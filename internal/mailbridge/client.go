package mailbridge

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"html"
	"io"
	"io/fs"
	"net"
	"net/http"
	"net/url"
	"os"
	"os/exec"
	"path"
	"path/filepath"
	"regexp"
	"strings"
	"sync"
	"time"

	nethtml "golang.org/x/net/html"
)

const (
	defaultNodePath   = "node"
	defaultBridgePort = "19150"
	bridgeHost        = "127.0.0.1"
)

var (
	ErrLinkNotFound = errors.New("HeyGen verification link not found")
	ErrCodeNotFound = errors.New("HeyGen verification code not found")
)

var verificationCodePattern = regexp.MustCompile(`(?:^|\D)(\d{4,6})(?:\D|$)`)

type Config struct {
	NodePath string
	RootPath string
	Port     string
}

type Client struct {
	cfg Config

	mu   sync.Mutex
	cmd  *exec.Cmd
	http *http.Client
}

type Message struct {
	ID             string `json:"id"`
	FolderID       string `json:"folderId"`
	Subject        string `json:"subject"`
	From           string `json:"from"`
	Date           string `json:"date"`
	Snippet        string `json:"snippet"`
	HasAttachments bool   `json:"hasAttachments"`
}

type fetchResponse struct {
	Messages []Message `json:"messages"`
}

type previewResponse struct {
	Message struct {
		ID       string `json:"id"`
		FolderID string `json:"folderId"`
		Subject  string `json:"subject"`
		From     string `json:"from"`
		Date     string `json:"date"`
		HTML     string `json:"html"`
	} `json:"message"`
}

type LinkResult struct {
	URL       string `json:"url"`
	MessageID string `json:"message_id"`
	Subject   string `json:"subject"`
	From      string `json:"from"`
	Date      string `json:"date"`
}

type CodeResult struct {
	Code      string `json:"code"`
	MessageID string `json:"message_id"`
	Subject   string `json:"subject"`
	From      string `json:"from"`
	Date      string `json:"date"`
}

type bridgeError struct {
	Code       string `json:"code"`
	Message    string `json:"message"`
	StatusCode int    `json:"-"`
}

func (e *bridgeError) Error() string {
	if e == nil {
		return "mail bridge error"
	}
	return e.Message
}

func New(cfg Config) *Client {
	if strings.TrimSpace(cfg.NodePath) == "" {
		cfg.NodePath = defaultNodePath
	}
	if strings.TrimSpace(cfg.Port) == "" {
		cfg.Port = defaultBridgePort
	}
	if strings.TrimSpace(cfg.RootPath) == "" {
		cfg.RootPath = filepath.Join("data", "mailbridge")
	}
	return &Client{cfg: cfg, http: &http.Client{Timeout: 30 * time.Second}}
}

func (c *Client) Close() error {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.cmd == nil || c.cmd.Process == nil {
		return nil
	}
	err := c.cmd.Process.Kill()
	_ = c.cmd.Wait()
	c.cmd = nil
	return err
}

func (c *Client) Fetch(ctx context.Context, email, password string) ([]Message, error) {
	var result fetchResponse
	err := c.post(ctx, "/fetch", map[string]any{
		"username": email,
		"password": password,
		"limit":    20,
	}, &result)
	return result.Messages, err
}

func (c *Client) Preview(ctx context.Context, email, password, id, folderID string) (string, error) {
	var result previewResponse
	err := c.post(ctx, "/preview", map[string]any{
		"username": email,
		"password": password,
		"mailId":   id,
		"folderId": folderID,
	}, &result)
	return result.Message.HTML, err
}

