package proxy

import (
	"bytes"
	"encoding/json"
	"io"
	"log"
	"net/http"
	"net/http/httputil"
	"net/url"
	"strings"
	"time"

	"github.com/docker-navigator/docker-session/protect"
	"github.com/docker-navigator/docker-session/service"
	"github.com/docker-navigator/docker-session/session"
)

// NewSeleniumHandler returns a handler that manages the full Selenium session lifecycle.
func NewSeleniumHandler(sessions *session.Map, queue *protect.Queue, manager service.Manager) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		// Route existing sessions without touching the queue
		if sid := extractSessionID(r.URL.Path); sid != "" {
			if sess, ok := sessions.Get(sid); ok {
				if r.Method == http.MethodDelete {
					serveWithCachedProxy(w, r, sess)
					sess.Cancel()
					sessions.Remove(sid)
					return
				}
				sessions.UpdateActivity(sid)
				serveWithCachedProxy(w, r, sess)
				return
			}
		}

		// New session — go through the queue
		queue.Protect(func(w http.ResponseWriter, r *http.Request) {
			starter, ok := manager.Find(session.ProtocolSelenium, "", "", 0)
			if !ok {
				queue.Drop()
				http.Error(w, "no matching browser in config", http.StatusBadRequest)
				return
			}

			svc, err := starter.StartWithCancel(r.Context())
			if err != nil {
				queue.Drop()
				http.Error(w, err.Error(), http.StatusInternalServerError)
				return
			}
			queue.Create()

			// Capture the response to extract the session ID
			rec := &responseRecorder{ResponseWriter: w, buf: &bytes.Buffer{}}
			proxyRequest(rec, r, svc.URL)

			sid := extractSessionIDFromBody(rec.buf.Bytes())
			if sid == "" {
				log.Printf("[selenium] could not extract session ID from response")
				svc.Cancel()
				queue.Release()
				return
			}

			cachedProxy := httputil.NewSingleHostReverseProxy(svc.URL)
			sess := &session.Session{
				Protocol:    session.ProtocolSelenium,
				URL:         svc.URL,
				ContainerID: svc.ContainerID,
				Cancel:      func() { svc.Cancel(); queue.Release() },
				VNCAddr:     svc.VNCAddr,
				Name:        sessionName(r, svc.ContainerID),
				Group:       sessionGroup(r),
				Proxy:       cachedProxy,
			}
			sess.SetLastActivity(time.Now())
			sessions.Put(sid, sess)
		})(w, r)
	})
}

func extractSessionID(path string) string {
	// /wd/hub/session/{id}/...  or  /wd/hub/session/{id}
	const prefix = "/wd/hub/session/"
	if !strings.HasPrefix(path, prefix) {
		return ""
	}
	rest := path[len(prefix):]
	if rest == "" {
		return ""
	}
	if i := strings.IndexByte(rest, '/'); i > 0 {
		return rest[:i]
	}
	return rest
}

func extractSessionIDFromBody(body []byte) string {
	var resp struct {
		SessionID string `json:"sessionId"`
	}
	if err := json.Unmarshal(body, &resp); err != nil {
		return ""
	}
	return resp.SessionID
}

// serveWithCachedProxy uses the pre-built ReverseProxy stored on the session,
// avoiding a new allocation (and new transport) on every Selenium command.
func serveWithCachedProxy(w http.ResponseWriter, r *http.Request, sess *session.Session) {
	r.URL.Host = sess.URL.Host
	r.URL.Scheme = sess.URL.Scheme
	r.Host = sess.URL.Host
	sess.Proxy.ServeHTTP(w, r)
}

func proxyRequest(w http.ResponseWriter, r *http.Request, target *url.URL) {
	proxy := httputil.NewSingleHostReverseProxy(target)
	r.URL.Host = target.Host
	r.URL.Scheme = target.Scheme
	r.Host = target.Host
	proxy.ServeHTTP(w, r)
}

// responseRecorder captures the response body while still writing to the real ResponseWriter.
type responseRecorder struct {
	http.ResponseWriter
	buf  *bytes.Buffer
	code int
}

func (r *responseRecorder) WriteHeader(code int) {
	r.code = code
	r.ResponseWriter.WriteHeader(code)
}

func (r *responseRecorder) Write(b []byte) (int, error) {
	r.buf.Write(b)
	return r.ResponseWriter.Write(b)
}

// Ensure responseRecorder satisfies http.Flusher if the underlying writer does.
func (r *responseRecorder) Flush() {
	if f, ok := r.ResponseWriter.(http.Flusher); ok {
		f.Flush()
	}
}

// readAll is unused but kept for clarity.
var _ io.Writer = (*responseRecorder)(nil)
