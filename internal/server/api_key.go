package server

import (
	"crypto/rand"
	"crypto/subtle"
	"encoding/hex"
	"fmt"
	"os"
	"strings"
	"sync"
)

type apiKeyStore struct {
	mu      sync.RWMutex
	current string
	envFile string
}

func newAPIKeyStore(initial, envFile string) (*apiKeyStore, error) {
	key := strings.TrimSpace(initial)
	if envFile != "" {
		if b, err := os.ReadFile(envFile); err == nil {
			for _, line := range strings.Split(string(b), "\n") {
				line = strings.TrimSpace(line)
				if line == "" || strings.HasPrefix(line, "#") {
					continue
				}
				if strings.HasPrefix(line, "HEYGENSTUDIO_API_KEY=") {
					key = strings.TrimSpace(strings.TrimPrefix(line, "HEYGENSTUDIO_API_KEY="))
					break
				}
				if !strings.Contains(line, "=") {
					key = line
					break
				}
			}
		}
	}
	if strings.TrimSpace(key) == "" {
		return nil, fmt.Errorf("api key is empty")
	}
	return &apiKeyStore{current: strings.TrimSpace(key), envFile: envFile}, nil
}

func (s *apiKeyStore) Current() string {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return s.current
}

func (s *apiKeyStore) Match(provided string) bool {
	cur := s.Current()
	provided = strings.TrimSpace(provided)
	if cur == "" || provided == "" {
		return false
	}
	return subtle.ConstantTimeCompare([]byte(cur), []byte(provided)) == 1
}

func (s *apiKeyStore) Masked() string {
	cur := s.Current()
	if len(cur) <= 8 {
		return "********"
	}
	return cur[:4] + strings.Repeat("*", len(cur)-8) + cur[len(cur)-4:]
}

func (s *apiKeyStore) Rotate() (string, error) {
	buf := make([]byte, 32)
	if _, err := rand.Read(buf); err != nil {
		return "", err
	}
	next := hex.EncodeToString(buf)
	s.mu.Lock()
	s.current = next
	envFile := s.envFile
	s.mu.Unlock()
	if envFile != "" {
		content := "HEYGENSTUDIO_API_KEY=" + next + "\n"
		if err := os.WriteFile(envFile, []byte(content), 0o600); err != nil {
			return next, err
		}
	}
	return next, nil
}
