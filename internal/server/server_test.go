package server

import (
	"bytes"
	"encoding/json"
	"io"
	"net/http"
	"net/http/cookiejar"
	"net/http/httptest"
	"path/filepath"
	"strconv"
	"testing"
	"time"

	"github.com/heygen-studio/heygenstudio/internal/config"
	"github.com/heygen-studio/heygenstudio/internal/heygen"
	"github.com/heygen-studio/heygenstudio/internal/service"
	"github.com/heygen-studio/heygenstudio/internal/store"
)

func TestWebAPIRegression(t *testing.T) {
	testDir := t.TempDir()
	st, err := store.Open(filepath.Join(testDir, "web.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()

	cfg := config.Config{
		Host:          "127.0.0.1",
		Port:          "0",
		DBPath:        filepath.Join(testDir, "web.db"),
		SessionSecret: "web-regression-session-secret",
		AdminPassword: "web-admin-password",
		APIKey:        "web-api-key",
		APIKeyEnvFile: filepath.Join(testDir, "api-key.env"),
		ProviderMode:  "mock",
	}
	pool := service.NewHeyGenPool(st, heygen.NewMock())
	srv, err := New(cfg, st, pool)
	if err != nil {
		t.Fatal(err)
	}
	defer srv.Close()

	httpServer := httptest.NewServer(srv.Engine())
	defer httpServer.Close()
	jar, err := cookiejar.New(nil)
	if err != nil {
		t.Fatal(err)
	}
	client := &http.Client{Jar: jar}

	status, _ := requestJSON(t, client, http.MethodPost, httpServer.URL+"/admin/login", map[string]any{
		"password": cfg.AdminPassword,
	}, nil)
	requireStatus(t, "admin login", status, http.StatusOK)

	for _, path := range []string{
		"/admin/api/pool",
		"/admin/api/logs",
		"/admin/api/credit-estimates",
		"/admin/api/models",
		"/admin/api/integration",
	} {
		status, _ = requestJSON(t, client, http.MethodGet, httpServer.URL+path, nil, nil)
		requireStatus(t, path, status, http.StatusOK)
	}
	status, _ = requestJSON(t, client, http.MethodPost, httpServer.URL+"/admin/api/subscriptions", map[string]any{
		"email": "invalid",
	}, nil)
	requireStatus(t, "invalid subscription start", status, http.StatusBadRequest)
	status, _ = requestJSON(t, client, http.MethodGet, httpServer.URL+"/admin/api/subscriptions/missing", nil, nil)
	requireStatus(t, "missing subscription status", status, http.StatusNotFound)
	status, _ = requestJSON(t, client, http.MethodDelete, httpServer.URL+"/admin/api/subscriptions/missing", nil, nil)
	requireStatus(t, "missing subscription cancel", status, http.StatusConflict)

	status, imported := requestJSON(t, client, http.MethodPost, httpServer.URL+"/admin/api/accounts/import", map[string]any{
		"email":    "web-regression@example.test",
		"password": "test-password",
		"balance":  600,
		"offline":  true,
	}, nil)
	requireStatus(t, "email import", status, http.StatusOK)
	accountID := int64(imported["id"].(float64))
	accountPath := httpServer.URL + "/admin/api/accounts/" + strconv.FormatInt(accountID, 10)

	status, _ = requestJSON(t, client, http.MethodPost, httpServer.URL+"/admin/api/accounts/import", map[string]any{
		"label":   "token-regression",
		"api_key": "token-regression-key",
		"balance": 600,
		"offline": true,
	}, nil)
	requireStatus(t, "token import", status, http.StatusOK)

	status, _ = requestJSON(t, client, http.MethodPost, httpServer.URL+"/admin/api/accounts/batch-import", map[string]any{
		"lines":   "batch-regression@example.test----batch-password",
		"offline": true,
	}, nil)
	requireStatus(t, "batch import", status, http.StatusOK)

	status, _ = requestJSON(t, client, http.MethodPatch, accountPath, map[string]any{"enabled": false}, nil)
	requireStatus(t, "disable account", status, http.StatusOK)
	status, _ = requestJSON(t, client, http.MethodPatch, accountPath, map[string]any{"enabled": true}, nil)
	requireStatus(t, "enable account", status, http.StatusOK)
	status, _ = requestJSON(t, client, http.MethodPost, accountPath+"/revalidate", map[string]any{}, nil)
	requireStatus(t, "revalidate account", status, http.StatusOK)
	status, _ = requestJSON(t, client, http.MethodPost, accountPath+"/relogin", map[string]any{}, nil)
	requireStatus(t, "relogin account", status, http.StatusOK)
	status, _ = requestJSON(t, client, http.MethodPost, httpServer.URL+"/admin/api/accounts/refresh", map[string]any{}, nil)
	requireStatus(t, "mock refresh accounts", status, http.StatusConflict)

	videoBody := map[string]any{
		"model":        "seedance_pro",
		"resolution":   "720p",
		"aspect_ratio": "16:9",
		"duration":     4,
		"prompt":       "web regression mock",
	}
	status, generated := requestJSON(t, client, http.MethodPost, httpServer.URL+"/admin/api/videos/generations", videoBody, nil)
	requireStatus(t, "admin video generation", status, http.StatusOK)
	provider := generated["provider"].(map[string]any)
	if provider["model"] != "seedance_2" || int(provider["duration"].(float64)) != 4 {
		t.Fatalf("unexpected provider metadata: %#v", provider)
	}

	auth := map[string]string{"Authorization": "Bearer " + cfg.APIKey}
	status, _ = requestJSON(t, client, http.MethodGet, httpServer.URL+"/v1/models", nil, auth)
	requireStatus(t, "v1 models", status, http.StatusOK)
	asyncHeaders := map[string]string{
		"Authorization": "Bearer " + cfg.APIKey,
		"Prefer":        "respond-async",
	}
	status, queued := requestJSON(t, client, http.MethodPost, httpServer.URL+"/v1/videos/generations", videoBody, asyncHeaders)
	requireStatus(t, "async video generation", status, http.StatusAccepted)
	jobID := int64(queued["job_id"].(float64))
	jobPath := httpServer.URL + "/v1/videos/jobs/" + strconv.FormatInt(jobID, 10)
	waitForJobStatus(t, client, jobPath, auth, store.JobCompleted)

	status, _ = requestJSON(t, client, http.MethodGet, httpServer.URL+"/admin/api/logs", nil, nil)
	requireStatus(t, "generation logs", status, http.StatusOK)
	status, _ = requestJSON(t, client, http.MethodGet, httpServer.URL+"/admin/api/credit-estimates", nil, nil)
	requireStatus(t, "credit estimates", status, http.StatusOK)

	if err := srv.queue.Stop(); err != nil {
		t.Fatal(err)
	}
	status, pending := requestJSON(t, client, http.MethodPost, httpServer.URL+"/v1/videos/generations", videoBody, asyncHeaders)
	requireStatus(t, "pending video generation", status, http.StatusAccepted)
	pendingID := int64(pending["job_id"].(float64))
	pendingPath := httpServer.URL + "/v1/videos/jobs/" + strconv.FormatInt(pendingID, 10)
	status, canceled := requestJSON(t, client, http.MethodDelete, pendingPath, nil, auth)
	requireStatus(t, "cancel video job", status, http.StatusOK)
	if canceled["status"] != store.JobCanceled {
		t.Fatalf("expected canceled job, got %#v", canceled)
	}

	status, rotated := requestJSON(t, client, http.MethodPost, httpServer.URL+"/admin/api/integration/api-key/rotate", map[string]any{
		"password": cfg.AdminPassword,
	}, nil)
	requireStatus(t, "rotate api key", status, http.StatusOK)
	newKey := rotated["api_key"].(string)
	status, _ = requestJSON(t, client, http.MethodGet, httpServer.URL+"/v1/models", nil, auth)
	requireStatus(t, "old api key", status, http.StatusUnauthorized)
	status, _ = requestJSON(t, client, http.MethodGet, httpServer.URL+"/v1/models", nil, map[string]string{
		"Authorization": "Bearer " + newKey,
	})
	requireStatus(t, "rotated api key", status, http.StatusOK)

	status, _ = requestJSON(t, client, http.MethodDelete, accountPath, nil, nil)
	requireStatus(t, "delete account", status, http.StatusOK)
}

func requestJSON(t *testing.T, client *http.Client, method, url string, body any, headers map[string]string) (int, map[string]any) {
	t.Helper()
	var reader io.Reader
	if body != nil {
		raw, err := json.Marshal(body)
		if err != nil {
			t.Fatal(err)
		}
		reader = bytes.NewReader(raw)
	}
	req, err := http.NewRequest(method, url, reader)
	if err != nil {
		t.Fatal(err)
	}
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	for key, value := range headers {
		req.Header.Set(key, value)
	}
	resp, err := client.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	raw, err := io.ReadAll(resp.Body)
	if err != nil {
		t.Fatal(err)
	}
	payload := map[string]any{}
	if len(raw) > 0 {
		if err := json.Unmarshal(raw, &payload); err != nil {
			t.Fatalf("decode %s %s response: %v: %q", method, url, err, raw)
		}
	}
	return resp.StatusCode, payload
}

func requireStatus(t *testing.T, name string, got, want int) {
	t.Helper()
	if got != want {
		t.Fatalf("%s status: got %d want %d", name, got, want)
	}
}

func waitForJobStatus(t *testing.T, client *http.Client, url string, headers map[string]string, want string) {
	t.Helper()
	deadline := time.Now().Add(2 * time.Second)
	for time.Now().Before(deadline) {
		status, payload := requestJSON(t, client, http.MethodGet, url, nil, headers)
		requireStatus(t, "get video job", status, http.StatusOK)
		if payload["status"] == want {
			return
		}
		time.Sleep(20 * time.Millisecond)
	}
	t.Fatalf("job did not reach %q", want)
}
