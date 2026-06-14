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
	"strconv"
	"strings"
	"sync"
	"syscall"
	"time"

	"github.com/docker-navigator/docker-session/config"
	"github.com/docker-navigator/docker-session/hub"
	"github.com/docker-navigator/docker-session/internal/reaper"
	"github.com/docker-navigator/docker-session/protect"
	"github.com/docker-navigator/docker-session/proxy"
	"github.com/docker-navigator/docker-session/service"
	"github.com/docker-navigator/docker-session/session"
)

var (
	Version   = "dev"
	BuildTime = "unknown"
)

func envString(key, fallback string) string {
	if v := os.Getenv(key); v != "" {
		return v
	}
	return fallback
}

func envInt(key string, fallback int) int {
	if v := os.Getenv(key); v != "" {
		if n, err := strconv.Atoi(v); err == nil {
			return n
		}
	}
	return fallback
}

func envDuration(key string, fallback time.Duration) time.Duration {
	if v := os.Getenv(key); v != "" {
		if d, err := time.ParseDuration(v); err == nil {
			return d
		}
	}
	return fallback
}

func main() {
	var (
		listen          = flag.String("listen", envString("DOCKER_SESSION_LISTEN", ":4444"), "Address to listen on")
		configPath      = flag.String("config", envString("DOCKER_SESSION_CONFIG", "browsers.json"), "Path to browsers config file")
		seleniumLimit   = flag.Int("selenium-limit", envInt("DOCKER_SESSION_SELENIUM_LIMIT", 10), "Max concurrent Selenium sessions")
		playwrightLimit = flag.Int("playwright-limit", envInt("DOCKER_SESSION_PLAYWRIGHT_LIMIT", 10), "Max concurrent Playwright sessions")
		startupTimeout  = flag.Duration("startup-timeout", envDuration("DOCKER_SESSION_STARTUP_TIMEOUT", 30*time.Second), "Container startup timeout")
		idleTimeout     = flag.Duration("idle-timeout", envDuration("DOCKER_SESSION_IDLE_TIMEOUT", 5*time.Minute), "Session idle timeout")
		containerHost   = flag.String("container-host", envString("DOCKER_SESSION_CONTAINER_HOST", "127.0.0.1"), "Host used to reach Docker port bindings (use host.docker.internal when running inside Docker)")
		prefetch        = flag.Bool("prefetch", false, "Pull all configured images at startup before accepting traffic")
	)
	flag.Parse()

	cfg, err := config.Load(*configPath)
	if err != nil {
		log.Fatalf("load config: %v", err)
	}

	dc := &shellDockerClient{containerHost: *containerHost}

	log.Printf("[docker-session] version=%s built=%s", Version, BuildTime)

	if *prefetch {
		prefetchImages(dc, cfg.AllImages())
	}

	sessions := session.NewMap()
	seleniumQ := protect.New(*seleniumLimit)
	playwrightQ := protect.New(*playwrightLimit)
	mgr := &configManager{cfg: cfg, docker: dc, startupTimeout: *startupTimeout}

	setupConfigReload(mgr, configPath)

	versionJSON, _ := json.Marshal(map[string]any{
		"version":   Version,
		"buildTime": BuildTime,
		"protocols": []string{"selenium", "playwright"},
	})

	h := &hub.Hub{
		SeleniumHandler:   proxy.NewSeleniumHandler(sessions, seleniumQ, mgr).ServeHTTP,
		PlaywrightHandler: proxy.NewPlaywrightHandler(sessions, playwrightQ, mgr).ServeHTTP,
		VNCHandler:        proxy.NewVNCHandler(sessions),
		SessionsHandler:   proxy.NewSessionsHandler(sessions),
		VersionHandler: func(w http.ResponseWriter, r *http.Request) {
			w.Header().Set("Content-Type", "application/json")
			w.Write(versionJSON)
		},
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

// prefetchImages pulls all unique Docker images in parallel, blocking until
// every pull attempt completes. Per-image failures are logged but do not abort
// startup — the hub continues with whatever images were successfully pulled.
func prefetchImages(dc service.DockerClient, images []string) {
	if len(images) == 0 {
		return
	}
	log.Printf("[prefetch] pulling %d unique image(s) in parallel", len(images))
	var wg sync.WaitGroup
	for _, img := range images {
		img := img
		wg.Add(1)
		go func() {
			defer wg.Done()
			log.Printf("[prefetch] pulling %s", img)
			if _, err := dc.ImagePull(context.Background(), img); err != nil {
				log.Printf("[prefetch] %s: %v", img, err)
				return
			}
			log.Printf("[prefetch] %s ready", img)
		}()
	}
	wg.Wait()
	log.Printf("[prefetch] all pull attempts completed (%d total)", len(images))
}

func reapIdleSessions(sessions *session.Map, idleTimeout time.Duration) {
	ticker := time.NewTicker(30 * time.Second)
	defer ticker.Stop()
	for range ticker.C {
		reaper.Reap(sessions, idleTimeout)
	}
}

// configManager implements service.Manager using the loaded config.
// cfg is protected by mu so that Reload can swap it without races.
type configManager struct {
	mu             sync.RWMutex
	cfg            *config.Config
	docker         service.DockerClient
	startupTimeout time.Duration
}

func (m *configManager) Reload(cfg *config.Config) {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.cfg = cfg
}

func (m *configManager) Find(protocol session.Protocol, name, version string, _ uint64) (service.Starter, bool) {
	m.mu.RLock()
	cfg := m.cfg
	m.mu.RUnlock()
	switch protocol {
	case session.ProtocolSelenium:
		v, ok := cfg.FindBrowser(name, version)
		if !ok {
			return nil, false
		}
		return service.NewSeleniumStarter(m.docker, v, m.startupTimeout), true
	case session.ProtocolPlaywright:
		v, ok := cfg.FindPlaywright(version)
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
