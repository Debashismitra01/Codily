# Codily — Implementation Gist

A precise technical reference for **Codily**, a high-performance multitenant async job relay and operations dashboard. This document reflects the current shipped implementation.

---

## 1. Directory Structure

```
codily/
├── backend/
│   ├── cmd/
│   │   ├── api/main.go             # API server entry point
│   │   └── worker/main.go          # Worker pool service entry point
│   ├── docs/
│   │   ├── swagger.yaml            # OpenAPI 3.0 specification
│   │   └── README.md               # API docs and curl examples
│   ├── internal/
│   │   ├── api/
│   │   │   ├── routes.go           # Gin router, middleware, OAuth handlers
│   │   │   ├── handler.go          # Job HTTP handlers
│   │   │   ├── org_handler.go      # Org/project/invite HTTP handlers
│   │   │   └── handler_test.go
│   │   ├── auth/auth.go            # OAuth + HMAC session manager
│   │   ├── config/config.go        # Env-based configuration
│   │   ├── db/db.go                # pgxpool connection setup
│   │   ├── metrics/metrics.go      # Tenant-scoped Redis counters
│   │   ├── model/
│   │   │   ├── job.go              # Job, JobSummary, SubmitRequest, SubmitResponse
│   │   │   └── org.go              # Organization, Project, ProjectAccess, Invite
│   │   ├── processor/
│   │   │   ├── processor.go        # Handler registry + dispatch
│   │   │   ├── email.go            # Email job handler
│   │   │   ├── image_resize.go     # Image resize handler
│   │   │   ├── data_transform.go   # ETL handler
│   │   │   └── util.go
│   │   ├── queue/queue.go          # Redis queue wrappers (enqueue, dequeue, delay)
│   │   ├── retry/retry.go          # Exponential backoff policy
│   │   ├── service/job_service.go  # Business logic layer
│   │   ├── storage/
│   │   │   ├── job_store.go        # PostgreSQL job queries (raw pgx)
│   │   │   └── org_store.go        # Org/project/invite queries
│   │   ├── tenant/tenant.go        # RBAC roles and context helpers
│   │   └── worker/worker.go        # Worker pool + scheduler goroutine
│   ├── migrations/                 # golang-migrate SQL scripts (5 versions)
│   ├── docker/
│   │   ├── Dockerfile.api
│   │   └── Dockerfile.worker
│   ├── docker-compose.yml
│   ├── Makefile
│   └── scripts/
│       ├── seed.sh
│       ├── seed_showcase.sh
│       └── load_test.sh
├── frontend/
│   ├── pages/
│   │   ├── index.js                # Dashboard — job stream, health tiles, metrics
│   │   ├── submit.js               # Job submission form
│   │   ├── jobs/[id].js            # Job detail view
│   │   ├── admin.js                # Operator console (multi-tenant)
│   │   ├── sdk.js                  # SDK showcase (Node.js, Go, Python, Java)
│   │   ├── settings.js             # Org/project management, invite flow
│   │   ├── privacy.js / terms.js   # Legal placeholders
│   │   └── _app.js
│   ├── components/
│   │   ├── Header.js               # Nav, tenant switcher, auth button
│   │   ├── JobCard.js              # Reusable job summary card
│   │   └── Layout.js               # Page wrapper
│   ├── lib/
│   │   ├── api.js                  # Axios client (tenant headers, credentials)
│   │   └── tenant.js               # localStorage tenant state helpers
│   └── styles/globals.css
├── showcase/
│   └── assets/                     # SVG dashboard previews
├── README.md
├── CHANGELOG.md
├── CONTRIBUTING.md
├── CODILY_GIST.md                  # This file
└── FEATURES_TODO.md
```

---

## 2. Architecture Flow

```mermaid
flowchart TD
    Client[Browser / SDK Client] -->|HTTP + Cookie / X-Tenant-ID| API[Go API :55221]
    API -->|authMiddleware| Session[HMAC Session / Header Auth]
    Session -->|tenant.WithContext| Handler[Job Handler]
    Handler -->|INSERT job| DB[(PostgreSQL)]
    Handler -->|RPUSH job_id| Redis[(Redis Priority Queue)]
    WorkerPool[Go Worker Pool] -->|BLPOP high→medium→low| Redis
    WorkerPool -->|SELECT + UPDATE running| DB
    WorkerPool -->|context.WithTimeout| Processor[Job Processor]
    Processor -->|Success / ErrRetryable / permanent| WorkerPool
    WorkerPool -->|UPDATE success/failed| DB
    WorkerPool -->|ZADD delayed_queue| Redis
    WorkerPool -->|POST webhook_url async| Webhook[Webhook Endpoint]
    Scheduler[Scheduler Goroutine every 2s] -->|ZRangeByScore → RPUSH| Redis
    Scheduler -->|scheduled_at, cron renewal| DB
    Scheduler -->|stale worker/job recovery| DB
```

