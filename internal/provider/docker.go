package provider

import (
	"context"
	"encoding/binary"
	"encoding/json"
	"fmt"
	"io"
	"net"
	"net/http"
	"os"
	"os/exec"
	"strings"
	"time"

	"chachanide/internal/model"
	"chachanide/internal/proc"
)

type DockerProvider struct {
	sockPath string
	binPath  string
	client   *http.Client
}

func NewDockerProvider() *DockerProvider {
	return &DockerProvider{sockPath: "/var/run/docker.sock"}
}

func (d *DockerProvider) Type() model.ProviderType { return model.ProviderDocker }

func (d *DockerProvider) Detect() (bool, string) {
	d.binPath, _ = exec.LookPath("docker")
	// Check rootless docker socket as well as /var/run/docker.sock
	candidates := []string{"/var/run/docker.sock"}
	if xdg := os.Getenv("XDG_RUNTIME_DIR"); xdg != "" {
		candidates = append(candidates, xdg+"/docker.sock")
	}
	var lastErrDetail string
	for _, s := range candidates {
		if info, err := os.Stat(s); err == nil && (info.Mode()&os.ModeSocket != 0 || !info.IsDir()) {
			client := newUnixHTTPClient(s)
			// Verify daemon responds quickly via socket (zero CLI spawn!)
			ctx, cancel := context.WithTimeout(context.Background(), 1200*time.Millisecond)
			req, _ := http.NewRequestWithContext(ctx, http.MethodGet, "http://docker/_ping", nil)
			resp, err := client.Do(req)
			cancel()
			if err == nil {
				resp.Body.Close()
				if resp.StatusCode < 400 {
					d.sockPath = s
					d.client = client
					return true, fmt.Sprintf("docker daemon via %s", s)
				}
				lastErrDetail = fmt.Sprintf("docker socket %s returned HTTP %d", s, resp.StatusCode)
				continue
			}
			lastErrDetail = fmt.Sprintf("docker socket %s permission denied or daemon stopped", s)
		}
	}
	if lastErrDetail != "" {
		return false, lastErrDetail
	}
	return false, "docker socket not found"
}

func (d *DockerProvider) PollInterval() time.Duration { return 5 * time.Second }

func newUnixHTTPClient(sock string) *http.Client {
	return &http.Client{
		Transport: &http.Transport{
			DialContext: func(ctx context.Context, _, _ string) (net.Conn, error) {
				var dialer net.Dialer
				return dialer.DialContext(ctx, "unix", sock)
			},
			DisableCompression: true,
		},
		Timeout: 4 * time.Second,
	}
}

type dockerContainerJSON struct {
	ID      string            `json:"Id"`
	Names   []string          `json:"Names"`
	Image   string            `json:"Image"`
	Command string            `json:"Command"`
	Created int64             `json:"Created"`
	State   string            `json:"State"`
	Status  string            `json:"Status"`
	Labels  map[string]string `json:"Labels"`
	Ports   []struct {
		PrivatePort uint16 `json:"PrivatePort"`
		PublicPort  uint16 `json:"PublicPort"`
		Type        string `json:"Type"`
	} `json:"Ports"`
}

// ParseDockerContainers parses the Docker Engine API `/containers/json` payload.
func ParseDockerContainers(body []byte) ([]model.ManagedItem, error) {
	var list []dockerContainerJSON
	if err := json.Unmarshal(body, &list); err != nil {
		return nil, err
	}
	items := make([]model.ManagedItem, 0, len(list))
	for _, c := range list {
		shortID := c.ID
		if len(shortID) > 12 {
			shortID = shortID[:12]
		}
		name := shortID
		if len(c.Names) > 0 {
			name = strings.TrimPrefix(c.Names[0], "/")
		}
		st := model.StatusStopped
		switch strings.ToLower(c.State) {
		case "running":
			st = model.StatusRunning
		case "paused", "restarting":
			st = model.StatusSleeping
		case "dead":
			st = model.StatusFailed
		}
		seenPort := make(map[string]bool)
		var ports []string
		for _, p := range c.Ports {
			if p.PublicPort > 0 {
				label := fmt.Sprintf(":%d", p.PublicPort)
				if p.Type == "udp" {
					label = fmt.Sprintf("udp:%d", p.PublicPort)
				}
				if !seenPort[label] {
					seenPort[label] = true
					ports = append(ports, label)
				}
			}
		}

		composeFile := ""
		if cf := c.Labels["com.docker.compose.project.config_files"]; cf != "" {
			composeFile = strings.Split(cf, ",")[0]
		}
		cwd := c.Labels["com.docker.compose.project.working_dir"]

		items = append(items, model.ManagedItem{
			ID:         "docker:" + shortID,
			NativeID:   shortID,
			Name:       name,
			Command:    fmt.Sprintf("%s (%s)", c.Image, c.Command),
			Provider:   model.ProviderDocker,
			SubLabel:   "docker",
			Status:     st,
			RawStatus:  c.Status,
			Ports:      ports,
			CWD:        cwd,
			ConfigPath: composeFile,
			Meta: map[string]string{
				"full_id": c.ID,
				"image":   c.Image,
			},
			Caps: model.Capabilities{
				Attach:  st == model.StatusRunning,
				Edit:    composeFile != "",
				Logs:    true,
				Stop:    st == model.StatusRunning,
				Restart: true,
				Shell:   cwd != "",
			},
		})
	}
	return items, nil
}

