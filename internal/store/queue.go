package store

import (
	"database/sql"
	"encoding/json"
	"fmt"
)

// AddQueueJob inserts a pending job and returns its id.
func (s *Store) AddQueueJob(job QueueJob) (int64, error) {
	now := nowTS()
	if job.Status == "" {
		job.Status = JobPending
	}
	res, err := s.db.Exec(`
		INSERT INTO queue_jobs(
			status, prompt, model, resolution, duration, aspect_ratio,
			image_url, end_frame_url, account_id, provider_job_id,
			result_json, error_message, created_at, updated_at
		) VALUES (?,?,?,?,?,?,?,?,?,?,?,?,?,?)`,
		job.Status, job.Prompt, job.Model, job.Resolution, job.Duration, job.AspectRatio,
		job.ImageURL, job.EndFrameURL, job.AccountID, job.ProviderJobID,
		job.ResultJSON, job.ErrorMessage, now, now,
	)
	if err != nil {
		return 0, err
	}
	return res.LastInsertId()
}

// GetQueueJob loads a job by id.
func (s *Store) GetQueueJob(id int64) (QueueJob, error) {
	row := s.db.QueryRow(`
		SELECT id, status, prompt, model, resolution, duration, aspect_ratio,
			image_url, end_frame_url, account_id, provider_job_id,
			result_json, error_message, created_at, updated_at
		FROM queue_jobs WHERE id=?`, id)
	return scanQueueJob(row)
}

func scanQueueJob(row *sql.Row) (QueueJob, error) {
	var j QueueJob
	err := row.Scan(
		&j.ID, &j.Status, &j.Prompt, &j.Model, &j.Resolution, &j.Duration, &j.AspectRatio,
		&j.ImageURL, &j.EndFrameURL, &j.AccountID, &j.ProviderJobID,
		&j.ResultJSON, &j.ErrorMessage, &j.CreatedAt, &j.UpdatedAt,
	)
	if err == sql.ErrNoRows {
		return QueueJob{}, ErrNotFound
	}
	if err != nil {
		return QueueJob{}, err
	}
	return j, nil
}

// UpdateQueueJobStatus updates status and optional fields.
func (s *Store) UpdateQueueJobStatus(id int64, status, resultJSON, errMsg, providerJobID string, accountID int64) error {
	_, err := s.db.Exec(`
		UPDATE queue_jobs SET status=?, result_json=CASE WHEN ?!='' THEN ? ELSE result_json END,
			error_message=CASE WHEN ?!='' THEN ? ELSE error_message END,
			provider_job_id=CASE WHEN ?!='' THEN ? ELSE provider_job_id END,
			account_id=CASE WHEN ?>0 THEN ? ELSE account_id END,
			updated_at=?
		WHERE id=?`,
		status, resultJSON, resultJSON, errMsg, errMsg, providerJobID, providerJobID, accountID, accountID, nowTS(), id,
	)
	return err
}

// CancelQueueJob cancels a pending job only.
func (s *Store) CancelQueueJob(id int64) error {
	res, err := s.db.Exec(`UPDATE queue_jobs SET status=?, updated_at=? WHERE id=? AND status=?`,
		JobCanceled, nowTS(), id, JobPending)
	if err != nil {
		return err
	}
	n, _ := res.RowsAffected()
	if n == 0 {
		return fmt.Errorf("store: job not cancelable")
	}
	return nil
}

// ClaimNextPendingJob marks the oldest pending job as running.
func (s *Store) ClaimNextPendingJob() (QueueJob, error) {
	tx, err := s.db.Begin()
	if err != nil {
		return QueueJob{}, err
	}
	defer func() { _ = tx.Rollback() }()

	var id int64
	err = tx.QueryRow(`SELECT id FROM queue_jobs WHERE status=? ORDER BY id ASC LIMIT 1`, JobPending).Scan(&id)
	if err == sql.ErrNoRows {
		return QueueJob{}, ErrNotFound
	}
	if err != nil {
		return QueueJob{}, err
	}
	_, err = tx.Exec(`UPDATE queue_jobs SET status=?, updated_at=? WHERE id=? AND status=?`,
		JobRunning, nowTS(), id, JobPending)
	if err != nil {
		return QueueJob{}, err
	}
	if err := tx.Commit(); err != nil {
		return QueueJob{}, err
	}
	return s.GetQueueJob(id)
}

// ListQueueJobsByStatus returns jobs for recovery.
func (s *Store) ListQueueJobsByStatus(status string, limit int) ([]QueueJob, error) {
	if limit <= 0 {
		limit = 100
	}
	rows, err := s.db.Query(`
		SELECT id, status, prompt, model, resolution, duration, aspect_ratio,
			image_url, end_frame_url, account_id, provider_job_id,
			result_json, error_message, created_at, updated_at
		FROM queue_jobs WHERE status=? ORDER BY id ASC LIMIT ?`, status, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := make([]QueueJob, 0)
	for rows.Next() {
		var j QueueJob
		if err := rows.Scan(
			&j.ID, &j.Status, &j.Prompt, &j.Model, &j.Resolution, &j.Duration, &j.AspectRatio,
			&j.ImageURL, &j.EndFrameURL, &j.AccountID, &j.ProviderJobID,
			&j.ResultJSON, &j.ErrorMessage, &j.CreatedAt, &j.UpdatedAt,
		); err != nil {
			return nil, err
		}
		out = append(out, j)
	}
	return out, rows.Err()
}

// CountJobsByStatus counts jobs.
func (s *Store) CountJobsByStatus(status string) (int, error) {
	var n int
	err := s.db.QueryRow(`SELECT COUNT(1) FROM queue_jobs WHERE status=?`, status).Scan(&n)
	return n, err
}

// AddGenerationLog inserts an audit log.
func (s *Store) AddGenerationLog(log GenerationLog) error {
	_, err := s.db.Exec(`
		INSERT INTO generation_logs(
			provider_generation_id, account_id, model, resolution, duration, prompt,
			mp4_url, credit_cost, success, error_message, created_at
		) VALUES (?,?,?,?,?,?,?,?,?,?,?)`,
		log.ProviderGeneration, log.AccountID, log.Model, log.Resolution, log.Duration, log.Prompt,
		log.MP4URL, log.CreditCost, boolToInt(log.Success), log.ErrorMessage, nowTS(),
	)
	return err
}

// ListGenerationLogs returns newest logs.
func (s *Store) ListGenerationLogs(limit int) ([]GenerationLog, error) {
	if limit <= 0 {
		limit = 100
	}
	rows, err := s.db.Query(`
		SELECT id, provider_generation_id, account_id, model, resolution, duration, prompt,
			mp4_url, credit_cost, success, error_message, created_at
		FROM generation_logs ORDER BY id DESC LIMIT ?`, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := make([]GenerationLog, 0)
	for rows.Next() {
		var l GenerationLog
		var success int
		if err := rows.Scan(
			&l.ID, &l.ProviderGeneration, &l.AccountID, &l.Model, &l.Resolution, &l.Duration, &l.Prompt,
			&l.MP4URL, &l.CreditCost, &success, &l.ErrorMessage, &l.CreatedAt,
		); err != nil {
			return nil, err
		}
		l.Success = success == 1
		out = append(out, l)
	}
	return out, rows.Err()
}

// MarshalResult helper for jobs.
func MarshalResult(v any) string {
	b, err := json.Marshal(v)
	if err != nil {
		return ""
	}
	return string(b)
}

func boolToInt(v bool) int {
	if v {
		return 1
	}
	return 0
}
