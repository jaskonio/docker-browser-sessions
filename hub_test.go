package main

import (
	"context"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/docker-navigator/docker-session/service"
	"github.com/stretchr/testify/assert"
)

func TestHub_WebSocketUpgrade_RoutesToPlaywright(t *testing.T) {
	var playwrightCalled bool
	hub := &Hub{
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
	hub.ServeHTTP(httptest.NewRecorder(), req)

	assert.True(t, playwrightCalled)
}

func TestHub_HttpPost_WdHub_RoutesToSelenium(t *testing.T) {
	var seleniumCalled bool
	hub := &Hub{
		SeleniumHandler: func(w http.ResponseWriter, r *http.Request) {
			seleniumCalled = true
			w.WriteHeader(http.StatusOK)
		},
		PlaywrightHandler: func(w http.ResponseWriter, r *http.Request) {
			t.Error("playwright handler must not be called for POST /wd/hub/session")
		},
	}

	req := httptest.NewRequest(http.MethodPost, "/wd/hub/session", nil)
	hub.ServeHTTP(httptest.NewRecorder(), req)

	assert.True(t, seleniumCalled)
}

func TestHub_UnknownPath_Returns404(t *testing.T) {
	hub := &Hub{
		SeleniumHandler: func(w http.ResponseWriter, r *http.Request) {
			t.Error("selenium handler must not be called for unknown path")
		},
		PlaywrightHandler: func(w http.ResponseWriter, r *http.Request) {
			t.Error("playwright handler must not be called for unknown path")
		},
	}

	req := httptest.NewRequest(http.MethodGet, "/unknown/path", nil)
	rw := httptest.NewRecorder()
	hub.ServeHTTP(rw, req)

	assert.Equal(t, http.StatusNotFound, rw.Code)
}

func TestHub_WebSocketOnWdHubPath_RoutesToSelenium(t *testing.T) {
	// WS upgrade on /wd/hub/* must still go to Selenium — BiDi is out of MVP scope.
	var seleniumCalled bool
	hub := &Hub{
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
	hub.ServeHTTP(httptest.NewRecorder(), req)

	assert.True(t, seleniumCalled)
}

// --- prefetchImages tests ---

// mockPullClient records which images were pulled and can simulate failures.
type mockPullClient struct {
	service.DockerClient // embed nil — only ImagePull is used

	mu          sync.Mutex
	pulled      []string
	failOn     map[string]bool // images that should return an error
	pullDelay  time.Duration   // simulate a slow pull
}

func (m *mockPullClient) ImagePull(_ context.Context, ref string) (io.ReadCloser, error) {
	m.mu.Lock()
	m.pulled = append(m.pulled, ref)
	fail := m.failOn[ref]
	m.mu.Unlock()

	if m.pullDelay > 0 {
		time.Sleep(m.pullDelay)
	}

	if fail {
		return nil, assert.AnError
	}
	return io.NopCloser(strings.NewReader("")), nil
}

func TestPrefetchImages_PullsAllUniqueImages(t *testing.T) {
	mock := &mockPullClient{}
	images := []string{"img-a:1", "img-b:2", "img-c:3"}

	prefetchImages(mock, images)

	mock.mu.Lock()
	assert.ElementsMatch(t, images, mock.pulled)
	mock.mu.Unlock()
}

func TestPrefetchImages_EmptyInputReturnsImmediately(t *testing.T) {
	mock := &mockPullClient{}
	prefetchImages(mock, nil) // no panic, no pulls
	mock.mu.Lock()
	assert.Empty(t, mock.pulled)
	mock.mu.Unlock()

	prefetchImages(mock, []string{}) // empty slice
	mock.mu.Lock()
	assert.Empty(t, mock.pulled)
	mock.mu.Unlock()
}

func TestPrefetchImages_LogsErrorsContinues(t *testing.T) {
	mock := &mockPullClient{
		failOn: map[string]bool{"img-bad:1": true},
	}
	images := []string{"img-good:1", "img-bad:1"}

	// Must not panic or abort — errors are logged only.
	prefetchImages(mock, images)

	mock.mu.Lock()
	assert.ElementsMatch(t, images, mock.pulled)
	mock.mu.Unlock()
}

func TestPrefetchImages_ParallelExecution(t *testing.T) {
	// With a 200ms delay, two images should complete in ~200ms total
	// (parallel) not ~400ms (sequential).
	mock := &mockPullClient{pullDelay: 200 * time.Millisecond}
	images := []string{"slow-a:1", "slow-b:2"}

	start := time.Now()
	prefetchImages(mock, images)
	elapsed := time.Since(start)

	assert.Less(t, elapsed, 350*time.Millisecond,
		"prefetch took %v — expected parallel execution under 350ms", elapsed)

	mock.mu.Lock()
	assert.ElementsMatch(t, images, mock.pulled)
	mock.mu.Unlock()
}

func TestPrefetchImages_Deduplication(t *testing.T) {
	mock := &mockPullClient{}
	// Call with the same image listed twice — prefetchImages itself does
	// NOT deduplicate (that's config.AllImages' job), but the function
	// must handle duplicates gracefully (pull each occurrence).
	images := []string{"selenoid/chrome:120.0", "selenoid/chrome:120.0"}

	prefetchImages(mock, images)

	mock.mu.Lock()
	assert.Len(t, mock.pulled, 2, "prefetchImages does not deduplicate — pulls each entry")
	mock.mu.Unlock()
}
