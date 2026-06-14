package proxy_test

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"

	"github.com/docker-navigator/docker-session/proxy"
	"github.com/docker-navigator/docker-session/protect"
	"github.com/docker-navigator/docker-session/service"
	"github.com/docker-navigator/docker-session/session"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

type stubStarter struct{ svc *service.StartedService }

func (s *stubStarter) StartWithCancel() (*service.StartedService, error) { return s.svc, nil }

type stubManager struct{ starter service.Starter }

func (m *stubManager) Find(_ session.Protocol, _, _ string, _ uint64) (service.Starter, bool) {
	return m.starter, m.starter != nil
}

func mustParseURL(raw string) *url.URL {
	u, _ := url.Parse(raw)
	return u
}

func TestSeleniumHandler_SessionStoredAfterCreate(t *testing.T) {
	const sessionID = "test-session-id-001"

	fakeContainer := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		json.NewEncoder(w).Encode(map[string]any{"sessionId": sessionID, "value": map[string]any{}})
	}))
	defer fakeContainer.Close()

	cancelCalled := false
	svc := &service.StartedService{
		URL:         mustParseURL(fakeContainer.URL),
		Protocol:    session.ProtocolSelenium,
		ContainerID: "ctr-001",
		Cancel:      func() { cancelCalled = true },
	}

	sessions := session.NewMap()
	q := protect.New(5)
	handler := proxy.NewSeleniumHandler(sessions, q, &stubManager{starter: &stubStarter{svc: svc}})

	req := httptest.NewRequest(http.MethodPost, "/wd/hub/session", strings.NewReader(`{"capabilities":{}}`))
	req.Header.Set("Content-Type", "application/json")
	handler.ServeHTTP(httptest.NewRecorder(), req)

	assert.Equal(t, 1, sessions.Len(), "session must be stored after creation")
	s, ok := sessions.Get(sessionID)
	assert.True(t, ok)
	assert.Equal(t, session.ProtocolSelenium, s.Protocol)
	_ = cancelCalled
}

func TestSeleniumHandler_DeleteRemovesSessionAndCallsCancel(t *testing.T) {
	const sessionID = "test-session-id-002"

	fakeContainer := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method == http.MethodDelete {
			w.WriteHeader(http.StatusOK)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		json.NewEncoder(w).Encode(map[string]any{"sessionId": sessionID, "value": map[string]any{}})
	}))
	defer fakeContainer.Close()

	cancelCalled := false
	svc := &service.StartedService{
		URL:         mustParseURL(fakeContainer.URL),
		Protocol:    session.ProtocolSelenium,
		ContainerID: "ctr-002",
		Cancel:      func() { cancelCalled = true },
	}

	sessions := session.NewMap()
	q := protect.New(5)
	handler := proxy.NewSeleniumHandler(sessions, q, &stubManager{starter: &stubStarter{svc: svc}})

	req := httptest.NewRequest(http.MethodPost, "/wd/hub/session", strings.NewReader(`{"capabilities":{}}`))
	req.Header.Set("Content-Type", "application/json")
	handler.ServeHTTP(httptest.NewRecorder(), req)
	require.Equal(t, 1, sessions.Len())

	deleteReq := httptest.NewRequest(http.MethodDelete, "/wd/hub/session/"+sessionID, nil)
	handler.ServeHTTP(httptest.NewRecorder(), deleteReq)

	assert.Equal(t, 0, sessions.Len(), "session must be removed after DELETE")
	assert.True(t, cancelCalled, "Cancel must be called on DELETE")
}

func TestSeleniumHandler_UnknownBrowser_Returns400(t *testing.T) {
	sessions := session.NewMap()
	q := protect.New(5)
	handler := proxy.NewSeleniumHandler(sessions, q, &stubManager{starter: nil})

	req := httptest.NewRequest(http.MethodPost, "/wd/hub/session", strings.NewReader(`{"capabilities":{}}`))
	rw := httptest.NewRecorder()
	handler.ServeHTTP(rw, req)

	assert.Equal(t, http.StatusBadRequest, rw.Code)
	assert.Equal(t, 0, sessions.Len())
}

// TestSeleniumHandler_CachedProxyIsNotNil verifies that after session creation
// the Session.Proxy field is non-nil (Fix 1 — cache *httputil.ReverseProxy).
func TestSeleniumHandler_CachedProxyIsNotNil(t *testing.T) {
	const sessionID = "test-session-proxy-001"

	fakeContainer := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		json.NewEncoder(w).Encode(map[string]any{"sessionId": sessionID, "value": map[string]any{}})
	}))
	defer fakeContainer.Close()

	svc := &service.StartedService{
		URL:         mustParseURL(fakeContainer.URL),
		Protocol:    session.ProtocolSelenium,
		ContainerID: "ctr-proxy",
		Cancel:      func() {},
	}

	sessions := session.NewMap()
	q := protect.New(5)
	handler := proxy.NewSeleniumHandler(sessions, q, &stubManager{starter: &stubStarter{svc: svc}})

	req := httptest.NewRequest(http.MethodPost, "/wd/hub/session", strings.NewReader(`{"capabilities":{}}`))
	req.Header.Set("Content-Type", "application/json")
	handler.ServeHTTP(httptest.NewRecorder(), req)

	s, ok := sessions.Get(sessionID)
	require.True(t, ok)
	assert.NotNil(t, s.Proxy, "Proxy must be non-nil after session creation")
}

// TestSeleniumHandler_SameProxyInstanceReused verifies that multiple requests
// to the same session use the pre-built proxy (same pointer) rather than
// allocating a new one on each request.
func TestSeleniumHandler_SameProxyInstanceReused(t *testing.T) {
	const sessionID = "test-session-proxy-002"
	callCount := 0

	fakeContainer := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		callCount++
		w.Header().Set("Content-Type", "application/json")
		json.NewEncoder(w).Encode(map[string]any{"sessionId": sessionID, "value": map[string]any{}})
	}))
	defer fakeContainer.Close()

	svc := &service.StartedService{
		URL:         mustParseURL(fakeContainer.URL),
		Protocol:    session.ProtocolSelenium,
		ContainerID: "ctr-proxy-reuse",
		Cancel:      func() {},
	}

	sessions := session.NewMap()
	q := protect.New(5)
	handler := proxy.NewSeleniumHandler(sessions, q, &stubManager{starter: &stubStarter{svc: svc}})

	// Create session.
	createReq := httptest.NewRequest(http.MethodPost, "/wd/hub/session", strings.NewReader(`{"capabilities":{}}`))
	createReq.Header.Set("Content-Type", "application/json")
	handler.ServeHTTP(httptest.NewRecorder(), createReq)
	require.Equal(t, 1, sessions.Len())

	s, _ := sessions.Get(sessionID)
	proxyBefore := s.Proxy
	require.NotNil(t, proxyBefore)

	// Second request to the existing session — should reuse the same proxy.
	req2 := httptest.NewRequest(http.MethodGet, "/wd/hub/session/"+sessionID+"/url", nil)
	handler.ServeHTTP(httptest.NewRecorder(), req2)

	// The Proxy pointer on the session must not have changed.
	assert.Same(t, proxyBefore, s.Proxy, "Proxy must be the same instance across requests")
}
