package server

import (
	"context"
	"errors"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/heygen-studio/heygenstudio/internal/mailbridge"
	"github.com/heygen-studio/heygenstudio/internal/service"
	"github.com/heygen-studio/heygenstudio/internal/store"
	"github.com/heygen-studio/heygenstudio/internal/subscription"
)

func (s *Server) handleAdminPage(c *gin.Context) {
	c.Data(http.StatusOK, "text/html; charset=utf-8", []byte(adminHTML))
}

func (s *Server) handleAdminPool(c *gin.Context) {
	ready, depleted, disabled, total, err := s.store.PoolSummary()
	if err != nil {
		writeError(c, http.StatusInternalServerError, "pool summary failed")
		return
	}
	running, _ := s.store.CountJobsByStatus(store.JobRunning)
	accounts, err := s.store.ListAccounts(true)
	if err != nil {
		writeError(c, http.StatusInternalServerError, "list accounts failed")
		return
	}
	list := make([]gin.H, 0, len(accounts))
	for _, a := range accounts {
		list = append(list, gin.H{
			"id":                a.ID,
			"label":             a.Label,
			"balance":           a.Balance,
			"available_credits": a.AvailableCredits,
			"status":            a.Status,
			"enabled":           a.Enabled,
			"last_error":        a.LastError,
			"disabled_reason":   a.DisabledReason,
			"password_stored":   a.PasswordStored,
			"proxy":             a.Proxy,
			"last_used_at":      a.LastUsedAt,
			"last_checked_at":   a.LastCheckedAt,
		})
	}
	c.JSON(http.StatusOK, gin.H{
		"summary": gin.H{
			"ready":         ready,
			"depleted":      depleted,
			"disabled":      disabled,
			"total_balance": total,
			"running":       running,
		},
		"accounts": list,
	})
}

func (s *Server) handleAdminLogs(c *gin.Context) {
	logs, err := s.store.ListGenerationLogs(100)
	if err != nil {
		writeError(c, http.StatusInternalServerError, "list logs failed")
		return
	}
	c.JSON(http.StatusOK, gin.H{"logs": logs})
}

func (s *Server) handleAdminCredits(c *gin.Context) {
	rows, err := s.store.ListCreditEstimates()
	if err != nil {
		writeError(c, http.StatusInternalServerError, "list estimates failed")
		return
	}
	c.JSON(http.StatusOK, gin.H{"estimates": rows})
}

func (s *Server) handleAdminModels(c *gin.Context) {
	c.JSON(http.StatusOK, gin.H{"models": service.ListVideoModels()})
}

func (s *Server) handleAdminImport(c *gin.Context) {
	var body struct {
		Label    string `json:"label"`
		Email    string `json:"email"`
		Password string `json:"password"`
		APIKey   string `json:"api_key"`
		Proxy    string `json:"proxy"`
		Balance  int64  `json:"balance"`
		Offline  bool   `json:"offline"`
		Login    bool   `json:"login"`
	}
	if err := c.ShouldBindJSON(&body); err != nil {
		writeError(c, http.StatusBadRequest, "invalid json")
		return
	}
	email := strings.TrimSpace(body.Email)
	if email == "" {
		email = strings.TrimSpace(body.Label)
	}
	var (
		acc store.Account
		err error
	)
	if strings.TrimSpace(body.Password) != "" && strings.Contains(email, "@") {
		if body.Login || !body.Offline {
			acc, err = s.pool.AddAccountWithPassword(c.Request.Context(), email, body.Password, body.Proxy)
		} else {
			acc, err = s.pool.ImportCredentials(email, body.Password, body.Proxy, body.Balance)
		}
	} else if body.Offline {
		acc, err = s.pool.ImportAPIKeyOffline(body.Label, body.APIKey, body.Proxy, body.Balance)
	} else {
		acc, err = s.pool.ImportAPIKey(c.Request.Context(), body.Label, body.APIKey, body.Proxy, body.Balance)
	}
	if err != nil {
		writePublicError(c, err)
		return
	}
	c.JSON(http.StatusOK, gin.H{"id": acc.ID, "label": acc.Label, "balance": acc.Balance, "status": acc.Status})
}

