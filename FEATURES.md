# Features

## Done

### Routing & Hub
- [x] Single binary hub on `:4444` — routes Selenium, Playwright, VNC, and `/sessions` from one port
- [x] Protocol detection: WebSocket + `/session/{id}/vnc` → VNC; WebSocket + non-`/wd/hub` path → Playwright; `/wd/hub/**` → Selenium; `/sessions` → session list

### Selenium WebDriver
- [x] `POST /wd/hub/session` — starts a Docker container, waits for readiness, proxies the WebDriver response
- [x] `* /wd/hub/session/{id}/**` — reverse-proxies all subsequent WebDriver commands directly to the container
- [x] `DELETE /wd/hub/session/{id}` — proxies the delete, then stops and removes the container
- [x] Configurable concurrency limit (`-selenium-limit`, default 10) via channel-based semaphore queue

### Playwright Remote
- [x] `GET ws://:4444/?version=X` — starts a container running `playwright run-server`, proxies the bidirectional WebSocket
- [x] Header forwarding from client to container (`x-playwright-launch-options`, `x-playwright-browser`, etc.)
- [x] `headless: false` support via `x-playwright-launch-options` header — required to render the browser on the Xvfb display for VNC visibility
- [x] Configurable concurrency limit (`-playwright-limit`, default 10)

### VNC Live View
- [x] `GET ws://:4444/session/{id}/vnc` — WebSocket → raw TCP pump (RFB protocol), noVNC-compatible
- [x] Works for both Selenium and Playwright sessions (whenever `vnc_port` is set in `browsers.json`)
- [x] Correct error codes: 404 if session not found, 409 if VNC not configured, WebSocket close 1011 if TCP unreachable

### Session Management
- [x] Thread-safe session map (`session.Map`, RWMutex)
- [x] `GET /sessions` — lists all active sessions (id, protocol, containerId, vncAddr, lastActivity) as JSON
- [x] Idle reaper — scans every 30 s, cancels sessions idle longer than `-idle-timeout` (default 5 m)
- [x] Graceful shutdown — all active sessions cancelled concurrently on SIGTERM/SIGINT (max 12 s), then HTTP server drains (max 3 s)

### Docker Integration
- [x] No Docker SDK — all container lifecycle via `docker` CLI (`os/exec`); compiles with Go 1.22+, tests run without a daemon
- [x] `docker create`, `start`, `stop`, `rm -f`, `inspect`, `pull`
- [x] Port binding discovery via `docker inspect --format '{{json .NetworkSettings.Ports}}'`
- [x] Startup readiness probes: HTTP poll for Selenium (`/wd/hub/status`), WebSocket dial for Playwright

### Configuration
- [x] `browsers.json` — Selenium browsers (name → default version + image/port per version) and Playwright versions (image + command + port)
- [x] Optional `vnc_port` per version — omitting it disables VNC for that entry
- [x] `command: []` for images with their own entrypoint (e.g. `playwright-vnc`)

### VNC-Enabled Playwright Image (`images/playwright-vnc/`)
- [x] Dockerfile: Microsoft Playwright base + Xvfb + Fluxbox + x11vnc + wmctrl
- [x] Entrypoint: `xvfb-run` → `wmctrl -m` readiness loop (waits for Fluxbox, not just Xvfb) → x11vnc → `playwright run-server`
- [x] Exposes ports 3000 (Playwright) and 5900 (VNC)

### Hub Docker Image (`Dockerfile` + `docker-compose.yml`)
- [x] Multi-stage build: `golang:1.25-alpine` builder → `docker:27-cli` runtime
- [x] Runtime image includes Docker CLI so the hub can shell out to `docker` commands
- [x] `/var/run/docker.sock` mounted via compose — hub manages host browser containers
- [x] `browsers.json` mounted as read-only volume — editable without rebuilding the hub image

### Tests
- [x] `config` — `Load`, `FindBrowser`, `FindPlaywright`, default version resolution
- [x] `protect` — queue capacity, concurrent access, Drop/Release/Create state transitions
- [x] `service` — Selenium and Playwright starters with mocked `DockerClient`
- [x] `proxy/selenium` — reverse proxy routing and session lifecycle
- [x] `proxy/playwright` — WebSocket pump, header forwarding
- [x] `proxy/vnc` — bidirectional TCP pump, 404/409/1011 error paths, invalid path parsing, multi-frame relay
- [x] `hub` — routing decisions for all four handler types

---

## Not Implemented

- [ ] **Queue status endpoint** — expose pending/used/queued counts per protocol (useful for a UI dashboard)
- [ ] **Selenium VNC** — `browsers.json` includes `120.0-vnc` (Selenoid VNC image) but the end-to-end flow has not been validated
- [ ] **Selenoid UI compatibility** — `selenoid-ui/docker-compose.yml` exists as a reference but docker-session does not implement the Selenoid `/status` JSON schema that Selenoid UI polls
- [ ] **Auto image pull** — if the image is not present locally the container create fails; no automatic `docker pull` on first use
- [ ] **WebDriver BiDi** — out of scope
- [ ] **Authentication** — no API key or bearer token protection on any endpoint
- [ ] **Queue timeout** — the session waits as long as the client's HTTP context is alive; there is no independent max-wait setting
- [ ] **Per-session resource limits** — no CPU/memory constraints passed to `docker create`
