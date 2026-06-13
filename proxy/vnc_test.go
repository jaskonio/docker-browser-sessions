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

func TestVNCHandler_UnreachableVNC_ClosesWithInternalError(t *testing.T) {
	// Reserve a port then close it immediately so the address is unreachable.
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	require.NoError(t, err)
	deadAddr := ln.Addr().String()
	ln.Close()

	sessions := session.NewMap()
	sessions.Put("dead-vnc-session", &session.Session{
		Protocol:     session.ProtocolSelenium,
		VNCAddr:      deadAddr,
		LastActivity: time.Now(),
	})

	srv := httptest.NewServer(proxy.NewVNCHandler(sessions))
	defer srv.Close()

	wsURL := "ws" + strings.TrimPrefix(srv.URL, "http") + "/session/dead-vnc-session/vnc"
	conn, _, err := websocket.DefaultDialer.Dial(wsURL, nil)
	require.NoError(t, err)
	defer conn.Close()

	conn.SetReadDeadline(time.Now().Add(2 * time.Second))
	_, _, err = conn.ReadMessage()
	require.Error(t, err)

	closeErr, ok := err.(*websocket.CloseError)
	require.True(t, ok, "expected WebSocket close error, got %T: %v", err, err)
	assert.Equal(t, websocket.CloseInternalServerErr, closeErr.Code)
}

func TestVNCHandler_InvalidPath_Returns404(t *testing.T) {
	sessions := session.NewMap()
	srv := httptest.NewServer(proxy.NewVNCHandler(sessions))
	defer srv.Close()

	for _, path := range []string{
		"/session//vnc",
		"/session/abc",
		"/vnc",
		"/session/abc/def/vnc",
	} {
		req, _ := http.NewRequest(http.MethodGet, srv.URL+path, nil)
		resp, err := http.DefaultClient.Do(req)
		require.NoError(t, err)
		resp.Body.Close()
		assert.Equal(t, http.StatusNotFound, resp.StatusCode, "path %s", path)
	}
}

func TestVNCHandler_MultipleMessages(t *testing.T) {
	tcpAddr := startEchoTCP(t)

	sessions := session.NewMap()
	sessions.Put("multi-msg-session", &session.Session{
		Protocol:     session.ProtocolSelenium,
		VNCAddr:      tcpAddr,
		LastActivity: time.Now(),
	})

	srv := httptest.NewServer(proxy.NewVNCHandler(sessions))
	defer srv.Close()

	wsURL := "ws" + strings.TrimPrefix(srv.URL, "http") + "/session/multi-msg-session/vnc"
	conn, _, err := websocket.DefaultDialer.Dial(wsURL, nil)
	require.NoError(t, err)
	defer conn.Close()

	messages := [][]byte{
		[]byte("frame-1"),
		[]byte("frame-2"),
		{0x00, 0xFF, 0x03, 0x04}, // binary VNC-like payload
	}

	for _, payload := range messages {
		require.NoError(t, conn.WriteMessage(websocket.BinaryMessage, payload))
		conn.SetReadDeadline(time.Now().Add(2 * time.Second))
		_, got, err := conn.ReadMessage()
		require.NoError(t, err)
		assert.Equal(t, payload, got)
	}
}
