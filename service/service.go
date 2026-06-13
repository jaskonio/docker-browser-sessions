package service

import (
	"net/url"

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
	StartWithCancel() (*StartedService, error)
}

// Manager picks the correct Starter for a given protocol, browser, and version.
type Manager interface {
	Find(protocol session.Protocol, name, version string, requestID uint64) (Starter, bool)
}
