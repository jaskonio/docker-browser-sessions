#!/usr/bin/env bash
# Chaos test: verify queue saturation behaviour.
#
# Sends (limit + 1) concurrent session requests. The extra request must queue
# rather than fail immediately. After the first sessions are deleted, the queued
# request must complete.
#
# Usage: bash tests/chaos/queue-saturation.sh [hub_url] [limit]

set -uo pipefail

HUB="${1:-http://localhost:4444}"
LIMIT="${2:-2}"
PASS=0
FAIL=0

ok()   { echo "[chaos] PASS — $*"; ((PASS++)) || true; }
fail() { echo "[chaos] FAIL — $*"; ((FAIL++)) || true; }

TOTAL=$(( LIMIT + 1 ))
echo "[chaos] Sending $TOTAL concurrent session requests (queue limit=$LIMIT)..."

SESSION_IDS=()
PIDS=()
TMPDIR_CHAOS=$(mktemp -d)

for i in $(seq 1 "$TOTAL"); do
  tmpfile="${TMPDIR_CHAOS}/session_${i}.json"
  (curl -sf -X POST "${HUB}/wd/hub/session" \
    -H "Content-Type: application/json" \
    -H "X-Session-Group: chaos-queue" \
    -d '{"capabilities":{"browserName":"playwright","browserVersion":"1.60.0"}}' \
    -o "$tmpfile" 2>/dev/null; echo $? > "${tmpfile}.exit") &
  PIDS+=($!)
done

# Give time for limit requests to be accepted and one to be queued
sleep 2

# Check /sessions — should have exactly LIMIT sessions active
ACTIVE=$(curl -sf "${HUB}/sessions" 2>/dev/null | jq '. | length' || echo "0")
if [[ "$ACTIVE" -le "$LIMIT" ]]; then
  ok "Queue respected: $ACTIVE active sessions (≤ limit $LIMIT)"
else
  fail "Queue overflowed: $ACTIVE sessions running (expected ≤ $LIMIT)"
fi

# Delete all active sessions to unblock the queued one
echo "[chaos] Cleaning up active sessions..."
curl -sf "${HUB}/sessions" 2>/dev/null | jq -r '.[].id' | while read -r sid; do
  curl -sf -X DELETE "${HUB}/wd/hub/session/${sid}" > /dev/null 2>&1 || true
done

# Wait for all background requests to finish
for pid in "${PIDS[@]}"; do
  wait "$pid" 2>/dev/null || true
done

# Count how many got a valid sessionId
SUCCESS=0
for i in $(seq 1 "$TOTAL"); do
  tmpfile="${TMPDIR_CHAOS}/session_${i}.json"
  if [[ -f "$tmpfile" ]] && jq -e '.sessionId' "$tmpfile" > /dev/null 2>&1; then
    ((SUCCESS++)) || true
  fi
done

if [[ "$SUCCESS" -eq "$TOTAL" ]]; then
  ok "All $TOTAL requests eventually succeeded (queued request unblocked)"
else
  fail "Only $SUCCESS/$TOTAL requests succeeded"
fi

rm -rf "$TMPDIR_CHAOS"

echo ""
echo "Results: ${PASS} passed, ${FAIL} failed"
[[ "$FAIL" -eq 0 ]]
