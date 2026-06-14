package proxy

import "net/http"

const defaultGroup = "default"

// sessionName returns the X-Session-Name header value, falling back to containerID.
func sessionName(r *http.Request, containerID string) string {
	if name := r.Header.Get("X-Session-Name"); name != "" {
		return name
	}
	return containerID
}

// sessionGroup returns the X-Session-Group header value, falling back to "default".
func sessionGroup(r *http.Request) string {
	if group := r.Header.Get("X-Session-Group"); group != "" {
		return group
	}
	return defaultGroup
}
