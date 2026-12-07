package backend

import (
	"context"
	"fmt"
	"net"
	"net/http"
	"net/url"
	"strings"
)

// DefaultDockerHost is used when docker_host and $DOCKER_HOST are empty.
const DefaultDockerHost = "unix:///var/run/docker.sock"

// Docker is a minimal Docker Engine API client.
type Docker struct {
	base string
	http *http.Client
	// PublishHost is the host name where published container ports are reachable.
	PublishHost string
}

// NewDocker parses a unix:// or tcp:// Docker host.
// tcp:// uses plain HTTP; TLS is not supported.
func NewDocker(host string) (*Docker, error) {
	u, err := url.Parse(host)
	if err != nil {
		return nil, fmt.Errorf("docker_host %q: %w", host, err)
	}
	switch u.Scheme {
	case "unix":
		if u.Path == "" {
			return nil, fmt.Errorf("docker_host %q: missing socket path", host)
		}
		sock := u.Path
		tr := &http.Transport{
			DialContext: func(ctx context.Context, _, _ string) (net.Conn, error) {
				return (&net.Dialer{}).DialContext(ctx, "unix", sock)
			},
		}
		return &Docker{base: "http://docker", http: &http.Client{Transport: tr}, PublishHost: "localhost"}, nil
	case "tcp":
		if u.Hostname() == "" || u.Port() == "" {
			return nil, fmt.Errorf("docker_host %q: want tcp://host:port", host)
		}
		return &Docker{base: "http://" + u.Host, http: &http.Client{}, PublishHost: u.Hostname()}, nil
	default:
		return nil, fmt.Errorf("docker_host %q: unsupported scheme; use unix:// or tcp://", host)
	}
}

// ContainerSpec is the subset of container options this provider sets.
type ContainerSpec struct {
	Name          string
	Image         string
	Cmd           []string
	Env           map[string]string
	ContainerPort int
	HostPort      int
	GPUCount      int64 // -1 = all, 0 = none
	Labels        map[string]string
}

// ContainerState is the subset of GET /containers/{id}/json this provider reads.
type ContainerState struct {
	ID    string `json:"Id"`
	State struct {
		Running  bool   `json:"Running"`
		Status   string `json:"Status"`
		ExitCode int    `json:"ExitCode"`
	} `json:"State"`
}

// EnsureImage pulls the image if the daemon does not have it.
// An untagged image is pulled as :latest: with no tag, the API pulls every tag.
func (d *Docker) EnsureImage(ctx context.Context, image string) error {
	image = withLatestTag(image)
	err := doJSON(ctx, d.http, http.MethodGet, d.base+"/images/"+image+"/json", nil, nil, nil)
	if err == nil || !IsNotFound(err) {
		return err
	}
	_, err = doStream(ctx, d.http, http.MethodPost, d.base+"/images/create?fromImage="+url.QueryEscape(image), nil)
	return err
}

// CreateContainer creates (does not start) a container and returns its ID.
func (d *Docker) CreateContainer(ctx context.Context, s ContainerSpec) (string, error) {
	port := fmt.Sprintf("%d/tcp", s.ContainerPort)
	env := make([]string, 0, len(s.Env))
	for k, v := range s.Env {
		env = append(env, k+"="+v)
	}
	hostConfig := map[string]any{
		"PortBindings":  map[string]any{port: []map[string]string{{"HostPort": fmt.Sprint(s.HostPort)}}},
		"IpcMode":       "host",
		"RestartPolicy": map[string]string{"Name": "unless-stopped"},
	}
	if s.GPUCount != 0 {
		hostConfig["DeviceRequests"] = []map[string]any{{
			"Driver": "nvidia", "Count": s.GPUCount, "Capabilities": [][]string{{"gpu"}},
		}}
	}
	body := map[string]any{
		"Image":        s.Image,
		"Cmd":          s.Cmd,
		"Env":          env,
		"Labels":       s.Labels,
		"ExposedPorts": map[string]any{port: struct{}{}},
		"HostConfig":   hostConfig,
	}
	var out struct {
		ID string `json:"Id"`
	}
	err := doJSON(ctx, d.http, http.MethodPost, d.base+"/containers/create?name="+url.QueryEscape(s.Name), nil, body, &out)
	return out.ID, err
}

// StartContainer starts a created container.
func (d *Docker) StartContainer(ctx context.Context, id string) error {
	return doJSON(ctx, d.http, http.MethodPost, d.base+"/containers/"+url.PathEscape(id)+"/start", nil, nil, nil)
}

// InspectContainer returns the container, or nil if it does not exist.
func (d *Docker) InspectContainer(ctx context.Context, id string) (*ContainerState, error) {
	var c ContainerState
	err := doJSON(ctx, d.http, http.MethodGet, d.base+"/containers/"+url.PathEscape(id)+"/json", nil, nil, &c)
	if IsNotFound(err) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return &c, nil
}

// RemoveContainer force-removes a container. A missing container is not an error.
func (d *Docker) RemoveContainer(ctx context.Context, id string) error {
	err := doJSON(ctx, d.http, http.MethodDelete, d.base+"/containers/"+url.PathEscape(id)+"?force=true", nil, nil, nil)
	if IsNotFound(err) {
		return nil
	}
	return err
}

// HostForURL returns PublishHost in a form valid inside a URL (IPv6 in brackets).
func (d *Docker) HostForURL() string {
	if strings.Contains(d.PublishHost, ":") {
		return "[" + d.PublishHost + "]"
	}
	return d.PublishHost
}
