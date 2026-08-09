package server

import (
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"net/http"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/gin-gonic/gin"
)

const adminCookieName = "heygenstudio_admin"

type loginLimiter struct {
	mu       sync.Mutex
	failures map[string][]time.Time
	limit    int
	window   time.Duration
}

func newLoginLimiter(limit int, window time.Duration) *loginLimiter {
	return &loginLimiter{failures: make(map[string][]time.Time), limit: limit, window: window}
}

func (l *loginLimiter) allow(ip string) bool {
	l.mu.Lock()
	defer l.mu.Unlock()
	now := time.Now()
	cut := now.Add(-l.window)
	arr := l.failures[ip]
	kept := arr[:0]
	for _, t := range arr {
		if t.After(cut) {
			kept = append(kept, t)
		}
	}
	l.failures[ip] = kept
	return len(kept) < l.limit
}

func (l *loginLimiter) fail(ip string) {
	l.mu.Lock()
	defer l.mu.Unlock()
	l.failures[ip] = append(l.failures[ip], time.Now())
}

func (l *loginLimiter) clear(ip string) {
	l.mu.Lock()
	defer l.mu.Unlock()
	delete(l.failures, ip)
}

func (s *Server) requireAPIKey(c *gin.Context) {
	auth := c.GetHeader("Authorization")
	const prefix = "Bearer "
	if !strings.HasPrefix(auth, prefix) || !s.apiKeys.Match(strings.TrimSpace(strings.TrimPrefix(auth, prefix))) {
		c.Header("WWW-Authenticate", "Bearer")
		writeError(c, http.StatusUnauthorized, "Valid API key required")
		c.Abort()
		return
	}
	c.Next()
}

func (s *Server) requireAdminSession(c *gin.Context) {
	cookie, err := c.Cookie(adminCookieName)
	if err != nil || !s.validAdminSession(cookie) {
		if strings.HasPrefix(c.Request.URL.Path, "/admin/api/") {
			writeError(c, http.StatusUnauthorized, "admin login required")
		} else {
			c.Redirect(http.StatusSeeOther, "/admin/login")
		}
		c.Abort()
		return
	}
	c.Next()
}

func (s *Server) issueAdminSession() (string, error) {
	exp := time.Now().Add(12 * time.Hour).Unix()
	payload := strconv.FormatInt(exp, 10)
	mac := hmac.New(sha256.New, []byte(s.cfg.SessionSecret))
	_, _ = mac.Write([]byte(payload))
	sig := hex.EncodeToString(mac.Sum(nil))
	return payload + "." + sig, nil
}

func (s *Server) validAdminSession(value string) bool {
	parts := strings.Split(value, ".")
	if len(parts) != 2 {
		return false
	}
	exp, err := strconv.ParseInt(parts[0], 10, 64)
	if err != nil || time.Now().Unix() > exp {
		return false
	}
	mac := hmac.New(sha256.New, []byte(s.cfg.SessionSecret))
	_, _ = mac.Write([]byte(parts[0]))
	expected := hex.EncodeToString(mac.Sum(nil))
	return hmac.Equal([]byte(expected), []byte(parts[1]))
}

func (s *Server) handleAdminLoginPage(c *gin.Context) {
	c.Data(http.StatusOK, "text/html; charset=utf-8", []byte(loginHTML))
}

func (s *Server) handleAdminLogin(c *gin.Context) {
	ip := c.ClientIP()
	if !s.loginLimiter.allow(ip) {
		writeError(c, http.StatusTooManyRequests, "too many login attempts")
		return
	}
	var body struct {
		Password string `json:"password" form:"password"`
	}
	_ = c.ShouldBind(&body)
	if strings.TrimSpace(body.Password) == "" {
		body.Password = c.PostForm("password")
	}
	if subtleEqual(body.Password, s.cfg.AdminPassword) {
		s.loginLimiter.clear(ip)
		token, err := s.issueAdminSession()
		if err != nil {
			writeError(c, http.StatusInternalServerError, "session error")
			return
		}
		c.SetSameSite(http.SameSiteStrictMode)
		c.SetCookie(adminCookieName, token, int((12 * time.Hour).Seconds()), "/admin", "", false, true)
		if strings.Contains(c.GetHeader("Accept"), "application/json") || c.ContentType() == "application/json" {
			c.JSON(http.StatusOK, gin.H{"ok": true})
			return
		}
		c.Redirect(http.StatusSeeOther, "/admin")
		return
	}
	s.loginLimiter.fail(ip)
	writeError(c, http.StatusUnauthorized, "invalid password")
}

func (s *Server) handleAdminLogout(c *gin.Context) {
	c.SetCookie(adminCookieName, "", -1, "/admin", "", false, true)
	c.Redirect(http.StatusSeeOther, "/admin/login")
}

func subtleEqual(a, b string) bool {
	if len(a) != len(b) {
		return false
	}
	var v byte
	for i := 0; i < len(a); i++ {
		v |= a[i] ^ b[i]
	}
	return v == 0
}
