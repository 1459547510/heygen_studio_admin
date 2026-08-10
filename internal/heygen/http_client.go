package heygen

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/url"
	"strings"
	"time"
)

const (
	// Web API base used by generate-b-roll / Seedance 2.
	webBaseURL = "https://api2.heygen.com"
	// Developer API base (quota etc.).
	devBaseURL = "https://api.heygen.com"
	userAgent  = "heygenstudio/1.0"
)

// HTTPClient talks to HeyGen web Seedance2 APIs.
type HTTPClient struct {
	WebBaseURL   string
	DevBaseURL   string
	HTTPClient   *http.Client
	PollInterval time.Duration
	PollTimeout  time.Duration
}

// NewHTTP builds a live HeyGen web driver.
func NewHTTP() *HTTPClient {
	return &HTTPClient{
		WebBaseURL: webBaseURL,
		DevBaseURL: devBaseURL,
		HTTPClient: &http.Client{
			Timeout: 60 * time.Second,
			Transport: &http.Transport{
				Proxy: http.ProxyFromEnvironment,
				DialContext: (&net.Dialer{
					Timeout:   15 * time.Second,
					KeepAlive: 30 * time.Second,
				}).DialContext,
				MaxIdleConns:          32,
				IdleConnTimeout:       90 * time.Second,
				TLSHandshakeTimeout:   15 * time.Second,
				ExpectContinueTimeout: 1 * time.Second,
			},
		},
		PollInterval: 5 * time.Second,
		PollTimeout:  12 * time.Minute,
	}
}

func (h *HTTPClient) webBase() string {
	if strings.TrimSpace(h.WebBaseURL) == "" {
		return webBaseURL
	}
	return strings.TrimRight(h.WebBaseURL, "/")
}

func (h *HTTPClient) clientFor(proxy string) *http.Client {
	proxy = strings.TrimSpace(proxy)
	if proxy == "" {
		if h.HTTPClient != nil {
			return h.HTTPClient
		}
		return http.DefaultClient
	}
	u, err := url.Parse(proxy)
	if err != nil {
		if h.HTTPClient != nil {
			return h.HTTPClient
		}
		return http.DefaultClient
	}
	tr := &http.Transport{
		Proxy: http.ProxyURL(u),
		DialContext: (&net.Dialer{
			Timeout:   15 * time.Second,
			KeepAlive: 30 * time.Second,
		}).DialContext,
		TLSHandshakeTimeout: 15 * time.Second,
	}
	timeout := 60 * time.Second
	if h.HTTPClient != nil && h.HTTPClient.Timeout > 0 {
		timeout = h.HTTPClient.Timeout
	}
	return &http.Client{Timeout: timeout, Transport: tr}
}

func (h *HTTPClient) ResolveSession(ctx context.Context, accountID int64, label, apiKey, password, proxy string) (Session, error) {
	label = strings.TrimSpace(label)
	apiKey = strings.TrimSpace(apiKey)
	password = strings.TrimSpace(password)
	email := label
	if !strings.Contains(email, "@") {
		email = ""
	}

	// Prefer stored access token first (avoid re-login wind-control).
	// Stored material may be "access_token" or "access_token||heygen_session=...".
	if apiKey != "" {
		tok, cookie := splitTokenCookie(apiKey)
		return Session{
			AccountID:     accountID,
			Label:         label,
			Email:         email,
			Password:      password,
			AccessToken:   tok,
			SessionCookie: cookie,
			APIKey:        apiKey,
			Proxy:         proxy,
		}, nil
	}

	if email != "" && password != "" {
		tok, _, err := h.LoginEmail(ctx, email, password, proxy)
		if err != nil {
			return Session{}, err
		}
		return Session{
			AccountID:   accountID,
			Label:       label,
			Email:       email,
			Password:    password,
			AccessToken: tok,
			Proxy:       proxy,
		}, nil
	}

	return Session{}, &ProviderError{Kind: KindAuth, Message: "missing access token and password", Status: 401}
}

type loginResponse struct {
	Code    int    `json:"code"`
	Message string `json:"message"`
	Data    struct {
		AccessToken  string `json:"access_token"`
		SessionToken string `json:"session_token"`
		Email        string `json:"email"`
		SpaceID      string `json:"space_id"`
	} `json:"data"`
}

