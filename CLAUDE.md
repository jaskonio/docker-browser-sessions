# docker-session — Claude Code Context

## What this is

A Go HTTP/WebSocket hub that routes browser automation sessions (Selenium WebDriver + Playwright remote) to ephemeral Docker containers. Each protocol has its own concurrency queue. No Docker SDK — all container lifecycle goes through the `docker` CLI via `os/exec`.

## Build

```bash
go build -o docker-session.exe .   # Windows
go build -o docker-session .       # Linux/macOS
```

Never run `go build ./...` — it fails with Go 1.26+ due to the `hub.go` / `hub/hub.go` filename collision in the root.

## Tests

```bash
go test ./config/... ./protect/... ./session/... ./service/... ./proxy/... ./hub/...
```

Tests don't need Docker. Run this before any commit. All packages are mocked at the `service.DockerClient` interface boundary.

## Package map

| Package | Role |
|---------|------|
| `main` | Flags, wiring, `shellDockerClient` (os/exec), idle reaper, graceful shutdown |
| `hub` | Routes incoming requests: WebSocket + no `/wd/hub` prefix → Playwright; `/wd/hub` → Selenium |
| `config` | Loads `browsers.json`, `FindBrowser()`, `FindPlaywright()` |
| `session` | `Session` struct + thread-safe `Map` (RWMutex) |
| `service` | `DockerClient` interface, `Starter`/`Manager` interfaces, selenium/playwright starters |
| `proxy` | `SeleniumHandler` (net/http ReverseProxy) + `PlaywrightHandler` (gorilla WebSocket pump) |
| `protect` | Channel-based semaphore queue (adapted from Selenoid) |

## Critical invariant

**No package may import `github.com/docker/docker`** (or any Docker SDK). `main.go` implements `service.DockerClient` using `exec.CommandContext`. This is intentional — it avoids a Go 1.26+ compile bug in the SDK and keeps all tests Docker-free.

## Key interfaces

- `service.DockerClient` — the only boundary between business logic and Docker. Mock this in tests.
- `service.Starter` — returned by `Manager.Find()`; starts a container and returns its address.
- `service.Manager` — resolves a `(protocol, name, version)` tuple to a `Starter`.

## Configuration

`browsers.json` at startup. Playwright requires exact version strings — no inference, no `latest`.

## Test patterns

- Mock `service.DockerClient` per test; inject via constructor.
- `protect.Queue` is real in tests (no mock needed — it's just a semaphore).
- WebSocket tests use `httptest.NewServer` + `gorilla/websocket`.
- Table-driven tests (`[]struct{ name, input, want }`) throughout.

## What NOT to do

- Don't add the Docker SDK as a dependency.
- Don't use `go build ./...` — use per-package paths.
- Don't add a `Dockerfile` to run the hub itself unless asked — the hub IS the Docker orchestrator.