func (s *Server) handleAdminBatchImport(c *gin.Context) {
	var body struct {
		Proxy   string   `json:"proxy"`
		Balance int64    `json:"balance"`
		Offline bool     `json:"offline"`
		Keys    []string `json:"keys"`
		// Lines: one key per line, or label----key
		Lines string `json:"lines"`
	}
	if err := c.ShouldBindJSON(&body); err != nil {
		writeError(c, http.StatusBadRequest, "invalid json")
		return
	}
	type item struct {
		Label string
		Key   string
	}
	items := make([]item, 0)
	for _, k := range body.Keys {
		k = strings.TrimSpace(k)
		if k == "" {
			continue
		}
		items = append(items, item{Key: k})
	}
	for _, line := range strings.Split(body.Lines, "\n") {
		line = strings.TrimSpace(line)
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		label, key := "", line
		if i := strings.Index(line, "----"); i >= 0 {
			label = strings.TrimSpace(line[:i])
			key = strings.TrimSpace(line[i+4:])
		} else if parts := strings.SplitN(line, " ", 2); len(parts) == 2 {
			// label key
			label = strings.TrimSpace(parts[0])
			key = strings.TrimSpace(parts[1])
		}
		if key == "" {
			continue
		}
		items = append(items, item{Label: label, Key: key})
	}
	if len(items) == 0 {
		writeError(c, http.StatusBadRequest, "no keys to import")
		return
	}
	ok := make([]gin.H, 0, len(items))
	fail := make([]gin.H, 0)
	for _, it := range items {
		var (
			acc store.Account
			err error
		)
		if body.Offline {
			acc, err = s.pool.ImportCredentials(it.Label, it.Key, body.Proxy, body.Balance) // label=email, key=password when email
		} else {
			acc, err = s.pool.ImportAPIKey(c.Request.Context(), it.Label, it.Key, body.Proxy, body.Balance)
		}
		if err != nil {
			fail = append(fail, gin.H{"label": it.Label, "error": err.Error()})
			continue
		}
		ok = append(ok, gin.H{"id": acc.ID, "label": acc.Label, "balance": acc.Balance, "status": acc.Status})
	}
	c.JSON(http.StatusOK, gin.H{"imported": len(ok), "failed": len(fail), "accounts": ok, "errors": fail})
}

func (s *Server) handleAdminRelogin(c *gin.Context) {
	id, err := strconv.ParseInt(c.Param("id"), 10, 64)
	if err != nil {
		writeError(c, http.StatusBadRequest, "invalid id")
		return
	}
	acc, err := s.pool.ReLoginAccount(c.Request.Context(), id)
	if err != nil {
		writePublicError(c, err)
		return
	}
	// After re-login, force one balance pull so UI shows real plan_credit.
	if acc2, rerr := s.pool.RevalidateAccount(c.Request.Context(), id); rerr == nil {
		acc = acc2
	}
	c.JSON(http.StatusOK, gin.H{
		"id":              acc.ID,
		"label":           acc.Label,
		"balance":         acc.Balance,
		"status":          acc.Status,
		"password_stored": acc.PasswordStored,
	})
}

func (s *Server) handleAdminAccountLogin(c *gin.Context) {
	var body struct {
		Email    string `json:"email"`
		Password string `json:"password"`
		Proxy    string `json:"proxy"`
	}
	if err := c.ShouldBindJSON(&body); err != nil {
		writeError(c, http.StatusBadRequest, "invalid json")
		return
	}
	acc, err := s.pool.AddAccountWithPassword(c.Request.Context(), body.Email, body.Password, body.Proxy)
	if err != nil {
		writePublicError(c, err)
		return
	}
	c.JSON(http.StatusOK, gin.H{"id": acc.ID, "label": acc.Label, "balance": acc.Balance, "status": acc.Status})
}

