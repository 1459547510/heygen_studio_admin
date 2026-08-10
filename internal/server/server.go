package server

import (
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/heygen-studio/heygenstudio/internal/config"
	"github.com/heygen-studio/heygenstudio/internal/heygen"
	"github.com/heygen-studio/heygenstudio/internal/mailbridge"
	"github.com/heygen-studio/heygenstudio/internal/service"
	"github.com/heygen-studio/heygenstudio/internal/store"
	"github.com/heygen-studio/heygenstudio/internal/subscription"
)

// Server is the HTTP surface for Sub2 + admin.
type Server struct {
	cfg           config.Config
	store         *store.Store
	pool          *service.HeyGenPool
	queue         *service.QueueManager
	engine        *gin.Engine
	apiKeys       *apiKeyStore
	loginLimiter  *loginLimiter
	mailbox       *mailbridge.Client
	subscriptions *subscription.Manager
}

// New wires routes and starts the async queue.
func New(cfg config.Config, st *store.Store, pool *service.HeyGenPool) (*Server, error) {
	if err := cfg.ValidateServerAuth(); err != nil {
		return nil, err
	}
	if err := st.SetCredentialKey(cfg.SessionSecret); err != nil {
		return nil, err
	}
	keys, err := newAPIKeyStore(cfg.APIKey, cfg.APIKeyEnvFile)
	if err != nil {
		return nil, err
	}
	q := service.NewQueueManager(pool, st)
	mailbox := mailbridge.New(mailbridge.Config{
		NodePath: cfg.MailNodePath,
		RootPath: cfg.MailBridgeRoot,
		Port:     cfg.MailBridgePort,
	})
	s := &Server{
		cfg:          cfg,
		store:        st,
		pool:         pool,
		queue:        q,
		apiKeys:      keys,
		loginLimiter: newLoginLimiter(5, 10*time.Minute),
		mailbox:      mailbox,
		subscriptions: subscription.NewManager(
			mailbox,
			heygen.NewHTTP(),
			pool,
			subscription.NewChromeFactory(cfg.ChromePath),
		),
	}
	gin.SetMode(gin.ReleaseMode)
	r := gin.New()
	r.Use(gin.Recovery())
	s.registerRoutes(r)
	s.engine = r
	q.Start()
	return s, nil
}

// Run listens on addr.
func (s *Server) Run(addr string) error {
	defer s.Close()
	return s.engine.Run(addr)
}

// Close stops background workers.
func (s *Server) Close() error {
	if s.subscriptions != nil {
		_ = s.subscriptions.Close()
	}
	if s.mailbox != nil {
		_ = s.mailbox.Close()
	}
	if s.queue != nil {
		return s.queue.Stop()
	}
	return nil
}

// Engine exposes gin for tests.
func (s *Server) Engine() *gin.Engine { return s.engine }

