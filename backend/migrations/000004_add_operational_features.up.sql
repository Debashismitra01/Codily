ALTER TABLE jobs
    ADD COLUMN IF NOT EXISTS idempotency_key TEXT NULL,
    ADD COLUMN IF NOT EXISTS priority TEXT NOT NULL DEFAULT 'medium',
    ADD COLUMN IF NOT EXISTS scheduled_at TIMESTAMPTZ NULL,
    ADD COLUMN IF NOT EXISTS cron_expression TEXT NULL,
    ADD COLUMN IF NOT EXISTS webhook_url TEXT NULL,
    ADD COLUMN IF NOT EXISTS dependency_ids JSONB NOT NULL DEFAULT '[]'::jsonb,
    ADD COLUMN IF NOT EXISTS cancelling_at TIMESTAMPTZ NULL,
    ADD COLUMN IF NOT EXISTS cancelled_at TIMESTAMPTZ NULL,
    ADD COLUMN IF NOT EXISTS cancel_requested_at TIMESTAMPTZ NULL;

CREATE UNIQUE INDEX IF NOT EXISTS idx_jobs_tenant_idempotency_key
    ON jobs (tenant_id, idempotency_key)
    WHERE idempotency_key IS NOT NULL;

CREATE INDEX IF NOT EXISTS idx_jobs_status_priority_created_at
    ON jobs (status, priority, created_at DESC);

CREATE INDEX IF NOT EXISTS idx_jobs_scheduled_at
    ON jobs (scheduled_at)
    WHERE scheduled_at IS NOT NULL;

CREATE INDEX IF NOT EXISTS idx_jobs_cron_expression
    ON jobs (cron_expression)
    WHERE cron_expression IS NOT NULL;

CREATE TABLE IF NOT EXISTS worker_registry (
    worker_id      TEXT        PRIMARY KEY,
    hostname       TEXT        NOT NULL,
    status         TEXT        NOT NULL,
    last_heartbeat TIMESTAMPTZ NOT NULL,
    current_job    UUID        NULL,
    started_at     TIMESTAMPTZ NOT NULL,
    updated_at     TIMESTAMPTZ NOT NULL
);

CREATE INDEX IF NOT EXISTS idx_worker_registry_heartbeat
    ON worker_registry (last_heartbeat);
