package config

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
)

// Config is loaded from HEYGENSTUDIO_* environment variables.
type Config struct {
	Host          string
	Port          string
	DBPath        string
	SessionSecret string
	AdminPassword string
	APIKey        string
	APIKeyEnvFile string
	// ProviderMode is retained for test configuration; production startup forces "http".
	ProviderMode   string
	MailNodePath   string
	MailBridgeRoot string
	MailBridgePort string
	ChromePath     string
}

// Load reads configuration from the environment.
func Load() Config {
	cwd, _ := os.Getwd()
	return Config{
		Host:           envOr("HEYGENSTUDIO_HOST", "127.0.0.1"),
		Port:           envOr("HEYGENSTUDIO_PORT", "19100"),
		DBPath:         envOr("HEYGENSTUDIO_DB", filepath.Join(cwd, "data", "app.db")),
		SessionSecret:  os.Getenv("HEYGENSTUDIO_SESSION_SECRET"),
		AdminPassword:  os.Getenv("HEYGENSTUDIO_ADMIN_PASSWORD"),
		APIKey:         os.Getenv("HEYGENSTUDIO_API_KEY"),
		APIKeyEnvFile:  os.Getenv("HEYGENSTUDIO_API_KEY_ENV_FILE"),
		ProviderMode:   envOr("HEYGENSTUDIO_PROVIDER", "http"),
		MailNodePath:   envOr("HEYGENSTUDIO_MAIL_NODE", "node"),
		MailBridgeRoot: envOr("HEYGENSTUDIO_MAIL_BRIDGE_ROOT", filepath.Join(cwd, "data", "mailbridge")),
		MailBridgePort: envOr("HEYGENSTUDIO_MAIL_BRIDGE_PORT", "19150"),
		ChromePath:     os.Getenv("HEYGENSTUDIO_CHROME"),
	}
}

// Addr returns host:port.
func (c Config) Addr() string {
	return fmt.Sprintf("%s:%s", c.Host, c.Port)
}

// ValidateServerAuth rejects configs that would expose routes without credentials.
func (c Config) ValidateServerAuth() error {
	switch {
	case strings.TrimSpace(c.AdminPassword) == "":
		return errors.New("HEYGENSTUDIO_ADMIN_PASSWORD is required")
	case strings.TrimSpace(c.APIKey) == "":
		return errors.New("HEYGENSTUDIO_API_KEY is required")
	case strings.TrimSpace(c.SessionSecret) == "" || c.SessionSecret == "change-this-session-secret":
		return errors.New("HEYGENSTUDIO_SESSION_SECRET is required and must not use the default value")
	default:
		return nil
	}
}

func envOr(key, fallback string) string {
	if v := os.Getenv(key); v != "" {
		return v
	}
	return fallback
}