func (s *Server) registerRoutes(r *gin.Engine) {
	r.GET("/health", func(c *gin.Context) {
		c.JSON(http.StatusOK, gin.H{"status": "ok"})
	})

	v1 := r.Group("/v1")
	v1.Use(s.requireAPIKey)
	v1.POST("/videos/generations", s.handleGenerateVideo)
	v1.GET("/videos/jobs/:id", s.handleGetVideoJob)
	v1.DELETE("/videos/jobs/:id", s.handleCancelVideoJob)
	v1.GET("/models", s.handleModels)

	r.GET("/admin/login", s.handleAdminLoginPage)
	r.POST("/admin/login", s.handleAdminLogin)
	r.POST("/admin/logout", s.handleAdminLogout)

	admin := r.Group("/admin")
	admin.Use(s.requireAdminSession)
	admin.GET("", s.handleAdminPage)
	admin.GET("/", s.handleAdminPage)
	api := admin.Group("/api")
	api.GET("/pool", s.handleAdminPool)
	api.GET("/logs", s.handleAdminLogs)
	api.GET("/credit-estimates", s.handleAdminCredits)
	api.GET("/models", s.handleAdminModels)
	api.POST("/accounts/import", s.handleAdminImport)
	api.POST("/accounts/import-credentials", s.handleAdminImportCredentials)
	api.POST("/accounts/batch-import", s.handleAdminBatchImport)
	api.POST("/accounts/batch-import-credentials", s.handleAdminBatchImportCredentials)
	api.POST("/accounts/login", s.handleAdminAccountLogin)
	api.POST("/accounts/:id/relogin", s.handleAdminRelogin)
	api.POST("/accounts/:id/revalidate", s.handleAdminRevalidate)
	api.PATCH("/accounts/:id", s.handleAdminPatchAccount)
	api.DELETE("/accounts/:id", s.handleAdminDeleteAccount)
	api.POST("/accounts/refresh", s.handleAdminRefresh)
	api.POST("/mail/heygen-link", s.handleAdminHeyGenMailLink)
	api.POST("/subscriptions", s.handleAdminStartSubscription)
	api.GET("/subscriptions/:id", s.handleAdminSubscriptionStatus)
	api.DELETE("/subscriptions/:id", s.handleAdminCancelSubscription)
	api.GET("/integration", s.handleAdminIntegration)
	api.POST("/integration/api-key/rotate", s.handleAdminRotateKey) // Sub2 接入 Key，不是 HeyGen 账号
	api.POST("/videos/generations", s.handleGenerateVideo)
}

type videoGenerationRequest struct {
	Prompt      string `json:"prompt"`
	Model       string `json:"model"`
	AspectRatio string `json:"aspect_ratio"`
	Resolution  string `json:"resolution"`
	Duration    int    `json:"duration"`
	ImageURL    string `json:"image_url"`
	EndFrameURL string `json:"end_frame_url"`
}

func (s *Server) handleGenerateVideo(c *gin.Context) {
	body, err := io.ReadAll(io.LimitReader(c.Request.Body, 1<<20))
	if err != nil {
		writeError(c, http.StatusBadRequest, "invalid body")
		return
	}
	dec := json.NewDecoder(strings.NewReader(string(body)))
	dec.DisallowUnknownFields()
	var payload videoGenerationRequest
	if err := dec.Decode(&payload); err != nil {
		writeError(c, http.StatusBadRequest, "invalid json: "+err.Error())
		return
	}

	req := service.VideoRequest{
		Prompt:      payload.Prompt,
		Model:       payload.Model,
		AspectRatio: payload.AspectRatio,
		Resolution:  payload.Resolution,
		Duration:    payload.Duration,
		ImageURL:    payload.ImageURL,
		EndFrameURL: payload.EndFrameURL,
	}

	if prefersRespondAsync(c.Request.Header) {
		s.handleAsyncVideoGeneration(c, req)
		return
	}

	resp, err := s.pool.GenerateVideo(c.Request.Context(), req)
	if err != nil {
		writePublicError(c, err)
		return
	}
	c.JSON(http.StatusOK, resp)
}

func (s *Server) handleAsyncVideoGeneration(c *gin.Context, req service.VideoRequest) {
	normalized, err := service.NormalizeVideoRequest(req)
	if err != nil {
		writePublicError(c, err)
		return
	}
	id, err := s.queue.Enqueue(normalized)
	if err != nil {
		writeError(c, http.StatusInternalServerError, "Video job could not be created")
		return
	}
	statusURL := "/v1/videos/jobs/" + strconv.FormatInt(id, 10)
	c.Header("Preference-Applied", "respond-async")
	c.Header("Location", statusURL)
	c.Header("Cache-Control", "no-store")
	c.JSON(http.StatusAccepted, gin.H{
		"job_id":     id,
		"status":     store.JobPending,
		"status_url": statusURL,
	})
}