---

## 3. Database Schema (PostgreSQL)

PostgreSQL is the source of truth. Only job UUIDs travel through Redis.

### `jobs`

| Column | Type | Notes |
|--------|------|-------|
| `id` | `UUID` | PK, generated on submit |
| `tenant_id` | `TEXT NOT NULL DEFAULT 'demo'` | Multitenant isolation key |
| `type` | `TEXT NOT NULL` | `email`, `image_resize`, `data_transform` |
| `status` | `TEXT NOT NULL DEFAULT 'pending'` | `pending` `running` `success` `failed` `dead_lettered` `cancelling` `cancelled` |
| `priority` | `TEXT NOT NULL DEFAULT 'medium'` | `high` `medium` `low` |
| `payload` | `JSONB NOT NULL` | Original job arguments |
| `result` | `JSONB` | Processor output (nullable) |
| `error` | `TEXT` | Error string if failed/dead_lettered |
| `retry_count` | `INT NOT NULL DEFAULT 0` | Current attempt index |
| `max_retries` | `INT NOT NULL DEFAULT 3` | Per-job retry cap (max 10) |
| `total_attempts` | `INT NOT NULL DEFAULT 0` | Lifetime executions — not reset on requeue |
| `idempotency_key` | `TEXT` | Deduplication key (nullable, unique per tenant) |
| `scheduled_at` | `TIMESTAMPTZ` | One-off delayed execution |
| `cron_expression` | `TEXT` | Cron syntax for recurring jobs |
| `webhook_url` | `TEXT` | POST to on terminal state |
| `dependency_ids` | `UUID[]` | Upstream jobs that must succeed first |
| `created_at` | `TIMESTAMPTZ NOT NULL DEFAULT NOW()` | |
| `updated_at` | `TIMESTAMPTZ NOT NULL DEFAULT NOW()` | |
| `started_at` | `TIMESTAMPTZ` | When worker started current attempt |
| `completed_at` | `TIMESTAMPTZ` | When job reached terminal state |

**Indexes:**
```sql
idx_jobs_status                    ON jobs(status)
idx_jobs_created_at                ON jobs(created_at DESC)
idx_jobs_type                      ON jobs(type)
idx_jobs_tenant_id                 ON jobs(tenant_id)
idx_jobs_tenant_status_created_at  ON jobs(tenant_id, status, created_at DESC)
idx_jobs_tenant_type               ON jobs(tenant_id, type)
```

### `worker_registry`

| Column | Type | Notes |
|--------|------|-------|
| `worker_id` | `TEXT PK` | Unique worker instance ID |
| `hostname` | `TEXT` | Host the worker runs on |
| `status` | `TEXT` | `idle` or `busy` |
| `last_heartbeat` | `TIMESTAMPTZ` | Updated every 5s; stale threshold 20s |
| `current_job` | `UUID` | Job being processed (nullable) |
| `started_at` | `TIMESTAMPTZ` | When current job started |

### `organizations`

| Column | Type | Notes |
|--------|------|-------|
| `id` | `UUID PK` | |
| `name` | `TEXT NOT NULL` | Display name |
| `slug` | `TEXT UNIQUE NOT NULL` | URL-safe, derived from name |
| `created_at` | `TIMESTAMPTZ` | |

### `projects`

| Column | Type | Notes |
|--------|------|-------|
| `id` | `UUID PK` | |
| `organization_id` | `UUID FK → organizations.id` | |
| `name` | `TEXT NOT NULL` | |
| `slug` | `TEXT NOT NULL` | Unique within org |
| `tenant_id` | `TEXT UNIQUE NOT NULL` | `{org-slug}-{project-slug}` — maps to `jobs.tenant_id` |
| `created_at` | `TIMESTAMPTZ` | |

### `org_members`

