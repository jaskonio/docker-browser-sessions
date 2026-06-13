# docker-session

Unified browser automation hub. Speaks both **Selenium WebDriver** and **Playwright remote** — each protocol gets its own concurrency queue backed by ephemeral Docker containers.

```
Client (Selenium)   →  POST /wd/hub/session  →  docker create/start  →  ReverseProxy
Client (Playwright) →  ws://:4444/?version=X  →  docker create/start  →  WebSocket pump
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

```bash
go build -o docker-session .          # Linux/macOS
go build -o docker-session.exe .      # Windows

./docker-session -config browsers.json
```

The hub listens on `:4444` by default.

---

## Configuration

`browsers.json` declares which Docker images to use per browser/version:

```json
{
  "browsers": {
    "chrome": {
      "default": "120.0",
      "versions": {
        "120.0": { "image": "selenoid/chrome:120.0", "port": "4444" }
      }
    }
  },
  "playwright": {
    "1.60.0": {
      "image": "mcr.microsoft.com/playwright:v1.60.0-noble",
      "command": ["npx", "playwright@1.60.0", "run-server", "--port", "3000", "--host", "0.0.0.0"],
      "port": "3000"
    }
  }
}
```

Playwright requires an **exact** version match — no `latest`, no inference.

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

## Usage

### Selenium (any language)

Point your WebDriver client at `http://localhost:4444/wd/hub`:

```python
driver = webdriver.Remote(
    command_executor="http://localhost:4444/wd/hub",
    options=webdriver.ChromeOptions()
)
```

### Playwright

Connect via WebSocket with the exact version as query param:

```typescript
const browser = await chromium.connect('ws://localhost:4444/?version=1.60.0');
```

See [`examples/typescript/`](examples/typescript/) for runnable examples.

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
hub/             — request router: Selenium vs Playwright dispatch
config/          — browsers.json loader
session/         — Session struct + concurrent Map (RWMutex)
service/         — DockerClient interface, Starter/Manager, selenium/playwright starters
proxy/           — SeleniumHandler (ReverseProxy) + PlaywrightHandler (WebSocket pump)
protect/         — semaphore queue (channel-based)
```

**Key invariant**: no package imports the Docker SDK. `main.go` implements `service.DockerClient` via the Docker CLI, keeping the dependency tree small and tests Docker-free.

---

## Known limitations

- No WebDriver BiDi support (out of scope).
- Queue timeout is not independently configurable — it follows the client HTTP context.
- `reapIdleSessions` lives in `main` and has no direct unit test.
