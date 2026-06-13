# Codily

Codily is a productized async job relay and operations dashboard for teams that want a fast, polished control plane for queued work, retries, dead-lettering, and tenant-scoped job visibility.

The project is built to feel like a real shipped product, not a base repo demo:

- Premium dashboard-first UI with health, metrics, and job activity
- Job submission, detail, cancel, requeue, and idempotent retry flows
- SDK showcase for Node.js, Go, Python, and Java backend teams
- Multitenant hosting support with tenant-aware API scoping
- Postgres-backed job storage with Redis queues for dispatch, retries, and priority lanes
- Worker heartbeats, stale-worker recovery, job timeouts, scheduled runs, webhooks, and DAG dependencies

## What it does

Codily lets a team or platform operator:

- submit async jobs over HTTP
- inspect queue health and live job status
- requeue failed or dead-lettered jobs
- cancel pending or running jobs
- switch tenants in a centralized shared host
- present SDK examples for multiple backend stacks
- submit jobs with `Idempotency-Key` to avoid duplicates

## Operational features

- `POST /jobs` accepts `Idempotency-Key` and returns the original job on retry.
- `POST /jobs/:id/cancel` cancels pending jobs immediately and marks running jobs as cancelling.
- Priority queues consume high, medium, and low work in order.
- Scheduled and cron-backed jobs are promoted when due.
- Worker heartbeats and stale-worker recovery requeue orphaned work.
- Terminal outcomes trigger optional webhooks.
- Jobs can declare dependencies and wait until upstream jobs succeed.

## Product surface

| Area | Purpose |
| --- | --- |
| Dashboard | Live job stream, health tiles, summary cards, and status breakdown |
| Submit flow | Create new jobs with a polished form and structured API response |
| Job detail | Inspect payloads, status, and requeue actions |
| SDK showcase | Copy-friendly examples for Node.js, Go, Python, and Java |
| Admin console | Platform operator view for multitenant hosting |

## Architecture

```mermaid
flowchart LR
  Client[Browser / SDK client] --> API[Go API]
  API --> PG[(Postgres)]
  API --> Redis[(Redis queue)]
  Redis --> Worker[Go worker pool]
  Worker --> PG
  Worker --> Redis
```

Postgres stores the source of truth for job payloads, status, and tenant ownership. Redis carries only job IDs so the queue stays lightweight.

## Multitenant hosting

Codily can be hosted centrally for multiple organizations.

- Tenant context is sent with `X-Tenant-ID`
- Role context is sent with `X-Tenant-Role`
- Jobs are filtered in Postgres by `tenant_id`
- Viewer roles are read-only; owner/admin/operator can mutate jobs

Default local values:

- tenant: `demo`
- role: `owner`

## Quick start

```bash
docker compose up --build
```

API: `http://localhost:55221`

Frontend:

```bash
cd frontend
npm install
npm run dev
```

## Seed demo data

Use the showcase seed script to populate realistic jobs across tenants:

```bash
./backend/scripts/seed_showcase.sh
```

## Showcase assets

The `showcase/assets` folder contains lightweight shareable assets for the product story:

- `dashboard-preview.svg` for a polished dashboard screenshot style
- `dashboard-tour.svg` for a looping motion/storyboard asset

## Routes

- `/` dashboard
- `/submit` job submission
- `/jobs/[id]` job detail
- `/sdk` backend SDK showcase
- `/admin` multitenant operator console
- `/privacy` placeholder privacy page
- `/terms` placeholder terms page

## Related docs

- [backend/README.md](backend/README.md)
- [frontend/README.md](frontend/README.md)