| Column | Type | Notes |
|--------|------|-------|
| `id` | `UUID PK` | |
| `organization_id` | `UUID FK` | |
| `identity_key` | `TEXT NOT NULL` | Normalized user identity (`provider:subject` or `email`) |
| `email` | `TEXT` | |
| `role` | `TEXT NOT NULL` | `owner` `admin` `operator` `viewer` |
| `created_at` | `TIMESTAMPTZ` | |

### `project_members`

Same shape as `org_members` but scoped to a `project_id`. Project-level role overrides org role for that project.

### `org_invites`

| Column | Type | Notes |
|--------|------|-------|
| `id` | `UUID PK` | |
| `organization_id` | `UUID FK` | |
| `project_id` | `UUID FK` | Nullable — org-wide if NULL |
| `email` | `TEXT NOT NULL` | Invitee email |
| `role` | `TEXT NOT NULL` | `admin` `operator` `viewer` (owner not assignable) |
| `status` | `TEXT NOT NULL DEFAULT 'pending'` | `pending` `accepted` |
| `invited_by` | `TEXT NOT NULL` | Identity key of inviter |
| `created_at` | `TIMESTAMPTZ` | |
| `accepted_at` | `TIMESTAMPTZ` | |

**Indexes:**
```sql
idx_org_invites_email_status   ON org_invites(email, status)
idx_org_members_identity       ON org_members(organization_id, identity_key)
idx_project_members_identity   ON project_members(project_id, identity_key)
```

---

## 4. Redis Structure

Redis stores only UUIDs — all state lives in PostgreSQL.

| Key | Type | Usage |
|-----|------|-------|
| `codily:jobs:high` | `LIST` | High priority job IDs |
| `codily:jobs:medium` | `LIST` | Medium priority job IDs |
| `codily:jobs:low` | `LIST` | Low priority job IDs |
| `codily:delayed` | `ZSET` | Score = Unix nanosecond when job is ready; Member = job UUID |
| `codily:dead` | `LIST` | Dead-lettered job IDs |
| `codily:metrics:<metric>:<tenant_id>` | `STRING` | Per-tenant counters (submitted, processed, failed, retried, duration_ms, duration_count) |

Workers use `BLPOP codily:jobs:high codily:jobs:medium codily:jobs:low <timeout>` — priority order is enforced by list ordering in the BLPOP call.

---

## 5. Job Lifecycle

```
submit → pending → [scheduler picks up scheduled_at / cron] 
                 → enqueue → running
                           → success       (terminal)
                           → cancelling    (running, cancel requested)
                             → cancelled   (terminal)
                           → failed        (retryable: → delayed → pending → running again)
                           → dead_lettered (terminal — retries exhausted)
```

### Worker Processing Loop

```
BLPOP priority queues
  → SELECT job FROM postgres
  → check dependency_ids (block if upstream not done)
  → UPDATE status='running', total_attempts++, started_at=now
  → context.WithTimeout(JOB_TIMEOUT_SEC)
  → processor.Handle(ctx, job)
  → on success: UPDATE status='success', result=..., completed_at=now
  → on ErrRetryable && retry_count < max_retries:
      delay = min(base * 2^attempt, max_delay)
      UPDATE retry_count++, status='pending'
      ZADD codily:delayed score=now+delay member=job_id
  → on ErrRetryable && exhausted: UPDATE status='dead_lettered'; RPUSH codily:dead
  → on permanent error: UPDATE status='failed'
  → async: POST webhook_url if set
```

### Scheduler Goroutine (every 2s)

1. **Promote delayed jobs** — `ZRangeByScore(codily:delayed, -inf, now)` → pipeline `ZRem` + `RPUSH` to priority queue
2. **Promote scheduled jobs** — fetch `status='pending' AND scheduled_at <= now` → enqueue
3. **Cron renewal** — on job success with `cron_expression`, compute next run and `INSERT` new job
4. **Stale worker recovery** — find `last_heartbeat > WORKER_STALE_AFTER_SEC` → requeue current job → delete registry entry
5. **Timeout recovery** — find `status='running' AND started_at < now - JOB_TIMEOUT_SEC` → mark failed

---

## 6. Authentication & Session Management

**Architecture:** OAuth 2.0 → HMAC-SHA256 signed session token → HTTP-only cookie

### OAuth Providers
- GitHub (`GITHUB_OAUTH_CLIENT_ID` / `GITHUB_OAUTH_CLIENT_SECRET`)
- Google (`GCP_OAUTH_CLIENT_ID` / `GCP_OAUTH_CLIENT_SECRET`)

