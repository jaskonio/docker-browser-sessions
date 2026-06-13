# docker-session — Specifications

## Domain: Protocol Router

### Requirement: Detect Incoming Protocol

The hub MUST inspect each incoming request and route to the correct handler before any session is created.
WebDriver BiDi is explicitly out of MVP scope.

#### Scenario: Playwright WebSocket request
- GIVEN a client sends an HTTP request with `Connection: Upgrade` + `Upgrade: websocket` on a path NOT under `/wd/hub`
- WHEN the request reaches the hub
- THEN the hub MUST route it to the Playwright session handler

#### Scenario: Selenium WebDriver request
- GIVEN a client sends `POST /wd/hub/session` without WebSocket upgrade headers
- WHEN the request reaches the hub
- THEN the hub MUST route it to the Selenium session handler

#### Scenario: Unknown path
- GIVEN any request to an unrecognized path
- WHEN the request reaches the hub
- THEN the hub MUST respond HTTP 404

---

## Domain: Selenium Session

### Requirement: Create and Proxy Selenium Session

The hub MUST start a Docker container and proxy the WebDriver session end-to-end.

#### Scenario: Successful session creation
- GIVEN a valid `POST /wd/hub/session` with a capabilities body
- WHEN the hub receives the request
- THEN it MUST start the mapped browser container, wait for its WebDriver endpoint to be ready, proxy the request, and store the session ID → container mapping

#### Scenario: Teardown on DELETE
- GIVEN an active Selenium session `{sid}`
- WHEN the client sends `DELETE /wd/hub/session/{sid}`
- THEN the hub MUST proxy the DELETE, destroy the container, and remove the session from the store

#### Scenario: Unknown capability
- GIVEN a `POST /wd/hub/session` for a browser/version not in config
- WHEN the hub processes the request
- THEN it MUST respond HTTP 400 with a descriptive error before pulling any image

---

## Domain: Playwright Session

### Requirement: Create and Proxy Playwright Session

The hub MUST accept a WebSocket connection and proxy it bidirectionally to a `playwright run-server` container.

#### Scenario: Successful WS session
- GIVEN a client connects via `ws://hub:port/?version=1.60.0`
- WHEN the upgrade is accepted
- THEN the hub MUST start `mcr.microsoft.com/playwright:<exact-version>` running `run-server`, wait until its WS port is reachable, and pipe all frames bidirectionally

#### Scenario: Teardown on WS close
- GIVEN an active Playwright session
- WHEN either side closes the WebSocket
- THEN the hub MUST close the other side and destroy the container

#### Scenario: Version not configured
- GIVEN a client requests a Playwright version absent from config
- WHEN the hub attempts to start a container
- THEN it MUST close the WebSocket with a descriptive error and NOT start any container

### Requirement: Exact Version Pin

The hub MUST use exact version matching for Playwright container images — no ranges, no `latest`.

#### Scenario: Exact version matched
- GIVEN config maps `playwright@1.60.0` → `mcr.microsoft.com/playwright:v1.60.0-noble`
- WHEN a client requests `?version=1.60.0`
- THEN the hub MUST use exactly that image tag

#### Scenario: Unrecognized version rejected
- GIVEN no config entry for a requested version
- WHEN the hub processes the request
- THEN it MUST reject with a descriptive error without attempting to pull an alternative image

---

## Domain: Container Lifecycle

### Requirement: Readiness Probe Before Proxying

The hub MUST verify a container is ready before proxying any traffic to it.

#### Scenario: Ready timeout exceeded
- GIVEN a container is started
- WHEN it does not become ready within the configured startup timeout
- THEN the hub MUST destroy the container and return an error to the client

### Requirement: Idle Timeout Reaper

The hub MUST destroy containers for sessions that exceed the configured idle timeout.

#### Scenario: Idle session reaped
- GIVEN a session with no traffic for longer than `idle_timeout`
- WHEN the background reaper runs
- THEN the hub MUST close the session and destroy the container

---

## Domain: Configuration

### Requirement: Browser and Version Mapping

The hub MUST load a config file mapping protocol/browser/version → Docker image and startup parameters.

#### Scenario: Valid config at startup
- GIVEN a well-formed config file on disk
- WHEN the hub starts
- THEN it MUST load all mappings and make them available for session routing

#### Scenario: Missing entry fails fast
- GIVEN a session request for an unmapped browser/version
- WHEN the hub processes it
- THEN it MUST fail immediately with a descriptive error before any image pull

---

## Domain: Session Limits

### Requirement: Per-Protocol Session Cap

The hub MUST enforce separate configurable caps for Selenium and Playwright sessions.

#### Scenario: Protocol at capacity — request queued
- GIVEN one protocol's queue is at its cap
- WHEN a new session request arrives for that protocol
- THEN the hub MUST queue the request until a slot opens or queue timeout is exceeded

#### Scenario: Full protocol does not block the other
- GIVEN the Selenium queue is at capacity
- WHEN a Playwright session request arrives
- THEN the hub MUST process it normally without waiting for a Selenium slot

#### Scenario: Queue timeout exceeded
- GIVEN the queue is at capacity and no slot opens within `queue_timeout`
- WHEN the waiting request times out
- THEN the hub MUST return an error to the client without starting a container
