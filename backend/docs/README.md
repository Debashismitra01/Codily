# Codily API Documentation

This directory contains the API specification and reference documentation for the Codily backend.

## Files

| File | Description |
|------|-------------|
| `swagger.yaml` | OpenAPI 3.0 specification — complete API contract |
| `README.md` | This file |

---

## Viewing the API Docs

### Option 1 — Swagger UI (Docker, zero setup)

```bash
docker run --rm -p 8080:8080 \
  -e SWAGGER_JSON=/docs/swagger.yaml \
  -v $(pwd)/backend/docs:/docs \
  swaggerapi/swagger-ui
```

Open [http://localhost:8080](http://localhost:8080).

### Option 2 — Swagger UI (via docker-compose)

Add the following service to `docker-compose.yml`:

```yaml
swagger-ui:
  image: swaggerapi/swagger-ui
  ports:
    - "8080:8080"
  environment:
    SWAGGER_JSON: /docs/swagger.yaml
  volumes:
    - ./docs:/docs
```

Then run `docker-compose up swagger-ui`.

### Option 3 — Redoc (static HTML)

```bash
npx @redocly/cli preview-docs backend/docs/swagger.yaml
```

### Option 4 — VS Code Extension

Install the **OpenAPI (Swagger) Editor** extension (`42Crunch.vscode-openapi`) and open `swagger.yaml` directly.

---

## Quick Reference

### Base URL

```
http://localhost:55221
```

### Authentication

**OAuth mode** (`AUTH_ENABLED=true`):
```bash
# 1. Redirect browser to:
GET /auth/github/login
# or
GET /auth/google/login

# 2. After callback, the session cookie (codily_session) is set automatically.
```

**Dev mode** (`AUTH_ENABLED=false`):
```bash
curl -H "X-Tenant-ID: demo" -H "X-Tenant-Role: owner" http://localhost:55221/jobs
```

---

## Job Types & Payloads

### `email`
```json
{
  "type": "email",
  "payload": {
    "to": "user@example.com",
    "subject": "Hello",
    "body": "Welcome to Codily"
  }
}
```
- `to` containing `"flaky"` → triggers retryable failure (for testing)
- `to` containing `"fail"` → triggers permanent failure (for testing)

### `image_resize`
```json
{
  "type": "image_resize",
  "payload": {
    "url": "https://example.com/photo.jpg",
    "width": 800,
    "height": 600
  }
}
```
- `url` containing `"timeout"` → triggers retryable timeout
- `url` containing `"corrupt"` → triggers permanent failure

### `data_transform`
```json
{
  "type": "data_transform",
  "payload": {
    "input_data": [
      { "id": 1, "value": "abc" },
      { "id": 2, "value": "xyz" }
    ]
  }
}
```
- Input containing key `"invalid"` → triggers permanent failure

---

## Common Curl Examples

### Submit a job
```bash
curl -s -X POST http://localhost:55221/jobs \
  -H "Content-Type: application/json" \
  -H "X-Tenant-ID: demo" \
  -H "X-Tenant-Role: owner" \
  -H "Idempotency-Key: my-unique-key-001" \
  -d '{
    "type": "email",
    "payload": { "to": "user@example.com", "subject": "Hi", "body": "Hello" },
    "priority": "high"
  }'
```

### Get a job
```bash
curl -s http://localhost:55221/jobs/<job-id> \
  -H "X-Tenant-ID: demo"
```

### List failed jobs
```bash
curl -s "http://localhost:55221/jobs?status=failed&limit=20" \
  -H "X-Tenant-ID: demo"
```

### Requeue a dead-lettered job
```bash
curl -s -X POST http://localhost:55221/jobs/<job-id>/requeue \
  -H "X-Tenant-ID: demo" \
  -H "X-Tenant-Role: operator"
```

### Cancel a pending job
```bash
curl -s -X POST http://localhost:55221/jobs/<job-id>/cancel \
  -H "X-Tenant-ID: demo" \
  -H "X-Tenant-Role: operator"
```

### Get metrics
```bash
curl -s http://localhost:55221/metrics \
  -H "X-Tenant-ID: demo"
```

---

## Webhook Payload

When a job reaches a terminal state, Codily POSTs to the configured `webhook_url`:

```json
{
  "event": "job.completed",
  "job": { /* full Job object */ },
  "duration_ms": 312,
  "message": "job completed successfully"
}
```

Events: `job.completed`, `job.failed`, `job.dead_lettered`, `job.timeout`, `job.cancelled`

Webhook delivery has a 5-second timeout and does not retry.

---

## Error Responses

All errors follow this shape:

```json
{
  "error": "human-readable message"
}
```

| HTTP Code | Meaning |
|-----------|---------|
| `400` | Bad request — invalid body, params, or state |
| `401` | Not authenticated |
| `403` | Authenticated but insufficient role |
| `404` | Resource not found |
| `409` | Conflict — e.g. job already cancelled |
| `500` | Internal server error |