func (s *Server) handleAdminImportCredentials(c *gin.Context) {
	var body struct {
		Email    string `json:"email"`
		Password string `json:"password"`
		Proxy    string `json:"proxy"`
		Balance  int64  `json:"balance"`
	}
	if err := c.ShouldBindJSON(&body); err != nil {
		writeError(c, http.StatusBadRequest, "invalid json")
		return
	}
	acc, err := s.pool.ImportCredentials(body.Email, body.Password, body.Proxy, body.Balance)
	if err != nil {
		writePublicError(c, err)
		return
	}
	c.JSON(http.StatusOK, gin.H{
		"id":              acc.ID,
		"label":           acc.Label,
		"balance":         acc.Balance,
		"status":          acc.Status,
		"password_stored": acc.PasswordStored,
		"note":            "password stored; session pending until login/relogin",
	})
}

func (s *Server) handleAdminBatchImportCredentials(c *gin.Context) {
	var body struct {
		Proxy   string `json:"proxy"`
		Balance int64  `json:"balance"`
		Lines   string `json:"lines"`
	}
	if err := c.ShouldBindJSON(&body); err != nil {
		writeError(c, http.StatusBadRequest, "invalid json")
		return
	}
	type item struct{ Email, Password string }
	items := make([]item, 0)
	for _, line := range strings.Split(body.Lines, "\n") {
		line = strings.TrimSpace(line)
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		email, pass := "", ""
		if i := strings.Index(line, "----"); i >= 0 {
			email = strings.TrimSpace(line[:i])
			pass = strings.TrimSpace(line[i+4:])
		} else if parts := strings.SplitN(line, " ", 2); len(parts) == 2 && strings.Contains(parts[0], "@") {
			email = strings.TrimSpace(parts[0])
			pass = strings.TrimSpace(parts[1])
		}
		if email == "" || pass == "" {
			continue
		}
		items = append(items, item{Email: email, Password: pass})
	}
	if len(items) == 0 {
		writeError(c, http.StatusBadRequest, "no accounts to import")
		return
	}
	ok := make([]gin.H, 0, len(items))
	fail := make([]gin.H, 0)
	for _, it := range items {
		acc, err := s.pool.ImportCredentials(it.Email, it.Password, body.Proxy, body.Balance)
		if err != nil {
			fail = append(fail, gin.H{"email": it.Email, "error": err.Error()})
			continue
		}
		ok = append(ok, gin.H{"id": acc.ID, "label": acc.Label, "status": acc.Status})
	}
	c.JSON(http.StatusOK, gin.H{"imported": len(ok), "failed": len(fail), "accounts": ok, "errors": fail})
}

func (s *Server) handleAdminRevalidate(c *gin.Context) {
	id, err := strconv.ParseInt(c.Param("id"), 10, 64)
	if err != nil {
		writeError(c, http.StatusBadRequest, "invalid id")
		return
	}
	// Balance-only refresh; does not force re-login.
	acc, err := s.pool.RevalidateAccount(c.Request.Context(), id)
	if err != nil {
		writePublicError(c, err)
		return
	}
	c.JSON(http.StatusOK, gin.H{"id": acc.ID, "label": acc.Label, "balance": acc.Balance, "status": acc.Status})
}

func (s *Server) handleAdminPatchAccount(c *gin.Context) {
	id, err := strconv.ParseInt(c.Param("id"), 10, 64)
	if err != nil {
		writeError(c, http.StatusBadRequest, "invalid id")
		return
	}
	var body struct {
		Enabled *bool `json:"enabled"`
	}
	if err := c.ShouldBindJSON(&body); err != nil {
		writeError(c, http.StatusBadRequest, "invalid json")
		return
	}
	if body.Enabled != nil {
		if err := s.store.SetAccountEnabled(id, *body.Enabled); err != nil {
			writeError(c, http.StatusNotFound, "account not found")
			return
		}
	}
	acc, err := s.store.GetAccount(id)
	if err != nil {
		writeError(c, http.StatusNotFound, "account not found")
		return
	}
	c.JSON(http.StatusOK, gin.H{"id": acc.ID, "enabled": acc.Enabled, "status": acc.Status})
}

func (s *Server) handleAdminDeleteAccount(c *gin.Context) {
	id, err := strconv.ParseInt(c.Param("id"), 10, 64)
	if err != nil {
		writeError(c, http.StatusBadRequest, "invalid id")
		return
	}
	if err := s.store.DeleteAccount(id); err != nil {
		writeError(c, http.StatusNotFound, "account not found")
		return
	}
	c.JSON(http.StatusOK, gin.H{"ok": true})
}

