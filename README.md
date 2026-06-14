# docker-session

Unified browser automation hub. Speaks both **Selenium WebDriver** and **Playwright remote** — each protocol gets its own concurrency queue backed by ephemeral Docker containers.

```
Client (Selenium)   →  POST /wd/hub/session       →  docker create/start  →  ReverseProxy
Client (Playwright) →  ws://:4444/?version=X       →  docker create/start  →  WebSocket pump
Client (VNC)        →  ws://:4444/session/{id}/vnc →  TCP pump to container VNC port
```

No Docker SDK in the binary. Container lifecycle is managed via the `docker` CLI (`os/exec`), which means it compiles with any modern Go version and all tests run without a Docker daemon.

---

## Requirements

| Tool | Version |
|------|---------|
| Go | 1.22+ |
| Docker CLI | 24+ (daemon running, `docker` in PATH) |

---

## Quick start

**Binary (local Go toolchain)**
```bash
go build -o docker-session .          # Linux/macOS
go build -o docker-session.exe .      # Windows

./docker-session -config browsers.json
```

**Docker Compose (no Go required)**
```bash
docker compose up --build
```

The hub listens on `:4444` by default. The compose file mounts `/var/run/docker.sock` so the hub can manage browser containers on the host Docker daemon, and mounts `browsers.json` as a read-only volume so you can edit it without rebuilding.

To override flags:
```yaml
# docker-compose.yml
command: ["-listen", ":4444", "-config", "/app/browsers.json", "-selenium-limit", "5"]
```

---

## Building the browser images

The `images/playwright-vnc/` directory contains a VNC-enabled Playwright image. Use the included `build.sh` script — it accepts a version and an optional Ubuntu distro (default: `noble`):

```bash
# Default distro (noble = Ubuntu 24.04)
bash images/playwright-vnc/build.sh 1.60.0

# Explicit distro
bash images/playwright-vnc/build.sh 1.60.0 jammy   # Ubuntu 22.04
bash images/playwright-vnc/build.sh 1.60.0 focal   # Ubuntu 20.04
```

The script prints the exact `browsers.json` snippet to add after the build completes. Available distros mirror the tags published at `mcr.microsoft.com/playwright`: `noble`, `jammy`, `focal`.

---

## Endpoints

### `POST /wd/hub/session` — Create Selenium session

Creates a new Selenium WebDriver session. Starts a Docker container with the requested browser, waits until it's ready, and proxies the WebDriver response.

**Request**
```http
POST /wd/hub/session
Content-Type: application/json
X-Session-Name: my-session        (optional)
X-Session-Group: ci-pipeline      (optional, default: "default")

{
  "capabilities": {
    "alwaysMatch": {
      "browserName": "chrome",
      "browserVersion": "120.0"
    }
  }
}
```

**Response** — standard WebDriver JSON with `sessionId`.

**Notes**
- Subject to the `-selenium-limit` concurrency queue.
- `browserVersion` must match a key in `browsers.json`. Omit it to use the `default` version.
- `X-Session-Name` defaults to the Docker container ID if omitted.
- `X-Session-Group` defaults to `"default"` if omitted.

---

### `* /wd/hub/session/{id}/*` — Proxy existing Selenium session

All subsequent WebDriver commands for an existing session are proxied directly to the container — no queue involved.

```http
POST /wd/hub/session/{id}/url
GET  /wd/hub/session/{id}/title
...
```

---

### `DELETE /wd/hub/session/{id}` — Delete Selenium session

Proxies the DELETE to the container, then stops and removes the container.

```http
DELETE /wd/hub/session/{id}
```

---

### `GET ws://:4444/?version=X` — Connect Playwright session

WebSocket endpoint. Starts a Docker container running `playwright run-server` for the requested version, then proxies the bidirectional WebSocket connection.

**Query params**

| Param | Required | Description |
|-------|----------|-------------|
| `version` | yes | Exact Playwright version (e.g. `1.60.0`). Must match a key in `browsers.json`. |

**Client example**
```typescript
const browser = await chromium.connect('ws://localhost:4444/?version=1.60.0', {
  headers: {
    'X-Session-Name':  'my-session',    // optional, defaults to container ID
    'X-Session-Group': 'ci-pipeline',   // optional, defaults to "default"
  },
});
```

**VNC-enabled example** (version `1.60.0-vnc`):
```typescript
const browser = await chromium.connect('ws://localhost:4444/?version=1.60.0-vnc', {
  headers: {
    'X-Session-Name':  'my-vnc-session',
    'X-Session-Group': 'ci-pipeline',
    // Tells playwright run-server to launch Chromium headed so it renders on
    // the Xvfb display that x11vnc is capturing. Without this the browser
    // runs headless and VNC shows a blank desktop.
    'x-playwright-launch-options': JSON.stringify({
      headless: false,
      args: ['--disable-dev-shm-usage'],
    }),
  },
});
```

**Notes**
- Subject to the `-playwright-limit` concurrency queue.
- Version must be an exact match — no `latest`, no range resolution.
- The hub forwards all client headers to the container (including `x-playwright-launch-options` and `x-playwright-browser`).
- `X-Session-Name` and `X-Session-Group` are consumed by the hub and are NOT forwarded to the container.

---

### `GET ws://:4444/session/{id}/vnc` — Live VNC view

WebSocket endpoint (noVNC-compatible). Pumps raw RFB frames between the client and the container's VNC port.

**Path params**

