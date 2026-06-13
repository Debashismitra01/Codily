DROP INDEX IF EXISTS idx_jobs_tenant_type;
DROP INDEX IF EXISTS idx_jobs_tenant_status_created_at;
DROP INDEX IF EXISTS idx_jobs_tenant_id;

ALTER TABLE jobs
    DROP COLUMN IF EXISTS tenant_id;