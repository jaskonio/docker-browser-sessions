package session

import (
	"net/url"
	"sync"
	"time"
)

type Protocol string

const (
	ProtocolSelenium   Protocol = "selenium"
	ProtocolPlaywright Protocol = "playwright"
)

type Session struct {
	Protocol     Protocol
	URL          *url.URL
	ContainerID  string
	Cancel       func()
	LastActivity time.Time
	VNCAddr      string // empty if VNC is not configured for this session
	Name         string
	Group        string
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

// UpdateActivity updates the LastActivity field of the session identified by k
// under the write lock, preventing data races on the time.Time field.
func (m *Map) UpdateActivity(k string) {
	m.l.Lock()
	defer m.l.Unlock()
	if s, ok := m.m[k]; ok {
		s.LastActivity = time.Now()
	}
}
