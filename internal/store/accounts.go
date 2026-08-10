package store

import (
	"database/sql"
	"fmt"
	"log"
	"strings"
	"time"
)

// UpsertAccountByEmail stores a web account (email/password + optional access token).
// APIKey field is reused as encrypted access token / api key material.
func (s *Store) UpsertAccountByEmail(email, accessToken, password, proxy string, balance int64) (Account, error) {
	email = strings.TrimSpace(strings.ToLower(email))
	if email == "" {
		return Account{}, fmt.Errorf("store: email is required")
	}
	tokenCT, err := s.encrypt(accessToken)
	if err != nil {
		return Account{}, err
	}
	passCT, err := s.encrypt(password)
	if err != nil {
		return Account{}, err
	}
	now := nowTS()
	existing, err := s.GetAccountByLabel(email)
	if err == nil {
		_, err = s.db.Exec(`
			UPDATE accounts SET
				api_key_ciphertext=CASE WHEN ?!='' THEN ? ELSE api_key_ciphertext END,
				password_ciphertext=CASE WHEN ?!='' THEN ? ELSE password_ciphertext END,
				proxy=?, balance=?, status=?, enabled=1, last_error='',
				disabled_reason='', last_checked_at=?, cooldown_until=0
			WHERE id=?`,
			tokenCT, tokenCT, passCT, passCT, proxy, balance, StatusReady, now, existing.ID,
		)
		if err != nil {
			return Account{}, err
		}
		return s.GetAccount(existing.ID)
	}
	if err != ErrNotFound {
		return Account{}, err
	}
	if balance < 0 {
		balance = 0
	}
	res, err := s.db.Exec(`
		INSERT INTO accounts(
			label, api_key_ciphertext, password_ciphertext, proxy, balance, status, enabled,
			last_error, disabled_reason, last_used_at, last_checked_at, cooldown_until, created_at
		) VALUES (?,?,?,?,?,?,1,'','',0,?,0,?)`,
		email, tokenCT, passCT, proxy, balance, StatusReady, now, now,
	)
	if err != nil {
		return Account{}, err
	}
	id, _ := res.LastInsertId()
	return s.GetAccount(id)
}

// UpsertAccountByAPIKey inserts or updates an account keyed by label (or key suffix).
func (s *Store) UpsertAccountByAPIKey(label, apiKey, proxy string, balance int64) (Account, error) {
	apiKey = strings.TrimSpace(apiKey)
	if apiKey == "" {
		return Account{}, fmt.Errorf("store: api key is required")
	}
	label = strings.TrimSpace(label)
	if label == "" {
		label = maskKeyLabel(apiKey)
	}
	keyCT, err := s.encrypt(apiKey)
	if err != nil {
		return Account{}, err
	}
	now := nowTS()
	existing, err := s.GetAccountByLabel(label)
	if err == nil {
		_, err = s.db.Exec(`
			UPDATE accounts SET
				api_key_ciphertext=?,
				proxy=?, balance=?, status=?, enabled=1, last_error='',
				disabled_reason='', last_checked_at=?, cooldown_until=0
			WHERE id=?`,
			keyCT, proxy, balance, StatusReady, now, existing.ID,
		)
		if err != nil {
			return Account{}, err
		}
		return s.GetAccount(existing.ID)
	}
	if err != ErrNotFound {
		return Account{}, err
	}
	if balance < 0 {
		balance = 0
	}
	res, err := s.db.Exec(`
		INSERT INTO accounts(
			label, api_key_ciphertext, proxy, balance, status, enabled,
			last_error, disabled_reason, last_used_at, last_checked_at, cooldown_until, created_at
		) VALUES (?,?,?,?,?,1,'','',0,?,0,?)`,
		label, keyCT, proxy, balance, StatusReady, now, now,
	)
	if err != nil {
		return Account{}, err
	}
	id, _ := res.LastInsertId()
	return s.GetAccount(id)
}

// ImportAPIKey stores a key without requiring live validation success.
func (s *Store) ImportAPIKey(label, apiKey, proxy string, balance int64) (Account, error) {
	return s.UpsertAccountByAPIKey(label, apiKey, proxy, balance)
}

// ImportCredentials stores email+password for later login.
func (s *Store) ImportCredentials(email, password, proxy string, balance int64) (Account, error) {
	email = strings.TrimSpace(strings.ToLower(email))
	password = strings.TrimSpace(password)
	if email == "" {
		return Account{}, fmt.Errorf("store: email is required")
	}
	if password == "" {
		return Account{}, fmt.Errorf("store: password is required")
	}
	return s.UpsertAccountByEmail(email, "", password, proxy, balance)
}

// GetAccount loads one account with secrets decrypted.
func (s *Store) GetAccount(id int64) (Account, error) {
	row := s.db.QueryRow(`
		SELECT id, label, api_key_ciphertext, password_ciphertext, proxy, balance, status, enabled,
			last_error, disabled_reason, last_used_at, last_checked_at, cooldown_until, created_at
		FROM accounts WHERE id=?`, id)
	return s.scanAccount(row)
}

