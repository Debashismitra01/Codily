package storage

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"codily/internal/model"
	"codily/internal/tenant"
)

var (
	ErrNotFound       = errors.New("job not found")
	ErrNotRequeueable = errors.New("job is not in a requeuable state (must be failed or dead_lettered)")
	ErrDuplicateKey   = errors.New("duplicate idempotency key")
	ErrForbidden      = errors.New("forbidden")
)

type JobStore struct {
	pool *pgxpool.Pool
}

func NewJobStore(pool *pgxpool.Pool) *JobStore {
	return &JobStore{pool: pool}
}

const insertJobSQL = `
INSERT INTO jobs (id, tenant_id, type, status, priority, payload, retry_count, max_retries, created_at, updated_at,
				  idempotency_key, scheduled_at, cron_expression, webhook_url, dependency_ids)
VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11, $12, $13, $14, $15)
`

func (s *JobStore) Create(ctx context.Context, job *model.Job) error {
	if job.TenantID == "" {
		if tenantID, ok := tenant.IDFromContext(ctx); ok {
			job.TenantID = tenantID
		} else {
			job.TenantID = tenant.DefaultTenantID
		}
	}
	_, err := s.pool.Exec(ctx, insertJobSQL,
		job.ID, job.TenantID, job.Type, string(job.Status), string(job.Priority), job.Payload,
		job.RetryCount, job.MaxRetries, job.CreatedAt, job.UpdatedAt,
		job.IdempotencyKey, job.ScheduledAt, job.CronExpression, job.WebhookURL, mustJSON(job.DependencyIDs),
	)
	if err != nil {
		return fmt.Errorf("insert job: %w", err)
	}
	return nil
}

func mustJSON(v any) []byte {
	b, _ := json.Marshal(v)
	return b
}

const getJobSQL = `
SELECT id, tenant_id, type, status, priority, payload, result, error,
	   retry_count, max_retries, total_attempts,
	   created_at, updated_at, started_at, completed_at,
	   idempotency_key, scheduled_at, cron_expression, webhook_url, dependency_ids
FROM jobs
WHERE id = $1
`

const getJobByTenantSQL = `
SELECT id, tenant_id, type, status, priority, payload, result, error,
	   retry_count, max_retries, total_attempts,
	   created_at, updated_at, started_at, completed_at,
	   idempotency_key, scheduled_at, cron_expression, webhook_url, dependency_ids
FROM jobs
WHERE id = $1 AND tenant_id = $2
`

const getJobByIdempotencySQL = `
SELECT id, tenant_id, type, status, priority, payload, result, error,
	   retry_count, max_retries, total_attempts,
	   created_at, updated_at, started_at, completed_at,
	   idempotency_key, scheduled_at, cron_expression, webhook_url, dependency_ids
FROM jobs
WHERE tenant_id = $1 AND idempotency_key = $2
`

func (s *JobStore) GetByID(ctx context.Context, id uuid.UUID) (*model.Job, error) {
	if tenantID, ok := tenant.IDFromContext(ctx); ok {
		row := s.pool.QueryRow(ctx, getJobByTenantSQL, id, tenantID)
		job, err := scanJob(row)
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, ErrNotFound
		}
		if err != nil {
			return nil, fmt.Errorf("get job: %w", err)
		}
		return job, nil
	}

	row := s.pool.QueryRow(ctx, getJobSQL, id)
	job, err := scanJob(row)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, ErrNotFound
	}
	if err != nil {
		return nil, fmt.Errorf("get job: %w", err)
	}
	return job, nil
}

func (s *JobStore) GetByIdempotencyKey(ctx context.Context, tenantID, key string) (*model.Job, error) {
	row := s.pool.QueryRow(ctx, getJobByIdempotencySQL, tenantID, key)
	job, err := scanJob(row)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, ErrNotFound
	}
	if err != nil {
		return nil, fmt.Errorf("get job by idempotency key: %w", err)
	}
	return job, nil
}

// total_attempts increments every time we start, even on requeues
const markRunningSQL = `
UPDATE jobs
SET status = 'running', started_at = $2, updated_at = $2,
    total_attempts = total_attempts + 1
WHERE id = $1
`

const markRunningByTenantSQL = `
UPDATE jobs
SET status = 'running', started_at = $3, updated_at = $3,
    total_attempts = total_attempts + 1
WHERE id = $1 AND tenant_id = $2
`

