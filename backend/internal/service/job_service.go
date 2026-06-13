package service

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/url"
	"log/slog"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgconn"

	"codily/internal/metrics"
	"codily/internal/model"
	"codily/internal/queue"
	"codily/internal/storage"
	"codily/internal/tenant"
)

var ErrForbidden = errors.New("forbidden")


type Servicer interface {
	Submit(ctx context.Context, req *model.SubmitRequest) (*model.SubmitResponse, error)
	GetJob(ctx context.Context, id uuid.UUID) (*model.Job, error)
	ListJobs(ctx context.Context, status model.Status, jobType string, limit int) ([]*model.JobSummary, error)
	ListDeadLettered(ctx context.Context, limit int) ([]*model.JobSummary, error)
	RequeueJob(ctx context.Context, id uuid.UUID) (*model.Job, error)
	CancelJob(ctx context.Context, id uuid.UUID) (*model.Job, error)
}

type JobService struct {
	store      *storage.JobStore
	queue      *queue.Queue
	metrics    *metrics.Counters
	maxRetries int
	log        *slog.Logger
}

func NewJobService(store *storage.JobStore, q *queue.Queue, m *metrics.Counters, maxRetries int, log *slog.Logger) *JobService {
	return &JobService{
		store:      store,
		queue:      q,
		metrics:    m,
		maxRetries: maxRetries,
		log:        log,
	}
}

var validJobTypes = map[string]bool{
	"email":          true,
	"image_resize":   true,
	"data_transform": true,
}

func (s *JobService) Submit(ctx context.Context, req *model.SubmitRequest) (*model.SubmitResponse, error) {
	info, ok := tenant.FromContext(ctx)
	if !ok {
		info = tenant.Info{ID: tenant.DefaultTenantID, Role: tenant.RoleOwner}
	}
	if !tenant.CanWrite(info.Role) {
		return nil, ErrForbidden
	}
	if req.Type == "" {
		return nil, fmt.Errorf("'type' is required")
	}
	if !validJobTypes[req.Type] {
		return nil, fmt.Errorf("unsupported job type %q; valid types: email, image_resize, data_transform", req.Type)
	}
	if len(req.Payload) == 0 || string(req.Payload) == "null" {
		return nil, fmt.Errorf("'payload' is required and must be a JSON object")
	}
	priority := req.Priority
	if priority == "" {
		priority = model.PriorityMedium
	}
	if priority != model.PriorityHigh && priority != model.PriorityMedium && priority != model.PriorityLow {
		return nil, fmt.Errorf("'priority' must be high, medium, or low")
	}
	if req.WebhookURL != "" {
		if _, err := url.ParseRequestURI(req.WebhookURL); err != nil {
			return nil, fmt.Errorf("'webhook_url' must be a valid URL: %w", err)
		}
	}
	// Ensure payload is valid JSON.
	var raw json.RawMessage
	if err := json.Unmarshal(req.Payload, &raw); err != nil {
		return nil, fmt.Errorf("'payload' must be valid JSON: %w", err)
	}

	maxRetries := s.maxRetries
	if req.MaxRetries != nil {
		if *req.MaxRetries < 0 || *req.MaxRetries > 10 {
			return nil, fmt.Errorf("'max_retries' must be between 0 and 10")
		}
		maxRetries = *req.MaxRetries
	}

	if req.IdempotencyKey != "" {
		if existing, err := s.store.GetByIdempotencyKey(ctx, info.ID, req.IdempotencyKey); err == nil {
			return submitResponse(existing), nil
		} else if !errors.Is(err, storage.ErrNotFound) {
			return nil, err
		}
	}

	now := time.Now().UTC()
	runAfter := req.ScheduledAt
	if req.CronExpression != "" {
		nextRun, err := nextCronTime(req.CronExpression, now)
		if err != nil {
			return nil, err
		}
		runAfter = &nextRun
	}

	job := &model.Job{
		ID:             uuid.New(),
		TenantID:       info.ID,
		Type:           req.Type,
		Status:         model.StatusPending,
		Priority:       priority,
		Payload:        req.Payload,
		RetryCount:     0,
		MaxRetries:     maxRetries,
		CreatedAt:      now,
		UpdatedAt:      now,
		ScheduledAt:    runAfter,
		CronExpression: nullableString(req.CronExpression),
		WebhookURL:     nullableString(req.WebhookURL),
		DependencyIDs:   req.Dependencies,
		IdempotencyKey: nullableString(req.IdempotencyKey),
	}

	if err := s.store.Create(ctx, job); err != nil {
		var pgErr *pgconn.PgError
		if errors.As(err, &pgErr) && pgErr.Code == "23505" && req.IdempotencyKey != "" {
			existing, lookupErr := s.store.GetByIdempotencyKey(ctx, info.ID, req.IdempotencyKey)
			if lookupErr == nil {
				return submitResponse(existing), nil
			}
			return nil, fmt.Errorf("persist job: %w", err)
		}
		return nil, fmt.Errorf("persist job: %w", err)
	}

	if runAfter == nil || !runAfter.After(now) {
		if err := s.queue.Enqueue(ctx, job.ID.String(), string(job.Priority)); err != nil {
			s.log.Error("failed to enqueue job after DB insert", "job_id", job.ID, "err", err)
			return nil, fmt.Errorf("enqueue job: %w", err)
		}
	}

	s.metrics.IncSubmitted(ctx)
	s.log.Info("job submitted", "job_id", job.ID, "type", job.Type, "max_retries", maxRetries)

	return submitResponse(job), nil
}

