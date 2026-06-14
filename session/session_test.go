// Run with: go test -race ./session/...
package session_test

import (
	"sync"
	"testing"
	"time"

	"github.com/docker-navigator/docker-session/session"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// TestUpdateActivity_NoConcurrentRace verifies that many goroutines calling
// UpdateActivity concurrently neither panic nor corrupt the session map.
// Run with -race to detect any races.
func TestUpdateActivity_NoConcurrentRace(t *testing.T) {
	const key = "sess-1"
	m := session.NewMap()
	s := &session.Session{}
	s.SetLastActivity(time.Now())
	m.Put(key, s)

	var wg sync.WaitGroup
	for i := 0; i < 100; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			m.UpdateActivity(key)
		}()
	}
	wg.Wait()

	// Verify the session is still retrievable and activity was updated.
	got, ok := m.Get(key)
	require.True(t, ok)
	assert.False(t, got.GetLastActivity().IsZero())
}

// TestSession_SetGetLastActivity verifies the atomic accessor round-trips correctly.
func TestSession_SetGetLastActivity(t *testing.T) {
	s := &session.Session{}
	now := time.Now().Truncate(time.Nanosecond)
	s.SetLastActivity(now)
	got := s.GetLastActivity()
	// UnixNano round-trip should be exact.
	assert.Equal(t, now.UnixNano(), got.UnixNano())
}

// TestMap_Each_CancelOutsideLock demonstrates the safe snapshot-then-cancel
// pattern: Cancel calls m.Remove (write lock) — calling it inside Each (read
// lock) would deadlock. The test verifies no deadlock when it's done outside.
func TestMap_Each_CancelOutsideLock(t *testing.T) {
	m := session.NewMap()

	// Populate sessions whose Cancel calls m.Remove.
	for _, id := range []string{"a", "b", "c"} {
		id := id // capture
		s := &session.Session{}
		s.SetLastActivity(time.Now())
		s.Cancel = func() { m.Remove(id) }
		m.Put(id, s)
	}

	require.Equal(t, 3, m.Len())

	// Collect snapshot under read lock (Each), then cancel outside.
	type entry struct {
		id     string
		cancel func()
	}
	var dead []entry
	m.Each(func(id string, s *session.Session) {
		dead = append(dead, entry{id: id, cancel: s.Cancel})
	})

	// Calling Cancel here — outside Each — must not deadlock.
	done := make(chan struct{})
	go func() {
		for _, d := range dead {
			d.cancel()
		}
		close(done)
	}()

	select {
	case <-done:
	case <-time.After(2 * time.Second):
		t.Fatal("deadlock detected: Cancel inside post-Each loop did not complete")
	}

	assert.Equal(t, 0, m.Len())
}
