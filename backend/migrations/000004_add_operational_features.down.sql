DROP TABLE IF EXISTS worker_registry;

DROP INDEX IF EXISTS idx_jobs_cron_expression;
DROP INDEX IF EXISTS idx_jobs_scheduled_at;
DROP INDEX IF EXISTS idx_jobs_status_priority_created_at;
DROP INDEX IF EXISTS idx_jobs_tenant_idempotency_key;

ALTER TABLE jobs
    DROP COLUMN IF EXISTS cancel_requested_at,
    DROP COLUMN IF EXISTS cancelled_at,
    DROP COLUMN IF EXISTS cancelling_at,
    DROP COLUMN IF EXISTS dependency_ids,
    DROP COLUMN IF EXISTS webhook_url,
    DROP COLUMN IF EXISTS cron_expression,
    DROP COLUMN IF EXISTS scheduled_at,
    DROP COLUMN IF EXISTS priority,
    DROP COLUMN IF EXISTS idempotency_key;