// GetAccountByLabel loads by label.
func (s *Store) GetAccountByLabel(label string) (Account, error) {
	row := s.db.QueryRow(`
		SELECT id, label, api_key_ciphertext, password_ciphertext, proxy, balance, status, enabled,
			last_error, disabled_reason, last_used_at, last_checked_at, cooldown_until, created_at
		FROM accounts WHERE lower(label)=lower(?)`, strings.TrimSpace(label))
	return s.scanAccount(row)
}

func (s *Store) scanAccount(row *sql.Row) (Account, error) {
	var (
		a       Account
		keyCT   string
		passCT  string
		enabled int
	)
	err := row.Scan(
		&a.ID, &a.Label, &keyCT, &passCT, &a.Proxy, &a.Balance, &a.Status, &enabled,
		&a.LastError, &a.DisabledReason, &a.LastUsedAt, &a.LastCheckedAt, &a.CooldownUntil, &a.CreatedAt,
	)
	if err == sql.ErrNoRows {
		return Account{}, ErrNotFound
	}
	if err != nil {
		return Account{}, err
	}
	a.Enabled = enabled == 1
	if a.APIKey, err = s.decrypt(keyCT); err != nil {
		return Account{}, err
	}
	if a.Password, err = s.decrypt(passCT); err != nil {
		return Account{}, err
	}
	a.PasswordStored = a.Password != ""
	a.AvailableCredits = a.Balance
	return a, nil
}

