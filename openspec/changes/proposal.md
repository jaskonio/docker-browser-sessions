# Change Proposal: docker-session

## 1. Intent

### What
Build a new Go service, **docker-session**, that exposes a single network endpoint and, on demand:
1. Detects whether an incoming connection is a **Selenium WebDriver** session (`POST /wd/hub/session`) or a **Playwright remote** session (`ws://hub:port/?version=X`).
2. Spawns the correct Docker container (aerokube browser image for Selenium, `mcr.microsoft.com/playwright:<ver>` running `run-server` for Playwright).
3. Proxies the live connection — HTTP for Selenium, full-duplex WebSocket for Playwright — to that container.
4. Tears the container down when the session ends (explicit DELETE, WS close, or idle timeout).

### Why
Teams running both Selenium and Playwright today need two separate hubs. A unified hub gives one endpoint, one container pool, one lifecycle policy. Selenoid is unmaintained — the moment is right to build the abstraction correctly from scratch.

### Success
- Selenium client (`RemoteWebDriver` at `http://hub:4444/wd/hub`) gets a session, drives a browser, container destroyed on quit.
- Playwright client (`chromium.connect('ws://hub:4444/?version=1.60.0')`) gets a browser, container destroyed on disconnect.
- Both share one session store and one Docker manager.
- Full test coverage written test-first (Strict TDD).

---

## 2. Scope

### In scope (MVP)
- Protocol detection: WebSocket upgrade vs plain HTTP WebDriver.
- **Selenium path**: `POST /wd/hub/session` → spawn container → reverse-proxy → `DELETE` destroys.
- **Playwright path**: WS connect → spawn `playwright run-server` container → pipe frames → close destroys.
- Container lifecycle: create, readiness probe, destroy, idle-timeout reaper.
- Session store: in-memory, protocol-tagged, concurrency-safe.
- Config: JSON file mapping browser/version → Docker image.
- Session limits: two separate queues (one per protocol) with configurable caps.
- Graceful shutdown: drain all containers on SIGTERM.

### Out of scope (MVP)
VNC, video recording, S3 upload, cluster routing, dashboard, AuthN/AuthZ, TLS, WebDriver BiDi.

---

## 3. Approach

### Protocol detection
Single `http.Server`. Top handler inspects `Connection: Upgrade` + `Upgrade: websocket` headers plus path prefix:
- WS upgrade + path NOT under `/wd/hub` → Playwright handler.
- Everything else → Selenium handler.

### Starter/Manager abstraction
`Manager.Find(protocol, name, version)` → `Starter` → `StartWithCancel()` returns `StartedService{URL, Protocol, Cancel}`. Two concrete implementations: `seleniumDocker` and `playwrightDocker`. Both embed a shared `dockerBase` and satisfy the same `Starter` interface.

### Proxying
- **Selenium**: `httputil.ReverseProxy` to the container.
- **Playwright**: `gorilla/websocket` upgrade on client side, dial container WS, two goroutines copying frames. Dumb pipe — no protocol parsing.

### Docker boundary
Narrow `DockerClient` interface (owned) wrapping the SDK — enables mock injection in tests without a running daemon.

### Session limits
Two `Queue` instances (channel-based semaphore, adapted from Selenoid) — one per protocol. Selenium saturation cannot block Playwright slots.

---

## 4. Risks

| Risk | Mitigation |
|------|------------|
| Playwright version/image mismatch | Exact-pin only; fail fast if version not in config |
| WS proxy goroutine leaks | Read/write deadlines + idle reaper; close propagation tested |
| Container ready-check races | Protocol-specific readiness probe before proxying |
| Docker SDK API drift | Narrow interface; pin version; integration-test in CI |

---

## 5. Alternatives Rejected

| Option | Why rejected |
|--------|-------------|
| Fork Selenoid | Unmaintained; HTTP-centric architecture resists first-class WS sessions |
| Two separate services | Defeats unified pool/quota goal; doubles operational surface |

---

## 6. Open Questions Resolved

- WebDriver BiDi: **out of MVP scope**
- Playwright version policy: **exact pin only**
- Playwright version signaling: **query param `?version=X`**
- Session cap: **separate queues per protocol**