// FindHeyGenLink polls the local mail transport and returns only an HTTPS link
// hosted by auth.heygen.com or app.heygen.com.
func (c *Client) FindHeyGenLink(ctx context.Context, email, password string, after time.Time) (LinkResult, error) {
	if strings.TrimSpace(email) == "" {
		return LinkResult{}, &bridgeError{Code: "LOGIN_REQUIRED", Message: "mailbox email is required", StatusCode: http.StatusBadRequest}
	}
	deadline := time.Now().Add(2 * time.Minute)
	seen := make(map[string]struct{})
	for {
		if err := ctx.Err(); err != nil {
			return LinkResult{}, err
		}
		if time.Now().After(deadline) {
			return LinkResult{}, ErrLinkNotFound
		}

		messages, err := c.Fetch(ctx, email, password)
		if err != nil {
			return LinkResult{}, err
		}
		for _, message := range messages {
			if !isHeyGenLinkMessage(message) || !isAfter(message.Date, after) {
				continue
			}
			key := message.ID + "\x00" + message.Date
			if _, ok := seen[key]; ok {
				continue
			}
			seen[key] = struct{}{}
			body, err := c.Preview(ctx, email, password, message.ID, message.FolderID)
			if err != nil {
				continue
			}
			if link := extractHeyGenLink(body); link != "" {
				return LinkResult{
					URL: link, MessageID: message.ID, Subject: message.Subject,
					From: message.From, Date: message.Date,
				}, nil
			}
		}

		timer := time.NewTimer(3 * time.Second)
		select {
		case <-ctx.Done():
			timer.Stop()
			return LinkResult{}, ctx.Err()
		case <-timer.C:
		}
	}
}

// FindHeyGenCode polls for a HeyGen password or verification-code email.
func (c *Client) FindHeyGenCode(ctx context.Context, email, password string, after time.Time) (CodeResult, error) {
	if strings.TrimSpace(email) == "" {
		return CodeResult{}, &bridgeError{Code: "LOGIN_REQUIRED", Message: "mailbox email is required", StatusCode: http.StatusBadRequest}
	}
	deadline := time.Now().Add(2 * time.Minute)
	seen := make(map[string]struct{})
	for {
		if err := ctx.Err(); err != nil {
			return CodeResult{}, err
		}
		if time.Now().After(deadline) {
			return CodeResult{}, ErrCodeNotFound
		}

		messages, err := c.Fetch(ctx, email, password)
		if err != nil {
			return CodeResult{}, err
		}
		for _, message := range messages {
			if !isHeyGenPasswordMessage(message) || !isAfter(message.Date, after) {
				continue
			}
			key := message.ID + "\x00" + message.Date
			if _, ok := seen[key]; ok {
				continue
			}
			seen[key] = struct{}{}
			body, err := c.Preview(ctx, email, password, message.ID, message.FolderID)
			if err != nil {
				continue
			}
			if code := extractHeyGenCode(message.Subject + " " + message.Snippet + " " + body); code != "" {
				return CodeResult{
					Code: code, MessageID: message.ID, Subject: message.Subject,
					From: message.From, Date: message.Date,
				}, nil
			}
		}

		timer := time.NewTimer(3 * time.Second)
		select {
		case <-ctx.Done():
			timer.Stop()
			return CodeResult{}, ctx.Err()
		case <-timer.C:
		}
	}
}

func (c *Client) post(ctx context.Context, path string, payload map[string]any, out any) error {
	if err := c.ensureStarted(ctx); err != nil {
		return err
	}
	body, err := json.Marshal(payload)
	if err != nil {
		return err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, c.endpoint(path), bytes.NewReader(body))
	if err != nil {
		return err
	}
	req.Header.Set("Content-Type", "application/json")
	resp, err := c.http.Do(req)
	if err != nil {
		return &bridgeError{Code: "BRIDGE_UNAVAILABLE", Message: err.Error(), StatusCode: http.StatusBadGateway}
	}
	defer resp.Body.Close()
	raw, err := io.ReadAll(io.LimitReader(resp.Body, 2<<20))
	if err != nil {
		return err
	}
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		var envelope struct {
			Error bridgeError `json:"error"`
		}
		if json.Unmarshal(raw, &envelope) == nil && envelope.Error.Message != "" {
			envelope.Error.StatusCode = resp.StatusCode
			return &envelope.Error
		}
		return &bridgeError{Code: "BRIDGE_ERROR", Message: fmt.Sprintf("mail bridge HTTP %d", resp.StatusCode), StatusCode: resp.StatusCode}
	}
	if err := json.Unmarshal(raw, out); err != nil {
		return fmt.Errorf("decode mail bridge response: %w", err)
	}
	return nil
}

