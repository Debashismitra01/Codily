ALTER TABLE jobs
    ADD COLUMN IF NOT EXISTS tenant_id TEXT NOT NULL DEFAULT 'demo';

UPDATE jobs
SET tenant_id = 'demo'
WHERE tenant_id IS NULL OR tenant_id = '';

CREATE INDEX IF NOT EXISTS idx_jobs_tenant_id ON jobs (tenant_id);
CREATE INDEX IF NOT EXISTS idx_jobs_tenant_status_created_at ON jobs (tenant_id, status, created_at DESC);
CREATE INDEX IF NOT EXISTS idx_jobs_tenant_type ON jobs (tenant_id, type);