package store

import (
	"database/sql"
	"fmt"
	"math"
)

// TryReserveCredits atomically reserves credits if available.
func (s *Store) TryReserveCredits(accountID, credits int64, model, resolution string) (reservationID int64, err error) {
	if credits <= 0 {
		credits = 1
	}
	tx, err := s.db.Begin()
	if err != nil {
		return 0, err
	}
	defer func() { _ = tx.Rollback() }()

	var balance int64
	var enabled int
	var status string
	err = tx.QueryRow(`SELECT balance, enabled, status FROM accounts WHERE id=?`, accountID).
		Scan(&balance, &enabled, &status)
	if err == sql.ErrNoRows {
		return 0, ErrNotFound
	}
	if err != nil {
		return 0, err
	}
	if enabled != 1 || (status != StatusReady && status != StatusCooldown) {
		return 0, ErrInsufficientCredits
	}
	var reserved int64
	_ = tx.QueryRow(`SELECT COALESCE(SUM(credits),0) FROM credit_reservations WHERE account_id=? AND status='reserved'`, accountID).Scan(&reserved)
	if balance-reserved < credits {
		return 0, ErrInsufficientCredits
	}
	now := nowTS()
	res, err := tx.Exec(`
		INSERT INTO credit_reservations(account_id, credits, status, model, resolution, provider_generation_id, created_at, updated_at)
		VALUES (?,?, 'reserved', ?, ?, '', ?, ?)`,
		accountID, credits, model, resolution, now, now,
	)
	if err != nil {
		return 0, err
	}
	id, _ := res.LastInsertId()
	if err := tx.Commit(); err != nil {
		return 0, err
	}
	return id, nil
}

// ReleaseCreditReservation frees an unused reservation.
func (s *Store) ReleaseCreditReservation(id int64) error {
	_, err := s.db.Exec(`UPDATE credit_reservations SET status='released', updated_at=? WHERE id=? AND status='reserved'`, nowTS(), id)
	return err
}

// SettleCreditReservation marks reservation settled.
func (s *Store) SettleCreditReservation(id int64, providerGenerationID string, actualCredits int64) error {
	_, err := s.db.Exec(`
		UPDATE credit_reservations SET status='settled', provider_generation_id=?, updated_at=?
		WHERE id=?`, providerGenerationID, nowTS(), id)
	return err
}

func (s *Store) recoverOpenReservations() error {
	_, err := s.db.Exec(`UPDATE credit_reservations SET status='recovered', updated_at=? WHERE status='reserved'`, nowTS())
	return err
}

// RecordCreditSample stores a learned observation (dedup by generation id).
func (s *Store) RecordCreditSample(providerGenerationID, model, resolution string, duration int, credits int64) error {
	if providerGenerationID == "" || credits <= 0 || duration <= 0 {
		return nil
	}
	now := nowTS()
	_, err := s.db.Exec(`
		INSERT INTO credit_samples(provider_generation_id, model, resolution, duration, credits, created_at)
		VALUES (?,?,?,?,?,?)
		ON CONFLICT(provider_generation_id) DO NOTHING`,
		providerGenerationID, model, resolution, duration, credits, now,
	)
	if err != nil {
		return err
	}
	rate := float64(credits) / float64(duration)
	var existingRate float64
	var count int
	err = s.db.QueryRow(`SELECT credits_per_second, sample_count FROM credit_estimates WHERE model=? AND resolution=?`, model, resolution).
		Scan(&existingRate, &count)
	if err == sql.ErrNoRows {
		_, err = s.db.Exec(`INSERT INTO credit_estimates(model, resolution, credits_per_second, sample_count, updated_at) VALUES (?,?,?,?,?)`,
			model, resolution, rate, 1, now)
		return err
	}
	if err != nil {
		return err
	}
	newCount := count + 1
	newRate := (existingRate*float64(count) + rate) / float64(newCount)
	_, err = s.db.Exec(`UPDATE credit_estimates SET credits_per_second=?, sample_count=?, updated_at=? WHERE model=? AND resolution=?`,
		newRate, newCount, now, model, resolution)
	return err
}

// MedianCreditsPerSecond returns learned rate for model+resolution if enough samples.
func (s *Store) MedianCreditsPerSecond(model, resolution string) (float64, int, error) {
	rows, err := s.db.Query(`
		SELECT CAST(credits AS REAL)/CAST(duration AS REAL)
		FROM credit_samples
		WHERE model=? AND resolution=? AND duration>0
		ORDER BY 1 ASC`, model, resolution)
	if err != nil {
		return 0, 0, err
	}
	defer rows.Close()
	rates := make([]float64, 0)
	for rows.Next() {
		var r float64
		if err := rows.Scan(&r); err != nil {
			return 0, 0, err
		}
		rates = append(rates, r)
	}
	if len(rates) == 0 {
		return 0, 0, nil
	}
	mid := rates[len(rates)/2]
	if len(rates)%2 == 0 && len(rates) > 1 {
		mid = (rates[len(rates)/2-1] + rates[len(rates)/2]) / 2
	}
	return mid, len(rates), nil
}

// EstimateCreditsFromDB prefers median samples then coarse estimates.
func (s *Store) EstimateCreditsFromDB(model, resolution string, duration int) (int64, string, error) {
	if duration <= 0 {
		duration = 5
	}
	if rate, n, err := s.MedianCreditsPerSecond(model, resolution); err == nil && n > 0 && rate > 0 {
		return int64(math.Ceil(rate * float64(duration))), "median", nil
	}
	var rate float64
	err := s.db.QueryRow(`SELECT credits_per_second FROM credit_estimates WHERE model=? AND resolution=?`, model, resolution).Scan(&rate)
	if err == nil && rate > 0 {
		return int64(math.Ceil(rate * float64(duration))), "estimate", nil
	}
	if err != nil && err != sql.ErrNoRows {
		return 0, "", err
	}
	return 0, "", fmt.Errorf("no estimate")
}

// ListCreditEstimates returns coarse profiles for admin UI.
func (s *Store) ListCreditEstimates() ([]map[string]any, error) {
	rows, err := s.db.Query(`SELECT model, resolution, credits_per_second, sample_count, updated_at FROM credit_estimates ORDER BY model, resolution`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := make([]map[string]any, 0)
	for rows.Next() {
		var model, resolution string
		var rate float64
		var count int
		var updated int64
		if err := rows.Scan(&model, &resolution, &rate, &count, &updated); err != nil {
			return nil, err
		}
		out = append(out, map[string]any{
			"model":              model,
			"resolution":         resolution,
			"credits_per_second": rate,
			"sample_count":       count,
			"updated_at":         updated,
		})
	}
	return out, rows.Err()
}
