package main

import (
	"context"
	"encoding/json"
	"flag"
	"fmt"
	"io"
	"log"
	"net"
	"net/http"
	"os"
	"os/exec"
	"os/signal"
	"strings"
	"sync"
	"syscall"
	"time"

	"github.com/docker-navigator/docker-session/config"
	"github.com/docker-navigator/docker-session/hub"
	"github.com/docker-navigator/docker-session/protect"
	"github.com/docker-navigator/docker-session/proxy"
	"github.com/docker-navigator/docker-session/service"
	"github.com/docker-navigator/docker-session/session"
)

func main() {
	var (
		listen          = flag.String("listen", ":4444", "Address to listen on")
		configPath      = flag.String("config", "browsers.json", "Path to browsers config file")
		seleniumLimit   = flag.Int("selenium-limit", 10, "Max concurrent Selenium sessions")
		playwrightLimit = flag.Int("playwright-limit", 10, "Max concurrent Playwright sessions")
		startupTimeout  = flag.Duration("startup-timeout", 30*time.Second, "Container startup timeout")
		idleTimeout     = flag.Duration("idle-timeout", 5*time.Minute, "Session idle timeout")
		containerHost   = flag.String("container-host", "127.0.0.1", "Host used to reach Docker port bindings (use host.docker.internal when running inside Docker)")
	)
	flag.Parse()

	cfg, err := config.Load(*configPath)
	if err != nil {
		log.Fatalf("load config: %v", err)
	}

	dc := &shellDockerClient{containerHost: *containerHost}

	sessions := session.NewMap()
	seleniumQ := protect.New(*seleniumLimit)
	playwrightQ := protect.New(*playwrightLimit)
	mgr := &configManager{cfg: cfg, docker: dc, startupTimeout: *startupTimeout}

	h := &hub.Hub{
		SeleniumHandler:   proxy.NewSeleniumHandler(sessions, seleniumQ, mgr).ServeHTTP,
		PlaywrightHandler: proxy.NewPlaywrightHandler(sessions, playwrightQ, mgr).ServeHTTP,
		VNCHandler:        proxy.NewVNCHandler(sessions),
		SessionsHandler:   proxy.NewSessionsHandler(sessions),
	}

	go reapIdleSessions(sessions, *idleTimeout)

	// Bind first so a port conflict fails immediately with a clear error,
	// before printing "listening" or starting any background work.
	ln, err := net.Listen("tcp", *listen)
	if err != nil {
		log.Fatalf("listen: %v", err)
	}
	log.Printf("[docker-session] listening on %s", ln.Addr())

	srv := &http.Server{Handler: h}
	go func() {
		if err := srv.Serve(ln); err != nil && err != http.ErrServerClosed {
			log.Printf("[docker-session] serve error: %v", err)
		}
	}()

	quit := make(chan os.Signal, 1)
	signal.Notify(quit, syscall.SIGTERM, syscall.SIGINT)
	<-quit

	log.Println("[docker-session] shutting down — cancelling all sessions")

	// Collect cancel funcs before calling them: Each holds RLock, and Playwright's
	// Cancel calls sessions.Remove (Lock) — calling Cancel inside Each deadlocks.
	var cancels []func()
	sessions.Each(func(_ string, s *session.Session) {
		if s.Cancel != nil {
			cancels = append(cancels, s.Cancel)
		}
	})

	// Run all docker stop/rm calls concurrently — each can take up to 10 s.
	// Sequential execution multiplies that by the number of active sessions.
	cancelDone := make(chan struct{})
	go func() {
		var wg sync.WaitGroup
		for _, c := range cancels {
			wg.Add(1)
			c := c
			go func() { defer wg.Done(); c() }()
		}
		wg.Wait()
		close(cancelDone)
	}()
	select {
	case <-cancelDone:
	case <-time.After(12 * time.Second):
		log.Println("[docker-session] session cleanup timed out")
	}

	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()
	_ = srv.Shutdown(ctx)
	log.Println("[docker-session] stopped")
}

type reapEntry struct {
	id     string
	cancel func()
}

func reapIdleSessions(sessions *session.Map, idleTimeout time.Duration) {
	ticker := time.NewTicker(30 * time.Second)
	defer ticker.Stop()
	for range ticker.C {
		// Collect under read lock only — do NOT call Cancel inside Each.
		// Playwright's Cancel calls sessions.Remove (write lock) which would
		// deadlock against the read lock held by Each.
		var dead []reapEntry
		sessions.Each(func(id string, s *session.Session) {
			if time.Since(s.GetLastActivity()) > idleTimeout {
				dead = append(dead, reapEntry{id: id, cancel: s.Cancel})
			}
		})
		for _, d := range dead {
			log.Printf("[reaper] idle session %s — cancelling", d.id)
			if d.cancel != nil {
				d.cancel()
			}
		}
	}
}

// configManager implements service.Manager using the loaded config.
type configManager struct {
	cfg            *config.Config
	docker         service.DockerClient
	startupTimeout time.Duration
}

