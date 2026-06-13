package protect

import (
	"math"
	"net/http"
)

// Queue is a channel-based semaphore that limits concurrent sessions.
// Adapted from github.com/aerokube/selenoid/protect.
type Queue struct {
	limit   chan struct{}
	queued  chan struct{}
	pending chan struct{}
	used    chan struct{}
}

// New creates a Queue with the given capacity.
func New(size int) *Queue {
	return &Queue{
		limit:   make(chan struct{}, size),
		queued:  make(chan struct{}, math.MaxInt32),
		pending: make(chan struct{}, math.MaxInt32),
		used:    make(chan struct{}, math.MaxInt32),
	}
}

// Protect wraps a handler, blocking until a slot is available or the client disconnects.
func (q *Queue) Protect(next http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		go func() { q.queued <- struct{}{} }()
		select {
		case <-r.Context().Done():
			<-q.queued
			return
		case q.limit <- struct{}{}:
			q.pending <- struct{}{}
		}
		<-q.queued
		next.ServeHTTP(w, r)
	}
}

// Create moves a pending slot to used. Call after the container is confirmed started.
func (q *Queue) Create() {
	q.used <- <-q.pending
}

// Release frees a used slot. Call when a session ends.
func (q *Queue) Release() {
	<-q.limit
	<-q.used
}

// Drop frees a pending slot without promoting to used. Call on startup failure.
func (q *Queue) Drop() {
	<-q.limit
	<-q.pending
}

func (q *Queue) Used() int    { return len(q.used) }
func (q *Queue) Pending() int { return len(q.pending) }
func (q *Queue) Queued() int  { return len(q.queued) }
