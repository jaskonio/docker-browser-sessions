package proxy_test

import (
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/docker-navigator/docker-session/proxy"
	"github.com/docker-navigator/docker-session/session"
	"github.com/gorilla/websocket"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// startEchoTCP starts a TCP server that echoes every byte it receives.
func startEchoTCP(t *testing.T) string {
	t.Helper()
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	require.NoError(t, err)
	t.Cleanup(func() { ln.Close() })
	go func() {
		for {
			conn, err := ln.Accept()
			if err != nil {
				return
			}
			go func(c net.Conn) {
				defer c.Close()
				io.Copy(c, c) //nolint:errcheck
			}(conn)
		}
	}()
	return ln.Addr().String()
}

func TestVNCHandler_ProxiesFramesBothDirections(t *testing.T) {
	tcpAddr := startEchoTCP(t)

	sessions := session.NewMap()
	sessions.Put("test-session-id", &session.Session{
		Protocol:     session.ProtocolSelenium,
		VNCAddr:      tcpAddr,
		LastActivity: time.Now(),
	})

	srv := httptest.NewServer(proxy.NewVNCHandler(sessions))
	defer srv.Close()

	wsURL := "ws" + strings.TrimPrefix(srv.URL, "http") + "/session/test-session-id/vnc"
	conn, _, err := websocket.DefaultDialer.Dial(wsURL, nil)
	require.NoError(t, err)
	defer conn.Close()

	payload := []byte("hello vnc")
	require.NoError(t, conn.WriteMessage(websocket.BinaryMessage, payload))

	conn.SetReadDeadline(time.Now().Add(2 * time.Second))
	_, msg, err := conn.ReadMessage()
	require.NoError(t, err)
	assert.Equal(t, payload, msg)
}

func TestVNCHandler_SessionNotFound_Returns404(t *testing.T) {
	sessions := session.NewMap()
	srv := httptest.NewServer(proxy.NewVNCHandler(sessions))
	defer srv.Close()

	req, _ := http.NewRequest(http.MethodGet, srv.URL+"/session/nonexistent/vnc", nil)
	resp, err := http.DefaultClient.Do(req)
	require.NoError(t, err)
	defer resp.Body.Close()
	assert.Equal(t, http.StatusNotFound, resp.StatusCode)
}

func TestVNCHandler_VNCNotConfigured_Returns409(t *testing.T) {
	sessions := session.NewMap()
	sessions.Put("no-vnc-session", &session.Session{
		Protocol:     session.ProtocolSelenium,
		VNCAddr:      "",
		LastActivity: time.Now(),
	})

	srv := httptest.NewServer(proxy.NewVNCHandler(sessions))
	defer srv.Close()

	req, _ := http.NewRequest(http.MethodGet, srv.URL+"/session/no-vnc-session/vnc", nil)
	resp, err := http.DefaultClient.Do(req)
	require.NoError(t, err)
	defer resp.Body.Close()
	assert.Equal(t, http.StatusConflict, resp.StatusCode)
}
