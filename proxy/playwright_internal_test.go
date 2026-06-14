// Internal tests for unexported proxy functions.
package proxy

import (
	"net/http"
	"net/http/httptest"
	"sync"
	"testing"
	"time"

	"github.com/gorilla/websocket"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// testUpgrader is used in internal tests for dialContainerWS retry tests.
var testUpgrader = websocket.Upgrader{CheckOrigin: func(r *http.Request) bool { return true }}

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

// --- jitteredDelay tests ---

func TestJitteredDelay_Progression(t *testing.T) {
	base := 200 * time.Millisecond
	max := 3 * time.Second

	// Run multiple trials and check bounds.
	for trial := 0; trial < 100; trial++ {
		d0 := jitteredDelay(0, base, max)
		assert.GreaterOrEqual(t, d0, 100*time.Millisecond) // base * 0.5
		assert.Less(t, d0, 400*time.Millisecond)           // base * 2 * 1.0 (exclusive)

		d1 := jitteredDelay(1, base, max)
		assert.GreaterOrEqual(t, d1, 200*time.Millisecond) // base * 2 * 0.5
		assert.Less(t, d1, 800*time.Millisecond)           // base * 4 * 1.0 (exclusive)

		d2 := jitteredDelay(2, base, max)
		assert.GreaterOrEqual(t, d2, 400*time.Millisecond)
		assert.Less(t, d2, 1600*time.Millisecond)
	}
}

func TestJitteredDelay_Cap(t *testing.T) {
	base := 200 * time.Millisecond
	max := 3 * time.Second

	for trial := 0; trial < 100; trial++ {
		d := jitteredDelay(10, base, max) // 200 * 2^10 = 204.8s → capped
		assert.LessOrEqual(t, d, max)
		assert.GreaterOrEqual(t, d, max/2) // jitter halves it
	}
}

func TestJitteredDelay_ZeroBaseUsesDefault(t *testing.T) {
	d := jitteredDelay(0, 0, time.Second)
	assert.GreaterOrEqual(t, d, time.Millisecond)
	assert.Less(t, d, 2*time.Second)
}

// --- dialContainerWS tests ---

// retryWSServer returns a test WS server that rejects connections attemptLimit
// times (with HTTP error) and then upgrades on the next connection.
// It returns the server, and a channel that reports the total number of
// connection attempts.
func retryWSServer(t *testing.T, attemptLimit int) (*httptest.Server, <-chan int) {
	t.Helper()
	var mu sync.Mutex
	count := 0

	done := make(chan int, 1)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		mu.Lock()
		count++
		thisAttempt := count
		mu.Unlock()

		if thisAttempt <= attemptLimit {
			// Reject with HTTP error — websocket.Dial returns err.
			http.Error(w, "not ready", http.StatusServiceUnavailable)
			return
		}
		conn, err := testUpgrader.Upgrade(w, r, nil)
		if err != nil {
			return
		}
		conn.Close()
	}))
	t.Cleanup(srv.Close)

	go func() {
		// Wait for the handler goroutines to finish, then report final count.
		time.Sleep(50 * time.Millisecond)
		mu.Lock()
		done <- count
		mu.Unlock()
	}()

	return srv, done
}

func TestDialContainerWS_SucceedsOnFirstAttempt(t *testing.T) {
	srv, _ := retryWSServer(t, 0) // accept immediately (attemptLimit=0 means first succeeds)
	wsURL := "ws" + srv.URL[4:] + "/"

	origSleep := timeSleep
	timeSleep = func(d time.Duration) { t.Errorf("unexpected sleep: %v", d) }
	defer func() { timeSleep = origSleep }()

	conn, err := dialContainerWS(wsURL, nil, 3)
	require.NoError(t, err)
	conn.Close()
}

func TestDialContainerWS_RetriesThenSucceeds(t *testing.T) {
	srv, attemptsCh := retryWSServer(t, 1) // fail once, succeed second time
	wsURL := "ws" + srv.URL[4:] + "/"

	var sleeps []time.Duration
	var muSleep sync.Mutex
	origSleep := timeSleep
	timeSleep = func(d time.Duration) {
		muSleep.Lock()
		sleeps = append(sleeps, d)
		muSleep.Unlock()
	}
	defer func() { timeSleep = origSleep }()

	conn, err := dialContainerWS(wsURL, nil, 3)
	require.NoError(t, err)
	conn.Close()

	// Must have slept exactly once — one retry before second attempt.
	muSleep.Lock()
	assert.Len(t, sleeps, 1, "expected one retry-delay sleep")
	muSleep.Unlock()

	attempts := <-attemptsCh
	assert.Equal(t, 2, attempts, "expected 2 connection attempts (1 fail + 1 success)")
}

func TestDialContainerWS_AllAttemptsFail(t *testing.T) {
	srv, attemptsCh := retryWSServer(t, 99) // always reject
	wsURL := "ws" + srv.URL[4:] + "/"

	var sleeps int
	var muSleep sync.Mutex
	origSleep := timeSleep
	timeSleep = func(d time.Duration) {
		muSleep.Lock()
		sleeps++
		muSleep.Unlock()
	}
	defer func() { timeSleep = origSleep }()

	_, err := dialContainerWS(wsURL, nil, 3)
	require.Error(t, err)

	muSleep.Lock()
	assert.Equal(t, 2, sleeps, "expected 2 retry-delay sleeps for 3 total attempts")
	muSleep.Unlock()

	attempts := <-attemptsCh
	assert.Equal(t, 3, attempts, "expected 3 failed connection attempts")
}

func TestDialContainerWS_NoRetryWhenZeroAttempts(t *testing.T) {
	srv, _ := retryWSServer(t, 0)
	wsURL := "ws" + srv.URL[4:] + "/"

	origSleep := timeSleep
	timeSleep = func(d time.Duration) { t.Errorf("unexpected sleep: %v", d) }
	defer func() { timeSleep = origSleep }()

	_, err := dialContainerWS(wsURL, nil, 0)
	require.Error(t, err, "must return error with zero attempts")
}

// TestDialContainerWS_BoundedDelay verifies that the delay used between
// retries never exceeds maxDelay, even with many retries.
func TestDialContainerWS_BoundedDelay(t *testing.T) {
	max := 3 * time.Second
	for attempt := 0; attempt < 20; attempt++ {
		d := jitteredDelay(attempt, 200*time.Millisecond, max)
		assert.LessOrEqual(t, d, max, "attempt %d: delay %s exceeds max %s", attempt, d, max)
		assert.GreaterOrEqual(t, d, time.Millisecond, "attempt %d: delay %s too small", attempt, d)
	}
}
