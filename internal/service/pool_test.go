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
