package service

import (
	"context"
	"io"
)

// ContainerConfig specifies the container image and startup command.
type ContainerConfig struct {
	Image string
	Cmd   []string
}

// HostConfig specifies container host settings.
type HostConfig struct {
	// Ports lists container ports to publish to random host ports (e.g. "3000", "4444").
	// Preferred over PublishAllPorts because it works regardless of EXPOSE in the image.
	Ports []string
}

// CreateResponse is returned after creating a container.
type CreateResponse struct {
	ID string
}

// ContainerInfo holds the Docker inspect data we need.
// Ports maps container port (e.g. "4444") to the bound "host:port".
type ContainerInfo struct {
	Ports map[string]string
}

// DockerClient is a narrow interface over the Docker daemon.
// Owned by this project so tests never need the Docker SDK.
type DockerClient interface {
	ContainerCreate(ctx context.Context, cfg ContainerConfig, host HostConfig, name string) (CreateResponse, error)
	ContainerStart(ctx context.Context, id string) error
	ContainerStop(ctx context.Context, id string) error
	ContainerRemove(ctx context.Context, id string) error
	ImagePull(ctx context.Context, ref string) (io.ReadCloser, error)
	ContainerInspect(ctx context.Context, id string) (ContainerInfo, error)
}