// ListAccounts returns all accounts.
func (s *Store) ListAccounts(redact bool) ([]Account, error) {
	rows, err := s.db.Query(`
		SELECT a.id, a.label, a.api_key_ciphertext, a.password_ciphertext, a.proxy, a.balance, a.status, a.enabled,
			a.last_error, a.disabled_reason, a.last_used_at, a.last_checked_at, a.cooldown_until, a.created_at,
			COALESCE((
				SELECT SUM(r.credits) FROM credit_reservations r
				WHERE r.account_id=a.id AND r.status='reserved'
			), 0) AS reserved
		FROM accounts a
		ORDER BY a.id ASC`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := make([]Account, 0)
	for rows.Next() {
		var (
			a        Account
			keyCT    string
			passCT   string
			enabled  int
			reserved int64
		)
		if err := rows.Scan(
			&a.ID, &a.Label, &keyCT, &passCT, &a.Proxy, &a.Balance, &a.Status, &enabled,
			&a.LastError, &a.DisabledReason, &a.LastUsedAt, &a.LastCheckedAt, &a.CooldownUntil, &a.CreatedAt, &reserved,
		); err != nil {
			return nil, err
		}
		a.Enabled = enabled == 1
		a.PasswordStored = passCT != ""
		if !redact {
			if a.APIKey, err = s.decrypt(keyCT); err != nil {
				return nil, err
			}
			if a.Password, err = s.decrypt(passCT); err != nil {
				return nil, err
			}
		}
		a.AvailableCredits = a.Balance - reserved
		if a.AvailableCredits < 0 {
			a.AvailableCredits = 0
		}
		out = append(out, a)
	}
	return out, rows.Err()
}

// ListActiveAccountsByAvailableCredits returns enabled READY accounts ordered low-credit first.
func (s *Store) ListActiveAccountsByAvailableCredits() ([]Account, error) {
	now := nowTS()
	rows, err := s.db.Query(`
		SELECT a.id, a.label, a.api_key_ciphertext, a.password_ciphertext, a.proxy, a.balance, a.status, a.enabled,
			a.last_error, a.disabled_reason, a.last_used_at, a.last_checked_at, a.cooldown_until, a.created_at,
			COALESCE((
				SELECT SUM(r.credits) FROM credit_reservations r
				WHERE r.account_id=a.id AND r.status='reserved'
			), 0) AS reserved
		FROM accounts a
		WHERE a.enabled=1 AND a.status IN (?, ?)
			AND (a.cooldown_until=0 OR a.cooldown_until < ?)
		ORDER BY (a.balance - COALESCE((
				SELECT SUM(r.credits) FROM credit_reservations r
				WHERE r.account_id=a.id AND r.status='reserved'
			), 0)) ASC,
			a.last_used_at ASC,
			a.id ASC`,
		StatusReady, StatusCooldown, now,
	)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := make([]Account, 0)
	for rows.Next() {
		var (
			a        Account
			keyCT    string
			passCT   string
			enabled  int
			reserved int64
		)
		if err := rows.Scan(
			&a.ID, &a.Label, &keyCT, &passCT, &a.Proxy, &a.Balance, &a.Status, &enabled,
			&a.LastError, &a.DisabledReason, &a.LastUsedAt, &a.LastCheckedAt, &a.CooldownUntil, &a.CreatedAt, &reserved,
		); err != nil {
			return nil, err
		}
		a.Enabled = enabled == 1
		a.PasswordStored = passCT != ""
		if a.APIKey, err = s.decrypt(keyCT); err != nil {
			log.Printf("store: skipping account %d with undecryptable access token", a.ID)
			continue
		}
		if a.Password, err = s.decrypt(passCT); err != nil {
			log.Printf("store: skipping account %d with undecryptable password", a.ID)
			continue
		}
		a.AvailableCredits = a.Balance - reserved
		if a.AvailableCredits < 0 {
			a.AvailableCredits = 0
		}
		out = append(out, a)
	}
	return out, rows.Err()
}

// CountActiveAccounts returns enabled non-disabled accounts.
func (s *Store) CountActiveAccounts() (int, error) {
	var n int
	err := s.db.QueryRow(`SELECT COUNT(1) FROM accounts WHERE enabled=1 AND status!=?`, StatusDisabled).Scan(&n)
	return n, err
}

// PoolSummary returns ready/depleted/disabled counts and total balance.
func (s *Store) PoolSummary() (ready, depleted, disabled int, totalBalance int64, err error) {
	rows, err := s.db.Query(`SELECT status, COUNT(1), COALESCE(SUM(balance),0) FROM accounts GROUP BY status`)
	if err != nil {
		return 0, 0, 0, 0, err
	}
	defer rows.Close()
	for rows.Next() {
		var status string
		var count int
		var sum int64
		if err := rows.Scan(&status, &count, &sum); err != nil {
			return 0, 0, 0, 0, err
		}
		totalBalance += sum
		switch status {
		case StatusReady, StatusCooldown:
			ready += count
		case StatusDepleted:
			depleted += count
		case StatusDisabled:
			disabled += count
		}
	}
	return ready, depleted, disabled, totalBalance, rows.Err()
}

// UpdateAccountBalance sets balance and last_checked_at.
func (s *Store) UpdateAccountBalance(id, balance int64) error {
	_, err := s.db.Exec(`UPDATE accounts SET balance=?, last_checked_at=? WHERE id=?`, balance, nowTS(), id)
	return err
}

// UpdateAccountToken stores refreshed access token and balance.
func (s *Store) UpdateAccountToken(id int64, accessToken string, balance int64) error {
	tokenCT, err := s.encrypt(accessToken)
	if err != nil {
		return err
	}
	_, err = s.db.Exec(`
		UPDATE accounts SET api_key_ciphertext=?, balance=?, status=?, enabled=1,
			last_error='', disabled_reason='', cooldown_until=0, last_checked_at=?
		WHERE id=?`, tokenCT, balance, StatusReady, nowTS(), id)
	return err
}

// MarkAccountUsed updates last_used_at.
func (s *Store) MarkAccountUsed(id int64) error {
	_, err := s.db.Exec(`UPDATE accounts SET last_used_at=?, status=? WHERE id=?`, nowTS(), StatusReady, id)
	return err
}

// SetAccountEnabled toggles enabled flag.
func (s *Store) SetAccountEnabled(id int64, enabled bool) error {
	v := 0
	if enabled {
		v = 1
	}
	status := StatusReady
	if !enabled {
		status = StatusDisabled
	}
	res, err := s.db.Exec(`UPDATE accounts SET enabled=?, status=?, disabled_reason=CASE WHEN ?=0 THEN 'manual' ELSE '' END WHERE id=?`, v, status, v, id)
	if err != nil {
		return err
	}
	n, _ := res.RowsAffected()
	if n == 0 {
		return ErrNotFound
	}
	return nil
}

// DisableAccount marks depleted/disabled with reason.
func (s *Store) DisableAccount(id int64, status, reason, lastError string) error {
	if status == "" {
		status = StatusDisabled
	}
	_, err := s.db.Exec(`
		UPDATE accounts SET enabled=CASE WHEN ?= ? THEN 0 ELSE enabled END,
			status=?, disabled_reason=?, last_error=?, last_checked_at=?
		WHERE id=?`,
		status, StatusDisabled, status, reason, lastError, nowTS(), id,
	)
	return err
}

// SetAccountCooldown disables scheduling until untilTS.
func (s *Store) SetAccountCooldown(id int64, untilTS int64, lastError string) error {
	_, err := s.db.Exec(`
		UPDATE accounts SET status=?, cooldown_until=?, last_error=?, last_checked_at=?
		WHERE id=?`, StatusCooldown, untilTS, lastError, nowTS(), id)
	return err
}

// GetAccountPassword decrypts stored password.
func (s *Store) GetAccountPassword(id int64) (string, error) {
	var ct string
	err := s.db.QueryRow(`SELECT password_ciphertext FROM accounts WHERE id=?`, id).Scan(&ct)
	if err == sql.ErrNoRows {
		return "", ErrNotFound
	}
	if err != nil {
		return "", err
	}
	return s.decrypt(ct)
}

// DeleteAccount removes an account.
func (s *Store) DeleteAccount(id int64) error {
	res, err := s.db.Exec(`DELETE FROM accounts WHERE id=?`, id)
	if err != nil {
		return err
	}
	n, _ := res.RowsAffected()
	if n == 0 {
		return ErrNotFound
	}
	return nil
}

func maskKeyLabel(apiKey string) string {
	apiKey = strings.TrimSpace(apiKey)
	if len(apiKey) <= 8 {
		return fmt.Sprintf("key-%d", time.Now().UnixNano())
	}
	return apiKey[:4] + "..." + apiKey[len(apiKey)-4:]
}
