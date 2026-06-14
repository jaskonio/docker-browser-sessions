package service

import (
	"context"
	"fmt"
	"log"
	"net/url"
	"time"

	"github.com/docker-navigator/docker-session/config"
	"github.com/docker-navigator/docker-session/session"
	"github.com/gorilla/websocket"
)

const (
	backoffBase = 200 * time.Millisecond
	backoffMax  = 3 * time.Second
)

type playwrightDocker struct {
	client  DockerClient
	cfg     config.PlaywrightVersion
	timeout time.Duration
}

func NewPlaywrightStarter(client DockerClient, cfg config.PlaywrightVersion, timeout time.Duration) Starter {
	if timeout == 0 {
		timeout = defaultStartupTimeout
	}
	return &playwrightDocker{client: client, cfg: cfg, timeout: timeout}
}

func (p *playwrightDocker) StartWithCancel(ctx context.Context) (*StartedService, error) {
	// Derive a lifecycle context that respects both the caller's cancellation
	// and the startup timeout. Cleanup always uses context.Background() so
	// that stopped/removed containers are never orphaned.
	lifecycleCtx, cancel := context.WithTimeout(ctx, p.timeout)
	defer cancel()

	ports := []string{p.cfg.Port}
	if p.cfg.VNCPort != "" {
		ports = append(ports, p.cfg.VNCPort)
	}
	log.Printf("[playwright] creating container image=%s port=%s", p.cfg.Image, p.cfg.Port)
	resp, err := p.client.ContainerCreate(lifecycleCtx,
		ContainerConfig{Image: p.cfg.Image, Cmd: p.cfg.Command},
		HostConfig{Ports: ports},
		"",
	)
	if err != nil {
		return nil, fmt.Errorf("playwright: create container: %w", err)
	}
	log.Printf("[playwright] container created id=%s", short(resp.ID))

	if err := p.client.ContainerStart(lifecycleCtx, resp.ID); err != nil {
		_ = p.client.ContainerRemove(context.Background(), resp.ID)
		return nil, fmt.Errorf("playwright: start container %s: %w", short(resp.ID), err)
	}
	log.Printf("[playwright] container started id=%s", short(resp.ID))

	info, err := p.client.ContainerInspect(lifecycleCtx, resp.ID)
	if err != nil {
		_ = p.client.ContainerStop(context.Background(), resp.ID)
		_ = p.client.ContainerRemove(context.Background(), resp.ID)
		return nil, fmt.Errorf("playwright: inspect container %s: %w", short(resp.ID), err)
	}
	hostPort := info.Ports[p.cfg.Port]
	log.Printf("[playwright] container port binding: %s → %s", short(resp.ID), hostPort)

	wsURL := fmt.Sprintf("ws://%s", hostPort)
	log.Printf("[playwright] waiting for WS readiness at %s (timeout=%s)", wsURL, p.timeout)
	if err := waitWS(lifecycleCtx, wsURL); err != nil {
		_ = p.client.ContainerStop(context.Background(), resp.ID)
		_ = p.client.ContainerRemove(context.Background(), resp.ID)
		return nil, fmt.Errorf("playwright: container %s not ready: %w", short(resp.ID), err)
	}
	log.Printf("[playwright] container ready id=%s url=%s", short(resp.ID), wsURL)

	serviceURL, _ := url.Parse(wsURL)
	cancelFn := func() {
		log.Printf("[playwright] cancelling container %s", short(resp.ID))
		_ = p.client.ContainerStop(context.Background(), resp.ID)
		_ = p.client.ContainerRemove(context.Background(), resp.ID)
	}

	return &StartedService{
		URL:         serviceURL,
		Protocol:    session.ProtocolPlaywright,
		ContainerID: resp.ID,
		Cancel:      cancelFn,
		VNCAddr:     info.Ports[p.cfg.VNCPort],
	}, nil
}

// short returns the first 12 chars of a container ID, or the full string if shorter.
func short(id string) string {
	if len(id) > 12 {
		return id[:12]
	}
	return id
}

// waitWS probes the container by completing a real WebSocket handshake and
// immediately closing the connection. A TCP-only dial is insufficient because
// playwright run-server (Node.js) can accept TCP connections before it is ready
// to serve HTTP/WebSocket requests, causing the first real dial to get
// "unexpected EOF". Only a successful WS handshake confirms the server is up.
// Retries use exponential backoff with jitter until ctx is cancelled.
func waitWS(ctx context.Context, rawURL string) error {
	d := &websocket.Dialer{HandshakeTimeout: 2 * time.Second}
	baseDelay := backoffBase
	maxDelay := backoffMax
	attempt := 0
	var lastErr error
	for ctx.Err() == nil {
		conn, _, err := d.DialContext(ctx, rawURL, nil)
		if err == nil {
			conn.Close()
			return nil
		}
		lastErr = err

		delay := BackoffDelay(attempt, baseDelay, maxDelay)
		select {
		case <-time.After(delay):
		case <-ctx.Done():
			return fmt.Errorf("%s not ready (last error: %v)", rawURL, lastErr)
		}
		attempt++
	}
	return fmt.Errorf("%s not ready (last error: %v)", rawURL, lastErr)
}