type accountActionResponse struct {
	Code    int    `json:"code"`
	Message string `json:"message"`
}

func (h *HTTPClient) LoginEmail(ctx context.Context, email, password, proxy string) (string, int64, error) {
	email = strings.TrimSpace(email)
	password = strings.TrimSpace(password)
	if email == "" || password == "" {
		return "", 0, &ProviderError{Kind: KindInvalidRequest, Message: "email and password required", Status: 400}
	}
	payload := map[string]any{
		"login_type":  "email",
		"account":     email,
		"password":    password,
		"fingerprint": fmt.Sprintf("heygenstudio-%d", time.Now().UnixNano()),
	}
	raw, _ := json.Marshal(payload)
	body, status, hdrs, err := h.doFull(ctx, Session{Proxy: proxy}, http.MethodPost, h.webBase()+"/v1/pacific/login", raw, false)
	if err != nil {
		return "", 0, err
	}
	if status >= 400 {
		return "", 0, &ProviderError{Kind: ClassifyHTTP(status, string(body)), Message: extractErrorMessage(body, status), Status: status}
	}
	var parsed loginResponse
	if err := json.Unmarshal(body, &parsed); err != nil {
		return "", 0, &ProviderError{Kind: KindUnavailable, Message: "invalid login response", Status: 502}
	}
	if parsed.Code != 0 && parsed.Code != 100 {
		msg := parsed.Message
		if msg == "" {
			msg = "login failed"
		}
		return "", 0, &ProviderError{Kind: KindAuth, Message: msg, Status: 401}
	}
	tok := strings.TrimSpace(parsed.Data.AccessToken)
	if tok == "" {
		return "", 0, &ProviderError{Kind: KindAuth, Message: "login returned empty access_token", Status: 401}
	}
	cookie := extractSetCookie(hdrs, "heygen_session")
	if cookie == "" && strings.TrimSpace(parsed.Data.SessionToken) != "" {
		cookie = buildHeygenSessionCookie(parsed.Data.SessionToken)
	}
	packed := PackTokenCookie(tok, cookie)
	// Account login is only considered successful when the real quota is readable.
	bal, balErr := h.GetBalance(ctx, Session{AccessToken: tok, SessionCookie: cookie, Proxy: proxy})
	if balErr != nil {
		return "", 0, balErr
	}
	if bal < 0 {
		return "", 0, &ProviderError{Kind: KindUnavailable, Message: "quota lookup failed after login", Status: 503}
	}
	return packed, bal, nil
}

// RequestPasswordReset asks HeyGen to send an account verification code.
func (h *HTTPClient) RequestPasswordReset(ctx context.Context, email, proxy string) error {
	email = strings.TrimSpace(email)
	if email == "" {
		return &ProviderError{Kind: KindInvalidRequest, Message: "email is required", Status: 400}
	}
	return h.accountAction(ctx, proxy, "/v1/pacific/account/email.request", map[string]any{
		"product_type": "pacific",
		"email":        email,
	})
}

// VerifyPasswordReset verifies the code before a password update.
func (h *HTTPClient) VerifyPasswordReset(ctx context.Context, email, code, proxy string) error {
	if strings.TrimSpace(email) == "" || strings.TrimSpace(code) == "" {
		return &ProviderError{Kind: KindInvalidRequest, Message: "email and verification code required", Status: 400}
	}
	return h.accountAction(ctx, proxy, "/v1/pacific/account/email.verify", map[string]any{
		"email": strings.TrimSpace(email),
		"code":  strings.TrimSpace(code),
	})
}

// UpdatePassword applies a verified reset code to the HeyGen account.
func (h *HTTPClient) UpdatePassword(ctx context.Context, email, code, password, proxy string) error {
	if strings.TrimSpace(email) == "" || strings.TrimSpace(code) == "" || strings.TrimSpace(password) == "" {
		return &ProviderError{Kind: KindInvalidRequest, Message: "email, verification code, and password required", Status: 400}
	}
	return h.accountAction(ctx, proxy, "/v1/pacific/account/password.update", map[string]any{
		"email":         strings.TrimSpace(email),
		"new_password":  password,
		"verified_code": strings.TrimSpace(code),
	})
}

