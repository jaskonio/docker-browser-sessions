package reaper_test

import (
	"testing"
	"time"

	"github.com/docker-navigator/docker-session/internal/reaper"
	"github.com/docker-navigator/docker-session/session"
	"github.com/stretchr/testify/assert"
)

func expiredSession(cancel func()) *session.Session {
	s := &session.Session{Cancel: cancel}
	s.SetLastActivity(time.Now().Add(-10 * time.Minute))
	return s
}

func liveSession(cancel func()) *session.Session {
	s := &session.Session{Cancel: cancel}
	s.SetLastActivity(time.Now())
	return s
}

func TestReap_CancelsOnlyExpiredSessions(t *testing.T) {
	sessions := session.NewMap()

	expiredCancelled := false
	sessions.Put("expired", expiredSession(func() { expiredCancelled = true }))

	liveCancelled := false
	sessions.Put("live", liveSession(func() { liveCancelled = true }))

	reaper.Reap(sessions, 5*time.Minute)

	assert.True(t, expiredCancelled, "expired session must be cancelled")
	assert.False(t, liveCancelled, "live session must not be cancelled")
}

func TestReap_NilCancel_DoesNotPanic(t *testing.T) {
	sessions := session.NewMap()
	s := &session.Session{} // Cancel is nil
	s.SetLastActivity(time.Now().Add(-10 * time.Minute))
	sessions.Put("no-cancel", s)

	assert.NotPanics(t, func() {
		reaper.Reap(sessions, time.Second)
	})
}

func TestReap_EmptySessions_DoesNothing(t *testing.T) {
	sessions := session.NewMap()
	assert.NotPanics(t, func() {
		reaper.Reap(sessions, time.Minute)
	})
}

func TestReap_SessionJustBelowThreshold_IsNotCancelled(t *testing.T) {
	sessions := session.NewMap()
	cancelled := false
	s := &session.Session{Cancel: func() { cancelled = true }}
	// 4m59s idle — just under 5m threshold
	s.SetLastActivity(time.Now().Add(-(5*time.Minute - time.Second)))
	sessions.Put("recent", s)

	reaper.Reap(sessions, 5*time.Minute)

	assert.False(t, cancelled, "session below idle threshold must not be cancelled")
}

func TestReap_CancelCanRemoveFromMap_NoDeadlock(t *testing.T) {
	// Ensures that Cancel calling sessions.Remove (write lock) does not
	// deadlock against the read lock held by sessions.Each inside Reap.
	sessions := session.NewMap()

	done := make(chan struct{})
	s := expiredSession(func() {
		sessions.Remove("expired")
		close(done)
	})
	sessions.Put("expired", s)

	go reaper.Reap(sessions, time.Second)

	select {
	case <-done:
	case <-time.After(2 * time.Second):
		t.Fatal("deadlock: Cancel inside Reap blocked on session map write lock")
	}
}
