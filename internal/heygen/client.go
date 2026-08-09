package heygen

import (
	"context"
	"fmt"
	"strings"
	"time"
)

// Session holds resolved auth material for one pool account.
// Web Seedance2 path uses AccessToken (Bearer from pacific login).
// Developer API path may use APIKey (X-Api-Key).
type Session struct {
	AccountID   int64
	Label       string
	Email       string
	Password    string
	AccessToken string
	// SessionCookie is optional heygen_session cookie for web API.
	SessionCookie string
	APIKey        string
	Proxy         string
}

// VideoCreateRequest is the provider-facing pure model generation request.
type VideoCreateRequest struct {
	Prompt      string
	Model       string // seedance_2 / seedance_pro aliases
	Resolution  string
	Duration    int
	AspectRatio string
	ImageURL    string
	EndFrameURL string
	Text        string
}

// VideoResult is a completed generation.
type VideoResult struct {
	GenerationID string
	MP4URL       string
	ThumbnailURL string
	CreditCost   int64
	Resolution   string
	Duration     int
	Model        string
}

// ErrorKind classifies provider failures for pool rotation.
type ErrorKind string

const (
	KindAuth           ErrorKind = "authentication"
	KindInvalidRequest ErrorKind = "invalid_request"
	KindRateLimit      ErrorKind = "rate_limit"
	KindTimeout        ErrorKind = "timeout"
	KindDepleted       ErrorKind = "depleted"
	KindUnavailable    ErrorKind = "unavailable"
	KindUnknown        ErrorKind = "unknown"
)

// ProviderError is a classified provider failure.
type ProviderError struct {
	Kind    ErrorKind
	Message string
	Status  int
}

func (e *ProviderError) Error() string {
	if e == nil {
		return "provider error"
	}
	return e.Message
}

// Client is the HeyGen driver interface.
type Client interface {
	// ResolveSession builds a usable session. apiKey may be empty when password login is used.
	ResolveSession(ctx context.Context, accountID int64, label, apiKey, password, proxy string) (Session, error)
	GetBalance(ctx context.Context, session Session) (int64, error)
	CreateVideo(ctx context.Context, session Session, req VideoCreateRequest) (generationID string, estimatedCost int64, err error)
	WaitVideo(ctx context.Context, session Session, generationID string) (VideoResult, error)
	// LoginEmail performs web pacific login and returns packed credential (token[||cookie]) + balance.
	LoginEmail(ctx context.Context, email, password, proxy string) (packedCredential string, balance int64, err error)
	// ValidateCredential checks an access token / packed token||cookie / API key.
	ValidateCredential(ctx context.Context, accessTokenOrKey, proxy string) (balance int64, err error)
}

// MockClient implements Client for local tests.
type MockClient struct {
	Latency  time.Duration
	FailKind ErrorKind
	Balance  int64
	Cost     int64
}

// NewMock returns a working mock driver.
func NewMock() *MockClient {
	return &MockClient{
		Latency: 50 * time.Millisecond,
		Balance: 600,
		Cost:    60,
	}
}

func (m *MockClient) ResolveSession(_ context.Context, accountID int64, label, apiKey, password, proxy string) (Session, error) {
	if strings.TrimSpace(apiKey) == "" && strings.TrimSpace(password) == "" {
		return Session{}, &ProviderError{Kind: KindAuth, Message: "missing credentials", Status: 401}
	}
	tok := strings.TrimSpace(apiKey)
	if tok == "" {
		tok = "mock-access-token"
	}
	return Session{AccountID: accountID, Label: label, AccessToken: tok, APIKey: apiKey, Password: password, Proxy: proxy}, nil
}

func (m *MockClient) GetBalance(_ context.Context, _ Session) (int64, error) {
	return m.Balance, nil
}

func (m *MockClient) CreateVideo(ctx context.Context, session Session, req VideoCreateRequest) (string, int64, error) {
	if err := m.maybeFail(); err != nil {
		return "", 0, err
	}
	text := strings.TrimSpace(req.Text)
	if text == "" {
		text = strings.TrimSpace(req.Prompt)
	}
	if text == "" {
		return "", 0, &ProviderError{Kind: KindInvalidRequest, Message: "prompt is required", Status: 400}
	}
	select {
	case <-ctx.Done():
		return "", 0, &ProviderError{Kind: KindTimeout, Message: "create canceled", Status: 504}
	default:
	}
	id := fmt.Sprintf("mock-%d-%d", session.AccountID, time.Now().UnixNano())
	cost := m.Cost
	if cost <= 0 {
		cost = 60
	}
	return id, cost, nil
}

func (m *MockClient) WaitVideo(ctx context.Context, _ Session, generationID string) (VideoResult, error) {
	if err := m.maybeFail(); err != nil {
		return VideoResult{}, err
	}
	latency := m.Latency
	if latency <= 0 {
		latency = 20 * time.Millisecond
	}
	timer := time.NewTimer(latency)
	defer timer.Stop()
	select {
	case <-ctx.Done():
		return VideoResult{}, &ProviderError{Kind: KindTimeout, Message: "wait canceled", Status: 504}
	case <-timer.C:
	}
	cost := m.Cost
	if cost <= 0 {
		cost = 60
	}
	return VideoResult{
		GenerationID: generationID,
		MP4URL:       "https://interactive-examples.mdn.mozilla.net/media/cc0-videos/flower.mp4",
		CreditCost:   cost,
		Resolution:   "720p",
		Duration:     5,
		Model:        "seedance_2",
	}, nil
}

func (m *MockClient) LoginEmail(_ context.Context, email, password, _ string) (string, int64, error) {
	if strings.TrimSpace(email) == "" || strings.TrimSpace(password) == "" {
		return "", 0, &ProviderError{Kind: KindInvalidRequest, Message: "email and password required", Status: 400}
	}
	return PackTokenCookie("mock-access-token", "heygen_session=mock"), m.Balance, nil
}

func (m *MockClient) ValidateCredential(_ context.Context, cred, _ string) (int64, error) {
	if strings.TrimSpace(cred) == "" {
		return 0, &ProviderError{Kind: KindAuth, Message: "credential required", Status: 401}
	}
	return m.Balance, nil
}

func (m *MockClient) maybeFail() error {
	if m.FailKind == "" {
		return nil
	}
	status := 500
	switch m.FailKind {
	case KindAuth:
		status = 401
	case KindInvalidRequest:
		status = 400
	case KindRateLimit:
		status = 429
	case KindDepleted:
		status = 402
	case KindTimeout:
		status = 504
	}
	return &ProviderError{Kind: m.FailKind, Message: string(m.FailKind), Status: status}
}

// ClassifyHTTP maps status codes / body hints to ErrorKind.
func ClassifyHTTP(status int, body string) ErrorKind {
	lower := strings.ToLower(body)
	switch {
	case status == 401 || status == 403:
		return KindAuth
	case status == 400 || status == 422:
		return KindInvalidRequest
	case status == 429:
		if strings.Contains(lower, "quota") || strings.Contains(lower, "credit") || strings.Contains(lower, "balance") {
			return KindDepleted
		}
		return KindRateLimit
	case status == 402:
		return KindDepleted
	case status == 408 || status == 504:
		return KindTimeout
	case status >= 500:
		return KindUnavailable
	default:
		if strings.Contains(lower, "insufficient") || strings.Contains(lower, "quota") ||
			strings.Contains(lower, "credit") || strings.Contains(lower, "balance") {
			return KindDepleted
		}
		return KindUnknown
	}
}
