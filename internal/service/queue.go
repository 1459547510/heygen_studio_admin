package service

import (
	"context"
	"encoding/json"
	"errors"
	"log"
	"sync"
	"time"

	"github.com/heygen-studio/heygenstudio/internal/store"
)

// QueueManager runs durable async video jobs.
type QueueManager struct {
	pool   *HeyGenPool
	store  *store.Store
	cancel context.CancelFunc
	wg     sync.WaitGroup
}

// NewQueueManager builds a queue bound to the pool.
func NewQueueManager(pool *HeyGenPool, st *store.Store) *QueueManager {
	return &QueueManager{pool: pool, store: st}
}

// Start launches background workers.
func (q *QueueManager) Start() {
	if q == nil {
		return
	}
	ctx, cancel := context.WithCancel(context.Background())
	q.cancel = cancel
	workers := 2
	if q.pool != nil {
		if n := q.pool.VideoConcurrencyLimit(); n > workers {
			workers = n
		}
	}
	if workers > 16 {
		workers = 16
	}
	if running, err := q.store.ListQueueJobsByStatus(store.JobRunning, 1000); err == nil {
		for _, job := range running {
			_ = q.store.UpdateQueueJobStatus(job.ID, store.JobPending, "", "", "", 0)
		}
	}
	for i := 0; i < workers; i++ {
		q.wg.Add(1)
		go q.loop(ctx)
	}
}

// Stop waits for workers.
func (q *QueueManager) Stop() error {
	if q == nil {
		return nil
	}
	if q.cancel != nil {
		q.cancel()
	}
	q.wg.Wait()
	return nil
}

// Enqueue creates a pending job from a normalized request.
func (q *QueueManager) Enqueue(req VideoRequest) (int64, error) {
	return q.store.AddQueueJob(store.QueueJob{
		Status:      store.JobPending,
		Prompt:      req.Prompt,
		Model:       req.Model,
		Resolution:  req.Resolution,
		Duration:    req.Duration,
		AspectRatio: req.AspectRatio,
		ImageURL:    req.ImageURL,
		EndFrameURL: req.EndFrameURL,
	})
}

// Get returns a job.
func (q *QueueManager) Get(id int64) (store.QueueJob, error) {
	return q.store.GetQueueJob(id)
}

// Cancel cancels a pending job.
func (q *QueueManager) Cancel(id int64) error {
	return q.store.CancelQueueJob(id)
}

func (q *QueueManager) loop(ctx context.Context) {
	defer q.wg.Done()
	ticker := time.NewTicker(300 * time.Millisecond)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			job, err := q.store.ClaimNextPendingJob()
			if errors.Is(err, store.ErrNotFound) {
				continue
			}
			if err != nil {
				log.Printf("queue claim: %v", err)
				continue
			}
			q.runJob(ctx, job)
		}
	}
}

func (q *QueueManager) runJob(ctx context.Context, job store.QueueJob) {
	req := VideoRequest{
		Prompt:      job.Prompt,
		Model:       job.Model,
		Resolution:  job.Resolution,
		Duration:    job.Duration,
		AspectRatio: job.AspectRatio,
		ImageURL:    job.ImageURL,
		EndFrameURL: job.EndFrameURL,
	}
	jobCtx, cancel := context.WithTimeout(ctx, 16*time.Minute)
	defer cancel()

	resp, err := q.pool.GenerateVideo(jobCtx, req)
	if err != nil {
		msg := err.Error()
		var pub *PublicError
		if errors.As(err, &pub) && pub != nil {
			msg = pub.Message
		}
		_ = q.store.UpdateQueueJobStatus(job.ID, store.JobFailed, "", msg, "", 0)
		return
	}
	raw, _ := json.Marshal(resp)
	providerJob := ""
	accountID := int64(0)
	if resp != nil {
		providerJob = resp.Provider.GenerationID
		accountID = resp.Provider.UsedAccountID
	}
	_ = q.store.UpdateQueueJobStatus(job.ID, store.JobCompleted, string(raw), "", providerJob, accountID)
}

// JobResultFromStore decodes completed result JSON.
func JobResultFromStore(job store.QueueJob) (*VideoResponse, error) {
	if job.ResultJSON == "" {
		return nil, nil
	}
	var resp VideoResponse
	if err := json.Unmarshal([]byte(job.ResultJSON), &resp); err != nil {
		return nil, err
	}
	return &resp, nil
}
