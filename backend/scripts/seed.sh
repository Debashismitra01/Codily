#!/usr/bin/env bash
# Seed Codily with a handful of representative example jobs.

set -euo pipefail

API="${API_URL:-http://localhost:55221}"

echo "==> Seeding Codily at $API"

submit() {
  local label="$1"
  local body="$2"
  response=$(curl -s -X POST "$API/jobs" \
    -H "Content-Type: application/json" \
    -d "$body")
  job_id=$(echo "$response" | grep -o '"job_id":"[^"]*"' | cut -d'"' -f4)
  echo "  [$label] job_id=$job_id"
}

# --- email jobs ---
submit "email:success" '{
  "type": "email",
  "payload": {"to": "alice@example.com", "subject": "Welcome to Codily", "body": "Your async job system is ready."}
}'

submit "email:flaky" '{
  "type": "email",
  "payload": {"to": "flaky@example.com", "subject": "Retry test", "body": "This will be retried."}
}'

submit "email:fail" '{
  "type": "email",
  "payload": {"to": "fail@example.com", "subject": "Permanent fail", "body": "This will fail permanently."}
}'

# --- image_resize jobs ---
submit "image_resize:success" '{
  "type": "image_resize",
  "payload": {"source_url": "https://cdn.example.com/photo.jpg", "width": 1920, "height": 1080, "format": "webp"}
}'

submit "image_resize:small" '{
  "type": "image_resize",
  "payload": {"source_url": "https://cdn.example.com/thumb.png", "width": 200, "height": 200, "format": "jpeg"}
}'

submit "image_resize:timeout" '{
  "type": "image_resize",
  "payload": {"source_url": "https://cdn.example.com/timeout_large.tiff", "width": 800, "height": 600}
}'

# --- data_transform jobs ---
submit "data_transform:uppercase" '{
  "type": "data_transform",
  "payload": {"operation": "uppercase", "data": {"name": "alice", "city": "london", "role": "engineer"}}
}'

submit "data_transform:invert" '{
  "type": "data_transform",
  "payload": {"operation": "invert", "data": {"key": "value", "foo": "bar"}}
}'

submit "data_transform:normalize" '{
  "type": "data_transform",
  "payload": {"operation": "normalize", "data": {"note": "  hello world  ", "tag": " backend "}}
}'

submit "data_transform:slow_fail" '{
  "type": "data_transform",
  "payload": {"operation": "slow_fail", "data": {"x": "y"}}
}'

echo ""
echo "==> Seed complete. Check job status with:"
echo "    curl $API/jobs/<job_id>"