func (s *JobStore) MarkRunning(ctx context.Context, id uuid.UUID) error {
	now := time.Now().UTC()
	if tenantID, ok := tenant.IDFromContext(ctx); ok {
		_, err := s.pool.Exec(ctx, markRunningByTenantSQL, id, tenantID, now)
		return err
	}
	_, err := s.pool.Exec(ctx, markRunningSQL, id, now)
	return err
}

const markCancelledSQL = `
UPDATE jobs
SET status = 'cancelled', cancelled_at = $2, updated_at = $2
WHERE id = $1
`

const markCancelledByTenantSQL = `
UPDATE jobs
SET status = 'cancelled', cancelled_at = $3, updated_at = $3
WHERE id = $1 AND tenant_id = $2
`

func (s *JobStore) MarkCancelled(ctx context.Context, id uuid.UUID) error {
	now := time.Now().UTC()
	if tenantID, ok := tenant.IDFromContext(ctx); ok {
		_, err := s.pool.Exec(ctx, markCancelledByTenantSQL, id, tenantID, now)
		return err
	}
	_, err := s.pool.Exec(ctx, markCancelledSQL, id, now)
	return err
}

const markCancellingSQL = `
UPDATE jobs
SET status = 'cancelling', cancelling_at = $2, updated_at = $2
WHERE id = $1
`

const markCancellingByTenantSQL = `
UPDATE jobs
SET status = 'cancelling', cancelling_at = $3, updated_at = $3
WHERE id = $1 AND tenant_id = $2
`

func (s *JobStore) MarkCancelling(ctx context.Context, id uuid.UUID) error {
	now := time.Now().UTC()
	if tenantID, ok := tenant.IDFromContext(ctx); ok {
		_, err := s.pool.Exec(ctx, markCancellingByTenantSQL, id, tenantID, now)
		return err
	}
	_, err := s.pool.Exec(ctx, markCancellingSQL, id, now)
	return err
}

const markSuccessSQL = `
UPDATE jobs
SET status = 'success', result = $2, completed_at = $3, updated_at = $3
WHERE id = $1
`

const markSuccessByTenantSQL = `
UPDATE jobs
SET status = 'success', result = $3, completed_at = $4, updated_at = $4
WHERE id = $1 AND tenant_id = $2
`

func (s *JobStore) MarkSuccess(ctx context.Context, id uuid.UUID, result []byte) error {
	now := time.Now().UTC()
	if tenantID, ok := tenant.IDFromContext(ctx); ok {
		_, err := s.pool.Exec(ctx, markSuccessByTenantSQL, id, tenantID, result, now)
		return err
	}
	_, err := s.pool.Exec(ctx, markSuccessSQL, id, result, now)
	return err
}

const markFailedSQL = `
UPDATE jobs
SET status = $2, error = $3, retry_count = $4, updated_at = $5, completed_at = $5
WHERE id = $1
`

const markFailedByTenantSQL = `
UPDATE jobs
SET status = $3, error = $4, retry_count = $5, updated_at = $6, completed_at = $6
WHERE id = $1 AND tenant_id = $2
`

func (s *JobStore) MarkFailed(ctx context.Context, id uuid.UUID, status model.Status, errMsg string, retryCount int) error {
	now := time.Now().UTC()
	if tenantID, ok := tenant.IDFromContext(ctx); ok {
		_, err := s.pool.Exec(ctx, markFailedByTenantSQL, id, tenantID, string(status), errMsg, retryCount, now)
		return err
	}
	_, err := s.pool.Exec(ctx, markFailedSQL, id, string(status), errMsg, retryCount, now)
	return err
}

const incrementRetrySQL = `
UPDATE jobs
SET retry_count = $2, error = $3, status = 'pending', updated_at = $4
WHERE id = $1
`

const incrementRetryByTenantSQL = `
UPDATE jobs
SET retry_count = $3, error = $4, status = 'pending', updated_at = $5
WHERE id = $1 AND tenant_id = $2
`

func (s *JobStore) IncrementRetry(ctx context.Context, id uuid.UUID, retryCount int, lastErr string) error {
	now := time.Now().UTC()
	if tenantID, ok := tenant.IDFromContext(ctx); ok {
		_, err := s.pool.Exec(ctx, incrementRetryByTenantSQL, id, tenantID, retryCount, lastErr, now)
		return err
	}
	_, err := s.pool.Exec(ctx, incrementRetrySQL, id, retryCount, lastErr, now)
	return err
}

// empty status = all jobs
const listSummaryAllSQL = `
SELECT id, tenant_id, type, status, priority, error, retry_count, max_retries, total_attempts,
	   created_at, updated_at, started_at, completed_at, scheduled_at
FROM jobs
ORDER BY created_at DESC
LIMIT $1
`

