package mailbridge

import (
	"context"
	"fmt"
	"net"
	"os"
	"path/filepath"
	"testing"
	"time"
)

func TestExtractHeyGenLinkAllowlist(t *testing.T) {
	raw := `<html><body>
<a href="https://evil.example/steal">ignore</a>
<a href="https://auth.heygen.com/signup?token=abc&amp;next=1">continue</a>
</body></html>`
	got := extractHeyGenLink(raw)
	want := "https://auth.heygen.com/signup?token=abc&next=1"
	if got != want {
		t.Fatalf("extractHeyGenLink() = %q, want %q", got, want)
	}
}

func TestHeyGenLinkMessageClassification(t *testing.T) {
	if !isHeyGenLinkMessage(Message{Subject: "Your HeyGen Magic Link", From: "HeyGen <no-reply@heygen.com>"}) {
		t.Fatal("expected Magic Link message to be accepted")
	}
	if isHeyGenLinkMessage(Message{Subject: "Your HeyGen Verification Code", From: "HeyGen <no-reply@heygen.com>"}) {
		t.Fatal("verification-code message must not enter the Magic Link flow")
	}
}

func TestExtractHeyGenLinkUnwrapsMailComDerefer(t *testing.T) {
	raw := `<a href="../../../derefer?destination=https%3A%2F%2Fauth.heygen.com%2Fsignup%3Ftoken%3Dabc%26next%3D1">continue</a>`
	got := extractHeyGenLink(raw)
	want := "https://auth.heygen.com/signup?token=abc&next=1"
	if got != want {
		t.Fatalf("extractHeyGenLink() = %q, want %q", got, want)
	}
}

func TestExtractHeyGenLinkRejectsUntrustedURLs(t *testing.T) {
	for _, raw := range []string{
		`<a href="javascript:alert(1)">bad</a>`,
		`<a href="https://evil.heygen.com/login">bad</a>`,
		`<a href="http://auth.heygen.com/login">bad</a>`,
		`<a href="../../../derefer?destination=https%3A%2F%2Fevil.example%2Fsteal">bad</a>`,
	} {
		if got := extractHeyGenLink(raw); got != "" {
			t.Fatalf("extractHeyGenLink(%q) = %q, want empty", raw, got)
		}
	}
}

func TestExtractHeyGenCode(t *testing.T) {
	raw := `<html><body><p>Your HeyGen password verification code is</p><strong>482913</strong></body></html>`
	if got := extractHeyGenCode(raw); got != "482913" {
		t.Fatalf("extractHeyGenCode() = %q, want 482913", got)
	}
}

func TestExtractHeyGenCodeRejectsUnrelatedNumbers(t *testing.T) {
	for _, raw := range []string{
		`<p>Your order total is 48800.</p>`,
		`<p>HeyGen Pro renews in 2026.</p>`,
	} {
		if got := extractHeyGenCode(raw); got != "" {
			t.Fatalf("extractHeyGenCode(%q) = %q, want empty", raw, got)
		}
	}
}

func TestMaterializeAssets(t *testing.T) {
	root := t.TempDir()
	if err := materializeAssets(root); err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{
		"bridge.js",
		filepath.Join("src", "mailcom", "client.js"),
		filepath.Join("src", "utils.js"),
	} {
		info, err := os.Stat(filepath.Join(root, name))
		if err != nil {
			t.Fatalf("materialized %s: %v", name, err)
		}
		if info.Size() == 0 {
			t.Fatalf("materialized %s is empty", name)
		}
	}
}

func TestBridgeStartsWithoutMailboxRequest(t *testing.T) {
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	port := listener.Addr().(*net.TCPAddr).Port
	_ = listener.Close()

	client := New(Config{
		NodePath: "node",
		RootPath: t.TempDir(),
		Port:     fmt.Sprintf("%d", port),
	})
	defer client.Close()
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()
	if err := client.ensureStarted(ctx); err != nil {
		t.Fatalf("local mail bridge did not start: %v", err)
	}
}
