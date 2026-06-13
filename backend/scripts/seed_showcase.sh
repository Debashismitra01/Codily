#!/usr/bin/env bash
# Seed Codily with a richer multitenant showcase dataset.

set -euo pipefail

API="${API_URL:-http://localhost:55221}"
TENANTS=("demo" "acme" "northstar")
ROLE="${TENANT_ROLE:-owner}"

if ! command -v curl >/dev/null 2>&1; then
  echo "curl required"
  exit 1
fi

if ! command -v jq >/dev/null 2>&1; then
  echo "jq required"
  exit 1
fi

echo "==> Seeding Codily showcase at $API"

submit() {
  local tenant_id="$1"
  local label="$2"
  local body="$3"
  response=$(curl -s -X POST "$API/jobs" \
    -H "Content-Type: application/json" \
    -H "X-Tenant-ID: $tenant_id" \
    -H "X-Tenant-Role: $ROLE" \
    -d "$body")
  job_id=$(printf '%s' "$response" | jq -r '.job_id // empty')
  if [ -z "$job_id" ]; then
    echo "  [$tenant_id][$label] failed: $response"
    return 1
  fi
  echo "  [$tenant_id][$label] job_id=$job_id"
}

for tenant_id in "${TENANTS[@]}"; do
  submit "$tenant_id" "email:welcome" '{
    "type": "email",
    "payload": {"to": "team@example.com", "subject": "Welcome", "body": "Codily is live for this tenant."}
  }'

  submit "$tenant_id" "email:flaky" '{
    "type": "email",
    "payload": {"to": "flaky@example.com", "subject": "Retry me", "body": "This generates a retryable job."}
  }'

  submit "$tenant_id" "image_resize:hero" '{
    "type": "image_resize",
    "payload": {"source_url": "https://cdn.example.com/hero.jpg", "width": 1920, "height": 1080, "format": "webp"}
  }'

  submit "$tenant_id" "data_transform:normalize" '{
    "type": "data_transform",
    "payload": {"operation": "normalize", "data": {"name": "  Acme Labs  ", "env": "  staging "}}
  }'

done

echo ""
echo "==> Showcase seed complete"
echo "    Open the frontend dashboard and switch tenants to see the data separation."