const listSummaryFilteredSQL = `
SELECT id, tenant_id, type, status, priority, error, retry_count, max_retries, total_attempts,
	   created_at, updated_at, started_at, completed_at, scheduled_at
FROM jobs
WHERE status = $1
ORDER BY created_at DESC
LIMIT $2
`

const listSummaryAllByTenantSQL = `
SELECT id, tenant_id, type, status, priority, error, retry_count, max_retries, total_attempts,
	   created_at, updated_at, started_at, completed_at, scheduled_at
FROM jobs
WHERE tenant_id = $1
ORDER BY created_at DESC
LIMIT $2
`

const listSummaryFilteredByTenantSQL = `
SELECT id, tenant_id, type, status, priority, error, retry_count, max_retries, total_attempts,
	   created_at, updated_at, started_at, completed_at, scheduled_at
FROM jobs
WHERE tenant_id = $1 AND status = $2
ORDER BY created_at DESC
LIMIT $3
`

const listSummaryFilteredByTenantAndTypeSQL = `
SELECT id, tenant_id, type, status, priority, error, retry_count, max_retries, total_attempts,
	   created_at, updated_at, started_at, completed_at, scheduled_at
FROM jobs
WHERE tenant_id = $1 AND status = $2 AND type = $3
ORDER BY created_at DESC
LIMIT $4
`

const listSummaryAllByTenantAndTypeSQL = `
SELECT id, tenant_id, type, status, priority, error, retry_count, max_retries, total_attempts,
	   created_at, updated_at, started_at, completed_at, scheduled_at
FROM jobs
WHERE tenant_id = $1 AND type = $2
ORDER BY created_at DESC
LIMIT $3
`

const listSummaryFilteredByTypeSQL = `
SELECT id, tenant_id, type, status, priority, error, retry_count, max_retries, total_attempts,
	   created_at, updated_at, started_at, completed_at, scheduled_at
FROM jobs
WHERE status = $1 AND type = $2
ORDER BY created_at DESC
LIMIT $3
`

const listSummaryAllByTypeSQL = `
SELECT id, tenant_id, type, status, priority, error, retry_count, max_retries, total_attempts,
	   created_at, updated_at, started_at, completed_at, scheduled_at
FROM jobs
WHERE type = $1
ORDER BY created_at DESC
LIMIT $2
`

func (s *JobStore) ListSummary(ctx context.Context, status model.Status, jobType string, limit int) ([]*model.JobSummary, error) {
	if limit <= 0 || limit > 200 {
		limit = 50
	}

	var (
		rows pgx.Rows
		err  error
	)
	if tenantID, ok := tenant.IDFromContext(ctx); ok {
		if status == "" && jobType == "" {
			rows, err = s.pool.Query(ctx, listSummaryAllByTenantSQL, tenantID, limit)
		} else if status != "" && jobType != "" {
			rows, err = s.pool.Query(ctx, listSummaryFilteredByTenantAndTypeSQL, tenantID, string(status), jobType, limit)
		} else if status != "" {
			rows, err = s.pool.Query(ctx, listSummaryFilteredByTenantSQL, tenantID, string(status), limit)
		} else {
			rows, err = s.pool.Query(ctx, listSummaryAllByTenantAndTypeSQL, tenantID, jobType, limit)
		}
		if err != nil {
			return nil, fmt.Errorf("list jobs: %w", err)
		}
		defer rows.Close()

		var jobs []*model.JobSummary
		for rows.Next() {
			j, err := scanJobSummary(rows)
			if err != nil {
				return nil, err
			}
			jobs = append(jobs, j)
		}
		return jobs, rows.Err()
	}
	if status == "" && jobType == "" {
		rows, err = s.pool.Query(ctx, listSummaryAllSQL, limit)
	} else if status != "" && jobType != "" {
		rows, err = s.pool.Query(ctx, listSummaryFilteredByTypeSQL, string(status), jobType, limit)
	} else if status != "" {
		rows, err = s.pool.Query(ctx, listSummaryFilteredSQL, string(status), limit)
	} else {
		rows, err = s.pool.Query(ctx, listSummaryAllByTypeSQL, jobType, limit)
	}
	if err != nil {
		return nil, fmt.Errorf("list jobs: %w", err)
	}
	defer rows.Close()

	var jobs []*model.JobSummary
	for rows.Next() {
		j, err := scanJobSummary(rows)
		if err != nil {
			return nil, err
		}
		jobs = append(jobs, j)
	}
	return jobs, rows.Err()
}