### Session Flow
```
Browser → GET /auth/github/login
        → 302 to GitHub with state cookie set
        ← GitHub redirects to GET /auth/github/callback?code=...&state=...
        → validate state cookie → exchange code → fetch user profile
        → build Session{Provider, Subject, Email, Name, AvatarURL, TenantID, Role}
        → HMAC-SHA256 sign (base64(payload) + "." + signature)
        → Set-Cookie: codily_session=<token>; HttpOnly; Secure; SameSite=Lax
        → 302 → frontend / (or /settings if no project)
```

### Session Verification (every request)
- Read cookie `codily_session` or `Authorization: Bearer <token>` header
- Verify HMAC signature; check TTL (24h)
- Inject `tenant.Info{ID, Role}` into `context.Context`

### Dev Mode (`AUTH_ENABLED=false`)
- Reads `X-Tenant-ID` and `X-Tenant-Role` headers directly
- Role defaults to `owner`; tenant defaults to `demo` if headers absent

### Multi-Tenant Access Resolution
- `ResolveProjects(session)` queries `org_members` + `project_members` for user's identity key
- `POST /auth/session { tenant_id }` switches active project and issues updated session cookie

---

## 7. RBAC

| Role | Submit / Cancel / Requeue | Read (list, get, metrics) |
|------|--------------------------|--------------------------|
| `viewer` | ❌ 403 | ✅ |
| `operator` | ✅ | ✅ |
| `admin` | ✅ + cross-tenant list | ✅ |
| `owner` | ✅ + cross-tenant list | ✅ |

`CanWrite(role)` returns true for `operator`, `admin`, `owner`. All mutating handlers call this check before proceeding.

Tenant isolation is enforced at the storage layer: every query includes `WHERE tenant_id = $1` derived from context.

---

## 8. API Reference

Base URL: `http://localhost:55221`

> Full OpenAPI 3.0 spec: `backend/docs/swagger.yaml`

### Health

| Method | Path | Description |
|--------|------|-------------|
| `GET` | `/health` | Liveness — `{"status":"ok"}` |
| `GET` | `/ready` | Readiness — `{"status":"ready"}` |

### Auth

| Method | Path | Description | Auth Required |
|--------|------|-------------|---------------|
| `GET` | `/auth/:provider/login` | Start OAuth flow (`github` or `google`) | — |
| `GET` | `/auth/:provider/callback` | OAuth callback — sets session cookie | — |
| `POST` | `/auth/logout` | Clear session cookie | — |
| `GET` | `/auth/me` | Current user, tenant, role, projects | Cookie / Header |
| `POST` | `/auth/session` | Switch active project | Cookie |

### Organizations

| Method | Path | Description | Min Role |
|--------|------|-------------|----------|
| `GET` | `/projects` | List accessible projects | any |
| `POST` | `/organizations` | Create org + default project | authenticated |
| `POST` | `/organizations/:orgId/projects` | Add project to org | admin/owner |
| `POST` | `/organizations/:orgId/invites` | Invite user (admin/operator/viewer) | admin/owner |

### Jobs

| Method | Path | Description | Min Role |
|--------|------|-------------|----------|
| `POST` | `/jobs` | Submit job | operator |
| `GET` | `/jobs` | List jobs (status/type/tenant filters) | viewer |
| `GET` | `/jobs/dead` | List dead-lettered jobs | viewer |
| `GET` | `/jobs/:id` | Get full job details | viewer |
| `POST` | `/jobs/:id/cancel` | Cancel pending or running job | operator |
| `POST` | `/jobs/:id/requeue` | Requeue failed/dead-lettered job | operator |
| `GET` | `/metrics` | Aggregated job counters + queue depth | viewer |

### Submit Job — Request Body

```json
{
  "type": "email",
  "payload": { "to": "user@example.com", "subject": "Hi", "body": "Hello" },
  "max_retries": 3,
  "priority": "high",
  "scheduled_at": "2026-07-01T09:00:00Z",
  "cron_expression": "0 9 * * 1-5",
  "webhook_url": "https://example.com/webhooks/jobs",
  "dependencies": ["3f7a1b2c-4d5e-6f7a-8b9c-0d1e2f3a4b5c"]
}
```

**Headers:** `Idempotency-Key: <string>` (optional — returns existing job on duplicate)

### Submit Job — Response `201 Created`

```json
{
  "job_id": "3f7a1b2c-4d5e-6f7a-8b9c-0d1e2f3a4b5c",
  "tenant_id": "acme-inc-production",
  "status": "pending",
  "created_at": "2026-06-13T10:00:00Z"
}
```

