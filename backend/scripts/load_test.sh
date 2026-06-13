#!/usr/bin/env bash
# Codily load test: submit N jobs as fast as possible and report throughput.
#
# Usage:
#   ./scripts/load_test.sh              # 1000 jobs, 20 parallel workers
#   JOBS=500 PARALLEL=10 ./scripts/load_test.sh

set -euo pipefail

API="${API_URL:-http://localhost:55221}"
JOBS="${JOBS:-1000}"
PARALLEL="${PARALLEL:-20}"

echo "==> Codily load test"
echo "    API:      $API"
echo "    Jobs:     $JOBS"
echo "    Parallel: $PARALLEL"
echo ""

# Check curl is available
command -v curl >/dev/null 2>&1 || { echo "curl required"; exit 1; }

# Verify API is up
if ! curl -sf "$API/health" >/dev/null; then
  echo "ERROR: API not reachable at $API"
  exit 1
fi

TYPES=("email" "image_resize" "data_transform")
PAYLOADS=(
  '{"to":"load@example.com","subject":"Load Test","body":"Codily benchmark"}'
  '{"source_url":"https://cdn.example.com/bench.jpg","width":640,"height":480,"format":"jpeg"}'
  '{"operation":"uppercase","data":{"key":"value","hello":"world"}}'
)

submit_job() {
  local idx=$((RANDOM % 3))
  local type="${TYPES[$idx]}"
  local payload="${PAYLOADS[$idx]}"
  curl -sf -X POST "$API/jobs" \
    -H "Content-Type: application/json" \
    -d "{\"type\":\"$type\",\"payload\":$payload}" \
    >/dev/null
}

export -f submit_job
export API TYPES PAYLOADS

START_TIME=$(date +%s%N)

# Use xargs for parallel submission
seq 1 "$JOBS" | xargs -P "$PARALLEL" -I{} bash -c 'submit_job'

END_TIME=$(date +%s%N)
ELAPSED_MS=$(( (END_TIME - START_TIME) / 1000000 ))
ELAPSED_S=$(echo "scale=2; $ELAPSED_MS / 1000" | bc)
RPS=$(echo "scale=0; $JOBS * 1000 / $ELAPSED_MS" | bc)

echo ""
echo "==> Load test complete"
echo "    Submitted:    $JOBS jobs"
echo "    Duration:     ${ELAPSED_S}s"
echo "    Throughput:   ~${RPS} req/s"
echo ""
echo "    Monitor worker processing:"
echo "    docker compose logs -f worker"
