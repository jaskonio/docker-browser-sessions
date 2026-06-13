# Design: docker-session

## Technical Approach

New Go 1.22 service. Single HTTP server inspects each incoming request at the front door: WebSocket upgrade without `/wd/hub` prefix → Playwright handler; everything else → Selenium handler. Each handler acquires a slot from a protocol-specific queue, delegates to a `Starter` that spawns a Docker container, waits for readiness, then proxies the live connection. On session end the container is destroyed and the slot released.

---

## Architecture Decisions

| Decision | Choice | Rejected | Rationale |
|----------|--------|----------|-----------|
| Docker client boundary | Narrow `DockerClient` interface (owned) | Raw `*client.Client` | Mock injection in tests without a running daemon |
| WS library | `gorilla/websocket` | `golang.org/x/net/websocket` | Actively maintained; cleaner bidirectional API |
| Playwright version signaling | Query param `?version=1.60.0` | Custom header | Survives most WS client implementations transparently |
| Session ID (Playwright) | Hub-generated `uuid.New()` | Extract from protocol | Playwright's WS protocol has no session-ID concept |
| Config format | Single JSON file: `browsers` + `playwright` keys | Separate files | One file, one reload; familiar to Selenoid users |
| Session caps | Two separate `Queue` instances | Single global queue | Selenium saturation cannot block Playwright slots |

---

## Data Flow

```
── Selenium ────────────────────────────────────────────────────
Client  POST /wd/hub/session
  │
  ▼
Hub.ServeHTTP ──(no WS upgrade)──▶ SeleniumHandler
                                        │
                                  seleniumQueue.Acquire()
                                        │
                                  Manager.Find(caps)
                                        │
                                  seleniumDocker.StartWithCancel()
                                    docker create+start
                                    wait: HTTP HEAD /wd/hub/status
                                        │
                                  ReverseProxy ──▶ container
                                  extract session ID
                                  sessions.Put(id, Session)
                                        │
                                  return session ──▶ Client

── Playwright ──────────────────────────────────────────────────
Client  ws://hub:port/?version=1.60.0
  │
  ▼
Hub.ServeHTTP ──(WS upgrade)──▶ PlaywrightHandler
                                        │
                                  playwrightQueue.Acquire()
                                        │
                                  Manager.Find("playwright", version)
                                        │
                                  playwrightDocker.StartWithCancel()
                                    docker create+start (run-server)
                                    wait: TCP dial → WS handshake
                                        │
                                  gorilla upgrade client WS
                                  dial container WS
                                  sessions.Put(uuid, Session)
                                        │
                                  2 goroutines pump frames
                                  on close ──▶ Cancel() + Remove(uuid)
```

---

## File Structure

```
docker-session/
├── main.go                     # Flags, HTTP server, graceful shutdown
├── hub.go                      # Hub struct, ServeHTTP, isWebSocketUpgrade()
├── go.mod                      # module github.com/{user}/docker-session
├── config/
│   └── config.go               # BrowserVersion, PlaywrightVersion, Config, Load(), Find()
├── session/
│   └── session.go              # Protocol type, Session struct, Map (Get/Put/Remove/Each)
├── service/
│   ├── service.go              # Starter interface, Manager interface, StartedService
│   ├── docker_client.go        # DockerClient interface
│   ├── selenium.go             # seleniumDocker: StartWithCancel + waitHTTP
│   └── playwright.go           # playwrightDocker: StartWithCancel + waitWS
├── proxy/
│   ├── selenium.go             # SeleniumHandler: queue → start → ReverseProxy → store
│   └── playwright.go           # PlaywrightHandler: queue → start → WS pipe → teardown
└── protect/
    └── queue.go                # Channel-based semaphore (adapted from Selenoid)
```

---

## Interfaces / Contracts

```go
// service/service.go
type Protocol string
const (
    ProtocolSelenium   Protocol = "selenium"
    ProtocolPlaywright Protocol = "playwright"
)

type StartedService struct {
    URL      *url.URL
    Protocol Protocol
    Cancel   func()
}

type Starter interface {
    StartWithCancel() (*StartedService, error)
}

type Manager interface {
    Find(protocol Protocol, name, version string, requestID uint64) (Starter, bool)
}

// service/docker_client.go
type DockerClient interface {
    ContainerCreate(ctx, cfg, hostCfg, netCfg, name) (container.CreateResponse, error)
    ContainerStart(ctx, id string, opts container.StartOptions) error
    ContainerStop(ctx, id string, opts container.StopOptions) error
    ContainerRemove(ctx, id string, opts container.RemoveOptions) error
    ImagePull(ctx, ref string, opts image.PullOptions) (io.ReadCloser, error)
}
```

---

## Config Schema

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
    "default": "1.60.0",
    "versions": {
      "1.60.0": {
        "image": "mcr.microsoft.com/playwright:v1.60.0-noble",
        "command": ["npx", "playwright@1.60.0", "run-server", "--port", "3000", "--host", "0.0.0.0"],
        "port": "3000"
      }
    }
  }
}
```

---

## Testing Strategy

| Layer | What | Approach |
|-------|------|----------|
| Unit | Protocol router | Table-driven: request shapes → expected handler |
| Unit | `seleniumDocker`, `playwrightDocker` | Mock `DockerClient`; assert container config |
| Unit | Queue | Acquire/release/timeout/cross-protocol isolation |
| Unit | Config loader | Valid + malformed JSON; missing version |
| Integration | Selenium handler | `httptest.NewServer` as fake container |
| Integration | Playwright WS proxy | `httptest` WS server; assert frame passthrough + teardown |

---

## Open Questions

- [x] Playwright version via `?version=X` query param — confirmed
- [x] Separate queue caps per protocol — confirmed