| Param | Description |
|-------|-------------|
| `id` | Session ID — from `sessionId` (Selenium) or `GET /sessions` (Playwright). |

**Responses**

| Condition | Behavior |
|-----------|----------|
| Session found, VNC configured | WebSocket upgrade → raw TCP pump to container |
| Session not found | HTTP 404 |
| VNC not configured for session | HTTP 409 |

**Requirements**
- The container image must run a VNC server. See [`images/playwright-vnc/`](images/playwright-vnc/) for a ready-to-build image.
- `browsers.json` must have `vnc_port` set for that browser/version.

**Client example (noVNC)**
```javascript
import RFB from '@novnc/novnc/core/rfb.js';
new RFB(document.getElementById('screen'), 'ws://localhost:4444/session/abc123/vnc');
```

---

### `GET /sessions` — List active sessions

Returns a JSON array of all currently active sessions (both Selenium and Playwright).

**Response**
```json
[
  {
    "id": "abc123-xxxx-yyyy",
    "protocol": "selenium",
    "containerId": "a1b2c3d4e5f6",
    "vncAddr": "127.0.0.1:32900",
    "lastActivity": "2026-06-13T12:34:56Z",
    "name": "my-session",
    "group": "ci-pipeline"
  },
  {
    "id": "def456-xxxx-yyyy",
    "protocol": "playwright",
    "containerId": "b2c3d4e5f6a1",
    "lastActivity": "2026-06-13T12:35:10Z",
    "name": "b2c3d4e5f6a1",
    "group": "default"
  }
]
```

**Fields**

| Field | Description |
|-------|-------------|
| `id` | Session identifier used in all session-scoped endpoints |
| `protocol` | `selenium` or `playwright` |
| `containerId` | Docker container ID (first 12 chars) |
| `vncAddr` | Internal host:port of the VNC server. Only present if VNC is configured. |
| `lastActivity` | Timestamp of last proxied request (used for idle reaping) |
| `name` | Human-readable label. Set via `X-Session-Name` header; defaults to container ID. |
| `group` | Logical group for the session. Set via `X-Session-Group` header; defaults to `"default"`. |

Returns `[]` when no sessions are active.

---

## Routing summary

```
Request
│
├─ WS upgrade  +  /session/{id}/vnc        →  VNC handler
│
├─ WS upgrade  +  path ≠ /wd/hub           →  Playwright handler
│
├─ /wd/hub/**                              →  Selenium handler
│   ├─ POST /wd/hub/session                    queue → start → proxy → store
│   ├─ * /wd/hub/session/{id}/**               direct proxy (no queue)
│   └─ DELETE /wd/hub/session/{id}             proxy → cancel → remove
│
├─ GET /sessions                           →  Sessions list
│
└─ anything else                           →  404
```

---

## Configuration

`browsers.json` declares which Docker images to use per browser/version:

```json
{
  "browsers": {
    "chrome": {
      "default": "120.0",
      "versions": {
        "120.0": {
          "image": "selenoid/chrome:120.0",
          "port": "4444"
        },
        "120.0-vnc": {
          "image": "selenoid/vnc:chrome_120.0",
          "port": "4444",
          "vnc_port": "5900"
        }
      }
    }
  },
  "playwright": {
    "1.60.0": {
      "image": "mcr.microsoft.com/playwright:v1.60.0-noble",
      "command": ["npx", "playwright@1.60.0", "run-server", "--port", "3000", "--host", "0.0.0.0"],
      "port": "3000"
    },
    "1.60.0-vnc": {
      "image": "docker-session/playwright-vnc:1.60.0",
      "command": [],
      "port": "3000",
      "vnc_port": "5900"
    }
  }
}
```

`vnc_port` is optional. Omitting it disables VNC for that version.

---

## Flags

| Flag | Default | Description |
|------|---------|-------------|
| `-listen` | `:4444` | Address to listen on |
| `-config` | `browsers.json` | Path to browsers config |
| `-selenium-limit` | `10` | Max concurrent Selenium sessions |
| `-playwright-limit` | `10` | Max concurrent Playwright sessions |
| `-startup-timeout` | `30s` | Container startup deadline |
| `-idle-timeout` | `5m` | Session idle timeout before teardown |

---

## Running tests

Tests don't require Docker — all container interactions are mocked.

```bash
go test ./config/... ./protect/... ./session/... ./service/... ./proxy/... ./hub/...
```

With coverage:

```bash
go test -coverprofile=coverage.out ./config/... ./protect/... ./session/... ./service/... ./proxy/... ./hub/...
go tool cover -func=coverage.out
```

---

## Architecture

```
main.go          — flags, wiring, shellDockerClient (os/exec), graceful shutdown
hub/             — request router: Selenium vs Playwright vs VNC vs /sessions
config/          — browsers.json loader
session/         — Session struct + concurrent Map (RWMutex)
service/         — DockerClient interface, Starter/Manager, selenium/playwright starters
proxy/           — SeleniumHandler, PlaywrightHandler, VNCHandler, SessionsHandler
protect/         — semaphore queue (channel-based)
images/          — Dockerfiles for VNC-enabled browser images
```

**Key invariant**: no package imports the Docker SDK. `main.go` implements `service.DockerClient` via the Docker CLI, keeping the dependency tree small and tests Docker-free.

---

## Known limitations

- No WebDriver BiDi support (out of scope).
- Queue timeout is not independently configurable — it follows the client HTTP context.
- `reapIdleSessions` lives in `main` and has no direct unit test.
