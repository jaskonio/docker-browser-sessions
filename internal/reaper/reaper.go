package reaper

import (
	"log"
	"time"

	"github.com/docker-navigator/docker-session/session"
)

// Reap cancels sessions whose last activity exceeds idleTimeout.
// It collects expired sessions under a read lock and cancels them outside the lock,
// preventing deadlock when Cancel calls session.Map.Remove (which needs a write lock).
func Reap(sessions *session.Map, idleTimeout time.Duration) {
	type entry struct {
		id     string
		cancel func()
	}
	var dead []entry
	sessions.Each(func(id string, s *session.Session) {
		if time.Since(s.GetLastActivity()) > idleTimeout {
			dead = append(dead, entry{id: id, cancel: s.Cancel})
		}
	})
	for _, d := range dead {
		log.Printf("[reaper] idle session %s — cancelling", d.id)
		if d.cancel != nil {
			d.cancel()
		}
	}
}