const listDueScheduledAllSQL = `
SELECT id, tenant_id, type, status, priority, payload, result, error,
       retry_count, max_retries, total_attempts,
       created_at, updated_at, started_at, completed_at,
       idempotency_key, scheduled_at, cron_expression, webhook_url, dependency_ids
FROM jobs
WHERE status = 'pending' AND scheduled_at IS NOT NULL AND scheduled_at <= $1
ORDER BY scheduled_at ASC, created_at ASC
LIMIT $2
`

const listDueScheduledByTenantSQL = `
SELECT id, tenant_id, type, status, priority, payload, result, error,
       retry_count, max_retries, total_attempts,
       created_at, updated_at, started_at, completed_at,
       idempotency_key, scheduled_at, cron_expression, webhook_url, dependency_ids
FROM jobs
WHERE tenant_id = $1 AND status = 'pending' AND scheduled_at IS NOT NULL AND scheduled_at <= $2
ORDER BY scheduled_at ASC, created_at ASC
LIMIT $3
`

func (s *JobStore) ListDueScheduled(ctx context.Context, limit int) ([]*model.Job, error) {
	if limit <= 0 || limit > 200 {
		limit = 50
	}
	now := time.Now().UTC()
	var (
		rows pgx.Rows
		err  error
	)
	if tenantID, ok := tenant.IDFromContext(ctx); ok {
		rows, err = s.pool.Query(ctx, listDueScheduledByTenantSQL, tenantID, now, limit)
	} else {
		rows, err = s.pool.Query(ctx, listDueScheduledAllSQL, now, limit)
	}
	if err != nil {
		return nil, fmt.Errorf("list due scheduled jobs: %w", err)
	}
	defer rows.Close()

	var jobs []*model.Job
	for rows.Next() {
		job, err := scanJob(rows)
		if err != nil {
			return nil, err
		}
		jobs = append(jobs, job)
	}
	return jobs, rows.Err()
}

const listRunningOlderAllSQL = `
SELECT id, tenant_id, type, status, priority, payload, result, error,
       retry_count, max_retries, total_attempts,
       created_at, updated_at, started_at, completed_at,
       idempotency_key, scheduled_at, cron_expression, webhook_url, dependency_ids
FROM jobs
WHERE status = 'running' AND started_at IS NOT NULL AND started_at <= $1
ORDER BY started_at ASC
LIMIT $2
`

const listRunningOlderByTenantSQL = `
SELECT id, tenant_id, type, status, priority, payload, result, error,
       retry_count, max_retries, total_attempts,
       created_at, updated_at, started_at, completed_at,
       idempotency_key, scheduled_at, cron_expression, webhook_url, dependency_ids
FROM jobs
WHERE tenant_id = $1 AND status = 'running' AND started_at IS NOT NULL AND started_at <= $2
ORDER BY started_at ASC
LIMIT $3
`

func (s *JobStore) ListRunningOlderThan(ctx context.Context, cutoff time.Time, limit int) ([]*model.Job, error) {
	if limit <= 0 || limit > 200 {
		limit = 50
	}
	var (
		rows pgx.Rows
		err  error
	)
	if tenantID, ok := tenant.IDFromContext(ctx); ok {
		rows, err = s.pool.Query(ctx, listRunningOlderByTenantSQL, tenantID, cutoff, limit)
	} else {
		rows, err = s.pool.Query(ctx, listRunningOlderAllSQL, cutoff, limit)
	}
	if err != nil {
		return nil, fmt.Errorf("list running jobs: %w", err)
	}
	defer rows.Close()

	var jobs []*model.Job
	for rows.Next() {
		job, err := scanJob(rows)
		if err != nil {
			return nil, err
		}
		jobs = append(jobs, job)
	}
	return jobs, rows.Err()
}

// total_attempts intentionally not reset — want to know how many times it's run overall
const requeueSQL = `
UPDATE jobs
SET status = 'pending', retry_count = 0, error = NULL,
    completed_at = NULL, updated_at = $2
WHERE id = $1
  AND status IN ('failed', 'dead_lettered')
`

const requeueByTenantSQL = `
UPDATE jobs
SET status = 'pending', retry_count = 0, error = NULL,
    completed_at = NULL, updated_at = $3
WHERE id = $1
  AND tenant_id = $2
  AND status IN ('failed', 'dead_lettered')
`

