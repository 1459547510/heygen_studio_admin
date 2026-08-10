package heygen

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestPasswordResetFlowUsesOfficialAccountEndpoints(t *testing.T) {
	type request struct {
		Path string
		Body map[string]any
	}
	requests := make([]request, 0, 3)
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Origin") != "https://auth.heygen.com" {
			t.Errorf("unexpected origin: %q", r.Header.Get("Origin"))
		}
		var body map[string]any
		if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
			t.Fatal(err)
		}
		requests = append(requests, request{Path: r.URL.Path, Body: body})
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"code":0,"message":"ok"}`))
	}))
	defer server.Close()

	client := NewHTTP()
	client.WebBaseURL = server.URL
	ctx := context.Background()
	if err := client.RequestPasswordReset(ctx, "user@example.test", ""); err != nil {
		t.Fatal(err)
	}
	if err := client.VerifyPasswordReset(ctx, "user@example.test", "482913", ""); err != nil {
		t.Fatal(err)
	}
	if err := client.UpdatePassword(ctx, "user@example.test", "482913", "Password9", ""); err != nil {
		t.Fatal(err)
	}

	wantPaths := []string{
		"/v1/pacific/account/email.request",
		"/v1/pacific/account/email.verify",
		"/v1/pacific/account/password.update",
	}
	if len(requests) != len(wantPaths) {
		t.Fatalf("got %d requests, want %d", len(requests), len(wantPaths))
	}
	for i, want := range wantPaths {
		if requests[i].Path != want {
			t.Fatalf("request %d path = %q, want %q", i, requests[i].Path, want)
		}
	}
	if requests[2].Body["new_password"] != "Password9" || requests[2].Body["verified_code"] != "482913" {
		t.Fatalf("unexpected password update body: %#v", requests[2].Body)
	}
}
