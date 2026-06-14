package service_test

import (
	"context"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/docker-navigator/docker-session/config"
	"github.com/docker-navigator/docker-session/service"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

type mockDockerClient struct {
	createID      string
	inspectPorts  map[string]string // container port → "host:port"
	lastCreateCfg service.ContainerConfig
	stopCalled    bool
	removeCalled  bool
}

func (m *mockDockerClient) ContainerCreate(ctx context.Context, cfg service.ContainerConfig, _ service.HostConfig, _ string) (service.CreateResponse, error) {
	m.lastCreateCfg = cfg
	if ctx.Err() != nil {
		return service.CreateResponse{}, ctx.Err()
	}
	return service.CreateResponse{ID: m.createID}, nil
}
func (m *mockDockerClient) ContainerStart(ctx context.Context, _ string) error {
	if ctx.Err() != nil {
		return ctx.Err()
	}
	return nil
}
func (m *mockDockerClient) ContainerStop(_ context.Context, _ string) error {
	m.stopCalled = true
	return nil
}
func (m *mockDockerClient) ContainerRemove(_ context.Context, _ string) error {
	m.removeCalled = true
	return nil
}
func (m *mockDockerClient) ImagePull(_ context.Context, _ string) (io.ReadCloser, error) {
	return io.NopCloser(strings.NewReader("")), nil
}
func (m *mockDockerClient) ContainerInspect(ctx context.Context, _ string) (service.ContainerInfo, error) {
	if ctx.Err() != nil {
		return service.ContainerInfo{}, ctx.Err()
	}
	return service.ContainerInfo{Ports: m.inspectPorts}, nil
}

func TestSeleniumStarter_UsesCorrectImage(t *testing.T) {
	// Fake WebDriver container responding to HEAD /wd/hub/status
	fakeContainer := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
	}))
	defer fakeContainer.Close()

	addr := strings.TrimPrefix(fakeContainer.URL, "http://")
	mock := &mockDockerClient{createID: "ctr-abc", inspectPorts: map[string]string{"4444": addr}}
	cfg := config.BrowserVersion{Image: "selenoid/chrome:120.0", Port: "4444"}

	svc, err := service.NewSeleniumStarter(mock, cfg, 0).StartWithCancel(context.Background())

	require.NoError(t, err)
	assert.NotNil(t, svc)
	assert.Equal(t, "selenoid/chrome:120.0", mock.lastCreateCfg.Image)
}

func TestSeleniumStarter_CancelStopsAndRemovesContainer(t *testing.T) {
	fakeContainer := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
	}))
	defer fakeContainer.Close()

	addr := strings.TrimPrefix(fakeContainer.URL, "http://")
	mock := &mockDockerClient{createID: "ctr-xyz", inspectPorts: map[string]string{"4444": addr}}
	cfg := config.BrowserVersion{Image: "selenoid/chrome:120.0", Port: "4444"}

	svc, err := service.NewSeleniumStarter(mock, cfg, 0).StartWithCancel(context.Background())
	require.NoError(t, err)

	svc.Cancel()

	assert.True(t, mock.stopCalled)
	assert.True(t, mock.removeCalled)
}

func TestSeleniumStarter_VNCAddrPopulatedWhenConfigured(t *testing.T) {
	fakeContainer := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
	}))
	defer fakeContainer.Close()

	addr := strings.TrimPrefix(fakeContainer.URL, "http://")
	mock := &mockDockerClient{
		createID: "ctr-vnc",
		inspectPorts: map[string]string{
			"4444": addr,
			"5900": "127.0.0.1:32900",
		},
	}
	cfg := config.BrowserVersion{Image: "selenoid/vnc:chrome_120.0", Port: "4444", VNCPort: "5900"}

	svc, err := service.NewSeleniumStarter(mock, cfg, 0).StartWithCancel(context.Background())

	require.NoError(t, err)
	assert.Equal(t, "127.0.0.1:32900", svc.VNCAddr)
}

