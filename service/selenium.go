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

func (s *seleniumDocker) StartWithCancel() (*StartedService, error) {
	ctx := context.Background()

	ports := []string{s.cfg.Port}
	if s.cfg.VNCPort != "" {
		ports = append(ports, s.cfg.VNCPort)
	}
	resp, err := s.client.ContainerCreate(ctx,
		ContainerConfig{Image: s.cfg.Image},
		HostConfig{Ports: ports},
		"",
	)
	if err != nil {
		return nil, fmt.Errorf("selenium: create container: %w", err)
	}

	if err := s.client.ContainerStart(ctx, short(resp.ID)); err != nil {
		_ = s.client.ContainerRemove(ctx, short(resp.ID))
		return nil, fmt.Errorf("selenium: start container %s: %w", short(resp.ID), err)
	}

	info, err := s.client.ContainerInspect(ctx, short(resp.ID))
	if err != nil {
		_ = s.client.ContainerStop(ctx, short(resp.ID))
		_ = s.client.ContainerRemove(ctx, short(resp.ID))
		return nil, fmt.Errorf("selenium: inspect container %s: %w", short(resp.ID), err)
	}

	hostPort := info.Ports[s.cfg.Port]
	statusURL := fmt.Sprintf("http://%s/wd/hub/status", hostPort)
	if err := waitHTTP(statusURL, s.timeout); err != nil {
		_ = s.client.ContainerStop(ctx, short(resp.ID))
		_ = s.client.ContainerRemove(ctx, short(resp.ID))
		return nil, fmt.Errorf("selenium: container %s not ready: %w", short(resp.ID), err)
	}

	serviceURL, _ := url.Parse(fmt.Sprintf("http://%s", hostPort))
	cancel := func() {
		_ = s.client.ContainerStop(context.Background(), short(resp.ID))
		_ = s.client.ContainerRemove(context.Background(), short(resp.ID))
	}

	return &StartedService{
		URL:         serviceURL,
		Protocol:    session.ProtocolSelenium,
		ContainerID: short(resp.ID),
		Cancel:      cancel,
		VNCAddr:     info.Ports[s.cfg.VNCPort],
	}, nil
}

func waitHTTP(targetURL string, timeout time.Duration) error {
	// Use a short per-probe timeout so a hung container does not hold the
	// queue slot for the OS TCP timeout (which can be several minutes).
	// The context carries the overall deadline; each request also has an
	// independent 2 s client timeout so a single probe never blocks longer
	// than that even if context cancellation is slightly delayed.
	probeClient := &http.Client{Timeout: 2 * time.Second}
	ctx, cancel := context.WithTimeout(context.Background(), timeout)
	defer cancel()
	for {
		req, _ := http.NewRequestWithContext(ctx, http.MethodHead, targetURL, nil)
		req.Close = true
		resp, err := probeClient.Do(req)
		if resp != nil {
			_ = resp.Body.Close()
		}
		if err == nil {
			return nil
		}
		// If the overall deadline expired, surface that as the error.
		if ctx.Err() != nil {
			return fmt.Errorf("%s did not respond within %v", targetURL, timeout)
		}
		time.Sleep(50 * time.Millisecond)
	}
}
