package service_test

import (
	"context"
	"net"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/docker-navigator/docker-session/config"
	"github.com/docker-navigator/docker-session/service"
	"github.com/gorilla/websocket"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

var wsUpgrader = websocket.Upgrader{CheckOrigin: func(r *http.Request) bool { return true }}

// fakeRunServer starts a test WS server that accepts connections and immediately closes them.
func fakeRunServer(t *testing.T) *httptest.Server {
	t.Helper()
	return httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		conn, err := wsUpgrader.Upgrade(w, r, nil)
		if err != nil {
			return
		}
		conn.Close()
	}))
}

func TestPlaywrightStarter_UsesExactImageTag(t *testing.T) {
	srv := fakeRunServer(t)
	defer srv.Close()

	addr := strings.TrimPrefix(srv.URL, "http://")
	mock := &mockDockerClient{createID: "pw-001", inspectPorts: map[string]string{"3000": addr}}
	cfg := config.PlaywrightVersion{
		Image:   "mcr.microsoft.com/playwright:v1.60.0-noble",
		Command: []string{"npx", "playwright@1.60.0", "run-server", "--port", "3000", "--host", "0.0.0.0"},
		Port:    "3000",
	}

	svc, err := service.NewPlaywrightStarter(mock, cfg, 0).StartWithCancel(context.Background())

	require.NoError(t, err)
	assert.Equal(t, "mcr.microsoft.com/playwright:v1.60.0-noble", mock.lastCreateCfg.Image)
	assert.True(t, strings.HasPrefix(svc.URL.String(), "ws://"))
}

func TestPlaywrightStarter_CommandInjectedVerbatim(t *testing.T) {
	srv := fakeRunServer(t)
	defer srv.Close()

	addr := strings.TrimPrefix(srv.URL, "http://")
	mock := &mockDockerClient{createID: "pw-002", inspectPorts: map[string]string{"3000": addr}}
	cmd := []string{"npx", "playwright@1.60.0", "run-server", "--port", "3000"}
	cfg := config.PlaywrightVersion{
		Image:   "mcr.microsoft.com/playwright:v1.60.0-noble",
		Command: cmd,
		Port:    "3000",
	}

	_, err := service.NewPlaywrightStarter(mock, cfg, 0).StartWithCancel(context.Background())
	require.NoError(t, err)

	assert.Equal(t, cmd, mock.lastCreateCfg.Cmd)
}

func TestPlaywrightStarter_CancelStopsAndRemovesContainer(t *testing.T) {
	srv := fakeRunServer(t)
	defer srv.Close()

	addr := strings.TrimPrefix(srv.URL, "http://")
	mock := &mockDockerClient{createID: "pw-003", inspectPorts: map[string]string{"3000": addr}}
	cfg := config.PlaywrightVersion{
		Image:   "mcr.microsoft.com/playwright:v1.60.0-noble",
		Command: []string{"npx", "playwright@1.60.0", "run-server"},
		Port:    "3000",
	}

	svc, err := service.NewPlaywrightStarter(mock, cfg, 0).StartWithCancel(context.Background())
	require.NoError(t, err)

	svc.Cancel()

	assert.True(t, mock.stopCalled)
	assert.True(t, mock.removeCalled)
}

// TestPlaywrightStarter_CancelledContext_StopsContainerCreation verifies that
// when the caller's context is already cancelled, no container is created.
func TestPlaywrightStarter_CancelledContext_StopsContainerCreation(t *testing.T) {
	mock := &mockDockerClient{createID: "pw-cancel"}
	cfg := config.PlaywrightVersion{
		Image:   "mcr.microsoft.com/playwright:v1.60.0-noble",
		Command: []string{"npx", "playwright@1.60.0", "run-server"},
		Port:    "3000",
	}

	ctx, cancel := context.WithCancel(context.Background())
	cancel() // cancel immediately

	_, err := service.NewPlaywrightStarter(mock, cfg, 30*time.Second).StartWithCancel(ctx)
	require.Error(t, err)
	assert.False(t, mock.stopCalled, "must not call stop when container was never created")
	assert.False(t, mock.removeCalled, "must not call remove when container was never created")
}

