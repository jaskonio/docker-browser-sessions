package session

import (
	"net/http/httputil"
	"net/url"
	"sync"
	"sync/atomic"
	"time"
)

type Protocol string

const (
	ProtocolSelenium   Protocol = "selenium"
	ProtocolPlaywright Protocol = "playwright"
)

type Session struct {
	Protocol    Protocol
	URL         *url.URL
	ContainerID string
	Cancel      func()
	// lastActivity stores Unix nanoseconds; access via SetLastActivity/GetLastActivity.
	lastActivity atomic.Int64
	VNCAddr      string // empty if VNC is not configured for this session
	Name         string
	Group        string
	// Proxy is a cached reverse proxy for Selenium sessions. Created once on
	// session registration and reused for all subsequent requests to avoid
	// allocating a new transport on every WebDriver command.
	Proxy *httputil.ReverseProxy
}

// SetLastActivity stores t atomically; safe to call from multiple goroutines
// without holding any map lock.
func (s *Session) SetLastActivity(t time.Time) {
	s.lastActivity.Store(t.UnixNano())
}

// GetLastActivity returns the last recorded activity time.
func (s *Session) GetLastActivity() time.Time {
	return time.Unix(0, s.lastActivity.Load())
}

type Map struct {
	m map[string]*Session
	l sync.RWMutex
}

func NewMap() *Map {
	return &Map{m: make(map[string]*Session)}
}

func (m *Map) Get(k string) (*Session, bool) {
	m.l.RLock()
	defer m.l.RUnlock()
	s, ok := m.m[k]
	return s, ok
}

func (m *Map) Put(k string, v *Session) {
	m.l.Lock()
	defer m.l.Unlock()
	m.m[k] = v
}

func (m *Map) Remove(k string) {
	m.l.Lock()
	defer m.l.Unlock()
	delete(m.m, k)
}

func (m *Map) Each(fn func(k string, v *Session)) {
	m.l.RLock()
	defer m.l.RUnlock()
	for k, v := range m.m {
		fn(k, v)
	}
}

func (m *Map) Len() int {
	m.l.RLock()
	defer m.l.RUnlock()
	return len(m.m)
}

// UpdateActivity updates the session's last-activity timestamp without
// acquiring the map write lock. It takes a read lock only to retrieve the
// *Session pointer, then updates the atomic field directly on the struct.
func (m *Map) UpdateActivity(k string) {
	m.l.RLock()
	s, ok := m.m[k]
	m.l.RUnlock()
	if ok {
		s.SetLastActivity(time.Now())
	}
}
