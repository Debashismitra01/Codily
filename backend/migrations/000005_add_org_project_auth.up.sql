CREATE TABLE IF NOT EXISTS organizations (
    id         UUID        PRIMARY KEY,
    name       TEXT        NOT NULL,
    slug       TEXT        NOT NULL UNIQUE,
    created_at TIMESTAMPTZ NOT NULL
);

CREATE TABLE IF NOT EXISTS projects (
    id              UUID        PRIMARY KEY,
    organization_id UUID        NOT NULL REFERENCES organizations(id) ON DELETE CASCADE,
    name            TEXT        NOT NULL,
    slug            TEXT        NOT NULL,
    tenant_id       TEXT        NOT NULL UNIQUE,
    created_at      TIMESTAMPTZ NOT NULL,
    UNIQUE (organization_id, slug)
);

CREATE TABLE IF NOT EXISTS org_members (
    organization_id UUID        NOT NULL REFERENCES organizations(id) ON DELETE CASCADE,
    identity_key    TEXT        NOT NULL,
    email           TEXT        NULL,
    role            TEXT        NOT NULL,
    created_at      TIMESTAMPTZ NOT NULL,
    PRIMARY KEY (organization_id, identity_key)
);

CREATE TABLE IF NOT EXISTS project_members (
    project_id   UUID        NOT NULL REFERENCES projects(id) ON DELETE CASCADE,
    identity_key TEXT        NOT NULL,
    email        TEXT        NULL,
    role         TEXT        NOT NULL,
    created_at   TIMESTAMPTZ NOT NULL,
    PRIMARY KEY (project_id, identity_key)
);

CREATE TABLE IF NOT EXISTS org_invites (
    id              UUID        PRIMARY KEY,
    organization_id UUID        NOT NULL REFERENCES organizations(id) ON DELETE CASCADE,
    project_id      UUID        NULL REFERENCES projects(id) ON DELETE CASCADE,
    email           TEXT        NOT NULL,
    role            TEXT        NOT NULL,
    status          TEXT        NOT NULL DEFAULT 'pending',
    invited_by      TEXT        NOT NULL,
    created_at      TIMESTAMPTZ NOT NULL,
    accepted_at     TIMESTAMPTZ NULL
);

CREATE INDEX IF NOT EXISTS idx_org_invites_email_status
    ON org_invites (lower(email), status);

CREATE INDEX IF NOT EXISTS idx_org_members_identity
    ON org_members (identity_key);

CREATE INDEX IF NOT EXISTS idx_project_members_identity
    ON project_members (identity_key);
