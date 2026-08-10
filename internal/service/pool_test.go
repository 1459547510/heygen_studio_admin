package service

import (
	"context"
	"path/filepath"
	"testing"

	"github.com/heygen-studio/heygenstudio/internal/heygen"
	"github.com/heygen-studio/heygenstudio/internal/store"
)

func TestGenerateVideoMock(t *testing.T) {
	dir := t.TempDir()
	st, err := store.Open(filepath.Join(dir, "t.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()
	if err := st.SetCredentialKey("test-session-secret-for-pool"); err != nil {
		t.Fatal(err)
	}

	mock := heygen.NewMock()
	pool := NewHeyGenPool(st, mock)

	acc, err := pool.AddAccountWithPassword(context.Background(), "test@example.com", "pass", "")
	if err != nil {
		t.Fatal(err)
	}
	if acc.Balance != mock.Balance {
		t.Fatalf("expected balance %d got %d", mock.Balance, acc.Balance)
	}

	resp, err := pool.GenerateVideo(context.Background(), VideoRequest{
		Prompt:     "hello world",
		Model:      "seedance_pro",
		Resolution: "720p",
		Duration:   4,
	})
	if err != nil {
		t.Fatal(err)
	}
	if resp == nil || len(resp.Data) == 0 || resp.Data[0].MP4URL == "" {
		t.Fatalf("missing mp4: %+v", resp)
	}
	if resp.Provider.UsedAccountID != acc.ID {
		t.Fatalf("account id mismatch: %d vs %d", resp.Provider.UsedAccountID, acc.ID)
	}
	if resp.Provider.Model != "seedance_2" || resp.Provider.Resolution != "720p" || resp.Provider.Duration != 4 {
		t.Fatalf("request metadata mismatch: model=%q resolution=%q duration=%d", resp.Provider.Model, resp.Provider.Resolution, resp.Provider.Duration)
	}
}

func TestNormalizeRejectsEmptyPrompt(t *testing.T) {
	_, err := NormalizeVideoRequest(VideoRequest{Model: "seedance_pro"})
	if err == nil {
		t.Fatal("expected error")
	}
	pub, ok := err.(*PublicError)
	if !ok || pub.Status != 400 {
		t.Fatalf("expected 400 public error, got %#v", err)
	}
}

func TestGenerateVideoDoesNotSubmitWithUnknownBalance(t *testing.T) {
	dir := t.TempDir()
	st, err := store.Open(filepath.Join(dir, "t.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()
	if err := st.SetCredentialKey("test-session-secret-for-unknown-balance"); err != nil {
		t.Fatal(err)
	}

	client := &balanceUnavailableClient{MockClient: heygen.NewMock()}
	pool := NewHeyGenPool(st, client)
	if _, err := pool.ImportCredentials("unknown@example.test", "pass", "", 0); err != nil {
		t.Fatal(err)
	}

	_, err = pool.GenerateVideo(context.Background(), VideoRequest{
		Prompt:     "must not submit",
		Model:      "seedance_2",
		Resolution: "720p",
		Duration:   4,
	})
	if err == nil {
		t.Fatal("expected unavailable balance error")
	}
	if client.createCalls != 0 {
		t.Fatalf("provider create called %d times", client.createCalls)
	}
}

func TestAddAccountWithCredentialPersistsValidatedSession(t *testing.T) {
	st, err := store.Open(filepath.Join(t.TempDir(), "t.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()
	if err := st.SetCredentialKey("test-session-secret-for-browser-credential"); err != nil {
		t.Fatal(err)
	}
	client := heygen.NewMock()
	client.Balance = 725
	pool := NewHeyGenPool(st, client)
	acc, err := pool.AddAccountWithCredential(context.Background(), "browser@example.test", "browser-token", "Password9", "")
	if err != nil {
		t.Fatal(err)
	}
	if acc.Balance != 725 || !acc.PasswordStored || acc.APIKey != "browser-token" {
		t.Fatalf("unexpected persisted account: %+v", acc)
	}
}

func TestAddAccountDoesNotPersistWithoutQuota(t *testing.T) {
	dir := t.TempDir()
	st, err := store.Open(filepath.Join(dir, "t.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()
	if err := st.SetCredentialKey("test-session-secret-for-login-quota"); err != nil {
		t.Fatal(err)
	}

	pool := NewHeyGenPool(st, &unknownLoginQuotaClient{MockClient: heygen.NewMock()})
	if _, err := pool.AddAccountWithPassword(context.Background(), "unknown-login@example.test", "pass", ""); err == nil {
		t.Fatal("expected unavailable quota error")
	}
	accounts, err := st.ListAccounts(true)
	if err != nil {
		t.Fatal(err)
	}
	if len(accounts) != 0 {
		t.Fatalf("account persisted without quota: %+v", accounts)
	}
}

type balanceUnavailableClient struct {
	*heygen.MockClient
	createCalls int
}

type unknownLoginQuotaClient struct {
	*heygen.MockClient
}

func (c *unknownLoginQuotaClient) LoginEmail(context.Context, string, string, string) (string, int64, error) {
	return "session-token", -1, nil
}

func (c *balanceUnavailableClient) GetBalance(context.Context, heygen.Session) (int64, error) {
	return 0, &heygen.ProviderError{Kind: heygen.KindUnavailable, Message: "balance unavailable", Status: 503}
}

func (c *balanceUnavailableClient) CreateVideo(ctx context.Context, session heygen.Session, req heygen.VideoCreateRequest) (string, int64, error) {
	c.createCalls++
	return c.MockClient.CreateVideo(ctx, session, req)
}
