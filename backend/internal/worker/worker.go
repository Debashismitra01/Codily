package worker

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"os"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/google/uuid"

	"codily/internal/metrics"
	"codily/internal/model"
	"codily/internal/processor"
	"codily/internal/queue"
	"codily/internal/retry"
	"codily/internal/storage"
)

type Worker struct {
	store             *storage.JobStore
	queue             *queue.Queue
	registry          *processor.Registry
	retryPolicy       *retry.Policy
	metrics           *metrics.Counters
	concurrency       int
	pollTimeout       time.Duration
	jobTimeout        time.Duration
	heartbeatInterval time.Duration
	workerStaleAfter  time.Duration
	schedulePollEvery time.Duration
	webhookTimeout    time.Duration
	hostname          string
	log               *slog.Logger
}

type Config struct {
	Concurrency       int
	PollTimeout       time.Duration
	JobTimeout        time.Duration
	HeartbeatInterval time.Duration
	WorkerStaleAfter  time.Duration
	SchedulePollEvery time.Duration
	WebhookTimeout    time.Duration
	RetryPolicy       *retry.Policy
	Metrics           *metrics.Counters
}

func New(
	store *storage.JobStore,
	q *queue.Queue,
	registry *processor.Registry,
	cfg Config,
	log *slog.Logger,
) *Worker {
	jobTimeout := cfg.JobTimeout
	if jobTimeout <= 0 {
		jobTimeout = 30 * time.Second
	}
	hostname, _ := os.Hostname()
	if hostname == "" {
		hostname = "worker"
	}
	heartbeatInterval := cfg.HeartbeatInterval
	if heartbeatInterval <= 0 {
		heartbeatInterval = 5 * time.Second
	}
	workerStaleAfter := cfg.WorkerStaleAfter
	if workerStaleAfter <= 0 {
		workerStaleAfter = 20 * time.Second
	}
	schedulePollEvery := cfg.SchedulePollEvery
	if schedulePollEvery <= 0 {
		schedulePollEvery = 2 * time.Second
	}
	webhookTimeout := cfg.WebhookTimeout
	if webhookTimeout <= 0 {
		webhookTimeout = 5 * time.Second
	}
	return &Worker{
		store:             store,
		queue:             q,
		registry:          registry,
		retryPolicy:       cfg.RetryPolicy,
		metrics:           cfg.Metrics,
		concurrency:       cfg.Concurrency,
		pollTimeout:       cfg.PollTimeout,
		jobTimeout:        jobTimeout,
		heartbeatInterval: heartbeatInterval,
		workerStaleAfter:  workerStaleAfter,
		schedulePollEvery: schedulePollEvery,
		webhookTimeout:    webhookTimeout,
		hostname:          hostname,
		log:               log,
	}
}

// blocks until ctx is done
func (w *Worker) Run(ctx context.Context) {
	w.log.Info("worker pool starting", "concurrency", w.concurrency)

	var wg sync.WaitGroup

	wg.Add(1)
	go func() {
		defer wg.Done()
		w.runScheduler(ctx)
	}()

	for i := range w.concurrency {
		wg.Add(1)
		go func(id int) {
			defer wg.Done()
			w.runLoop(ctx, id)
		}(i + 1)
	}

	wg.Wait()
	w.log.Info("worker pool stopped")
}

func (w *Worker) runLoop(ctx context.Context, workerID int) {
	workerKey := fmt.Sprintf("%s-%d", w.hostname, workerID)
	log := w.log.With("worker_id", workerKey)
	log.Info("worker started")
	if err := w.store.UpsertWorker(ctx, workerKey, w.hostname, "idle", nil, time.Now().UTC(), time.Now().UTC()); err != nil {
		log.Error("register worker", "err", err)
	}

	var currentJob atomic.Pointer[uuid.UUID]
	go func() {
		ticker := time.NewTicker(w.heartbeatInterval)
		defer ticker.Stop()
		for {
			select {
			case <-ctx.Done():
				return
			case <-ticker.C:
				job := currentJob.Load()
				_ = w.store.UpsertWorker(ctx, workerKey, w.hostname, workerStatus(job), job, time.Now().UTC(), time.Now().UTC())
			}
		}
	}()
	defer func() {
		_ = w.store.ClearWorkerJob(context.Background(), workerKey)
	}()

	for {
		select {
		case <-ctx.Done():
			log.Info("worker shutting down")
			return
		default:
		}

		jobID, err := w.queue.Dequeue(ctx, w.pollTimeout)
		if err != nil {
			if ctx.Err() != nil {
				return
			}
			log.Error("dequeue error", "err", err)
			time.Sleep(time.Second) // back off briefly on Redis errors
			continue
		}
		if jobID == "" {
			continue // timeout, no job available
		}

		if err := w.processJob(ctx, workerKey, workerID, &currentJob, jobID); err != nil {
			log.Error("process job error", "job_id", jobID, "err", err)
		}
	}
}

