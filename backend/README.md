# Codily

Async job queue written in Go. Submit jobs over HTTP, they get pushed to Redis, picked up by workers, and results land in Postgres. Has retries with exponential backoff, dead-lettering, and metrics that work across multiple processes.

---

## Architecture

```
┌──────────────────────────────────────────────────────────────────┐
│  Client (curl / Postman / load_test.sh)                          │
└─────────────────────┬────────────────────────────────────────────┘
                      │ POST /jobs  │  GET /jobs/:id
                      ▼
┌─────────────────────────────────────────────────────────────────┐
│  API Service (Go / chi)                                         │
│  ┌─────────────┐  ┌──────────────┐   ┌──────────────────────┐   │
│  │  Handler    │─▶│  JobService  │─▶│  JobStore (Postgres) │   │
│  └─────────────┘  └──────┬───────┘   └──────────────────────┘   │
│                          │                                      │
│                          ▼                                      │
│                   ┌──────────────┐                              │
│                   │  Queue (Redis│                              │
│                   │  LIST RPUSH) │                              │
│                   └──────────────┘                              │
└─────────────────────────────────────────────────────────────────┘
                          │
          ┌───────────────┴──────────────────┐
          │         Redis                    │
          │  ┌──────────────────────────┐    │
          │  │  codily:jobs  (LIST) │    │  ◀── main queue (FIFO)
          │  │  codily:delayed (ZSET│    │  ◀── retry delayed jobs
          │  │  codily:dead   (LIST)│    │  ◀── dead letter queue
          │  └──────────────────────────┘    │
          └───────────────┬──────────────────┘
                          │ BLPOP
                          ▼
┌─────────────────────────────────────────────────────────────────┐
│  Worker Service (Go)                                            │
│                                                                 │
│  ┌──────────────────────────────────────────────┐               │
│  │  Worker Pool (N goroutines, configurable)    │               │
│  │                                              │               │
│  │  goroutine-1 ──▶  dequeue ──▶ process ──┐   │               │
│  │  goroutine-2 ──▶  dequeue ──▶ process ──┤   │               │
│  │  ...                                    │    │               │
│  │  goroutine-N ──▶  dequeue ──▶ process ──┘   │               │
│  │                                              │               │
│  │  scheduler goroutine (ZSET → LIST promotion) │               │
│  └──────────────────────────────────────────────┘               │
│                          │                                      │
│              ┌───────────▼───────────┐                          │
│              │  Processor Registry   │                          │
│              │  email                │                          │
│              │  image_resize         │                          │
│              │  data_transform       │                          │
│              └───────────┬───────────┘                          │
│                          │                                      │
│                  ┌───────▼──────┐                               │
│                  │  JobStore    │  ◀── mark running/success/failed
│                  │  (Postgres)  │                               │
│                  └──────────────┘                               │
└─────────────────────────────────────────────────────────────────┘
```

Jobs go `pending → running → success / failed / dead_lettered`. Retryable failures get rescheduled via the delayed ZSET with backoff. Once retries run out the job gets dead-lettered.

---

## Stack

- **gin** — HTTP router
- **pgx/v5** — Postgres driver, native not the database/sql wrapper
- **go-redis/v9** — Redis client
- **golang-migrate** — versioned migrations
- **slog** — structured JSON logging, stdlib, no extra deps

---

## Multitenant Hosting

Codily is tenant-aware and can be hosted centrally as a shared SaaS surface.

- Every job row stores a `tenant_id` in Postgres.
- API requests read the active tenant from `X-Tenant-ID`.
- Mutating actions honor `X-Tenant-Role`; `viewer` can read but cannot submit or requeue jobs.
- The frontend sends the active tenant and role on every API request.

Defaults for local development:

- tenant: `demo`
- role: `owner`

To switch tenants from the frontend, use the header controls in the app shell.

Only the job UUID goes into Redis. Full payload stays in Postgres so there's one source of truth and Redis stays lightweight.

---

## Quick Start

```bash
docker compose up --build
```

API runs at `http://localhost:55221`. Migrations run automatically on startup.

---

## API

```bash
# submit a job
curl -X POST http://localhost:55221/jobs \
  -H "Content-Type: application/json" \
  -d '{"type":"email","payload":{"to":"alice@example.com","subject":"Hi","body":"World"}}'
# {"job_id":"3f7a1b2c-...","status":"pending","created_at":"..."}

# check status
curl http://localhost:55221/jobs/3f7a1b2c-...

# list jobs (optional ?status=failed&limit=20)
curl http://localhost:55221/jobs

# dead-letter queue
curl http://localhost:55221/jobs/dead

# requeue a failed job
curl -X POST http://localhost:55221/jobs/3f7a1b2c-.../requeue

# metrics (stored in redis, same numbers across all workers)
curl http://localhost:55221/metrics
```

**Job types:** `email`, `image_resize`, `data_transform`

Put `"flaky"` in an email address or `"timeout"` in an image URL to get retryable errors. Use `"fail"` or `"corrupt"` for permanent ones.

**Retry backoff:** `delay = min(base × 2^attempt, max)` — defaults: base=2s, max=60s.

**Key env vars** (full list in `.env.example`):

| Variable | Default |
|----------|---------|
| `WORKER_CONCURRENCY` | `5` |
| `MAX_RETRIES` | `3` |
| `RETRY_BASE_DELAY_SEC` | `2` |
| `JOB_TIMEOUT_SEC` | `30` |

---

## Tests

```bash
make test
```

Covers retry backoff math, all three handlers (success/retryable/permanent), and the API layer with a mock service.

---

## Scaling

```bash
docker compose up --scale worker=5 -d
```

5 instances × 5 goroutines = 25 concurrent processors. Each worker runs its own scheduler goroutine to promote delayed jobs. ZREM before RPUSH means two schedulers racing won't double-enqueue anything.

---
