// Internal tests for unexported proxy functions.
package proxy

import (
	"net/http"
	"testing"

	"github.com/stretchr/testify/assert"
)

// TestForwardHeaders_ExcludesSkipHeaders verifies that WebSocket handshake
// headers are stripped and that custom headers are forwarded.
func TestForwardHeaders_ExcludesSkipHeaders(t *testing.T) {
	input := http.Header{
		"Upgrade":                  []string{"websocket"},
		"Connection":               []string{"Upgrade"},
		"Host":                     []string{"example.com"},
		"Origin":                   []string{"http://example.com"},
		"Sec-Websocket-Key":        []string{"dGhlIHNhbXBsZSBub25jZQ=="},
		"Sec-Websocket-Version":    []string{"13"},
		"Sec-Websocket-Extensions": []string{"permessage-deflate"},
		"Sec-Websocket-Protocol":   []string{"chat"},
		"X-Playwright-Browser":     []string{"chromium"},
		"X-Custom-Header":          []string{"my-value"},
	}

	got := forwardHeaders(input)

	// WebSocket handshake headers must be absent.
	for _, blocked := range []string{
		"Upgrade", "Connection", "Host", "Origin",
		"Sec-Websocket-Key", "Sec-Websocket-Version",
		"Sec-Websocket-Extensions", "Sec-Websocket-Protocol",
	} {
		assert.Empty(t, got[blocked], "header %q must be excluded", blocked)
	}

	// Custom headers must be forwarded.
	assert.Equal(t, []string{"chromium"}, got["X-Playwright-Browser"])
	assert.Equal(t, []string{"my-value"}, got["X-Custom-Header"])
}
