package main

import (
	"net/http"
	"strings"
)

// Hub is the front-door HTTP handler. It routes each request to the correct
// protocol handler based on connection type and path.
type Hub struct {
	SeleniumHandler   http.HandlerFunc
	PlaywrightHandler http.HandlerFunc
}

func (h *Hub) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	if isWebSocketUpgrade(r) && !strings.HasPrefix(r.URL.Path, "/wd/hub") {
		h.PlaywrightHandler(w, r)
		return
	}
	if strings.HasPrefix(r.URL.Path, "/wd/hub") {
		h.SeleniumHandler(w, r)
		return
	}
	http.NotFound(w, r)
}

func isWebSocketUpgrade(r *http.Request) bool {
	return strings.EqualFold(r.Header.Get("Upgrade"), "websocket")
}
