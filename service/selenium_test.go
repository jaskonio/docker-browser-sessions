package service_test

import (
	"context"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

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

func (m *mockDockerClient) ContainerCreate(_ context.Context, cfg service.ContainerConfig, _ service.HostConfig, _ string) (service.CreateResponse, error) {
	m.lastCreateCfg = cfg
	return service.CreateResponse{ID: m.createID}, nil
}
func (m *mockDockerClient) ContainerStart(_ context.Context, _ string) error { return nil }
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
func (m *mockDockerClient) ContainerInspect(_ context.Context, _ string) (service.ContainerInfo, error) {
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

	svc, err := service.NewSeleniumStarter(mock, cfg, 0).StartWithCancel()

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

	svc, err := service.NewSeleniumStarter(mock, cfg, 0).StartWithCancel()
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

	svc, err := service.NewSeleniumStarter(mock, cfg, 0).StartWithCancel()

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

	svc, err := service.NewSeleniumStarter(mock, cfg, 0).StartWithCancel()

	require.NoError(t, err)
	assert.Empty(t, svc.VNCAddr)
}