### Get Job — Response `200 OK`

```json
{
  "id": "3f7a1b2c-4d5e-6f7a-8b9c-0d1e2f3a4b5c",
  "tenant_id": "acme-inc-production",
  "type": "email",
  "status": "success",
  "priority": "high",
  "payload": { "to": "user@example.com", "subject": "Hi", "body": "Hello" },
  "result": { "status": "ok" },
  "error": null,
  "retry_count": 0,
  "max_retries": 3,
  "total_attempts": 1,
  "idempotency_key": "order-42-email",
  "scheduled_at": null,
  "cron_expression": null,
  "webhook_url": "https://example.com/webhooks/jobs",
  "dependency_ids": null,
  "created_at": "2026-06-13T10:00:00Z",
  "updated_at": "2026-06-13T10:00:03Z",
  "started_at": "2026-06-13T10:00:02Z",
  "completed_at": "2026-06-13T10:00:03Z"
}
```

### List Jobs — Response `200 OK`

```json
{
  "jobs": [ /* array of JobSummary — payload and result omitted */ ],
  "count": 42
}
```

**Query params:** `status`, `type`, `tenant` (admin/owner only), `limit` (max 200, default 50)

### Metrics — Response `200 OK`

```json
{
  "jobs_submitted_total": 145,
  "jobs_processed_total": 138,
  "jobs_failed_total": 4,
  "jobs_retried_total": 12,
  "queue_depth": 3,
  "avg_processing_duration_ms": 124.5
}
```

---

## 9. Job Processors

Each handler receives the full job and returns `(*Result, error)`. Wrap retryable errors in `processor.ErrRetryable`.

| Type | Payload Keys | Retryable Trigger | Permanent Fail Trigger |
|------|-------------|-------------------|----------------------|
| `email` | `to`, `subject`, `body` | `to` contains `"flaky"` | `to` contains `"fail"` |
| `image_resize` | `url`, `width`, `height` | `url` contains `"timeout"` | `url` contains `"corrupt"` |
| `data_transform` | `input_data` (array) | — | input has key `"invalid"` |

---

## 10. Retry & Backoff

```
delay = min(RETRY_BASE_DELAY_SEC * 2^retry_count, RETRY_MAX_DELAY_SEC)
```

| Attempt | Delay (defaults: base=2s, max=60s) |
|---------|-------------------------------------|
| 1 | 2s |
| 2 | 4s |
| 3 | 8s |
| 4 | 16s |
| 5 | 32s |
| 6+ | 60s (capped) |

On exhaustion (`retry_count >= max_retries`): status → `dead_lettered`, UUID → `codily:dead` LIST.

---

## 11. Webhooks

Sent asynchronously (non-blocking) on terminal state transitions:

```json
{
  "event": "job.completed",
  "job": { /* full Job object */ },
  "duration_ms": 312,
  "message": "job completed successfully"
}
```

**Events:** `job.completed`, `job.failed`, `job.dead_lettered`, `job.timeout`, `job.cancelled`

Webhook POST timeout: `WEBHOOK_TIMEOUT_SEC` (default 5s). No retry on webhook failure.

---

## 12. Configuration Reference

All settings are environment variables loaded at startup.

### Core

| Variable | Default | Description |
|----------|---------|-------------|
| `API_PORT` | `55221` | API listener port |
| `DATABASE_URL` | `postgres://codily:codily@localhost:5432/codily?sslmode=disable` | PostgreSQL connection string |
| `REDIS_ADDR` | `localhost:6379` | Redis address |
| `REDIS_PASSWORD` | `""` | Redis auth (optional) |
| `LOG_LEVEL` | `info` | slog level (`debug`, `info`, `warn`, `error`) |

### Worker

| Variable | Default | Description |
|----------|---------|-------------|
| `WORKER_CONCURRENCY` | `5` | Worker goroutines per instance |
| `DB_MAX_CONNS` | `CONCURRENCY + 4` | PostgreSQL connection pool size |
| `POLL_TIMEOUT_SEC` | `5` | BLPOP block timeout |
| `JOB_TIMEOUT_SEC` | `30` | Per-job execution timeout |
| `WORKER_HEARTBEAT_INTERVAL_SEC` | `5` | Registry heartbeat frequency |
| `WORKER_STALE_AFTER_SEC` | `20` | Threshold to declare worker dead |
| `SCHEDULE_POLL_SEC` | `2` | Scheduler loop interval |