func (w *Worker) processJob(ctx context.Context, workerKey string, workerID int, currentJob *atomic.Pointer[uuid.UUID], jobIDStr string) error {
	jobID, err := uuid.Parse(jobIDStr)
	if err != nil {
		return fmt.Errorf("invalid job id %q: %w", jobIDStr, err)
	}

	log := w.log.With("worker_id", workerKey, "job_id", jobID)

	job, err := w.store.GetByID(ctx, jobID)
	if err != nil {
		if errors.Is(err, storage.ErrNotFound) {
			log.Warn("job not found, skipping")
			return nil
		}
		return fmt.Errorf("fetch job: %w", err)
	}

	// scheduler can re-enqueue a job that already got picked up, skip it
	if job.Status == model.StatusRunning || job.Status == model.StatusSuccess {
		log.Warn("job already processed, skipping", "status", job.Status)
		return nil
	}

	if !dependenciesReady(ctx, w.store, job) {
		if err := w.queue.EnqueueDelayed(ctx, job.ID.String(), time.Now().Add(2*time.Second)); err != nil {
			return fmt.Errorf("delay blocked job: %w", err)
		}
		return nil
	}

	log.Info("job started", "type", job.Type, "retry_count", job.RetryCount)

	if err := w.store.MarkRunning(ctx, jobID); err != nil {
		return fmt.Errorf("mark running: %w", err)
	}
	currentJob.Store(&jobID)
	defer func() {
		currentJob.Store(nil)
		_ = w.store.ClearWorkerJob(ctx, workerKey)
	}()
	_ = w.store.UpsertWorker(ctx, workerKey, w.hostname, "busy", &jobID, time.Now().UTC(), time.Now().UTC())

	handler, ok := w.registry.Get(job.Type)
	if !ok {
		errMsg := fmt.Sprintf("no handler registered for job type %q", job.Type)
		log.Error("unknown job type", "type", job.Type)
		return w.handleFailure(ctx, job, errors.New(errMsg), 0, log)
	}

	jobCtx, cancel := context.WithTimeout(ctx, w.jobTimeout)
	defer cancel()
	jobCtx, cancelWatch := context.WithCancel(jobCtx)
	defer cancelWatch()
	go w.watchCancellation(jobCtx, cancelWatch, jobID, log)

	start := time.Now()
	result, procErr := handler.Process(jobCtx, job)
	durationMs := time.Since(start).Milliseconds()

	if errors.Is(jobCtx.Err(), context.DeadlineExceeded) {
		msg := fmt.Sprintf("job timed out after %s", w.jobTimeout)
		if err := w.store.MarkFailed(ctx, job.ID, model.StatusFailed, msg, job.RetryCount); err != nil {
			return fmt.Errorf("mark timeout failed: %w", err)
		}
		w.metrics.IncFailed(ctx, durationMs)
		log.Error("job timed out", "type", job.Type, "duration_ms", durationMs)
		w.emitWebhook(ctx, job, "job.timeout", durationMs, msg)
		return nil
	}

	if errors.Is(jobCtx.Err(), context.Canceled) || errors.Is(procErr, context.Canceled) {
		if err := w.store.MarkCancelled(ctx, job.ID); err != nil {
			return fmt.Errorf("mark cancelled: %w", err)
		}
		w.emitWebhook(ctx, job, "job.cancelled", durationMs, "job cancelled")
		return nil
	}

	if procErr == nil {
		return w.handleSuccess(ctx, job, result, durationMs, log)
	}
	return w.handleFailure(ctx, job, procErr, durationMs, log)
}

func (w *Worker) handleSuccess(ctx context.Context, job *model.Job, result *processor.Result, durationMs int64, log *slog.Logger) error {
	var resultBytes []byte
	if result != nil && result.Data != nil {
		resultBytes = result.Data
	} else {
		resultBytes, _ = json.Marshal(map[string]string{"status": "ok"})
	}

	if err := w.store.MarkSuccess(ctx, job.ID, resultBytes); err != nil {
		return fmt.Errorf("mark success: %w", err)
	}
	w.metrics.IncProcessed(ctx, durationMs)
	log.Info("job succeeded", "type", job.Type, "duration_ms", durationMs)
	w.emitWebhook(ctx, job, "job.succeeded", durationMs, "")
	if job.CronExpression != nil && *job.CronExpression != "" {
		nextRun, err := nextCronTime(*job.CronExpression, time.Now().UTC())
		if err == nil {
			recurring := &model.Job{
				ID:             uuid.New(),
				TenantID:       job.TenantID,
				Type:           job.Type,
				Status:         model.StatusPending,
				Priority:       job.Priority,
				Payload:        job.Payload,
				RetryCount:     0,
				MaxRetries:     job.MaxRetries,
				CreatedAt:      time.Now().UTC(),
				UpdatedAt:      time.Now().UTC(),
				ScheduledAt:    &nextRun,
				CronExpression: job.CronExpression,
				WebhookURL:     job.WebhookURL,
				DependencyIDs:  job.DependencyIDs,
			}
			if err := w.store.Create(ctx, recurring); err == nil {
				_ = w.queue.EnqueueDelayed(ctx, recurring.ID.String(), nextRun)
			}
		}
	}
	return nil
}

