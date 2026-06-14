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
// splitting. Printable space (0x20) is preserved.
func sanitiseHeaderValue(s string) string {
	s = strings.Map(func(r rune) rune {
		if unicode.IsControl(r) {
			return -1
		}
		return r
	}, s)
	if runes := []rune(s); len(runes) > maxHeaderLen {
		s = string(runes[:maxHeaderLen])
	}
	return s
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