func (s *Server) handleGetVideoJob(c *gin.Context) {
	c.Header("Cache-Control", "no-store")
	id, err := strconv.ParseInt(c.Param("id"), 10, 64)
	if err != nil || id <= 0 {
		writeError(c, http.StatusNotFound, "Video job not found")
		return
	}
	job, err := s.queue.Get(id)
	if errors.Is(err, store.ErrNotFound) {
		writeError(c, http.StatusNotFound, "Video job not found")
		return
	}
	if err != nil {
		writeError(c, http.StatusInternalServerError, "Video job state unavailable")
		return
	}
	dto := gin.H{
		"job_id":     job.ID,
		"status":     job.Status,
		"status_url": "/v1/videos/jobs/" + strconv.FormatInt(job.ID, 10),
		"created_at": job.CreatedAt,
		"updated_at": job.UpdatedAt,
	}
	if job.Status == store.JobCompleted {
		if result, rErr := service.JobResultFromStore(job); rErr == nil && result != nil {
			dto["result"] = result
		}
	}
	if job.Status == store.JobFailed && job.ErrorMessage != "" {
		dto["error"] = gin.H{"message": job.ErrorMessage}
	}
	c.JSON(http.StatusOK, dto)
}

func (s *Server) handleCancelVideoJob(c *gin.Context) {
	c.Header("Cache-Control", "no-store")
	id, err := strconv.ParseInt(c.Param("id"), 10, 64)
	if err != nil || id <= 0 {
		writeError(c, http.StatusNotFound, "Video job not found")
		return
	}
	job, err := s.queue.Get(id)
	if errors.Is(err, store.ErrNotFound) {
		writeError(c, http.StatusNotFound, "Video job not found")
		return
	}
	if err != nil {
		writeError(c, http.StatusInternalServerError, "Video job state unavailable")
		return
	}
	if job.Status != store.JobPending {
		writeError(c, http.StatusConflict, "Video job cannot be canceled")
		return
	}
	if err := s.queue.Cancel(id); err != nil {
		job, _ = s.queue.Get(id)
		if job.Status != store.JobPending {
			writeError(c, http.StatusConflict, "Video job cannot be canceled")
			return
		}
		writeError(c, http.StatusInternalServerError, "Video job cancel failed")
		return
	}
	job, _ = s.queue.Get(id)
	c.JSON(http.StatusOK, gin.H{
		"job_id":     job.ID,
		"status":     job.Status,
		"status_url": "/v1/videos/jobs/" + strconv.FormatInt(job.ID, 10),
		"created_at": job.CreatedAt,
		"updated_at": job.UpdatedAt,
	})
}

func (s *Server) handleModels(c *gin.Context) {
	models := service.ListVideoModels()
	data := make([]gin.H, 0, len(models))
	for _, m := range models {
		data = append(data, gin.H{
			"id":         m.Slug,
			"object":     "model",
			"owned_by":   "heygen-studio",
			"resolution": m.Resolutions,
			"duration":   gin.H{"min": m.MinDuration, "max": m.MaxDuration, "default": m.DefaultDuration},
		})
	}
	c.JSON(http.StatusOK, gin.H{"object": "list", "data": data})
}

func prefersRespondAsync(header http.Header) bool {
	for _, value := range header.Values("Prefer") {
		for _, preference := range strings.Split(value, ",") {
			if strings.EqualFold(strings.Trim(preference, " \t"), "respond-async") {
				return true
			}
		}
	}
	return false
}

func writeError(c *gin.Context, status int, message string) {
	c.JSON(status, gin.H{"error": gin.H{"message": message}})
}

func writePublicError(c *gin.Context, err error) {
	var pub *service.PublicError
	if errors.As(err, &pub) && pub != nil {
		status := pub.Status
		if status < 400 {
			status = http.StatusInternalServerError
		}
		writeError(c, status, pub.Message)
		return
	}
	writeError(c, http.StatusInternalServerError, "internal error")
}
