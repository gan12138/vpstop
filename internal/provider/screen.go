package provider

import (
	"context"
	"fmt"
	"os/exec"
	"regexp"
	"strconv"
	"strings"
	"time"

	"chachanide/internal/model"
	"chachanide/internal/proc"
)

type ScreenProvider struct {
	binPath string
}

func NewScreenProvider() *ScreenProvider {
	return &ScreenProvider{}
}

func (s *ScreenProvider) Type() model.ProviderType { return model.ProviderScreen }

func (s *ScreenProvider) Detect() (bool, string) {
	p, err := exec.LookPath("screen")
	if err != nil {
		return false, "screen not installed"
	}
	s.binPath = p
	return true, fmt.Sprintf("GNU screen (%s)", p)
}

func (s *ScreenProvider) PollInterval() time.Duration { return 4 * time.Second }

type screenSession struct {
	PID      int
	FullID   string
	Name     string
	RawState string
	Dead     bool
}

var screenLineRe = regexp.MustCompile(`^\s*(\d+)\.([^\s]+)\s+.*\(([^)]+)\)\s*$`)

// ParseScreenLS parses `screen -ls` output lines.
func ParseScreenLS(out string) []screenSession {
	var sessions []screenSession
	for _, line := range strings.Split(out, "\n") {
		m := screenLineRe.FindStringSubmatch(line)
		if len(m) < 4 {
			continue
		}
		pid, _ := strconv.Atoi(m[1])
		name := m[2]
		state := strings.TrimSpace(m[3])
		sessions = append(sessions, screenSession{
			PID:      pid,
			FullID:   fmt.Sprintf("%d.%s", pid, name),
			Name:     name,
			RawState: state,
			Dead:     strings.Contains(strings.ToLower(state), "dead"),
		})
	}
	return sessions
}

func (s *ScreenProvider) List(ctx context.Context, snap *proc.Snapshot) ([]model.ManagedItem, error) {
	if s.binPath == "" {
		return nil, nil
	}
	// Note: `screen -ls` frequently exits with code 1 even when listing valid sessions!
	out, _ := runCmd(ctx, s.binPath, "-ls")
	sessions := ParseScreenLS(out)
	if len(sessions) == 0 {
		return nil, nil
	}

	items := make([]model.ManagedItem, 0, len(sessions))
	for _, sess := range sessions {
		cmdLine := "screen -S " + sess.Name
		fgName := sess.Name
		cwd := ""
		status := model.StatusRunning
		if sess.Dead {
			status = model.StatusStopped
		}

		if snap != nil && sess.PID > 0 {
			if fg := snap.FindForegroundChild(sess.PID); fg != nil && fg.PID != sess.PID {
				cmdLine = fg.Cmdline
				fgName = fmt.Sprintf("%s (%s)", sess.Name, fg.Comm)
				cwd = fg.CWD
				if isInteractiveShell(fg.Comm) {
					status = model.StatusSleeping
				}
			}
		}

		scriptPath := guessScriptPath(cmdLine, cwd)
		items = append(items, model.ManagedItem{
			ID:         "screen:" + sess.FullID,
			NativeID:   sess.FullID,
			Name:       fgName,
			Command:    cmdLine,
			Provider:   model.ProviderScreen,
			SubLabel:   "screen",
			Status:     status,
			RawStatus:  sess.RawState,
			PID:        sess.PID,
			CWD:        cwd,
			ConfigPath: scriptPath,
			Caps: model.Capabilities{
				Attach:  !sess.Dead,
				Edit:    scriptPath != "",
				Logs:    false,
				Stop:    true,
				Restart: false,
				Shell:   cwd != "",
			},
		})
	}
	return items, nil
}

func (s *ScreenProvider) Preview(ctx context.Context, item model.ManagedItem, lines int) string {
	return fmt.Sprintf("Screen session: %s (%s)\nCommand: %s\nPress [Enter] to attach (Ctrl-a d to detach back here).",
		item.NativeID, item.RawStatus, item.Command)
}

func (s *ScreenProvider) AttachCmd(item model.ManagedItem) *exec.Cmd {
	if s.binPath == "" {
		return nil
	}
	// -x attaches even if already attached elsewhere, safely avoiding "already attached" errors
	return exec.Command(s.binPath, "-x", item.NativeID)
}

func (s *ScreenProvider) LogsCmd(item model.ManagedItem) *exec.Cmd { return nil }

func (s *ScreenProvider) EditTarget(item model.ManagedItem) (string, func(context.Context) string) {
	return item.ConfigPath, nil
}

func (s *ScreenProvider) Stop(ctx context.Context, item model.ManagedItem) error {
	_, err := runCmd(ctx, s.binPath, "-S", item.NativeID, "-X", "quit")
	return err
}

func (s *ScreenProvider) Restart(ctx context.Context, item model.ManagedItem) error {
	return fmt.Errorf("screen sessions do not support automatic restart; press Enter to attach")
}