func (s *Server) handleAdminRefresh(c *gin.Context) {
	mode := strings.ToLower(strings.TrimSpace(s.cfg.ProviderMode))
	if mode != "http" && mode != "live" && mode != "heygen" {
		writeError(c, http.StatusConflict, "real quota sync requires HEYGENSTUDIO_PROVIDER=http")
		return
	}
	n, err := s.pool.RefreshAccountBalances(c.Request.Context())
	if err != nil {
		writeError(c, http.StatusInternalServerError, "refresh failed")
		return
	}
	c.JSON(http.StatusOK, gin.H{"updated": n})
}

func (s *Server) handleAdminHeyGenMailLink(c *gin.Context) {
	var body struct {
		Email        string `json:"email"`
		MailPassword string `json:"mail_password"`
		After        string `json:"after"`
	}
	if err := c.ShouldBindJSON(&body); err != nil {
		writeError(c, http.StatusBadRequest, "invalid json")
		return
	}
	email := strings.TrimSpace(body.Email)
	if email == "" {
		writeError(c, http.StatusBadRequest, "mailbox email required")
		return
	}
	after := time.Now()
	if strings.TrimSpace(body.After) != "" {
		if parsed, err := time.Parse(time.RFC3339Nano, strings.TrimSpace(body.After)); err == nil {
			after = parsed
		}
	}
	ctx, cancel := context.WithTimeout(c.Request.Context(), 2*time.Minute+5*time.Second)
	defer cancel()
	link, err := s.mailbox.FindHeyGenLink(ctx, email, body.MailPassword, after)
	if err != nil {
		if errors.Is(err, mailbridge.ErrLinkNotFound) {
			writeError(c, http.StatusNotFound, "HeyGen verification link not found")
			return
		}
		writeError(c, http.StatusBadGateway, err.Error())
		return
	}
	c.JSON(http.StatusOK, link)
}

func (s *Server) handleAdminStartSubscription(c *gin.Context) {
	var body subscription.StartRequest
	if err := c.ShouldBindJSON(&body); err != nil {
		writeError(c, http.StatusBadRequest, "invalid json")
		return
	}
	status, err := s.subscriptions.Start(body)
	if err != nil {
		writeError(c, http.StatusBadRequest, err.Error())
		return
	}
	c.JSON(http.StatusAccepted, status)
}

func (s *Server) handleAdminSubscriptionStatus(c *gin.Context) {
	status, ok := s.subscriptions.Get(c.Param("id"))
	if !ok {
		writeError(c, http.StatusNotFound, "subscription flow not found")
		return
	}
	c.JSON(http.StatusOK, status)
}

func (s *Server) handleAdminCancelSubscription(c *gin.Context) {
	if !s.subscriptions.Cancel(c.Param("id")) {
		writeError(c, http.StatusConflict, "subscription flow cannot be canceled")
		return
	}
	c.JSON(http.StatusOK, gin.H{"ok": true})
}

func (s *Server) handleAdminIntegration(c *gin.Context) {
	c.JSON(http.StatusOK, gin.H{
		"api_key_masked": s.apiKeys.Masked(),
		"base_url":       "http://" + s.cfg.Addr() + "/v1",
		"provider_mode":  s.cfg.ProviderMode,
		"health":         "http://" + s.cfg.Addr() + "/health",
	})
}

func (s *Server) handleAdminRotateKey(c *gin.Context) {
	var body struct {
		Password string `json:"password"`
	}
	_ = c.ShouldBindJSON(&body)
	if !subtleEqual(strings.TrimSpace(body.Password), s.cfg.AdminPassword) {
		writeError(c, http.StatusUnauthorized, "password required to rotate key")
		return
	}
	next, err := s.apiKeys.Rotate()
	if err != nil {
		writeError(c, http.StatusInternalServerError, "rotate failed: "+err.Error())
		return
	}
	c.JSON(http.StatusOK, gin.H{"api_key": next, "api_key_masked": s.apiKeys.Masked()})
}