func (c *Client) ensureStarted(ctx context.Context) error {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.cmd != nil && c.cmd.ProcessState == nil {
		return nil
	}
	if err := materializeAssets(c.cfg.RootPath); err != nil {
		return fmt.Errorf("materialize mail bridge: %w", err)
	}
	cmd := exec.Command(c.cfg.NodePath, filepath.Join(c.cfg.RootPath, "bridge.js"))
	cmd.Dir = c.cfg.RootPath
	cmd.Stdout = io.Discard
	cmd.Stderr = io.Discard
	cmd.Env = append(os.Environ(),
		"MAILCOM_BRIDGE_HOST="+bridgeHost,
		"MAILCOM_BRIDGE_PORT="+c.cfg.Port,
		"MAILCOM_RUNTIME_ROOT="+filepath.Join(c.cfg.RootPath, "runtime", "mailcom"),
		"MAILCOM_PERSIST_PASSWORD=0",
	)
	if err := cmd.Start(); err != nil {
		return &bridgeError{Code: "BRIDGE_START_FAILED", Message: err.Error(), StatusCode: http.StatusServiceUnavailable}
	}
	c.cmd = cmd
	deadline := time.Now().Add(4 * time.Second)
	for time.Now().Before(deadline) {
		request, err := http.NewRequestWithContext(ctx, http.MethodGet, c.endpoint("/health"), nil)
		if err == nil {
			response, callErr := c.http.Do(request)
			if callErr == nil {
				_ = response.Body.Close()
				if response.StatusCode == http.StatusOK {
					return nil
				}
			}
		}
		select {
		case <-ctx.Done():
			_ = cmd.Process.Kill()
			_ = cmd.Wait()
			c.cmd = nil
			return ctx.Err()
		case <-time.After(50 * time.Millisecond):
		}
	}
	_ = cmd.Process.Kill()
	_ = cmd.Wait()
	c.cmd = nil
	return &bridgeError{Code: "BRIDGE_START_FAILED", Message: "mail bridge did not become ready", StatusCode: http.StatusServiceUnavailable}
}

func (c *Client) endpoint(path string) string {
	return "http://" + net.JoinHostPort(bridgeHost, c.cfg.Port) + path
}

func materializeAssets(root string) error {
	if err := os.MkdirAll(root, 0o700); err != nil {
		return err
	}
	source, err := fs.Sub(Assets, "assets")
	if err != nil {
		return err
	}
	return fsWalk(source, ".", root)
}

func fsWalk(source fs.FS, dir, root string) error {
	entries, err := fs.ReadDir(source, dir)
	if err != nil {
		return err
	}
	for _, entry := range entries {
		rel := filepath.FromSlash(filepath.Join(dir, entry.Name()))
		target := filepath.Join(root, rel)
		if entry.IsDir() {
			if err := os.MkdirAll(target, 0o700); err != nil {
				return err
			}
			if err := fsWalk(source, filepath.ToSlash(filepath.Join(dir, entry.Name())), root); err != nil {
				return err
			}
			continue
		}
		data, err := fs.ReadFile(source, filepath.ToSlash(filepath.Join(dir, entry.Name())))
		if err != nil {
			return err
		}
		if err := os.MkdirAll(filepath.Dir(target), 0o700); err != nil {
			return err
		}
		if err := os.WriteFile(target, data, 0o600); err != nil {
			return err
		}
	}
	return nil
}