func (d *DockerProvider) List(ctx context.Context, snap *proc.Snapshot) ([]model.ManagedItem, error) {
	if d.client == nil {
		return nil, nil
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, "http://docker/containers/json?all=true", nil)
	if err != nil {
		return nil, err
	}
	resp, err := d.client.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	if resp.StatusCode >= 400 {
		return nil, fmt.Errorf("docker API HTTP %d", resp.StatusCode)
	}
	body, err := io.ReadAll(io.LimitReader(resp.Body, 2*1024*1024))
	if err != nil {
		return nil, err
	}
	return ParseDockerContainers(body)
}

func (d *DockerProvider) Preview(ctx context.Context, item model.ManagedItem, lines int) string {
	if d.client == nil {
		return ""
	}
	url := fmt.Sprintf("http://docker/containers/%s/logs?stdout=1&stderr=1&tail=%d", item.NativeID, lines)
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	if err != nil {
		return ""
	}
	resp, err := d.client.Do(req)
	if err != nil {
		return "docker logs error: " + err.Error()
	}
	defer resp.Body.Close()
	raw, err := io.ReadAll(io.LimitReader(resp.Body, 32*1024))
	if err != nil {
		return ""
	}
	return strings.TrimSpace(demuxDockerLogs(raw))
}

// demuxDockerLogs strips the 8-byte Docker multiplexed stream headers when TTY=false.
func demuxDockerLogs(raw []byte) string {
	if len(raw) < 8 || (raw[0] != 1 && raw[0] != 2) || raw[1] != 0 || raw[2] != 0 || raw[3] != 0 {
		return string(raw)
	}
	var b strings.Builder
	for len(raw) >= 8 {
		size := binary.BigEndian.Uint32(raw[4:8])
		raw = raw[8:]
		if int(size) > len(raw) {
			b.Write(raw)
			break
		}
		b.Write(raw[:size])
		raw = raw[size:]
	}
	return b.String()
}

func (d *DockerProvider) cliArgs(subArgs ...string) []string {
	if d.sockPath != "" && d.sockPath != "/var/run/docker.sock" && os.Getenv("DOCKER_HOST") == "" {
		return append([]string{"-H", "unix://" + d.sockPath}, subArgs...)
	}
	return subArgs
}

func (d *DockerProvider) AttachCmd(item model.ManagedItem) *exec.Cmd {
	if d.binPath == "" {
		return nil
	}
	// Try bash first, cleanly fall back to sh for Alpine/busybox containers
	return exec.Command(d.binPath, d.cliArgs("exec", "-it", item.NativeID, "sh", "-c", "command -v bash >/dev/null 2>&1 && exec bash || exec sh")...)
}

func (d *DockerProvider) LogsCmd(item model.ManagedItem) *exec.Cmd {
	if d.binPath == "" {
		return nil
	}
	return exec.Command(d.binPath, d.cliArgs("logs", "--tail", "100", "-f", item.NativeID)...)
}

func (d *DockerProvider) EditTarget(item model.ManagedItem) (string, func(context.Context) string) {
	return item.ConfigPath, nil
}

func (d *DockerProvider) Stop(ctx context.Context, item model.ManagedItem) error {
	if d.client == nil {
		return fmt.Errorf("docker socket unavailable")
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, fmt.Sprintf("http://docker/containers/%s/stop?t=5", item.NativeID), nil)
	if err != nil {
		return err
	}
	resp, err := d.client.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	if resp.StatusCode >= 400 && resp.StatusCode != 304 {
		return fmt.Errorf("docker stop failed: HTTP %d", resp.StatusCode)
	}
	return nil
}

func (d *DockerProvider) Restart(ctx context.Context, item model.ManagedItem) error {
	if d.client == nil {
		return fmt.Errorf("docker socket unavailable")
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, fmt.Sprintf("http://docker/containers/%s/restart?t=5", item.NativeID), nil)
	if err != nil {
		return err
	}
	resp, err := d.client.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	if resp.StatusCode >= 400 {
		return fmt.Errorf("docker restart failed: HTTP %d", resp.StatusCode)
	}
	return nil
}
