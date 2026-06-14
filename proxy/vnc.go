package proxy

import (
	"io"
	"log"
	"net"
	"net/http"
	"strings"
	"sync"
	"time"

	"github.com/docker-navigator/docker-session/session"
	"github.com/gorilla/websocket"
)

// vncUpgrader does not enforce Origin — VNC sessions are already gated by a
// valid session ID and VNCAddr, so CSRF protection via origin check is
// redundant. The shared playwright upgrader IS strict because it controls
// container creation (a higher-privilege action). Browser clients connecting
// through a reverse proxy send an Origin that differs from r.Host; rejecting
// them here would block all UI-driven VNC connections.
var vncUpgrader = websocket.Upgrader{
	CheckOrigin: func(r *http.Request) bool { return true },
}

// vncBufPool pools 32 KiB TCP read buffers so they are reused across VNC
// connections instead of allocating per connection.
var vncBufPool = sync.Pool{
	New: func() any { return make([]byte, 32*1024) },
}

// NewVNCHandler returns a handler that proxies WebSocket → raw TCP to the container VNC port.
// Route: GET /session/{id}/vnc (WebSocket upgrade required).
func NewVNCHandler(sessions *session.Map) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		id := vncSessionID(r.URL.Path)
		if id == "" {
			http.NotFound(w, r)
			return
		}

		sess, ok := sessions.Get(id)
		if !ok {
			http.Error(w, "session not found", http.StatusNotFound)
			return
		}
		if sess.VNCAddr == "" {
			http.Error(w, "VNC not configured for this session", http.StatusConflict)
			return
		}

		clientConn, err := vncUpgrader.Upgrade(w, r, nil)
		if err != nil {
			log.Printf("[vnc] WS upgrade failed for session %s: %v", id[:8], err)
			return
		}

		tcpConn, err := net.Dial("tcp", sess.VNCAddr)
		if err != nil {
			log.Printf("[vnc] dial %s failed for session %s: %v", sess.VNCAddr, id[:8], err)
			// Write close frame before closing so the client gets the real error code (1011).
			_ = clientConn.WriteMessage(websocket.CloseMessage,
				websocket.FormatCloseMessage(websocket.CloseInternalServerErr, "VNC unreachable"))
			clientConn.Close()
			return
		}
		log.Printf("[vnc] proxying session %s ↔ %s", id[:8], sess.VNCAddr)

		done := make(chan struct{})
		var once sync.Once

		// teardown closes done (unblocking the handler) then sets short deadlines
		// to force the other pump goroutine to exit. sync.Once ensures it runs
		// exactly once regardless of which goroutine exits first.
		teardown := func() {
			once.Do(func() {
				close(done)
				deadline := time.Now().Add(100 * time.Millisecond)
				_ = clientConn.SetReadDeadline(deadline)
				_ = tcpConn.SetDeadline(deadline)
				clientConn.Close()
				tcpConn.Close()
			})
		}
		defer teardown()

		// WebSocket → TCP
		go func() {
			defer teardown()
			for {
				_, msg, err := clientConn.ReadMessage()
				if err != nil {
					return
				}
				if _, err := tcpConn.Write(msg); err != nil {
					return
				}
			}
		}()

		// TCP → WebSocket
		// This goroutine is the sole writer to clientConn. When the VNC server side
		// drops (container stops), it sends a clean WebSocket close frame before
		// tearing down so noVNC sees clean:true ("session closed") not clean:false
		// ("connection lost unexpectedly").
		// The TCP read buffer is pooled to avoid allocating 32 KiB per connection.
		go func() {
			defer teardown()
			buf := vncBufPool.Get().([]byte)
			defer vncBufPool.Put(buf)
			for {
				n, err := tcpConn.Read(buf)
				if n > 0 {
					if err2 := clientConn.WriteMessage(websocket.BinaryMessage, buf[:n]); err2 != nil {
						return
					}
				}
				if err != nil {
					if err != io.EOF {
						log.Printf("[vnc] TCP read error for session %s: %v", id[:8], err)
					}
					// VNC server dropped — notify noVNC cleanly before closing.
					_ = clientConn.WriteMessage(websocket.CloseMessage,
						websocket.FormatCloseMessage(websocket.CloseNormalClosure, ""))
					return
				}
			}
		}()

		<-done
		log.Printf("[vnc] session %s disconnected", id[:8])
	}
}

// vncSessionID extracts the session ID from /session/{id}/vnc.
func vncSessionID(path string) string {
	parts := strings.Split(strings.Trim(path, "/"), "/")
	if len(parts) == 3 && parts[0] == "session" && parts[2] == "vnc" && parts[1] != "" {
		return parts[1]
	}
	return ""
}
