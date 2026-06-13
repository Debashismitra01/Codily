package model

import (
	"encoding/json"
	"time"

	"github.com/google/uuid"
)

type Status string

const (
	StatusPending      Status = "pending"
	StatusRunning      Status = "running"
	StatusCancelling   Status = "cancelling"
	StatusCancelled    Status = "cancelled"
	StatusSuccess      Status = "success"
	StatusFailed       Status = "failed"
	StatusDeadLettered Status = "dead_lettered"
)

type Priority string

const (
	PriorityHigh   Priority = "high"
	PriorityMedium Priority = "medium"
	PriorityLow    Priority = "low"
)

type Job struct {
	ID             uuid.UUID       `json:"id"`
	TenantID       string          `json:"tenant_id"`
	Type           string          `json:"type"`
	Status         Status          `json:"status"`
	Priority       Priority        `json:"priority"`
	Payload        json.RawMessage `json:"payload"`
	Result         json.RawMessage `json:"result,omitempty"`
	Error          *string         `json:"error,omitempty"`
	RetryCount     int             `json:"retry_count"`
	MaxRetries     int             `json:"max_retries"`
	TotalAttempts  int             `json:"total_attempts"`
	CreatedAt      time.Time       `json:"created_at"`
	UpdatedAt      time.Time       `json:"updated_at"`
	StartedAt      *time.Time      `json:"started_at,omitempty"`
	CompletedAt    *time.Time      `json:"completed_at,omitempty"`
	IdempotencyKey *string         `json:"idempotency_key,omitempty"`
	ScheduledAt    *time.Time      `json:"scheduled_at,omitempty"`
	CronExpression *string         `json:"cron_expression,omitempty"`
	WebhookURL     *string         `json:"webhook_url,omitempty"`
	DependencyIDs   []uuid.UUID     `json:"dependencies,omitempty"`
}

// no payload/result fields — avoids sending big blobs on list endpoints
type JobSummary struct {
	ID             uuid.UUID  `json:"id"`
	TenantID       string     `json:"tenant_id"`
	Type           string     `json:"type"`
	Status         Status     `json:"status"`
	Priority       Priority   `json:"priority"`
	Error          *string    `json:"error,omitempty"`
	RetryCount     int        `json:"retry_count"`
	MaxRetries     int        `json:"max_retries"`
	TotalAttempts  int        `json:"total_attempts"`
	CreatedAt      time.Time  `json:"created_at"`
	UpdatedAt      time.Time  `json:"updated_at"`
	StartedAt      *time.Time `json:"started_at,omitempty"`
	CompletedAt    *time.Time `json:"completed_at,omitempty"`
	ScheduledAt    *time.Time `json:"scheduled_at,omitempty"`
}

type SubmitRequest struct {
	Type           string          `json:"type"`
	Payload        json.RawMessage `json:"payload"`
	MaxRetries     *int            `json:"max_retries,omitempty"`
	Priority       Priority        `json:"priority,omitempty"`
	ScheduledAt    *time.Time      `json:"scheduled_at,omitempty"`
	CronExpression string          `json:"cron_expression,omitempty"`
	WebhookURL     string          `json:"webhook_url,omitempty"`
	Dependencies   []uuid.UUID     `json:"dependencies,omitempty"`
	IdempotencyKey string          `json:"-"`
}

type SubmitResponse struct {
	JobID     uuid.UUID `json:"job_id"`
	TenantID  string    `json:"tenant_id"`
	Status    Status    `json:"status"`
	CreatedAt time.Time `json:"created_at"`
}

type Worker struct {
	WorkerID      string     `json:"worker_id"`
	Hostname      string     `json:"hostname"`
	Status        string     `json:"status"`
	LastHeartbeat time.Time  `json:"last_heartbeat"`
	CurrentJob    *uuid.UUID `json:"current_job,omitempty"`
	StartedAt     time.Time  `json:"started_at"`
}