func (h *HTTPClient) accountAction(ctx context.Context, proxy, path string, payload map[string]any) error {
	raw, err := json.Marshal(payload)
	if err != nil {
		return err
	}
	body, status, _, err := h.doFull(ctx, Session{Proxy: proxy}, http.MethodPost, h.webBase()+path, raw, false)
	if err != nil {
		return err
	}
	if status >= 400 {
		return &ProviderError{Kind: ClassifyHTTP(status, string(body)), Message: extractErrorMessage(body, status), Status: status}
	}
	var parsed accountActionResponse
	if err := json.Unmarshal(body, &parsed); err != nil {
		return &ProviderError{Kind: KindUnavailable, Message: "invalid account response", Status: 502}
	}
	if parsed.Code != 0 && parsed.Code != 100 {
		message := strings.TrimSpace(parsed.Message)
		if message == "" {
			message = "HeyGen account action failed"
		}
		return &ProviderError{Kind: KindAuth, Message: message, Status: 401}
	}
	return nil
}

func (h *HTTPClient) ValidateCredential(ctx context.Context, accessTokenOrKey, proxy string) (int64, error) {
	tok, cookie := splitTokenCookie(accessTokenOrKey)
	if tok == "" {
		return 0, &ProviderError{Kind: KindAuth, Message: "credential required", Status: 401}
	}
	session := Session{AccessToken: tok, SessionCookie: cookie, Proxy: proxy}
	// Validate by listing seedance generations (read-only, no credit burn).
	body, status, err := h.do(ctx, session, http.MethodGet, h.webBase()+"/v1/seedance2.list", nil, true)
	if err != nil {
		return -1, err
	}
	if status >= 400 {
		return -1, &ProviderError{Kind: ClassifyHTTP(status, string(body)), Message: extractErrorMessage(body, status), Status: status}
	}
	if bal, bErr := h.GetBalance(ctx, session); bErr == nil {
		return bal, nil
	}
	return 0, nil
}

type creditListResponse struct {
	Code int `json:"code"`
	Data any `json:"data"`
}

func (h *HTTPClient) GetBalance(ctx context.Context, session Session) (int64, error) {
	// Real web credits for Seedance/B-roll live under usage.report plan_info.available_quota_v2.
	body, status, err := h.do(ctx, session, http.MethodGet, h.webBase()+"/v1/space/usage.report", nil, true)
	if err != nil {
		return -1, err
	}
	if status >= 400 {
		return -1, &ProviderError{Kind: ClassifyHTTP(status, string(body)), Message: extractErrorMessage(body, status), Status: status}
	}
	if bal, ok := parsePlanCredits(body); ok {
		return bal, nil
	}
	return -1, nil
}

func parsePlanCredits(body []byte) (int64, bool) {
	var root map[string]any
	if err := json.Unmarshal(body, &root); err != nil {
		return 0, false
	}
	data, _ := root["data"].(map[string]any)
	if data == nil {
		return 0, false
	}
	plan, _ := data["plan_info"].(map[string]any)
	if plan == nil {
		return 0, false
	}
	quota, _ := plan["available_quota_v2"].(map[string]any)
	if quota == nil {
		return 0, false
	}
	// Seedance / generate-b-roll primarily burns plan_credit.
	// Fall back to free b_roll credits when plan_credit missing.
	for _, key := range []string{"plan_credit", "b_roll_free_credit", "generative_credits", "unlimited_regular"} {
		item, _ := quota[key].(map[string]any)
		if item == nil {
			continue
		}
		if n, ok := asInt64(item["amount"]); ok {
			return n, true
		}
	}
	return 0, false
}

type seedanceSubmitRequest struct {
	Prompt      string `json:"prompt"`
	Duration    int    `json:"duration"`
	AspectRatio string `json:"aspect_ratio"`
	Resolution  string `json:"resolution"`
}

type seedanceSubmitResponse struct {
	Code    int    `json:"code"`
	Message string `json:"message"`
	Data    struct {
		VideoID string `json:"video_id"`
	} `json:"data"`
}

