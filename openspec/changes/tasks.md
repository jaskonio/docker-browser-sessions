# Tasks: docker-session

> Strict TDD Mode active — RED → GREEN for every component.

## Phase 1: Foundation

- [x] 1.1 Create `docker-session/` directory + `go mod init github.com/docker-navigator/docker-session` — added deps: `docker/docker`, `gorilla/websocket`, `google/uuid`, `stretchr/testify`
- [x] 1.2 Create `session/session.go` — `Protocol` type (`selenium`|`playwright`), `Session` struct (Protocol, Cancel, ContainerID, LastActivity), `Map` with Get/Put/Remove/Each/Len
- [x] 1.3 Create `service/docker_client.go` — owned `DockerClient` interface with own wrapper types (no SDK dependency in tests)
- [x] 1.4 Create `service/service.go` — `Starter` interface, `Manager` interface, `StartedService` struct (URL `*url.URL`, Protocol, Cancel `func()`)
- [x] 1.5 Create `protect/queue.go` — channel-based semaphore adapted from Selenoid; `New(size int) *Queue`; methods: `Protect(http.HandlerFunc)`, `Create()`, `Release()`, `Drop()`

## Phase 2: Config + Queue (TDD)

- [x] 2.1 [RED] `config/config_test.go` — 8 tests: Load valid/malformed/missing; FindBrowser exact/unknown; FindPlaywright exact/unknown
- [x] 2.2 [GREEN] Create `config/config.go` — `BrowserVersion`, `PlaywrightVersion`, `BrowserEntry`, `Config` structs; `Load()`; `FindBrowser()`; `FindPlaywright()` exact-match only
- [x] 2.3 [RED] `protect/queue_test.go` — 3 tests: acquire+release; at-capacity blocks; two queues are independent
- [x] 2.4 [GREEN] Queue passed all tests as-is (no fixes needed)

## Phase 3: Protocol Router (TDD)

- [x] 3.1 [RED] `hub/hub_test.go` — 4 tests: WS→playwright; HTTP /wd/hub→selenium; unknown path→404; WS on /wd/hub→selenium
- [x] 3.2 [GREEN] Create `hub/hub.go` — `Hub` struct in own package; `ServeHTTP`; `isWebSocketUpgrade()`

## Phase 4: Starters (TDD)

- [x] 4.1 [RED] `service/selenium_test.go` — mock `DockerClient`; assert correct image; assert Cancel stops+removes
- [x] 4.2 [GREEN] Create `service/selenium.go` — `seleniumDocker` implementing `Starter`; `waitHTTP` readiness probe
- [x] 4.3 [RED] `service/playwright_test.go` — assert exact image tag; assert command injected verbatim; assert Cancel stops+removes
- [x] 4.4 [GREEN] Create `service/playwright.go` — `playwrightDocker` implementing `Starter`; `waitTCP` readiness probe; WS URL scheme

## Phase 5: Proxy Handlers (TDD)

- [x] 5.1 [RED] `proxy/selenium_test.go` — session stored after create; DELETE removes+cancels; unknown browser→400
- [x] 5.2 [GREEN] Create `proxy/selenium.go` — `NewSeleniumHandler`; queue; reverse proxy; session ID extraction; DELETE teardown
- [x] 5.3 [RED] `proxy/playwright_test.go` — frames pass both directions; client close cancels; unknown version closes WS
- [x] 5.4 [GREEN] Create `proxy/playwright.go` — `NewPlaywrightHandler`; gorilla upgrade; 2 goroutines; teardown on either side close

## Phase 6: Wiring + Config Example

- [x] 6.1 Create `main.go` — flags; two `Queue` instances; `configManager` implementing `service.Manager`; `realDockerClient` adapting SDK to `service.DockerClient`; SIGTERM drain
- [x] 6.2 Create `browsers.json` — Chrome 120.0 (Selenium) + Playwright 1.60.0 (`mcr.microsoft.com/playwright:v1.60.0-noble`)

## Notes

- `docker/docker` SDK (`+incompatible`) does not compile with Go 1.26.2 (`errors.Is/As` undefined — internal package shadow).
  `service.DockerClient` interface uses owned types (no SDK imports). The real adapter lives only in `main.go`.
  **Unit tests run without Docker**: `go test ./config/... ./protect/... ./session/... ./service/... ./proxy/... ./hub/...`
  **Binary build** requires a Go 1.22 toolchain or a compatible Docker SDK. Track: https://github.com/docker/docker/issues
