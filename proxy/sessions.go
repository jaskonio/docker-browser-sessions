package proxy

import (
	"encoding/json"
	"net/http"
	"time"

	"github.com/docker-navigator/docker-session/session"
)

type sessionInfo struct {
	ID           string    `json:"id"`
	Protocol     string    `json:"protocol"`
	ContainerID  string    `json:"containerId"`
	VNCAddr      string    `json:"vncAddr,omitempty"`
	LastActivity time.Time `json:"lastActivity"`
	Name         string    `json:"name"`
	Group        string    `json:"group"`
}

// NewSessionsHandler returns a handler that lists all active sessions as JSON.
func NewSessionsHandler(sessions *session.Map) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		var list []sessionInfo
		sessions.Each(func(id string, s *session.Session) {
			list = append(list, sessionInfo{
				ID:           id,
				Protocol:     string(s.Protocol),
				ContainerID:  s.ContainerID,
				VNCAddr:      s.VNCAddr,
				LastActivity: s.LastActivity,
				Name:         s.Name,
				Group:        s.Group,
			})
		})
		if list == nil {
			list = []sessionInfo{}
		}
		w.Header().Set("Content-Type", "application/json")
		json.NewEncoder(w).Encode(list) //nolint:errcheck
	}
}
