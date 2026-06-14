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

func TestQueue_Drop_ReleasesSlotWithoutCreatingSession(t *testing.T) {
	q := protect.New(1)
	handlerEntered := make(chan struct{})
	handlerShouldExit := make(chan struct{})

	go func() {
		q.Protect(func(w http.ResponseWriter, r *http.Request) {
			close(handlerEntered)
			<-handlerShouldExit
			// Drop instead of Create+Release — simulates startup failure.
			q.Drop()
		})(httptest.NewRecorder(), httptest.NewRequest(http.MethodGet, "/", nil))
	}()
	<-handlerEntered

	// A second request must be unblocked after Drop frees the slot.
	secondDone := make(chan struct{})
	go func() {
		q.Protect(func(w http.ResponseWriter, r *http.Request) {
			q.Create()
			defer q.Release()
		})(httptest.NewRecorder(), httptest.NewRequest(http.MethodGet, "/", nil))
		close(secondDone)
	}()

	// At this point the slot is still held — second must wait.
	select {
	case <-secondDone:
		t.Fatal("second request should be blocked while first holds the slot")
	case <-time.After(50 * time.Millisecond):
	}

	close(handlerShouldExit) // trigger Drop

	select {
	case <-secondDone:
	case <-time.After(500 * time.Millisecond):
		t.Fatal("second request must unblock after Drop releases the slot")
	}

	assert.Equal(t, 0, q.Used(), "used count must be 0 after Release")
}

func TestQueue_Pending_CountTracksLifecycle(t *testing.T) {
	q := protect.New(2)

	// No pending slots initially.
	assert.Equal(t, 0, q.Pending())

	handlerReady := make(chan struct{})
	handlerExit := make(chan struct{})

	go func() {
		q.Protect(func(w http.ResponseWriter, r *http.Request) {
			// After Protect() returns, a pending slot has been acquired.
			close(handlerReady)
			<-handlerExit
			// Drop instead of Create so the pending slot is freed without Used.
			q.Drop()
		})(httptest.NewRecorder(), httptest.NewRequest(http.MethodGet, "/", nil))
	}()
	<-handlerReady

	assert.Equal(t, 1, q.Pending(), "pending count must be 1 inside handler before Create/Drop")
	close(handlerExit)
	time.Sleep(20 * time.Millisecond) // let Drop execute
	assert.Equal(t, 0, q.Pending(), "pending count must be 0 after Drop")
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
