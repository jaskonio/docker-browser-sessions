#!/usr/bin/env bash
# End-to-end integration test for docker-session.
# Verifies the full Playwright + VNC session lifecycle: hub → container → browser → VNC proxy.
#
# Usage:
#   ./e2e-test.sh                # runs all checks (includes docker image rebuild)
#   ./e2e-test.sh --skip-build   # skip docker image rebuild (faster re-runs)
#
# Exit code: 0 = all passed, 1 = something failed.

set -euo pipefail

SKIP_BUILD=false
for arg in "$@"; do
  [[ "$arg" == "--skip-build" ]] && SKIP_BUILD=true
done

SCRIPT_DIR="$(cd "$(dirname "$0")" && pwd)"
EXAMPLES_DIR="${SCRIPT_DIR}/examples/typescript"
PASS=0
FAIL=0

log()  { echo "[e2e] $*"; }
ok()   { log "PASS — $*"; ((PASS++)) || true; }
fail() { log "FAIL — $*"; ((FAIL++)) || true; }

# ── 1. Go unit tests ──────────────────────────────────────────────────────────
log "Running Go unit tests..."
if (cd "$SCRIPT_DIR" && go test ./config/... ./protect/... ./session/... ./service/... ./proxy/... ./hub/...); then
  ok "Go unit tests"
else
  fail "Go unit tests"
fi

# ── 2. Rebuild docker image ───────────────────────────────────────────────────
if [[ "$SKIP_BUILD" == "false" ]]; then
  log "Building docker-session image..."
  if (cd "$SCRIPT_DIR" && docker compose build docker-session); then
    ok "docker image build"
  else
    fail "docker image build"
    echo "[e2e] Cannot continue without a working image."
    exit 1
  fi
fi

# ── 3. Start services ─────────────────────────────────────────────────────────
log "Starting docker compose..."
(cd "$SCRIPT_DIR" && docker compose --profile hub up -d)

# Wait for the hub to be listening on :4444
log "Waiting for hub on :4444..."
for i in $(seq 1 20); do
  if curl -sf http://localhost:4444/sessions > /dev/null 2>&1; then
    break
  fi
  sleep 0.5
done
if curl -sf http://localhost:4444/sessions > /dev/null 2>&1; then
  ok "hub reachable on :4444"
else
  fail "hub did not start on :4444 within 10s"
  (cd "$SCRIPT_DIR" && docker compose logs docker-session --tail=30)
  exit 1
fi

# ── 4. /version endpoint ──────────────────────────────────────────────────────
log "Checking /version endpoint..."
VERSION_BODY=$(curl -sf http://localhost:4444/version 2>/dev/null || true)
if echo "$VERSION_BODY" | grep -q '"version"'; then
  REPORTED_VERSION=$(echo "$VERSION_BODY" | grep -o '"version":"[^"]*"' | cut -d'"' -f4 || true)
  ok "/version returns JSON (version=${REPORTED_VERSION})"
else
  fail "/version did not return expected JSON — got: ${VERSION_BODY:0:80}"
fi

# ── 6. npm install (idempotent) ───────────────────────────────────────────────
log "Ensuring npm dependencies are installed..."
(cd "$EXAMPLES_DIR" && npm install --silent)

# ── 7. Playwright end-to-end ──────────────────────────────────────────────────
log "Running Playwright example (1.60.0-vnc) in background..."
(cd "$EXAMPLES_DIR" && npm run playwright) &
PW_PID=$!

# ── 8. VNC WebSocket probe ────────────────────────────────────────────────────
# Wait for the session to appear in the hub (up to 30s).
log "Waiting for VNC-capable session..."
SESSION_ID=""
VNC_ADDR=""
for i in $(seq 1 60); do
  SESSIONS=$(curl -sf http://localhost:4444/sessions 2>/dev/null || echo "[]")
  # Find first session with a non-empty vncAddr
  SESSION_ID=$(echo "$SESSIONS" | grep -o '"id":"[^"]*"' | head -1 | cut -d'"' -f4 || true)
  VNC_ADDR=$(echo "$SESSIONS"  | grep -o '"vncAddr":"[^"]*"' | head -1 | cut -d'"' -f4 || true)
  if [[ -n "$SESSION_ID" && -n "$VNC_ADDR" ]]; then
    break
  fi
  sleep 0.5
done

if [[ -z "$SESSION_ID" || -z "$VNC_ADDR" ]]; then
  fail "No VNC-capable session appeared within 30s"
else
  ok "VNC session created (id=${SESSION_ID:0:8}… vncAddr=${VNC_ADDR})"

  # Probe the VNC WebSocket endpoint — expect 101 Switching Protocols + RFB handshake.
  log "Probing VNC WebSocket at /session/${SESSION_ID}/vnc ..."
  VNC_OUTPUT=$(curl -sf --max-time 3 \
    -H "Upgrade: websocket" \
    -H "Connection: Upgrade" \
    -H "Sec-WebSocket-Key: dGhlIHNhbXBsZSBub25jZQ==" \
    -H "Sec-WebSocket-Version: 13" \
    -w "%{http_code}" \
    "http://localhost:4444/session/${SESSION_ID}/vnc" 2>&1 || true)

  if echo "$VNC_OUTPUT" | grep -q "101"; then
    ok "VNC WebSocket upgrade (101 Switching Protocols)"
  else
    fail "VNC WebSocket upgrade — expected 101, got: ${VNC_OUTPUT:0:80}"
  fi

  # Check that the RFB banner arrives (raw bytes contain "RFB")
  RFB_CHECK=$(curl -sf --max-time 3 \
    -H "Upgrade: websocket" \
    -H "Connection: Upgrade" \
    -H "Sec-WebSocket-Key: dGhlIHNhbXBsZSBub25jZQ==" \
    -H "Sec-WebSocket-Version: 13" \
    "http://localhost:4444/session/${SESSION_ID}/vnc" 2>/dev/null | cat || true)

  if echo "$RFB_CHECK" | grep -q "RFB"; then
    ok "VNC RFB banner received from container"
  else
    fail "VNC RFB banner not received — VNC proxy may not be working"
  fi
fi

# ── 9. Wait for playwright script to finish ───────────────────────────────────
log "Waiting for Playwright script to complete..."
if wait $PW_PID; then
  ok "Playwright session lifecycle (connect → navigate → close)"
else
  fail "Playwright session lifecycle"
  (cd "$SCRIPT_DIR" && docker compose logs docker-session --tail=50)
fi

# ── Summary ───────────────────────────────────────────────────────────────────
echo ""
echo "──────────────────────────────────────────────"
echo " Results: ${PASS} passed, ${FAIL} failed"
echo "──────────────────────────────────────────────"
[[ "$FAIL" -eq 0 ]]
