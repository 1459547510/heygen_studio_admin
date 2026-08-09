package store

import (
	"crypto/aes"
	"crypto/cipher"
	"crypto/rand"
	"crypto/sha256"
	"database/sql"
	"encoding/base64"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"

	_ "modernc.org/sqlite"
)

// Account status constants.
const (
	StatusReady    = "READY"
	StatusDepleted = "DEPLETED"
	StatusDisabled = "DISABLED"
	StatusCooldown = "COOLDOWN"
)

// Job status constants (Leo/Sub2 compatible).
const (
	JobPending   = "pending"
	JobRunning   = "running"
	JobCompleted = "completed"
	JobFailed    = "failed"
	JobCanceled  = "canceled"
)

var (
	ErrNotFound                 = errors.New("store: not found")
	ErrCredentialKeyUnavailable = errors.New("store: credential encryption key is unavailable")
	ErrInsufficientCredits      = errors.New("store: insufficient available credits")
)

// Store wraps a SQLite connection.
type Store struct {
	db            *sql.DB
	credentialMu  sync.RWMutex
	credentialKey []byte
}

// Account is a HeyGen pool entry (email/password web session or API key).
type Account struct {
	ID               int64
	Label            string // email or key label
	APIKey           string // access token or developer api key
	Password         string
	Proxy            string
	Balance          int64
	Status           string
	Enabled          bool
	LastError        string
	DisabledReason   string
	LastUsedAt       int64
	LastCheckedAt    int64
	CooldownUntil    int64
	PasswordStored   bool
	AvailableCredits int64
	CreatedAt        int64
}

// QueueJob is a durable async video job.
type QueueJob struct {
	ID            int64
	Status        string
	Prompt        string
	Model         string
	Resolution    string
	Duration      int
	AspectRatio   string
	ImageURL      string
	EndFrameURL   string
	AccountID     int64
	ProviderJobID string
	ResultJSON    string
	ErrorMessage  string
	CreatedAt     int64
	UpdatedAt     int64
}

// GenerationLog is an audit row.
type GenerationLog struct {
	ID                 int64
	ProviderGeneration string
	AccountID          int64
	Model              string
	Resolution         string
	Duration           int
	Prompt             string
	MP4URL             string
	CreditCost         int64
	Success            bool
	ErrorMessage       string
	CreatedAt          int64
}

// Open initialises the database and schema.
func Open(path string) (*Store, error) {
	if path == "" {
		return nil, fmt.Errorf("store: empty path")
	}
	if dir := filepath.Dir(path); dir != "" {
		if err := os.MkdirAll(dir, 0o755); err != nil {
			return nil, fmt.Errorf("store: create dir: %w", err)
		}
	}
	dsn := fmt.Sprintf("file:%s?_pragma=busy_timeout(30000)&_pragma=journal_mode(WAL)&_pragma=synchronous(NORMAL)", filepath.ToSlash(path))
	db, err := sql.Open("sqlite", dsn)
	if err != nil {
		return nil, fmt.Errorf("store: open: %w", err)
	}
	db.SetMaxOpenConns(1)
	s := &Store{db: db}
	if err := s.initSchema(); err != nil {
		_ = db.Close()
		return nil, err
	}
	if err := s.recoverOpenReservations(); err != nil {
		_ = db.Close()
		return nil, err
	}
	return s, nil
}

// Close releases the DB handle.
func (s *Store) Close() error {
	if s == nil || s.db == nil {
		return nil
	}
	return s.db.Close()
}

// SetCredentialKey derives an AES key from the session secret.
func (s *Store) SetCredentialKey(secret string) error {
	secret = strings.TrimSpace(secret)
	if secret == "" {
		return ErrCredentialKeyUnavailable
	}
	sum := sha256.Sum256([]byte(secret))
	s.credentialMu.Lock()
	s.credentialKey = sum[:]
	s.credentialMu.Unlock()
	return nil
}

