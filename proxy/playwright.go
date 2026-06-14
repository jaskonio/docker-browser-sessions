package proxy

import (
	"errors"
	"log"
	"math/rand"
	"net/http"
	"net/url"
	"strings"
	"sync"
	"time"

	"github.com/docker-navigator/docker-session/protect"
	"github.com/docker-navigator/docker-session/service"
	"github.com/docker-navigator/docker-session/session"
	"github.com/google/uuid"
	"github.com/gorilla/websocket"
)

var upgrader = websocket.Upgrader{
	// Allow non-browser clients (CLI tools, test harnesses) that omit Origin.
	// For browser clients, verify that the request origin matches the server host.
	CheckOrigin: func(r *http.Request) bool {
		origin := r.Header.Get("Origin")
		if origin == "" {
			return true
		}
		u, err := url.Parse(origin)
		if err != nil {
			return false
		}
		return u.Host == r.Host
	},
}

// NewPlaywrightHandler returns a handler that manages the full Playwright WS session lifecycle.
func NewPlaywrightHandler(sessions *session.Map, queue *protect.Queue, manager service.Manager) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		version := r.URL.Query().Get("version")
		log.Printf("[playwright] new connection request version=%s remote=%s", version, r.RemoteAddr)

		queue.Protect(func(w http.ResponseWriter, r *http.Request) {
			starter, ok := manager.Find(session.ProtocolPlaywright, "playwright", version, 0)
			if !ok {
				log.Printf("[playwright] version %q not in config", version)
				queue.Drop()
				conn, err := upgrader.Upgrade(w, r, nil)
				if err != nil {
					http.Error(w, "playwright version not in config", http.StatusBadRequest)
					return
				}
				_ = conn.WriteMessage(websocket.CloseMessage,
					websocket.FormatCloseMessage(websocket.CloseNormalClosure, "version not configured: "+version))
				conn.Close()
				return
			}

			svc, err := starter.StartWithCancel(r.Context())
			if err != nil {
				log.Printf("[playwright] start failed: %v", err)
				queue.Drop()
				http.Error(w, err.Error(), http.StatusInternalServerError)
				return
			}
			queue.Create()
			log.Printf("[playwright] container ready at %s", svc.URL)

			clientConn, err := upgrader.Upgrade(w, r, nil)
			if err != nil {
				log.Printf("[playwright] upgrade client WS failed: %v", err)
				svc.Cancel()
				queue.Release()
				return
			}
			log.Printf("[playwright] client WS upgraded, forwarding headers to container")

			// Forward client headers (especially x-playwright-browser) to the container.
			// The Playwright run-server uses x-playwright-browser to know which browser type
			// to prepare in its initial response. Without it the client gets an empty object.
			containerConn, err := dialContainerWS(svc.URL.String(), forwardHeaders(r.Header), 3)
			if err != nil {
				log.Printf("[playwright] dial container %s failed after retries: %v", svc.URL, err)
				_ = clientConn.WriteMessage(websocket.CloseMessage,
					websocket.FormatCloseMessage(websocket.CloseInternalServerErr, "container unreachable"))
				clientConn.Close()
				svc.Cancel()
				queue.Release()
				return
			}
			log.Printf("[playwright] proxying client ↔ container %s", svc.URL)

			sid := uuid.New().String()
			var once sync.Once
			var cancelOnce sync.Once

			sess := &session.Session{
				Protocol:    session.ProtocolPlaywright,
				URL:         svc.URL,
				ContainerID: svc.ContainerID,
				VNCAddr:     svc.VNCAddr,
				Name:        sessionName(r, svc.ContainerID),
				Group:       sessionGroup(r),
				Cancel: func() {
					cancelOnce.Do(func() {
						svc.Cancel()
						queue.Release()
						sessions.Remove(sid)
					})
				},
			}
			sess.SetLastActivity(time.Now())
			sessions.Put(sid, sess)

			teardown := func() {
				once.Do(func() {
					clientConn.Close()
					containerConn.Close()
					log.Printf("[playwright] session %s torn down", sid[:8])
					if s, ok := sessions.Get(sid); ok {
						s.Cancel()
					}
				})
			}

			// Client → Container
			go func() {
				defer teardown()
				for {
					mt, msg, err := clientConn.ReadMessage()
					if err != nil {
						return
					}
					if err := containerConn.WriteMessage(mt, msg); err != nil {
						return
					}
					sessions.UpdateActivity(sid)
				}
			}()

			// Container → Client
			go func() {
				defer teardown()
				for {
					mt, msg, err := containerConn.ReadMessage()
					if err != nil {
						return
					}
					if err := clientConn.WriteMessage(mt, msg); err != nil {
						return
					}
					sessions.UpdateActivity(sid)
				}
			}()
		})(w, r)
	})
}

// skipHeaders is the set of WebSocket handshake headers that must not be
// forwarded to the container — gorilla/websocket adds them automatically.
// Defined at package level to avoid reallocating the map on every connection.
var skipHeaders = map[string]struct{}{
	"upgrade": {}, "connection": {}, "host": {}, "origin": {},
	"sec-websocket-key": {}, "sec-websocket-version": {},
	"sec-websocket-extensions": {}, "sec-websocket-protocol": {},
}

// forwardHeaders copies client headers to forward to the container WebSocket,
// excluding the standard WebSocket handshake headers that gorilla adds automatically.
func forwardHeaders(h http.Header) http.Header {
	fwd := make(http.Header, len(h))
	for k, v := range h {
		if _, blocked := skipHeaders[strings.ToLower(k)]; !blocked {
			fwd[k] = v
		}
	}
	return fwd
}

// Overrideable for testing to avoid real waits in retry-loop tests.
var timeSleep = time.Sleep

// dialContainerWS attempts a WebSocket dial up to maxAttempts times, forwarding headers.
// Between retries it applies exponential backoff with jitter (200ms base, 3s cap).
func dialContainerWS(url string, headers http.Header, maxAttempts int) (*websocket.Conn, error) {
	if maxAttempts <= 0 {
		return nil, errors.New("dialContainerWS: maxAttempts must be > 0")
	}
	baseDelay := 200 * time.Millisecond
	maxDelay := 3 * time.Second
	var lastErr error
	for i := 0; i < maxAttempts; i++ {
		if i > 0 {
			delay := jitteredDelay(i-1, baseDelay, maxDelay)
			log.Printf("[playwright] dial retry %d/%d to %s (wait=%s)", i+1, maxAttempts, url, delay)
			timeSleep(delay)
		}
		conn, _, err := websocket.DefaultDialer.Dial(url, headers)
		if err == nil {
			return conn, nil
		}
		lastErr = err
	}
	return nil, lastErr
}

// jitteredDelay returns an exponential backoff duration with random jitter.
// attempt is 0-based: the first retry gets base, the second gets 2*base, etc.
// Each delay is multiplied by a random factor in [0.5, 1.0) and capped at max.
func jitteredDelay(attempt int, base, max time.Duration) time.Duration {
	d := base
	for i := 0; i < attempt; i++ {
		d *= 2
		if d >= max {
			d = max
			break
		}
	}
	if d > max {
		d = max
	}
	if d <= 0 {
		d = base
	}
	jitter := time.Duration(float64(d) * (0.5 + rand.Float64()*0.5))
	if jitter < time.Millisecond {
		jitter = time.Millisecond
	}
	return jitter
}
