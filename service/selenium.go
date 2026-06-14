package service

import (
	"context"
	"fmt"
	"net/http"
	"net/url"
	"time"

	"github.com/docker-navigator/docker-session/config"
	"github.com/docker-navigator/docker-session/session"
)

const defaultStartupTimeout = 30 * time.Second

// probeClient is a shared HTTP client for Selenium readiness probes.
// It has no Timeout set — per-probe cancellation is enforced exclusively
// via the request context. The transport is tuned for connection reuse
// across concurrent session starts.
var probeClient = &http.Client{
	Transport: &http.Transport{
		MaxIdleConns:        100,
		MaxIdleConnsPerHost: 10,
		IdleConnTimeout:     90 * time.Second,
	},
}

type seleniumDocker struct {
	client  DockerClient
	cfg     config.BrowserVersion
	timeout time.Duration
}

func NewSeleniumStarter(client DockerClient, cfg config.BrowserVersion, timeout time.Duration) Starter {
	if timeout == 0 {
		timeout = defaultStartupTimeout
	}
	return &seleniumDocker{client: client, cfg: cfg, timeout: timeout}
}

func (s *seleniumDocker) StartWithCancel(ctx context.Context) (*StartedService, error) {
	// Derive a lifecycle context that respects both the caller's cancellation
	// and the startup timeout. Cleanup always uses context.Background() so
	// that stopped/removed containers are never orphaned.
	lifecycleCtx, cancel := context.WithTimeout(ctx, s.timeout)
	defer cancel()

	ports := []string{s.cfg.Port}
	if s.cfg.VNCPort != "" {
		ports = append(ports, s.cfg.VNCPort)
	}
	resp, err := s.client.ContainerCreate(lifecycleCtx,
		ContainerConfig{Image: s.cfg.Image},
		HostConfig{Ports: ports},
		"",
	)
	if err != nil {
		return nil, fmt.Errorf("selenium: create container: %w", err)
	}

	if err := s.client.ContainerStart(lifecycleCtx, short(resp.ID)); err != nil {
		_ = s.client.ContainerRemove(context.Background(), short(resp.ID))
		return nil, fmt.Errorf("selenium: start container %s: %w", short(resp.ID), err)
	}

	info, err := s.client.ContainerInspect(lifecycleCtx, short(resp.ID))
	if err != nil {
		_ = s.client.ContainerStop(context.Background(), short(resp.ID))
		_ = s.client.ContainerRemove(context.Background(), short(resp.ID))
		return nil, fmt.Errorf("selenium: inspect container %s: %w", short(resp.ID), err)
	}

	hostPort := info.Ports[s.cfg.Port]
	statusURL := fmt.Sprintf("http://%s/wd/hub/status", hostPort)
	if err := waitHTTP(lifecycleCtx, statusURL); err != nil {
		_ = s.client.ContainerStop(context.Background(), short(resp.ID))
		_ = s.client.ContainerRemove(context.Background(), short(resp.ID))
		return nil, fmt.Errorf("selenium: container %s not ready: %w", short(resp.ID), err)
	}

	serviceURL, _ := url.Parse(fmt.Sprintf("http://%s", hostPort))
	cancelFn := func() {
		_ = s.client.ContainerStop(context.Background(), short(resp.ID))
		_ = s.client.ContainerRemove(context.Background(), short(resp.ID))
	}

	return &StartedService{
		URL:         serviceURL,
		Protocol:    session.ProtocolSelenium,
		ContainerID: short(resp.ID),
		Cancel:      cancelFn,
		VNCAddr:     info.Ports[s.cfg.VNCPort],
	}, nil
}

// waitHTTP polls the target URL using the shared probeClient. Cancellation
// is driven exclusively by ctx — there is no http.Client.Timeout. Each probe
// creates a new request with ctx so that context expiry cancels in-flight
// requests immediately.
func waitHTTP(ctx context.Context, targetURL string) error {
	for {
		req, err := http.NewRequestWithContext(ctx, http.MethodHead, targetURL, nil)
		if err != nil {
			return fmt.Errorf("%s: create request: %w", targetURL, err)
		}
		resp, err := probeClient.Do(req)
		if resp != nil {
			_ = resp.Body.Close()
		}
		if err == nil {
			return nil
		}
		// If the context deadline/cancellation expired, surface that as the error.
		if ctx.Err() != nil {
			return fmt.Errorf("%s did not respond: %w", targetURL, ctx.Err())
		}
		time.Sleep(50 * time.Millisecond)
	}
}