func (s *Store) initSchema() error {
	stmts := []string{
		`CREATE TABLE IF NOT EXISTS accounts (
			id INTEGER PRIMARY KEY AUTOINCREMENT,
			label TEXT NOT NULL DEFAULT '',
			api_key_ciphertext TEXT NOT NULL DEFAULT '',
			password_ciphertext TEXT NOT NULL DEFAULT '',
			proxy TEXT NOT NULL DEFAULT '',
			balance INTEGER NOT NULL DEFAULT 0,
			status TEXT NOT NULL DEFAULT 'READY',
			enabled INTEGER NOT NULL DEFAULT 1,
			last_error TEXT NOT NULL DEFAULT '',
			disabled_reason TEXT NOT NULL DEFAULT '',
			last_used_at INTEGER NOT NULL DEFAULT 0,
			last_checked_at INTEGER NOT NULL DEFAULT 0,
			cooldown_until INTEGER NOT NULL DEFAULT 0,
			created_at INTEGER NOT NULL
		)`,
		`CREATE UNIQUE INDEX IF NOT EXISTS idx_accounts_label ON accounts(label)`,
		`CREATE INDEX IF NOT EXISTS idx_accounts_enabled ON accounts(enabled, status)`,
		`CREATE TABLE IF NOT EXISTS settings (
			key TEXT PRIMARY KEY,
			value TEXT NOT NULL
		)`,
		`CREATE TABLE IF NOT EXISTS queue_jobs (
			id INTEGER PRIMARY KEY AUTOINCREMENT,
			status TEXT NOT NULL,
			prompt TEXT NOT NULL DEFAULT '',
			model TEXT NOT NULL DEFAULT '',
			resolution TEXT NOT NULL DEFAULT '',
			duration INTEGER NOT NULL DEFAULT 0,
			aspect_ratio TEXT NOT NULL DEFAULT '',
			image_url TEXT NOT NULL DEFAULT '',
			end_frame_url TEXT NOT NULL DEFAULT '',
			account_id INTEGER NOT NULL DEFAULT 0,
			provider_job_id TEXT NOT NULL DEFAULT '',
			result_json TEXT NOT NULL DEFAULT '',
			error_message TEXT NOT NULL DEFAULT '',
			created_at INTEGER NOT NULL,
			updated_at INTEGER NOT NULL
		)`,
		`CREATE INDEX IF NOT EXISTS idx_queue_jobs_status ON queue_jobs(status)`,
		`CREATE TABLE IF NOT EXISTS generation_logs (
			id INTEGER PRIMARY KEY AUTOINCREMENT,
			provider_generation_id TEXT NOT NULL DEFAULT '',
			account_id INTEGER NOT NULL DEFAULT 0,
			model TEXT NOT NULL DEFAULT '',
			resolution TEXT NOT NULL DEFAULT '',
			duration INTEGER NOT NULL DEFAULT 0,
			prompt TEXT NOT NULL DEFAULT '',
			mp4_url TEXT NOT NULL DEFAULT '',
			credit_cost INTEGER NOT NULL DEFAULT 0,
			success INTEGER NOT NULL DEFAULT 0,
			error_message TEXT NOT NULL DEFAULT '',
			created_at INTEGER NOT NULL
		)`,
		`CREATE TABLE IF NOT EXISTS credit_reservations (
			id INTEGER PRIMARY KEY AUTOINCREMENT,
			account_id INTEGER NOT NULL,
			credits INTEGER NOT NULL,
			status TEXT NOT NULL,
			model TEXT NOT NULL DEFAULT '',
			resolution TEXT NOT NULL DEFAULT '',
			provider_generation_id TEXT NOT NULL DEFAULT '',
			created_at INTEGER NOT NULL,
			updated_at INTEGER NOT NULL
		)`,
		`CREATE INDEX IF NOT EXISTS idx_credit_reservations_open ON credit_reservations(account_id, status)`,
		`CREATE TABLE IF NOT EXISTS credit_samples (
			id INTEGER PRIMARY KEY AUTOINCREMENT,
			provider_generation_id TEXT NOT NULL UNIQUE,
			model TEXT NOT NULL,
			resolution TEXT NOT NULL,
			duration INTEGER NOT NULL,
			credits INTEGER NOT NULL,
			created_at INTEGER NOT NULL
		)`,
		`CREATE TABLE IF NOT EXISTS credit_estimates (
			model TEXT NOT NULL,
			resolution TEXT NOT NULL,
			credits_per_second REAL NOT NULL,
			sample_count INTEGER NOT NULL DEFAULT 0,
			updated_at INTEGER NOT NULL,
			PRIMARY KEY(model, resolution)
		)`,
	}
	for _, q := range stmts {
		if _, err := s.db.Exec(q); err != nil {
			return fmt.Errorf("store: schema: %w", err)
		}
	}
	// Best-effort migrations for existing DBs.
	_, _ = s.db.Exec(`ALTER TABLE accounts ADD COLUMN password_ciphertext TEXT NOT NULL DEFAULT ''`)
	_, _ = s.db.Exec(`ALTER TABLE queue_jobs ADD COLUMN image_url TEXT NOT NULL DEFAULT ''`)
	_, _ = s.db.Exec(`ALTER TABLE queue_jobs ADD COLUMN end_frame_url TEXT NOT NULL DEFAULT ''`)
	return nil
}

func nowTS() int64 { return time.Now().Unix() }

func (s *Store) encrypt(plain string) (string, error) {
	if plain == "" {
		return "", nil
	}
	s.credentialMu.RLock()
	key := s.credentialKey
	s.credentialMu.RUnlock()
	if len(key) == 0 {
		return "", ErrCredentialKeyUnavailable
	}
	block, err := aes.NewCipher(key)
	if err != nil {
		return "", err
	}
	gcm, err := cipher.NewGCM(block)
	if err != nil {
		return "", err
	}
	nonce := make([]byte, gcm.NonceSize())
	if _, err := io.ReadFull(rand.Reader, nonce); err != nil {
		return "", err
	}
	out := gcm.Seal(nonce, nonce, []byte(plain), nil)
	return base64.StdEncoding.EncodeToString(out), nil
}

func (s *Store) decrypt(cipherB64 string) (string, error) {
	if cipherB64 == "" {
		return "", nil
	}
	s.credentialMu.RLock()
	key := s.credentialKey
	s.credentialMu.RUnlock()
	if len(key) == 0 {
		return "", ErrCredentialKeyUnavailable
	}
	raw, err := base64.StdEncoding.DecodeString(cipherB64)
	if err != nil {
		return "", err
	}
	block, err := aes.NewCipher(key)
	if err != nil {
		return "", err
	}
	gcm, err := cipher.NewGCM(block)
	if err != nil {
		return "", err
	}
	if len(raw) < gcm.NonceSize() {
		return "", errors.New("store: ciphertext too short")
	}
	nonce, ct := raw[:gcm.NonceSize()], raw[gcm.NonceSize():]
	plain, err := gcm.Open(nil, nonce, ct, nil)
	if err != nil {
		return "", err
	}
	return string(plain), nil
}