func isHeyGenLinkMessage(message Message) bool {
	haystack := strings.ToLower(strings.TrimSpace(message.Subject + " " + message.From + " " + message.Snippet))
	if !strings.Contains(haystack, "heygen") && !strings.Contains(haystack, "@heygen.com") {
		return false
	}
	return strings.Contains(haystack, "magic link") || strings.Contains(haystack, "login link")
}

func isHeyGenPasswordMessage(message Message) bool {
	haystack := strings.ToLower(strings.TrimSpace(message.Subject + " " + message.From + " " + message.Snippet))
	if !strings.Contains(haystack, "heygen") && !strings.Contains(haystack, "@heygen.com") {
		return false
	}
	return strings.Contains(haystack, "password") || strings.Contains(haystack, "verification code") ||
		strings.Contains(haystack, "security code") || strings.Contains(haystack, "reset")
}

func isAfter(raw string, after time.Time) bool {
	if after.IsZero() || strings.TrimSpace(raw) == "" {
		return true
	}
	date, err := time.Parse(time.RFC3339, raw)
	if err != nil {
		return true
	}
	return !date.Before(after.Add(-time.Minute))
}

func extractHeyGenLink(rawHTML string) string {
	doc, err := nethtml.Parse(strings.NewReader(rawHTML))
	if err != nil {
		return ""
	}
	var found string
	var visit func(*nethtml.Node)
	visit = func(node *nethtml.Node) {
		if found != "" {
			return
		}
		if node.Type == nethtml.ElementNode && node.Data == "a" {
			for _, attr := range node.Attr {
				if attr.Key != "href" {
					continue
				}
				if candidate := normalizeHeyGenURL(attr.Val); candidate != "" {
					found = candidate
					return
				}
			}
		}
		for child := node.FirstChild; child != nil; child = child.NextSibling {
			visit(child)
		}
	}
	visit(doc)
	return found
}

func extractHeyGenCode(rawHTML string) string {
	doc, err := nethtml.Parse(strings.NewReader(rawHTML))
	if err != nil {
		return ""
	}
	var text strings.Builder
	var visit func(*nethtml.Node)
	visit = func(node *nethtml.Node) {
		if node.Type == nethtml.TextNode {
			text.WriteString(" ")
			text.WriteString(node.Data)
		}
		for child := node.FirstChild; child != nil; child = child.NextSibling {
			visit(child)
		}
	}
	visit(doc)
	normalized := strings.Join(strings.Fields(html.UnescapeString(text.String())), " ")
	lower := strings.ToLower(normalized)
	if !strings.Contains(lower, "code") && !strings.Contains(lower, "password") && !strings.Contains(lower, "verification") {
		return ""
	}
	for _, match := range verificationCodePattern.FindAllStringSubmatchIndex(normalized, -1) {
		if len(match) < 4 {
			continue
		}
		start := match[2]
		end := match[3]
		contextStart := start - 80
		if contextStart < 0 {
			contextStart = 0
		}
		contextEnd := end + 80
		if contextEnd > len(normalized) {
			contextEnd = len(normalized)
		}
		contextText := strings.ToLower(normalized[contextStart:contextEnd])
		if strings.Contains(contextText, "code") || strings.Contains(contextText, "password") || strings.Contains(contextText, "verification") {
			return normalized[start:end]
		}
	}
	return ""
}

func normalizeHeyGenURL(raw string) string {
	candidate, err := url.Parse(html.UnescapeString(strings.TrimSpace(raw)))
	if err != nil {
		return ""
	}
	if candidate.Scheme == "" && candidate.Host == "" && path.Base(candidate.Path) == "derefer" {
		candidate, err = url.Parse(candidate.Query().Get("destination"))
	}
	if err != nil || candidate.Scheme != "https" || candidate.Host == "" {
		return ""
	}
	host := strings.ToLower(candidate.Hostname())
	if host != "auth.heygen.com" && host != "app.heygen.com" {
		return ""
	}
	return candidate.String()
}