func (m *configManager) Find(protocol session.Protocol, name, version string, _ uint64) (service.Starter, bool) {
	switch protocol {
	case session.ProtocolSelenium:
		v, ok := m.cfg.FindBrowser(name, version)
		if !ok {
			return nil, false
		}
		return service.NewSeleniumStarter(m.docker, v, m.startupTimeout), true
	case session.ProtocolPlaywright:
		v, ok := m.cfg.FindPlaywright(version)
		if !ok {
			return nil, false
		}
		return service.NewPlaywrightStarter(m.docker, v, m.startupTimeout), true
	}
	return nil, false
}

func shortID(id string) string {
	if len(id) > 12 {
		return id[:12]
	}
	return id
}

// shellDockerClient implements service.DockerClient by shelling out to the docker CLI.
// This avoids importing github.com/docker/docker +incompatible, which does not compile
// with Go 1.26+ due to an internal package shadowing bug in the SDK.
type shellDockerClient struct {
	containerHost string // host used to reach Docker port bindings; "127.0.0.1" locally, "host.docker.internal" inside Docker
}

func (s *shellDockerClient) ContainerCreate(ctx context.Context, cfg service.ContainerConfig, host service.HostConfig, name string) (service.CreateResponse, error) {
	args := []string{"create"}
	for _, p := range host.Ports {
		args = append(args, "-p", p)
	}
	if name != "" {
		args = append(args, "--name", name)
	}
	args = append(args, cfg.Image)
	args = append(args, cfg.Cmd...)

	log.Printf("[docker] create: %v", args)
	out, err := exec.CommandContext(ctx, "docker", args...).Output()
	if err != nil {
		return service.CreateResponse{}, fmt.Errorf("docker create: %w", err)
	}
	id := strings.TrimSpace(string(out))
	log.Printf("[docker] created container %s", shortID(id))
	return service.CreateResponse{ID: id}, nil
}

func (s *shellDockerClient) ContainerStart(ctx context.Context, id string) error {
	if out, err := exec.CommandContext(ctx, "docker", "start", id).CombinedOutput(); err != nil {
		return fmt.Errorf("docker start %s: %s", id, out)
	}
	return nil
}

func (s *shellDockerClient) ContainerStop(ctx context.Context, id string) error {
	if out, err := exec.CommandContext(ctx, "docker", "stop", id).CombinedOutput(); err != nil {
		return fmt.Errorf("docker stop %s: %s", id, out)
	}
	return nil
}

func (s *shellDockerClient) ContainerRemove(ctx context.Context, id string) error {
	if out, err := exec.CommandContext(ctx, "docker", "rm", "-f", id).CombinedOutput(); err != nil {
		return fmt.Errorf("docker rm %s: %s", id, out)
	}
	return nil
}

func (s *shellDockerClient) ImagePull(ctx context.Context, ref string) (io.ReadCloser, error) {
	cmd := exec.CommandContext(ctx, "docker", "pull", ref)
	cmd.Stdout = os.Stdout
	cmd.Stderr = os.Stderr
	if err := cmd.Run(); err != nil {
		return nil, fmt.Errorf("docker pull %s: %w", ref, err)
	}
	return io.NopCloser(strings.NewReader("")), nil
}

func (s *shellDockerClient) ContainerInspect(ctx context.Context, id string) (service.ContainerInfo, error) {
	out, err := exec.CommandContext(ctx, "docker", "inspect",
		"--format", "{{json .NetworkSettings.Ports}}", id).Output()
	if err != nil {
		return service.ContainerInfo{}, fmt.Errorf("docker inspect %s: %w", id, err)
	}
	log.Printf("[docker] inspect %s ports raw: %s", shortID(id), strings.TrimSpace(string(out)))

	var rawPorts map[string][]struct {
		HostIP   string `json:"HostIp"`
		HostPort string `json:"HostPort"`
	}
	if err := json.Unmarshal(out, &rawPorts); err != nil {
		return service.ContainerInfo{}, fmt.Errorf("parse ports for %s: %w", id, err)
	}

	result := make(map[string]string, len(rawPorts))
	for containerPort, bindings := range rawPorts {
		if len(bindings) == 0 {
			continue
		}
		host := bindings[0].HostIP
		if host == "" || host == "0.0.0.0" {
			host = s.containerHost
		}
		// containerPort is "4444/tcp" — strip the protocol suffix for the map key.
		key := strings.SplitN(containerPort, "/", 2)[0]
		result[key] = host + ":" + bindings[0].HostPort
	}

	if len(result) == 0 {
		// Dump container logs to help diagnose why no ports were bound
		if logsOut, logsErr := exec.CommandContext(ctx, "docker", "logs", "--tail", "20", id).CombinedOutput(); logsErr == nil {
			log.Printf("[docker] container %s logs:\n%s", shortID(id), string(logsOut))
		}
		return service.ContainerInfo{}, fmt.Errorf("no port bindings for container %s", shortID(id))
	}
	return service.ContainerInfo{Ports: result}, nil
}
