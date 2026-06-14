#!/usr/bin/env bash
# Chaos test: kill the browser container mid-session and verify cleanup.
#
# Verifies that after the container dies, the hub removes the session
# and GET /sessions returns an empty list within the idle timeout window.
#
# Prerequisites:
#   - docker-session hub running on :4444
#   - A Playwright or Selenium image configured in browsers.json
#   - curl, jq installed
#
# Usage: bash tests/chaos/container-kill.sh [hub_url]

set -uo pipefail

HUB="${1:-http://localhost:4444}"
PASS=0
FAIL=0

ok()   { echo "[chaos] PASS — $*"; ((PASS++)) || true; }
fail() { echo "[chaos] FAIL — $*"; ((FAIL++)) || true; }

# ── 1. Create a Playwright session ────────────────────────────────────────────
echo "[chaos] Creating Playwright session..."
SESSION_ID=$(curl -sf -X POST "${HUB}/wd/hub/session" \
  -H "Content-Type: application/json" \
  -d '{"capabilities":{"browserName":"playwright","browserVersion":"1.60.0"}}' \
  2>/dev/null | jq -r '.sessionId // empty' || true)

if [[ -z "$SESSION_ID" ]]; then
  fail "Could not create session — is a browser image configured?"
  exit 1
fi
ok "Session created (id=${SESSION_ID:0:8}…)"

# ── 2. Get the container ID from /sessions ────────────────────────────────────
CONTAINER_ID=$(curl -sf "${HUB}/sessions" 2>/dev/null \
  | jq -r --arg sid "$SESSION_ID" '.[] | select(.id == $sid) | .containerId // empty' || true)

if [[ -z "$CONTAINER_ID" ]]; then
  fail "Could not find containerId for session"
  exit 1
fi
ok "Container identified (id=${CONTAINER_ID:0:12}…)"

# ── 3. Kill the container ─────────────────────────────────────────────────────
echo "[chaos] Killing container ${CONTAINER_ID:0:12}…"
docker kill "$CONTAINER_ID" > /dev/null 2>&1 || true
ok "Container killed"

# ── 4. Wait for idle reaper to clean up (default idle timeout 5min, but reap runs every 30s) ──
# In tests we use a short idle timeout — set DOCKER_SESSION_IDLE_TIMEOUT=5s when running hub.
echo "[chaos] Waiting for session cleanup (up to 90s)..."
for i in $(seq 1 90); do
  COUNT=$(curl -sf "${HUB}/sessions" 2>/dev/null | jq '. | length' || echo "1")
  if [[ "$COUNT" -eq 0 ]]; then
    ok "Session removed from hub after container death (took ~${i}s)"
    break
  fi
  sleep 1
done

COUNT=$(curl -sf "${HUB}/sessions" 2>/dev/null | jq '. | length' || echo "1")
if [[ "$COUNT" -gt 0 ]]; then
  fail "Session still present after 90s — hub did not clean up after container death"
fi

# ── Summary ───────────────────────────────────────────────────────────────────
echo ""
echo "Results: ${PASS} passed, ${FAIL} failed"
[[ "$FAIL" -eq 0 ]]
