package proxy_test

import (
	"net/http"
	"net/http/httptest"
	"net/url"
	"testing"
	"time"

	"github.com/docker-navigator/docker-session/proxy"
	"github.com/docker-navigator/docker-session/protect"
	"github.com/docker-navigator/docker-session/service"
	"github.com/docker-navigator/docker-session/session"
	"github.com/gorilla/websocket"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

var wsUpgrader = websocket.Upgrader{CheckOrigin: func(r *http.Request) bool { return true }}

func containerWS(t *testing.T) (*httptest.Server, chan []byte, chan []byte) {
	t.Helper()
	fromClient := make(chan []byte, 8)
	toClient := make(chan []byte, 8)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		conn, err := wsUpgrader.Upgrade(w, r, nil)
		require.NoError(t, err)
		defer conn.Close()
		go func() {
			for msg := range toClient {
				_ = conn.WriteMessage(websocket.TextMessage, msg)
			}
		}()
		for {
			_, msg, err := conn.ReadMessage()
			if err != nil {
				return
			}
			fromClient <- msg
		}
	}))
	return srv, fromClient, toClient
}

func wsURL(srv *httptest.Server) *url.URL {
	u, _ := url.Parse("ws" + srv.URL[4:]) // http://... → ws://...
	return u
}

func TestPlaywrightHandler_FramesPassThroughBothDirections(t *testing.T) {
	containerSrv, fromClient, toClient := containerWS(t)
	defer containerSrv.Close()

	cancelCalled := false
	svc := &service.StartedService{
		URL:         wsURL(containerSrv),
		Protocol:    session.ProtocolPlaywright,
		ContainerID: "pw-001",
		Cancel:      func() { cancelCalled = true },
	}

	sessions := session.NewMap()
	q := protect.New(5)
	handler := proxy.NewPlaywrightHandler(sessions, q, &stubManager{starter: &stubStarter{svc: svc}})

	hubSrv := httptest.NewServer(handler)
	defer hubSrv.Close()

	hubWS := "ws" + hubSrv.URL[4:] + "/?version=1.60.0"
	client, _, err := websocket.DefaultDialer.Dial(hubWS, nil)
	require.NoError(t, err)
	defer client.Close()

	// Client → Container
	require.NoError(t, client.WriteMessage(websocket.TextMessage, []byte("hello")))
	select {
	case msg := <-fromClient:
		assert.Equal(t, "hello", string(msg))
	case <-time.After(2 * time.Second):
		t.Fatal("message from client did not reach container")
	}

	// Container → Client
	toClient <- []byte("world")
	_, reply, err := client.ReadMessage()
	require.NoError(t, err)
	assert.Equal(t, "world", string(reply))

	_ = cancelCalled
}

func TestPlaywrightHandler_ClientClose_CancelsSession(t *testing.T) {
	containerSrv, _, _ := containerWS(t)
	defer containerSrv.Close()

	cancelCalled := false
	svc := &service.StartedService{
		URL:         wsURL(containerSrv),
		Protocol:    session.ProtocolPlaywright,
		ContainerID: "pw-002",
		Cancel:      func() { cancelCalled = true },
	}

	sessions := session.NewMap()
	q := protect.New(5)
	handler := proxy.NewPlaywrightHandler(sessions, q, &stubManager{starter: &stubStarter{svc: svc}})

	hubSrv := httptest.NewServer(handler)
	defer hubSrv.Close()

	client, _, err := websocket.DefaultDialer.Dial("ws"+hubSrv.URL[4:]+"/?version=1.60.0", nil)
	require.NoError(t, err)

	// Let session register
	time.Sleep(50 * time.Millisecond)
	assert.Equal(t, 1, sessions.Len())

	client.Close()
	time.Sleep(200 * time.Millisecond)

	assert.True(t, cancelCalled, "Cancel must be called when client disconnects")
	assert.Equal(t, 0, sessions.Len(), "session must be removed after client disconnect")
}

func TestPlaywrightHandler_UnknownVersion_ClosesWithError(t *testing.T) {
	sessions := session.NewMap()
	q := protect.New(5)
	handler := proxy.NewPlaywrightHandler(sessions, q, &stubManager{starter: nil})

	hubSrv := httptest.NewServer(handler)
	defer hubSrv.Close()

	conn, resp, err := websocket.DefaultDialer.Dial("ws"+hubSrv.URL[4:]+"/?version=9.99.0", nil)
	if err == nil {
		defer conn.Close()
		// Should receive a close frame
		_, _, readErr := conn.ReadMessage()
		assert.Error(t, readErr, "connection should be closed by hub")
	} else {
		// Connection rejected at HTTP level is also acceptable
		assert.NotNil(t, resp)
	}

	assert.Equal(t, 0, sessions.Len(), "no session must be stored for unknown version")
}
