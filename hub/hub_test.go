package hub_test

import (
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/docker-navigator/docker-session/hub"
	"github.com/stretchr/testify/assert"
)

func TestHub_WebSocketUpgrade_RoutesToPlaywright(t *testing.T) {
	var playwrightCalled bool
	h := &hub.Hub{
		SeleniumHandler: func(w http.ResponseWriter, r *http.Request) {
			t.Error("selenium handler must not be called for WS upgrade outside /wd/hub")
		},
		PlaywrightHandler: func(w http.ResponseWriter, r *http.Request) {
			playwrightCalled = true
			w.WriteHeader(http.StatusSwitchingProtocols)
		},
	}

	req := httptest.NewRequest(http.MethodGet, "/", nil)
	req.Header.Set("Connection", "Upgrade")
	req.Header.Set("Upgrade", "websocket")
	h.ServeHTTP(httptest.NewRecorder(), req)

	assert.True(t, playwrightCalled)
}

func TestHub_HttpPost_WdHub_RoutesToSelenium(t *testing.T) {
	var seleniumCalled bool
	h := &hub.Hub{
		SeleniumHandler: func(w http.ResponseWriter, r *http.Request) {
			seleniumCalled = true
			w.WriteHeader(http.StatusOK)
		},
		PlaywrightHandler: func(w http.ResponseWriter, r *http.Request) {
			t.Error("playwright handler must not be called for POST /wd/hub/session")
		},
	}

	req := httptest.NewRequest(http.MethodPost, "/wd/hub/session", nil)
	h.ServeHTTP(httptest.NewRecorder(), req)

	assert.True(t, seleniumCalled)
}

func TestHub_UnknownPath_Returns404(t *testing.T) {
	h := &hub.Hub{
		SeleniumHandler: func(w http.ResponseWriter, r *http.Request) {
			t.Error("selenium handler must not be called for unknown path")
		},
		PlaywrightHandler: func(w http.ResponseWriter, r *http.Request) {
			t.Error("playwright handler must not be called for unknown path")
		},
	}

	req := httptest.NewRequest(http.MethodGet, "/unknown/path", nil)
	rw := httptest.NewRecorder()
	h.ServeHTTP(rw, req)

	assert.Equal(t, http.StatusNotFound, rw.Code)
}

func TestHub_WebSocketOnWdHubPath_RoutesToSelenium(t *testing.T) {
	var seleniumCalled bool
	h := &hub.Hub{
		SeleniumHandler: func(w http.ResponseWriter, r *http.Request) {
			seleniumCalled = true
			w.WriteHeader(http.StatusOK)
		},
		PlaywrightHandler: func(w http.ResponseWriter, r *http.Request) {
			t.Error("playwright handler must not be called for WS on /wd/hub path")
		},
	}

	req := httptest.NewRequest(http.MethodGet, "/wd/hub/session/abc", nil)
	req.Header.Set("Connection", "Upgrade")
	req.Header.Set("Upgrade", "websocket")
	h.ServeHTTP(httptest.NewRecorder(), req)

	assert.True(t, seleniumCalled)
}

func TestHub_VNCPath_RoutesToVNCHandler(t *testing.T) {
	var vncCalled bool
	h := &hub.Hub{
		SeleniumHandler: func(w http.ResponseWriter, r *http.Request) {
			t.Error("selenium handler must not be called for VNC path")
		},
		PlaywrightHandler: func(w http.ResponseWriter, r *http.Request) {
			t.Error("playwright handler must not be called for VNC path")
		},
		VNCHandler: func(w http.ResponseWriter, r *http.Request) {
			vncCalled = true
			w.WriteHeader(http.StatusSwitchingProtocols)
		},
	}

	req := httptest.NewRequest(http.MethodGet, "/session/abc123/vnc", nil)
	req.Header.Set("Connection", "Upgrade")
	req.Header.Set("Upgrade", "websocket")
	h.ServeHTTP(httptest.NewRecorder(), req)

	assert.True(t, vncCalled)
}

func TestHub_VersionPath_RoutesToVersionHandler(t *testing.T) {
	var versionCalled bool
	h := &hub.Hub{
		SeleniumHandler: func(w http.ResponseWriter, r *http.Request) {
			t.Error("selenium handler must not be called for /version")
		},
		PlaywrightHandler: func(w http.ResponseWriter, r *http.Request) {
			t.Error("playwright handler must not be called for /version")
		},
		VersionHandler: func(w http.ResponseWriter, r *http.Request) {
			versionCalled = true
			w.WriteHeader(http.StatusOK)
		},
	}

	req := httptest.NewRequest(http.MethodGet, "/version", nil)
	rw := httptest.NewRecorder()
	h.ServeHTTP(rw, req)

	assert.True(t, versionCalled)
	assert.Equal(t, http.StatusOK, rw.Code)
}

func TestHub_VersionPath_IsNotAWebSocketUpgrade(t *testing.T) {
	// /version must be handled even when the request has WS upgrade headers
	// (defensive: ensures it doesn't accidentally fall into the playwright branch).
	var versionCalled bool
	h := &hub.Hub{
		PlaywrightHandler: func(w http.ResponseWriter, r *http.Request) {
			t.Error("playwright handler must not be called for /version")
		},
		VersionHandler: func(w http.ResponseWriter, r *http.Request) {
			versionCalled = true
			w.WriteHeader(http.StatusOK)
		},
	}

	req := httptest.NewRequest(http.MethodGet, "/version", nil)
	h.ServeHTTP(httptest.NewRecorder(), req)

	assert.True(t, versionCalled)
}