func (w *Worker) handleFailure(ctx context.Context, job *model.Job, procErr error, durationMs int64, log *slog.Logger) error {
	isRetryable := processor.IsRetryable(procErr)
	nextRetry := job.RetryCount + 1

	// Honour per-job max_retries; fall back to the global policy cap.
	maxRetries := job.MaxRetries
	if maxRetries <= 0 {
		maxRetries = w.retryPolicy.MaxRetries
	}

	if isRetryable && job.RetryCount < maxRetries {
		delay := w.retryPolicy.NextDelay(job.RetryCount)
		executeAt := time.Now().Add(delay)

		log.Warn("job failed, scheduling retry",
			"type", job.Type,
			"error", procErr.Error(),
			"retry_count", nextRetry,
			"max_retries", job.MaxRetries,
			"retry_delay", delay.String(),
		)

		// db first so if enqueue fails we don't lose the retry state
		if err := w.store.IncrementRetry(ctx, job.ID, nextRetry, procErr.Error()); err != nil {
			return fmt.Errorf("increment retry: %w", err)
		}
		if err := w.queue.EnqueueDelayed(ctx, job.ID.String(), executeAt); err != nil {
			return fmt.Errorf("enqueue delayed: %w", err)
		}
		w.metrics.IncRetried(ctx, durationMs)
		return nil
	}

	finalStatus := model.StatusFailed
	if isRetryable && job.RetryCount >= maxRetries {
		// retries exhausted, off to the dlq
		finalStatus = model.StatusDeadLettered
		if err := w.queue.EnqueueDeadLetter(ctx, job.ID.String()); err != nil {
			log.Error("failed to enqueue dead letter", "err", err)
		}
		log.Warn("job dead-lettered", "type", job.Type, "retry_count", job.RetryCount)
	} else {
		log.Error("job failed permanently", "type", job.Type, "error", procErr.Error())
	}

	if err := w.store.MarkFailed(ctx, job.ID, finalStatus, procErr.Error(), nextRetry); err != nil {
		return fmt.Errorf("mark failed: %w", err)
	}
	w.metrics.IncFailed(ctx, durationMs)
	if finalStatus == model.StatusDeadLettered {
		w.emitWebhook(ctx, job, "job.dlq", durationMs, procErr.Error())
	} else {
		w.emitWebhook(ctx, job, "job.failed", durationMs, procErr.Error())
	}
	return nil
}

// polls the delayed zset every 2s and moves ready jobs to the main queue
func (w *Worker) runScheduler(ctx context.Context) {
	ticker := time.NewTicker(w.schedulePollEvery)
	defer ticker.Stop()

	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			members, err := w.queue.MoveDelayedReady(ctx)
			if err != nil && ctx.Err() == nil {
				w.log.Error("scheduler error moving delayed jobs", "err", err)
			}
			for _, jobID := range members {
				job, err := w.store.GetByID(ctx, mustParseUUID(jobID))
				if err != nil {
					continue
				}
				if err := w.queue.PromoteDelayed(ctx, jobID, string(job.Priority)); err == nil {
					w.log.Info("scheduler promoted delayed job", "job_id", jobID, "priority", job.Priority)
				}
			}

			dueJobs, err := w.store.ListDueScheduled(ctx, 50)
			if err == nil {
				for _, job := range dueJobs {
					if err := w.queue.Enqueue(ctx, job.ID.String(), string(job.Priority)); err != nil {
						w.log.Error("enqueue scheduled job", "job_id", job.ID, "err", err)
					}
				}
			}

			staleWorkers, err := w.store.ListStaleWorkers(ctx, time.Now().UTC().Add(-w.workerStaleAfter), 50)
			if err == nil {
				for _, worker := range staleWorkers {
					if worker.CurrentJob == nil {
						continue
					}
					job, err := w.store.GetByID(ctx, *worker.CurrentJob)
					if err != nil {
						_ = w.store.ClearWorkerJob(ctx, worker.WorkerID)
						continue
					}
					if job.Status == model.StatusRunning {
						if err := w.store.IncrementRetry(ctx, job.ID, job.RetryCount+1, "worker heartbeat expired"); err == nil {
							_ = w.queue.Enqueue(ctx, job.ID.String(), string(job.Priority))
						}
					}
					_ = w.store.ClearWorkerJob(ctx, worker.WorkerID)
				}
			}

			timedOutJobs, err := w.store.ListRunningOlderThan(ctx, time.Now().UTC().Add(-w.jobTimeout), 50)
			if err == nil {
				for _, job := range timedOutJobs {
					msg := fmt.Sprintf("job timed out after %s", w.jobTimeout)
					_ = w.store.MarkFailed(ctx, job.ID, model.StatusFailed, msg, job.RetryCount)
					w.emitWebhook(ctx, job, "job.timeout", w.jobTimeout.Milliseconds(), msg)
				}
			}
			if len(members) > 0 {
				w.log.Info("scheduler promoted delayed jobs", "count", len(members))
			}
		}
	}
}

