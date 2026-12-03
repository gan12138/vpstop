package provider

import (
	"context"
	"fmt"
	"os"
	"os/exec"
	"strconv"
	"strings"
	"syscall"
	"time"

	"chachanide/internal/model"
	"chachanide/internal/proc"
)

// StandaloneProvider surfaces listening-port processes (e.g. nohup, standalone binaries,
// python/node scripts) that are NOT already owned by tmux/screen/systemd/forever/pm2/docker.
type StandaloneProvider struct{}

func NewStandaloneProvider() *StandaloneProvider { return &StandaloneProvider{} }

func (s *StandaloneProvider) Type() model.ProviderType   { return model.ProviderStandalone }
func (s *StandaloneProvider) Detect() (bool, string)     { return true, "direct /proc scanner" }
func (s *StandaloneProvider) PollInterval() time.Duration { return 2 * time.Second }

func (s *StandaloneProvider) List(ctx context.Context, snap *proc.Snapshot) ([]model.ManagedItem, error) {
	return s.ListUnclaimed(snap, nil), nil
}

func (s *StandaloneProvider) ListUnclaimed(snap *proc.Snapshot, claimed map[int]bool) []model.ManagedItem {
	if snap == nil {
		return nil
	}
	selfPID := os.Getpid()
	var items []model.ManagedItem
	for pid, pinfo := range snap.Procs {
		if pid <= 1 || pid == selfPID || claimed[pid] {
			continue
		}
		// Only surface unclaimed processes that are actually listening on a network port
		// (keeps the list laser-focused on real background services instead of 200 kernel threads).
		if len(pinfo.Ports) == 0 {
			continue
		}
		// Skip docker-proxy since published container ports are already surfaced by DockerProvider.
		if pinfo.Comm == "docker-proxy" {
			continue
		}
		// Skip child worker processes if their parent also owns the same listening socket
		if parent, ok := snap.Procs[pinfo.PPID]; ok && len(parent.Ports) > 0 && parent.Comm == pinfo.Comm {
			continue
		}
		script := guessScriptPath(pinfo.Cmdline, pinfo.CWD)
		items = append(items, model.ManagedItem{
			ID:          "ports:" + strconv.Itoa(pid),
			NativeID:    strconv.Itoa(pid),
			Name:        pinfo.Comm,
			Command:     pinfo.Cmdline,
			Provider:    model.ProviderStandalone,
			SubLabel:    "listening",
			Status:      model.StatusRunning,
			RawStatus:   "listening",
			PID:         pid,
			CPUPercent:  pinfo.CPUPercent,
			MemoryBytes: pinfo.RSSBytes,
			Uptime:      pinfo.Uptime,
			Ports:       pinfo.Ports,
			CWD:         pinfo.CWD,
			ConfigPath:  script,
			Caps: model.Capabilities{
				Attach:  false,
				Edit:    script != "",
				Logs:    false,
				Stop:    true,
				Restart: false,
				Shell:   pinfo.CWD != "",
			},
		})
	}
	return items
}

func (s *StandaloneProvider) Preview(ctx context.Context, item model.ManagedItem, lines int) string {
	return fmt.Sprintf("Standalone process PID %d\nCommand: %s\nListening: %s\nCWD: %s",
		item.PID, item.Command, strings.Join(item.Ports, ", "), item.CWD)
}

func (s *StandaloneProvider) AttachCmd(item model.ManagedItem) *exec.Cmd { return nil }
func (s *StandaloneProvider) LogsCmd(item model.ManagedItem) *exec.Cmd   { return nil }

func (s *StandaloneProvider) EditTarget(item model.ManagedItem) (string, func(context.Context) string) {
	return item.ConfigPath, nil
}

func (s *StandaloneProvider) Stop(ctx context.Context, item model.ManagedItem) error {
	if item.PID <= 1 {
		return fmt.Errorf("invalid PID %d", item.PID)
	}
	proc, err := os.FindProcess(item.PID)
	if err != nil {
		return err
	}
	return proc.Signal(syscall.SIGTERM)
}

func (s *StandaloneProvider) Restart(ctx context.Context, item model.ManagedItem) error {
	return fmt.Errorf("standalone process has no supervisor; stop and relaunch manually")
}