// TestPlaywrightStarter_CancelledDuringProbe_CleanupUsesBackgroundContext
// verifies that when the context is cancelled during WS readiness probing,
// the container is stopped and removed using context.Background().
func TestPlaywrightStarter_CancelledDuringProbe_CleanupUsesBackgroundContext(t *testing.T) {
	// Start a TCP listener that accepts connections but never reads or responds,
	// so the WS dial blocks on the handshake until HandshakeTimeout or ctx cancel.
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	require.NoError(t, err)
	acceptDone := make(chan struct{})
	go func() {
		conn, aErr := ln.Accept()
		if aErr != nil {
			return
		}
		// Hold the connection without reading — WS handshake can't complete.
		<-acceptDone
		conn.Close()
	}()
	t.Cleanup(func() { close(acceptDone); ln.Close() })

	mock := &mockDockerClient{
		createID:     "pw-probe-cancel",
		inspectPorts: map[string]string{"3000": ln.Addr().String()},
	}
	cfg := config.PlaywrightVersion{
		Image:   "mcr.microsoft.com/playwright:v1.60.0-noble",
		Command: []string{"npx", "playwright@1.60.0", "run-server"},
		Port:    "3000",
	}

	ctx, cancel := context.WithCancel(context.Background())
	time.AfterFunc(150*time.Millisecond, cancel)

	_, err = service.NewPlaywrightStarter(mock, cfg, 5*time.Second).StartWithCancel(ctx)
	require.Error(t, err)

	assert.True(t, mock.stopCalled, "must stop container even on cancelled context")
	assert.True(t, mock.removeCalled, "must remove container even on cancelled context")
}

// TestPlaywrightStarter_StartupTimeoutExpiry verifies that when the startup
// timeout expires during WS readiness probing (without caller cancellation),
// the container is cleaned up and an error is returned.
func TestPlaywrightStarter_StartupTimeoutExpiry(t *testing.T) {
	// A TCP listener that accepts but never completes the WS handshake
	// forces waitWS to retry until the startup timeout expires.
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	require.NoError(t, err)
	acceptDone := make(chan struct{})
	go func() {
		conn, aErr := ln.Accept()
		if aErr != nil {
			return
		}
		<-acceptDone
		conn.Close()
	}()
	t.Cleanup(func() { close(acceptDone); ln.Close() })

	mock := &mockDockerClient{
		createID:     "pw-timeout",
		inspectPorts: map[string]string{"3000": ln.Addr().String()},
	}
	cfg := config.PlaywrightVersion{
		Image:   "mcr.microsoft.com/playwright:v1.60.0-noble",
		Command: []string{"npx", "playwright@1.60.0", "run-server"},
		Port:    "3000",
	}

	start := time.Now()
	// Pass a background context; the starter wraps it with 100ms timeout.
	_, err = service.NewPlaywrightStarter(mock, cfg, 100*time.Millisecond).StartWithCancel(context.Background())
	elapsed := time.Since(start)

	require.Error(t, err, "expected error from startup timeout expiry")
	assert.Less(t, elapsed, 300*time.Millisecond,
		"startup took too long (%v); timeout may not be working", elapsed)

	assert.True(t, mock.stopCalled, "must stop container on timeout")
	assert.True(t, mock.removeCalled, "must remove container on timeout")
}

// TestBackoffDelay_Progression verifies that BackoffDelay produces
// increasing delays that stay within [base*0.5, max).
func TestBackoffDelay_Progression(t *testing.T) {
	base := 200 * time.Millisecond
	max := 3 * time.Second

	// Run multiple trials and check bounds.
	for trial := 0; trial < 100; trial++ {
		d0 := service.BackoffDelay(0, base, max)
		assert.GreaterOrEqual(t, d0, 100*time.Millisecond) // base * 0.5
		assert.Less(t, d0, 400*time.Millisecond)           // base * 2 * 1.0 (exclusive)

		d1 := service.BackoffDelay(1, base, max)
		assert.GreaterOrEqual(t, d1, 200*time.Millisecond) // base * 2 * 0.5
		assert.Less(t, d1, 800*time.Millisecond)           // base * 4 * 1.0 (exclusive)

		d2 := service.BackoffDelay(2, base, max)
		assert.GreaterOrEqual(t, d2, 400*time.Millisecond)
		assert.Less(t, d2, 1600*time.Millisecond)
	}
}

// TestBackoffDelay_Cap verifies that delay is capped at max.
func TestBackoffDelay_Cap(t *testing.T) {
	base := 200 * time.Millisecond
	max := 3 * time.Second

	for trial := 0; trial < 100; trial++ {
		d := service.BackoffDelay(10, base, max) // 200 * 2^10 = 204.8s → capped
		assert.LessOrEqual(t, d, max)
		assert.GreaterOrEqual(t, d, max/2) // jitter halves it
	}
}
