package hub

import (
	"net/http"
	"strings"
)

// Hub is the front-door HTTP handler. It routes each request to the correct
// protocol handler based on connection type and path.
type Hub struct {
	SeleniumHandler   http.HandlerFunc
	PlaywrightHandler http.HandlerFunc
	VNCHandler        http.HandlerFunc
	SessionsHandler   http.HandlerFunc
	VersionHandler    http.HandlerFunc
}

func (h *Hub) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	// VNC must be checked before Playwright: both are WS upgrades without /wd/hub prefix.
	if isWebSocketUpgrade(r) && isVNCPath(r.URL.Path) {
		h.VNCHandler(w, r)
		return
	}
	if isWebSocketUpgrade(r) && !strings.HasPrefix(r.URL.Path, "/wd/hub") {
		h.PlaywrightHandler(w, r)
		return
	}
	if strings.HasPrefix(r.URL.Path, "/wd/hub") {
		h.SeleniumHandler(w, r)
		return
	}
	if r.URL.Path == "/sessions" {
		h.SessionsHandler(w, r)
		return
	}
	if r.URL.Path == "/version" {
		h.VersionHandler(w, r)
		return
	}
	http.NotFound(w, r)
}

func isWebSocketUpgrade(r *http.Request) bool {
	return strings.EqualFold(r.Header.Get("Upgrade"), "websocket")
}

// isVNCPath returns true for paths of the form /session/{id}/vnc.
func isVNCPath(path string) bool {
	parts := strings.Split(strings.Trim(path, "/"), "/")
	return len(parts) == 3 && parts[0] == "session" && parts[2] == "vnc"
}
