package service_test

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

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

	svc, err := service.NewPlaywrightStarter(mock, cfg, 0).StartWithCancel()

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

	_, err := service.NewPlaywrightStarter(mock, cfg, 0).StartWithCancel()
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

	svc, err := service.NewPlaywrightStarter(mock, cfg, 0).StartWithCancel()
	require.NoError(t, err)

	svc.Cancel()

	assert.True(t, mock.stopCalled)
	assert.True(t, mock.removeCalled)
}