func (h *HTTPClient) CreateVideo(ctx context.Context, session Session, req VideoCreateRequest) (string, int64, error) {
	prompt := strings.TrimSpace(req.Prompt)
	if prompt == "" {
		prompt = strings.TrimSpace(req.Text)
	}
	if prompt == "" {
		return "", 0, &ProviderError{Kind: KindInvalidRequest, Message: "prompt is required", Status: 400}
	}
	if strings.TrimSpace(session.AccessToken) == "" {
		return "", 0, &ProviderError{Kind: KindAuth, Message: "missing access token", Status: 401}
	}

	// Pure Seedance2 only for now (user request).
	if !isSeedanceModel(req.Model) {
		// Still route unknown/default to seedance_2.
		if strings.TrimSpace(req.Model) != "" && !isSeedanceAlias(req.Model) {
			return "", 0, &ProviderError{Kind: KindInvalidRequest, Message: "only seedance_2 pure model is supported on web path", Status: 400}
		}
	}

	duration := req.Duration
	if duration <= 0 {
		duration = 4 // Seedance UI minimum; keep tests cheap
	}
	aspect := strings.TrimSpace(req.AspectRatio)
	if aspect == "" {
		aspect = "16:9"
	}
	resolution := strings.ToLower(strings.TrimSpace(req.Resolution))
	if resolution == "" {
		resolution = "720p"
	}

	payload := seedanceSubmitRequest{
		Prompt:      prompt,
		Duration:    duration,
		AspectRatio: aspect,
		Resolution:  resolution,
	}
	raw, err := json.Marshal(payload)
	if err != nil {
		return "", 0, err
	}
	body, status, err := h.do(ctx, session, http.MethodPost, h.webBase()+"/v1/seedance2/submit", raw, true)
	if err != nil {
		return "", 0, err
	}
	// One re-login retry on auth failure when password is available.
	if status == 401 || status == 403 {
		if session.Email != "" && session.Password != "" {
			if packed, _, lerr := h.LoginEmail(ctx, session.Email, session.Password, session.Proxy); lerr == nil && packed != "" {
				tok, cookie := splitTokenCookie(packed)
				session.AccessToken = tok
				session.SessionCookie = cookie
				session.APIKey = packed
				body, status, err = h.do(ctx, session, http.MethodPost, h.webBase()+"/v1/seedance2/submit", raw, true)
				if err != nil {
					return "", 0, err
				}
			}
		}
	}
	if status >= 400 {
		return "", 0, &ProviderError{Kind: ClassifyHTTP(status, string(body)), Message: extractErrorMessage(body, status), Status: status}
	}
	var parsed seedanceSubmitResponse
	if err := json.Unmarshal(body, &parsed); err != nil {
		return "", 0, &ProviderError{Kind: KindUnavailable, Message: "invalid seedance2 submit response", Status: 502}
	}
	if parsed.Code != 0 && parsed.Code != 100 {
		msg := parsed.Message
		if msg == "" {
			msg = "seedance2 submit failed"
		}
		return "", 0, &ProviderError{Kind: ClassifyHTTP(status, msg), Message: msg, Status: status}
	}
	id := strings.TrimSpace(parsed.Data.VideoID)
	if id == "" {
		return "", 0, &ProviderError{Kind: KindUnavailable, Message: "empty video_id", Status: 502}
	}
	// Coarse estimate; pool learns from balance delta when available.
	estimate := int64(duration) * 4
	if resolution == "1080p" {
		estimate *= 2
	}
	return id, estimate, nil
}

type seedanceBatchResponse struct {
	Code    int    `json:"code"`
	Message string `json:"message"`
	Data    struct {
		Generations []seedanceGen `json:"generations"`
	} `json:"data"`
}

type seedanceGen struct {
	VideoID      string `json:"video_id"`
	Prompt       string `json:"prompt"`
	Ratio        string `json:"ratio"`
	Duration     int    `json:"duration"`
	Resolution   string `json:"resolution"`
	Title        string `json:"title"`
	Status       string `json:"status"`
	VideoURL     string `json:"video_url"`
	ErrorMessage string `json:"error_message"`
}