### Retry

| Variable | Default | Description |
|----------|---------|-------------|
| `MAX_RETRIES` | `3` | Default retry cap (overridable per job, max 10) |
| `RETRY_BASE_DELAY_SEC` | `2` | Backoff base delay |
| `RETRY_MAX_DELAY_SEC` | `60` | Backoff ceiling |
| `WEBHOOK_TIMEOUT_SEC` | `5` | Webhook POST timeout |

### Queue Names

| Variable | Default | Description |
|----------|---------|-------------|
| `QUEUE_NAME` | `codily:jobs` | Priority queue prefix |
| `DELAYED_QUEUE_NAME` | `codily:delayed` | Retry/scheduled ZSET |
| `DEAD_LETTER_QUEUE` | `codily:dead` | Dead-letter LIST |

### Auth

| Variable | Default | Description |
|----------|---------|-------------|
| `AUTH_ENABLED` | `false` | Enable OAuth (requires `AUTH_SESSION_SECRET`) |
| `AUTH_SESSION_SECRET` | `""` | HMAC signing secret (required if enabled) |
| `AUTH_COOKIE_NAME` | `codily_session` | Session cookie name |
| `AUTH_PUBLIC_URL` | `http://localhost:55221` | API public URL (OAuth redirect base) |
| `AUTH_FRONTEND_URL` | `http://localhost:3001` | Frontend URL (CORS + post-login redirect) |
| `AUTH_ALLOWED_USERS` | `""` | CSV: `email=tenant:role` or `provider:subject=tenant:role` |
| `GITHUB_OAUTH_CLIENT_ID` | `""` | GitHub OAuth app client ID |
| `GITHUB_OAUTH_CLIENT_SECRET` | `""` | GitHub OAuth app client secret |
| `GCP_OAUTH_CLIENT_ID` | `""` | Google OAuth client ID |
| `GCP_OAUTH_CLIENT_SECRET` | `""` | Google OAuth client secret |

---

## 13. Multitenancy Model

```
Organization (e.g. "Acme Inc")
  └── Project "production"  → tenant_id: "acme-inc-production"
  └── Project "staging"     → tenant_id: "acme-inc-staging"
```

- Every `jobs` query is filtered `WHERE tenant_id = $1` from context
- Session carries `TenantID` and `Role`; switching project → `POST /auth/session`
- `org_members` gives org-wide access; `project_members` overrides per project
- Metrics Redis keys: `codily:metrics:<metric>:acme-inc-production`

---

## 14. Frontend

Built with **Next.js** (pages router). Talks to the Go API via Axios with `withCredentials: true` and `X-Tenant-ID` / `X-Tenant-Role` headers from localStorage.

| Page | Route | Description |
|------|-------|-------------|
| Dashboard | `/` | Job stream, health tiles, status breakdown, live queue depth |
| Submit | `/submit` | Job submission form for all 3 types |
| Job Detail | `/jobs/[id]` | Full job view with payload, result, retry history |
| Admin | `/admin` | Operator console — cross-tenant job view |
| SDK | `/sdk` | Quickstart examples: Node.js, Go, Python, Java |
| Settings | `/settings` | Create org, add project, invite team members |
| Privacy / Terms | `/privacy` `/terms` | Legal placeholders |

---

## 15. Running Locally

```bash
# Start all services (Postgres, Redis, API, Worker, Frontend)
cd backend && docker-compose up -d

# Apply migrations
make migrate-up

# Seed demo data
bash scripts/seed_showcase.sh

# API is available at http://localhost:55221
# Frontend at http://localhost:3001
```

### Without Docker

```bash
# Terminal 1 — API
cd backend && go run ./cmd/api

# Terminal 2 — Worker
cd backend && go run ./cmd/worker

# Terminal 3 — Frontend
cd frontend && npm install && npm run dev
```

### Run Tests

```bash
cd backend && go test ./...
```

---

## 16. API Docs

The OpenAPI 3.0 spec lives at `backend/docs/swagger.yaml`.

```bash
# Serve Swagger UI
docker run --rm -p 8080:8080 \
  -e SWAGGER_JSON=/docs/swagger.yaml \
  -v $(pwd)/backend/docs:/docs \
  swaggerapi/swagger-ui
```

Open [http://localhost:8080](http://localhost:8080).

See `backend/docs/README.md` for more viewing options and full curl examples.
