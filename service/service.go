package service

import (
	"context"
	"math/rand"
	"net/url"
	"time"

	"github.com/docker-navigator/docker-session/session"
)

// StartedService holds everything needed to proxy traffic to a running container.
type StartedService struct {
	URL         *url.URL
	Protocol    session.Protocol
	ContainerID string
	Cancel      func()
	VNCAddr     string // empty if VNC is not configured for this image
}

// Starter creates a container session and returns a ready-to-proxy service.
type Starter interface {
	StartWithCancel(ctx context.Context) (*StartedService, error)
}

// Manager picks the correct Starter for a given protocol, browser, and version.
type Manager interface {
	Find(protocol session.Protocol, name, version string, requestID uint64) (Starter, bool)
}

// BackoffDelay returns a jittered exponential backoff duration.
// attempt is 0-based: the first retry gets base, the second gets 2*base, etc.
// Each delay is multiplied by a random factor in [0.5, 1.0).
// The result is capped at max.
func BackoffDelay(attempt int, base, max time.Duration) time.Duration {
	d := base
	for i := 0; i < attempt; i++ {
		d *= 2
		if d >= max {
			d = max
			break
		}
	}
	if d > max {
		d = max
	}
	if d <= 0 {
		d = base
	}
	// Jitter: [0.5, 1.0) * d
	jitter := time.Duration(float64(d) * (0.5 + rand.Float64()*0.5))
	if jitter < time.Millisecond {
		jitter = time.Millisecond
	}
	return jitter
}