func (h *HTTPClient) WaitVideo(ctx context.Context, session Session, generationID string) (VideoResult, error) {
	interval := h.PollInterval
	if interval <= 0 {
		interval = 5 * time.Second
	}
	deadline := time.Now().Add(h.PollTimeout)
	if h.PollTimeout <= 0 {
		deadline = time.Now().Add(12 * time.Minute)
	}

	for {
		if err := ctx.Err(); err != nil {
			return VideoResult{}, &ProviderError{Kind: KindTimeout, Message: "wait canceled", Status: 504}
		}
		if time.Now().After(deadline) {
			return VideoResult{}, &ProviderError{Kind: KindTimeout, Message: "video generation timed out", Status: 504}
		}

		payload, _ := json.Marshal(map[string]any{"video_ids": []string{generationID}})
		body, status, err := h.do(ctx, session, http.MethodPost, h.webBase()+"/v1/seedance2.batch_get", payload, true)
		if err != nil {
			return VideoResult{}, err
		}
		if status >= 400 {
			return VideoResult{}, &ProviderError{Kind: ClassifyHTTP(status, string(body)), Message: extractErrorMessage(body, status), Status: status}
		}
		var parsed seedanceBatchResponse
		if err := json.Unmarshal(body, &parsed); err != nil {
			return VideoResult{}, &ProviderError{Kind: KindUnavailable, Message: "invalid seedance2 batch_get response", Status: 502}
		}
		var gen *seedanceGen
		for i := range parsed.Data.Generations {
			if parsed.Data.Generations[i].VideoID == generationID {
				gen = &parsed.Data.Generations[i]
				break
			}
		}
		if gen == nil {
			// fall through to wait
		} else {
			st := strings.ToLower(strings.TrimSpace(gen.Status))
			switch st {
			case "completed", "success", "done":
				mp4 := strings.TrimSpace(gen.VideoURL)
				if mp4 == "" {
					return VideoResult{}, &ProviderError{Kind: KindUnavailable, Message: "completed without video_url", Status: 502}
				}
				return VideoResult{
					GenerationID: generationID,
					MP4URL:       mp4,
					Resolution:   gen.Resolution,
					Duration:     gen.Duration,
					Model:        "seedance_2",
				}, nil
			case "failed", "error", "canceled", "cancelled":
				msg := strings.TrimSpace(gen.ErrorMessage)
				if msg == "" {
					msg = "seedance2 generation failed"
				}
				return VideoResult{}, &ProviderError{Kind: ClassifyHTTP(status, msg), Message: msg, Status: 502}
			}
		}

		timer := time.NewTimer(interval)
		select {
		case <-ctx.Done():
			timer.Stop()
			return VideoResult{}, &ProviderError{Kind: KindTimeout, Message: "wait canceled", Status: 504}
		case <-timer.C:
		}
	}
}

func (h *HTTPClient) do(ctx context.Context, session Session, method, fullURL string, body []byte, authed bool) ([]byte, int, error) {
	raw, status, _, err := h.doFull(ctx, session, method, fullURL, body, authed)
	return raw, status, err
}

func (h *HTTPClient) doFull(ctx context.Context, session Session, method, fullURL string, body []byte, authed bool) ([]byte, int, http.Header, error) {
	var rdr io.Reader
	if body != nil {
		rdr = bytes.NewReader(body)
	}
	req, err := http.NewRequestWithContext(ctx, method, fullURL, rdr)
	if err != nil {
		return nil, 0, nil, err
	}
	req.Header.Set("Accept", "application/json")
	req.Header.Set("User-Agent", userAgent)
	req.Header.Set("Origin", "https://app.heygen.com")
	req.Header.Set("Referer", "https://app.heygen.com/apps/generate-b-roll")
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	if authed {
		tok := strings.TrimSpace(session.AccessToken)
		cookie := strings.TrimSpace(session.SessionCookie)
		if tok == "" {
			t2, c2 := splitTokenCookie(session.APIKey)
			tok = t2
			if cookie == "" {
				cookie = c2
			}
		} else if cookie == "" {
			_, c2 := splitTokenCookie(session.APIKey)
			cookie = c2
		}
		if tok != "" {
			req.Header.Set("Authorization", "Bearer "+tok)
		}
		if cookie != "" {
			// Accept either "heygen_session=..." or full cookie string.
			req.Header.Set("Cookie", cookie)
		}
	}
	// Login endpoint uses auth.heygen origin.
	if strings.Contains(fullURL, "/pacific/login") || strings.Contains(fullURL, "/pacific/account/") {
		req.Header.Set("Origin", "https://auth.heygen.com")
		req.Header.Set("Referer", "https://auth.heygen.com/login")
	}
	cli := h.clientFor(session.Proxy)
	resp, err := cli.Do(req)
	if err != nil {
		return nil, 0, nil, &ProviderError{Kind: KindUnavailable, Message: "heygen request failed: " + err.Error(), Status: 503}
	}
	defer resp.Body.Close()
	raw, err := io.ReadAll(io.LimitReader(resp.Body, 4<<20))
	if err != nil {
		return nil, resp.StatusCode, resp.Header, &ProviderError{Kind: KindUnavailable, Message: "read body failed", Status: 502}
	}
	return raw, resp.StatusCode, resp.Header, nil
}

