CREATE TABLE IF NOT EXISTS jobs (
    id            UUID        PRIMARY KEY,
    type          TEXT        NOT NULL,
    status        TEXT        NOT NULL DEFAULT 'pending',
    payload       JSONB       NOT NULL,
    result        JSONB       NULL,
    error         TEXT        NULL,
    retry_count   INT         NOT NULL DEFAULT 0,
    max_retries   INT         NOT NULL DEFAULT 3,
    created_at    TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at    TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    started_at    TIMESTAMPTZ NULL,
    completed_at  TIMESTAMPTZ NULL
);

CREATE INDEX IF NOT EXISTS idx_jobs_status     ON jobs (status);
CREATE INDEX IF NOT EXISTS idx_jobs_created_at ON jobs (created_at);
CREATE INDEX IF NOT EXISTS idx_jobs_type       ON jobs (type);