func (w *Worker) watchCancellation(ctx context.Context, cancel context.CancelFunc, jobID uuid.UUID, log *slog.Logger) {
	ticker := time.NewTicker(500 * time.Millisecond)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			job, err := w.store.GetByID(ctx, jobID)
			if err != nil {
				return
			}
			if job.Status == model.StatusCancelling || job.Status == model.StatusCancelled {
				log.Info("job cancellation requested")
				cancel()
				return
			}
		}
	}
}

func (w *Worker) emitWebhook(ctx context.Context, job *model.Job, event string, durationMs int64, message string) {
	if job.WebhookURL == nil || *job.WebhookURL == "" {
		return
	}
	go func() {
		payload := map[string]any{
			"event":       event,
			"job":         job,
			"duration_ms": durationMs,
			"message":     message,
		}
		body, _ := json.Marshal(payload)
		reqCtx, cancel := context.WithTimeout(context.Background(), w.webhookTimeout)
		defer cancel()
		req, err := http.NewRequestWithContext(reqCtx, http.MethodPost, *job.WebhookURL, bytes.NewReader(body))
		if err != nil {
			return
		}
		req.Header.Set("Content-Type", "application/json")
		_, _ = http.DefaultClient.Do(req)
	}()
}

func dependenciesReady(ctx context.Context, store *storage.JobStore, job *model.Job) bool {
	for _, depID := range job.DependencyIDs {
		dep, err := store.GetByID(ctx, depID)
		if err != nil || dep.Status != model.StatusSuccess {
			return false
		}
	}
	return true
}

func workerStatus(currentJob *uuid.UUID) string {
	if currentJob == nil {
		return "idle"
	}
	return "busy"
}

func mustParseUUID(s string) uuid.UUID {
	id, _ := uuid.Parse(s)
	return id
}

func nextCronTime(expr string, from time.Time) (time.Time, error) {
	fields := strings.Fields(expr)
	if len(fields) != 5 {
		return time.Time{}, fmt.Errorf("invalid cron expression: expected 5 fields")
	}

	allowedMinute, err := parseCronField(fields[0], 0, 59)
	if err != nil {
		return time.Time{}, err
	}
	allowedHour, err := parseCronField(fields[1], 0, 23)
	if err != nil {
		return time.Time{}, err
	}
	allowedDom, err := parseCronField(fields[2], 1, 31)
	if err != nil {
		return time.Time{}, err
	}
	allowedMonth, err := parseCronField(fields[3], 1, 12)
	if err != nil {
		return time.Time{}, err
	}
	allowedDow, err := parseCronField(fields[4], 0, 6)
	if err != nil {
		return time.Time{}, err
	}

	start := from.UTC().Truncate(time.Minute).Add(time.Minute)
	for i := 0; i < 525600; i++ {
		candidate := start.Add(time.Duration(i) * time.Minute)
		if !allowedMinute[candidate.Minute()] || !allowedHour[candidate.Hour()] || !allowedDom[candidate.Day()] || !allowedMonth[int(candidate.Month())] {
			continue
		}
		dow := int(candidate.Weekday())
		if dow == 7 {
			dow = 0
		}
		if !allowedDow[dow] {
			continue
		}
		return candidate, nil
	}
	return time.Time{}, fmt.Errorf("no next cron time found within one year")
}

func parseCronField(field string, minVal, maxVal int) (map[int]bool, error) {
	values := make(map[int]bool)
	if field == "*" {
		for i := minVal; i <= maxVal; i++ {
			values[i] = true
		}
		return values, nil
	}
	for _, part := range strings.Split(field, ",") {
		var value int
		if _, err := fmt.Sscanf(part, "%d", &value); err != nil {
			return nil, fmt.Errorf("invalid cron field %q", field)
		}
		if value < minVal || value > maxVal {
			return nil, fmt.Errorf("cron field %q out of range", field)
		}
		values[value] = true
	}
	return values, nil
}
