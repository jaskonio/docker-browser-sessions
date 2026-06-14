package proxy

import (
	"net/http"
	"strings"
	"unicode"
)

const (
	defaultGroup    = "default"
	maxHeaderLen    = 256
)

// sanitiseHeaderValue removes control characters (anything below 0x20, including
// CR, LF, and TAB) from a header value to prevent log injection and response
// splitting. Printable space (0x20) is preserved. Truncates at maxHeaderLen runes.
// Single-pass: no intermediate string allocation from strings.Map, no []rune copy.
func sanitiseHeaderValue(s string) string {
	var b strings.Builder
	b.Grow(len(s))
	count := 0
	for _, r := range s {
		if unicode.IsControl(r) {
			continue
		}
		if count >= maxHeaderLen {
			break
		}
		b.WriteRune(r)
		count++
	}
	return b.String()
}

// sessionName returns the X-Session-Name header value, falling back to containerID.
func sessionName(r *http.Request, containerID string) string {
	if name := sanitiseHeaderValue(r.Header.Get("X-Session-Name")); name != "" {
		return name
	}
	return containerID
}

// sessionGroup returns the X-Session-Group header value, falling back to "default".
func sessionGroup(r *http.Request) string {
	if group := sanitiseHeaderValue(r.Header.Get("X-Session-Group")); group != "" {
		return group
	}
	return defaultGroup
}