func submitResponse(job *model.Job) *model.SubmitResponse {
	return &model.SubmitResponse{
		JobID:     job.ID,
		TenantID:  job.TenantID,
		Status:    job.Status,
		CreatedAt: job.CreatedAt,
	}
}

func (s *JobService) GetJob(ctx context.Context, id uuid.UUID) (*model.Job, error) {
	return s.store.GetByID(ctx, id)
}

func (s *JobService) ListJobs(ctx context.Context, status model.Status, jobType string, limit int) ([]*model.JobSummary, error) {
	return s.store.ListSummary(ctx, status, jobType, limit)
}

func (s *JobService) ListDeadLettered(ctx context.Context, limit int) ([]*model.JobSummary, error) {
	return s.store.ListSummary(ctx, model.StatusDeadLettered, "", limit)
}

func (s *JobService) RequeueJob(ctx context.Context, id uuid.UUID) (*model.Job, error) {
	info, ok := tenant.FromContext(ctx)
	if !ok {
		info = tenant.Info{ID: tenant.DefaultTenantID, Role: tenant.RoleOwner}
	}
	if !tenant.CanWrite(info.Role) {
		return nil, ErrForbidden
	}
	if err := s.store.Requeue(ctx, id); err != nil {
		return nil, err
	}
	job, err := s.store.GetByID(ctx, id)
	if err != nil {
		return nil, err
	}
	if err := s.queue.Enqueue(ctx, id.String(), string(job.Priority)); err != nil {
		return nil, fmt.Errorf("re-enqueue job: %w", err)
	}
	s.log.Info("job requeued", "job_id", id)
	return s.store.GetByID(ctx, id)
}

func (s *JobService) CancelJob(ctx context.Context, id uuid.UUID) (*model.Job, error) {
	info, ok := tenant.FromContext(ctx)
	if !ok {
		info = tenant.Info{ID: tenant.DefaultTenantID, Role: tenant.RoleOwner}
	}
	if !tenant.CanWrite(info.Role) {
		return nil, ErrForbidden
	}
	job, err := s.store.GetByID(ctx, id)
	if err != nil {
		return nil, err
	}
	if job.Status == model.StatusPending || job.Status == model.StatusCancelling {
		if err := s.queue.Remove(ctx, id.String()); err != nil {
			return nil, err
		}
		if err := s.store.MarkCancelled(ctx, id); err != nil {
			return nil, err
		}
	} else if job.Status == model.StatusRunning {
		if err := s.store.MarkCancelling(ctx, id); err != nil {
			return nil, err
		}
	} else {
		return nil, fmt.Errorf("job cannot be cancelled from status %s", job.Status)
	}
	return s.store.GetByID(ctx, id)
}

func nullableString(v string) *string {
	if strings.TrimSpace(v) == "" {
		return nil
	}
	return &v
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
		return time.Time{}, fmt.Errorf("invalid cron expression: %w", err)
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