func (s *JobStore) Requeue(ctx context.Context, id uuid.UUID) error {
	if tenantID, ok := tenant.IDFromContext(ctx); ok {
		tag, err := s.pool.Exec(ctx, requeueByTenantSQL, id, tenantID, time.Now().UTC())
		if err != nil {
			return fmt.Errorf("requeue job: %w", err)
		}
		if tag.RowsAffected() == 0 {
			if _, err := s.GetByID(ctx, id); errors.Is(err, ErrNotFound) {
				return ErrNotFound
			}
			return ErrNotRequeueable
		}
		return nil
	}
	tag, err := s.pool.Exec(ctx, requeueSQL, id, time.Now().UTC())
	if err != nil {
		return fmt.Errorf("requeue job: %w", err)
	}
	if tag.RowsAffected() == 0 {
		if _, err := s.GetByID(ctx, id); errors.Is(err, ErrNotFound) {
			return ErrNotFound
		}
		return ErrNotRequeueable
	}
	return nil
}

// scanners

type scanner interface {
	Scan(dest ...any) error
}

func scanJob(s scanner) (*model.Job, error) {
	var job model.Job
	var statusStr string
	var priorityStr string
	var dependencyBytes []byte
	err := s.Scan(
		&job.ID, &job.TenantID, &job.Type, &statusStr, &priorityStr,
		&job.Payload, &job.Result, &job.Error,
		&job.RetryCount, &job.MaxRetries, &job.TotalAttempts,
		&job.CreatedAt, &job.UpdatedAt, &job.StartedAt, &job.CompletedAt,
		&job.IdempotencyKey, &job.ScheduledAt, &job.CronExpression, &job.WebhookURL, &dependencyBytes,
	)
	if err != nil {
		return nil, err
	}
	job.Status = model.Status(statusStr)
	job.Priority = model.Priority(priorityStr)
	if len(dependencyBytes) > 0 {
		_ = json.Unmarshal(dependencyBytes, &job.DependencyIDs)
	}
	return &job, nil
}

func scanJobSummary(s scanner) (*model.JobSummary, error) {
	var j model.JobSummary
	var statusStr string
	var priorityStr string
	err := s.Scan(
		&j.ID, &j.TenantID, &j.Type, &statusStr, &priorityStr, &j.Error,
		&j.RetryCount, &j.MaxRetries, &j.TotalAttempts,
		&j.CreatedAt, &j.UpdatedAt, &j.StartedAt, &j.CompletedAt, &j.ScheduledAt,
	)
	if err != nil {
		return nil, err
	}
	j.Status = model.Status(statusStr)
	j.Priority = model.Priority(priorityStr)
	return &j, nil
}

// worker registry -----------------------------------------------------------

const upsertWorkerSQL = `
INSERT INTO worker_registry (worker_id, hostname, status, last_heartbeat, current_job, started_at, updated_at)
VALUES ($1, $2, $3, $4, $5, $6, $7)
ON CONFLICT (worker_id) DO UPDATE
SET hostname = EXCLUDED.hostname,
    status = EXCLUDED.status,
    last_heartbeat = EXCLUDED.last_heartbeat,
    current_job = EXCLUDED.current_job,
    updated_at = EXCLUDED.updated_at
`

func (s *JobStore) UpsertWorker(ctx context.Context, workerID, hostname, status string, currentJob *uuid.UUID, startedAt, heartbeatAt time.Time) error {
	_, err := s.pool.Exec(ctx, upsertWorkerSQL, workerID, hostname, status, heartbeatAt, currentJob, startedAt, heartbeatAt)
	if err != nil {
		return fmt.Errorf("upsert worker: %w", err)
	}
	return nil
}

const listStaleWorkersSQL = `
SELECT worker_id, hostname, status, last_heartbeat, current_job, started_at
FROM worker_registry
WHERE last_heartbeat <= $1
ORDER BY last_heartbeat ASC
LIMIT $2
`

func (s *JobStore) ListStaleWorkers(ctx context.Context, cutoff time.Time, limit int) ([]model.Worker, error) {
	rows, err := s.pool.Query(ctx, listStaleWorkersSQL, cutoff, limit)
	if err != nil {
		return nil, fmt.Errorf("list stale workers: %w", err)
	}
	defer rows.Close()

	var workers []model.Worker
	for rows.Next() {
		var w model.Worker
		if err := rows.Scan(&w.WorkerID, &w.Hostname, &w.Status, &w.LastHeartbeat, &w.CurrentJob, &w.StartedAt); err != nil {
			return nil, err
		}
		workers = append(workers, w)
	}
	return workers, rows.Err()
}

func (s *JobStore) ClearWorkerJob(ctx context.Context, workerID string) error {
	_, err := s.pool.Exec(ctx, `UPDATE worker_registry SET current_job = NULL, status = 'idle', updated_at = NOW() WHERE worker_id = $1`, workerID)
	return err
}