func splitTokenCookie(raw string) (token, cookie string) {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return "", ""
	}
	if i := strings.Index(raw, "||"); i >= 0 {
		return strings.TrimSpace(raw[:i]), strings.TrimSpace(raw[i+2:])
	}
	return raw, ""
}

// PackTokenCookie stores access token and optional session cookie in one field.
func PackTokenCookie(token, cookie string) string {
	token = strings.TrimSpace(token)
	cookie = strings.TrimSpace(cookie)
	if cookie == "" {
		return token
	}
	if !strings.Contains(cookie, "=") {
		cookie = "heygen_session=" + cookie
	}
	return token + "||" + cookie
}

func extractSetCookie(h http.Header, name string) string {
	if h == nil {
		return ""
	}
	// Go joins Set-Cookie; parse each value carefully.
	for _, line := range h.Values("Set-Cookie") {
		line = strings.TrimSpace(line)
		if line == "" {
			continue
		}
		// first segment is name=value
		part := strings.SplitN(line, ";", 2)[0]
		if strings.HasPrefix(part, name+"=") {
			return part
		}
	}
	// fallback: raw header may be comma-joined on some transports
	raw := h.Get("Set-Cookie")
	if strings.Contains(raw, name+"=") {
		idx := strings.Index(raw, name+"=")
		rest := raw[idx:]
		return strings.SplitN(rest, ";", 2)[0]
	}
	return ""
}

func buildHeygenSessionCookie(sessionToken string) string {
	sessionToken = strings.TrimSpace(sessionToken)
	if sessionToken == "" {
		return ""
	}
	// Observed web cookie is base64(json{"session_token":"..."}).
	payload, _ := json.Marshal(map[string]string{"session_token": sessionToken})
	enc := base64.StdEncoding.EncodeToString(payload)
	return "heygen_session=" + enc
}

func isSeedanceModel(model string) bool {
	return isSeedanceAlias(model)
}

func isSeedanceAlias(model string) bool {
	m := strings.ToLower(strings.TrimSpace(model))
	m = strings.ReplaceAll(m, "-", "_")
	switch m {
	case "", "default", "heygen", "seedance", "seedance_2", "seedance2", "seedance_pro", "seedancepro", "sd2", "seedance_2.0", "seedance2.0":
		return true
	default:
		return strings.Contains(m, "seedance")
	}
}

func extractErrorMessage(body []byte, status int) string {
	if len(body) == 0 {
		return fmt.Sprintf("http %d", status)
	}
	var wrap struct {
		Error   any    `json:"error"`
		Message string `json:"message"`
		Msg     string `json:"msg"`
		Code    any    `json:"code"`
	}
	if err := json.Unmarshal(body, &wrap); err == nil {
		if wrap.Message != "" {
			return strings.TrimSpace(wrap.Message)
		}
		if wrap.Msg != "" {
			return strings.TrimSpace(wrap.Msg)
		}
		if s := formatAny(wrap.Error); s != "" {
			return s
		}
	}
	s := strings.TrimSpace(string(body))
	if len(s) > 280 {
		return s[:280]
	}
	return s
}

func formatAny(v any) string {
	if v == nil {
		return ""
	}
	switch t := v.(type) {
	case string:
		return strings.TrimSpace(t)
	case map[string]any:
		if m, ok := t["message"].(string); ok {
			return strings.TrimSpace(m)
		}
	}
	b, _ := json.Marshal(v)
	s := strings.TrimSpace(string(b))
	if s == "null" || s == "{}" || s == `""` {
		return ""
	}
	if len(s) > 280 {
		return s[:280]
	}
	return s
}

func asInt64(v any) (int64, bool) {
	switch t := v.(type) {
	case float64:
		return int64(t), true
	case int:
		return int64(t), true
	case int64:
		return t, true
	case json.Number:
		n, err := t.Int64()
		return n, err == nil
	case string:
		var n int64
		_, err := fmt.Sscanf(t, "%d", &n)
		return n, err == nil
	default:
		return 0, false
	}
}