func TestSeleniumStarter_VNCAddrEmptyWhenNotConfigured(t *testing.T) {
	fakeContainer := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
	}))
	defer fakeContainer.Close()

	addr := strings.TrimPrefix(fakeContainer.URL, "http://")
	mock := &mockDockerClient{createID: "ctr-novnc", inspectPorts: map[string]string{"4444": addr}}
	cfg := config.BrowserVersion{Image: "selenoid/chrome:120.0", Port: "4444"}

	svc, err := service.NewSeleniumStarter(mock, cfg, 0).StartWithCancel(context.Background())

	require.NoError(t, err)
	assert.Empty(t, svc.VNCAddr)
}

// TestWaitHTTP_TimeoutOnHungServer verifies that waitHTTP (via StartWithCancel)
// respects the startup timeout even when the upstream server never responds.
// The overall timeout is 100 ms so the call must fail quickly.
func TestWaitHTTP_TimeoutOnHungServer(t *testing.T) {
	// unblock is closed to release the hung handler before Server.Close().
	// t.Cleanup runs in LIFO order: register Close first, unblock second so
	// unblock fires first and lets the handler goroutine exit cleanly.
	unblock := make(chan struct{})

	hung := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		// Block until teardown, then return without writing a response.
		<-unblock
	}))
	t.Cleanup(hung.Close)              // registered first → runs second (LIFO)
	t.Cleanup(func() { close(unblock) }) // registered second → runs first (LIFO)

	addr := strings.TrimPrefix(hung.URL, "http://")
	mock := &mockDockerClient{createID: "ctr-hung", inspectPorts: map[string]string{"4444": addr}}
	cfg := config.BrowserVersion{Image: "selenoid/chrome:120.0", Port: "4444"}

	start := time.Now()
	// Pass a background context; the starter wraps it with the 100ms timeout.
	_, err := service.NewSeleniumStarter(mock, cfg, 100*time.Millisecond).StartWithCancel(context.Background())
	elapsed := time.Since(start)

	require.Error(t, err, "expected error from hung server")
	// Must fail within 300 ms — the context deadline cancels the probe
	// well before the OS TCP timeout.
	assert.Less(t, elapsed, 300*time.Millisecond,
		"waitHTTP took too long (%v); context timeout may not be working", elapsed)
}

// TestSeleniumStarter_CancelledContext_StopsContainerCreation verifies that
// when the caller's context is already cancelled before StartWithCancel,
// no container is created and the error is propagated immediately.
func TestSeleniumStarter_CancelledContext_StopsContainerCreation(t *testing.T) {
	mock := &mockDockerClient{createID: "ctr-cancel"}
	cfg := config.BrowserVersion{Image: "selenoid/chrome:120.0", Port: "4444"}

	ctx, cancel := context.WithCancel(context.Background())
	cancel() // cancel immediately

	_, err := service.NewSeleniumStarter(mock, cfg, 30*time.Second).StartWithCancel(ctx)
	require.Error(t, err)
	assert.False(t, mock.stopCalled, "must not call stop when container was never created")
	assert.False(t, mock.removeCalled, "must not call remove when container was never created")
}

// TestSeleniumStarter_CancelledDuringProbe_CleanupUsesBackgroundContext
// verifies that when the context is cancelled during readiness probing,
// the container is stopped and removed using context.Background() so
// cleanup always completes.
func TestSeleniumStarter_CancelledDuringProbe_CleanupUsesBackgroundContext(t *testing.T) {
	// Block the probe indefinitely
	unblock := make(chan struct{})
	hung := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		<-unblock
	}))
	t.Cleanup(hung.Close)
	t.Cleanup(func() { close(unblock) })

	addr := strings.TrimPrefix(hung.URL, "http://")
	mock := &mockDockerClient{createID: "ctr-probe-cancel", inspectPorts: map[string]string{"4444": addr}}
	cfg := config.BrowserVersion{Image: "selenoid/chrome:120.0", Port: "4444"}

	ctx, cancel := context.WithCancel(context.Background())
	time.AfterFunc(50*time.Millisecond, cancel)

	_, err := service.NewSeleniumStarter(mock, cfg, 5*time.Second).StartWithCancel(ctx)
	require.Error(t, err)

	// Cleanup should have been called (stop + remove) because the container
	// was already created and started before the probe began.
	assert.True(t, mock.stopCalled, "must stop container even on cancelled context")
	assert.True(t, mock.removeCalled, "must remove container even on cancelled context")
}
