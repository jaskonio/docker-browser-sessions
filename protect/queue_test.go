package protect_test

import (
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/docker-navigator/docker-session/protect"
	"github.com/stretchr/testify/assert"
)

func TestQueue_AcquireAndRelease(t *testing.T) {
	q := protect.New(2)
	called := false

	handler := q.Protect(func(w http.ResponseWriter, r *http.Request) {
		q.Create()
		defer q.Release()
		called = true
		w.WriteHeader(http.StatusOK)
	})

	req := httptest.NewRequest(http.MethodGet, "/", nil)
	handler(httptest.NewRecorder(), req)

	assert.True(t, called)
	assert.Equal(t, 0, q.Used())
}

func TestQueue_AtCapacityBlocksUntilRelease(t *testing.T) {
	q := protect.New(1)
	started := make(chan struct{})
	release := make(chan struct{})

	go func() {
		q.Protect(func(w http.ResponseWriter, r *http.Request) {
			q.Create()
			close(started)
			<-release
			q.Release()
		})(httptest.NewRecorder(), httptest.NewRequest(http.MethodGet, "/", nil))
	}()
	<-started

	done := make(chan struct{})
	go func() {
		q.Protect(func(w http.ResponseWriter, r *http.Request) {
			q.Create()
			defer q.Release()
		})(httptest.NewRecorder(), httptest.NewRequest(http.MethodGet, "/", nil))
		close(done)
	}()

	select {
	case <-done:
		t.Fatal("second request should be blocked while first holds the slot")
	case <-time.After(50 * time.Millisecond):
	}

	close(release)

	select {
	case <-done:
	case <-time.After(500 * time.Millisecond):
		t.Fatal("second request should unblock after first releases")
	}
}

func TestQueue_TwoQueuesAreIndependent(t *testing.T) {
	seleniumQ := protect.New(1)
	playwrightQ := protect.New(1)

	release := make(chan struct{})

	// Fill the Selenium queue
	go func() {
		seleniumQ.Protect(func(w http.ResponseWriter, r *http.Request) {
			seleniumQ.Create()
			<-release
			seleniumQ.Release()
		})(httptest.NewRecorder(), httptest.NewRequest(http.MethodGet, "/", nil))
	}()
	time.Sleep(20 * time.Millisecond)

	// Playwright queue must be unaffected
	done := make(chan struct{})
	go func() {
		playwrightQ.Protect(func(w http.ResponseWriter, r *http.Request) {
			playwrightQ.Create()
			defer playwrightQ.Release()
		})(httptest.NewRecorder(), httptest.NewRequest(http.MethodGet, "/", nil))
		close(done)
	}()

	select {
	case <-done:
		// Expected: playwright not blocked
	case <-time.After(500 * time.Millisecond):
		t.Fatal("playwright queue must not be blocked by a full selenium queue")
	}

	close(release)
}
