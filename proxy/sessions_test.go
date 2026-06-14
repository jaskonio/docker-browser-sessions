package proxy_test

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/docker-navigator/docker-session/proxy"
	"github.com/docker-navigator/docker-session/session"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// TestSessionsHandler_ReturnsEmptyArray verifies that with zero sessions the
// handler encodes an empty JSON array ("[]") rather than null.
func TestSessionsHandler_ReturnsEmptyArray(t *testing.T) {
	sessions := session.NewMap()
	handler := proxy.NewSessionsHandler(sessions)

	req := httptest.NewRequest(http.MethodGet, "/sessions", nil)
	rw := httptest.NewRecorder()
	handler.ServeHTTP(rw, req)

	require.Equal(t, http.StatusOK, rw.Code)
	require.Equal(t, "application/json", rw.Header().Get("Content-Type"))

	var got []map[string]any
	require.NoError(t, json.NewDecoder(rw.Body).Decode(&got))
	assert.NotNil(t, got, "JSON must decode to non-nil slice (not null)")
	assert.Len(t, got, 0)
}

// TestSessionsHandler_ReturnsSessions verifies that active sessions are listed
// with correct fields, and that LastActivity is populated via GetLastActivity.
func TestSessionsHandler_ReturnsSessions(t *testing.T) {
	sessions := session.NewMap()

	s := &session.Session{
		Protocol:    session.ProtocolSelenium,
		ContainerID: "ctr-abc",
		VNCAddr:     "127.0.0.1:5900",
		Name:        "my-session",
		Group:       "ci",
	}
	s.SetLastActivity(time.Now())
	sessions.Put("sess-id-1", s)

	handler := proxy.NewSessionsHandler(sessions)

	req := httptest.NewRequest(http.MethodGet, "/sessions", nil)
	rw := httptest.NewRecorder()
	handler.ServeHTTP(rw, req)

	require.Equal(t, http.StatusOK, rw.Code)

	var got []map[string]any
	require.NoError(t, json.NewDecoder(rw.Body).Decode(&got))
	require.Len(t, got, 1)

	assert.Equal(t, "sess-id-1", got[0]["id"])
	assert.Equal(t, "selenium", got[0]["protocol"])
	assert.Equal(t, "ctr-abc", got[0]["containerId"])
	assert.Equal(t, "127.0.0.1:5900", got[0]["vncAddr"])
	assert.Equal(t, "my-session", got[0]["name"])
	assert.Equal(t, "ci", got[0]["group"])
	assert.NotEmpty(t, got[0]["lastActivity"])
}
