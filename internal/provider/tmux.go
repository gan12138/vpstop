package provider

import (
	"context"
	"fmt"
	"os"
	"os/exec"
	"strconv"
	"strings"
	"time"

	"chachanide/internal/model"
	"chachanide/internal/proc"
)

type TmuxProvider struct {
	binPath string
}

func NewTmuxProvider() *TmuxProvider {
	return &TmuxProvider{}
}

func (t *TmuxProvider) Type() model.ProviderType { return model.ProviderTmux }

func (t *TmuxProvider) Detect() (bool, string) {
	p, err := exec.LookPath("tmux")
	if err != nil {
		return false, "tmux not installed"
	}
	t.binPath = p
	ctx, cancel := context.WithTimeout(context.Background(), 1500*time.Millisecond)
	defer cancel()
	ver, _ := runCmd(ctx, p, "-V")
	ver = strings.TrimSpace(ver)
	if ver == "" {
		ver = "tmux"
	}
	return true, fmt.Sprintf("%s (%s)", ver, p)
}

func (t *TmuxProvider) PollInterval() time.Duration { return 3 * time.Second }

// tmuxPaneRow is a parsed row from `tmux list-panes -a`.
type tmuxPaneRow struct {
	SessionName string
	WindowIdx   string
	WindowName  string
	PaneIdx     string
	PaneID      string
	PanePID     int
	CurrentCmd  string
	CurrentPath string
	Dead        bool
	Attached    bool
}

// ParseTmuxPanesOutput parses tab-delimited output of `tmux list-panes -a -F ...`.
func ParseTmuxPanesOutput(out string) []tmuxPaneRow {
	var rows []tmuxPaneRow
	for _, line := range strings.Split(strings.TrimSpace(out), "\n") {
		line = strings.TrimSpace(line)
		if line == "" {
			continue
		}
		parts := strings.Split(line, "\t")
		if len(parts) < 10 {
			continue
		}
		pid, _ := strconv.Atoi(parts[5])
		rows = append(rows, tmuxPaneRow{
			SessionName: parts[0],
			WindowIdx:   parts[1],
			WindowName:  parts[2],
			PaneIdx:     parts[3],
			PaneID:      parts[4],
			PanePID:     pid,
			CurrentCmd:  parts[6],
			CurrentPath: parts[7],
			Dead:        parts[8] == "1",
			Attached:    parts[9] != "0",
		})
	}
	return rows
}

func (t *TmuxProvider) List(ctx context.Context, snap *proc.Snapshot) ([]model.ManagedItem, error) {
	if t.binPath == "" {
		return nil, nil
	}
	format := "#{session_name}\t#{window_index}\t#{window_name}\t#{pane_index}\t#{pane_id}\t#{pane_pid}\t#{pane_current_command}\t#{pane_current_path}\t#{pane_dead}\t#{session_attached}"
	out, err := runCmd(ctx, t.binPath, "list-panes", "-a", "-F", format)
	if err != nil {
		// "no server running" is normal when no tmux sessions exist
		if strings.Contains(strings.ToLower(err.Error()), "no server running") ||
			strings.Contains(strings.ToLower(err.Error()), "no such file") {
			return nil, nil
		}
		return nil, err
	}

	rows := ParseTmuxPanesOutput(out)
	items := make([]model.ManagedItem, 0, len(rows))
	for _, r := range rows {
		target := fmt.Sprintf("%s:%s.%s", r.SessionName, r.WindowIdx, r.PaneIdx)
		cmdLine := r.CurrentCmd
		fgName := r.CurrentCmd
		fgPID := r.PanePID
		status := model.StatusRunning

		// Look inside the pane's process tree via /proc to discover what is ACTUALLY running inside the shell!
		if snap != nil && r.PanePID > 0 {
			if fg := snap.FindForegroundChild(r.PanePID); fg != nil {
				fgPID = fg.PID
				if fg.Cmdline != "" {
					cmdLine = fg.Cmdline
				}
				if fg.Comm != "" {
					fgName = fg.Comm
				}
				// If only an idle shell is sitting in the pane with no child process, mark as IDLE
				if fg.PID == r.PanePID && isInteractiveShell(fg.Comm) {
					status = model.StatusSleeping
				}
			}
		}
		if r.Dead {
			status = model.StatusStopped
		}

		displayName := fmt.Sprintf("%s (%s)", r.SessionName, fgName)
		if r.WindowName != "" && r.WindowName != fgName && r.WindowName != r.SessionName {
			displayName = fmt.Sprintf("%s/%s (%s)", r.SessionName, r.WindowName, fgName)
		}

		rawSt := "detached"
		if r.Attached {
			rawSt = "attached"
		}
		if r.Dead {
			rawSt = "dead"
		}

		scriptPath := guessScriptPath(cmdLine, r.CurrentPath)
		item := model.ManagedItem{
			ID:         "tmux:" + r.PaneID,
			NativeID:   target,
			Name:       displayName,
			Command:    cmdLine,
			Provider:   model.ProviderTmux,
			SubLabel:   fmt.Sprintf("tmux %s:%s.%s", r.SessionName, r.WindowIdx, r.PaneIdx),
			Status:     status,
			RawStatus:  rawSt,
			PID:        r.PanePID, // Keep pane root PID so AggregateTree captures entire pane subtree
			CWD:        r.CurrentPath,
			ConfigPath: scriptPath,
			Meta: map[string]string{
				"pane_id":     r.PaneID,
				"session":     r.SessionName,
				"window":      r.WindowIdx,
				"pane_target": target,
				"fg_pid":      strconv.Itoa(fgPID),
			},
			Caps: model.Capabilities{
				Attach:  true,
				Edit:    scriptPath != "",
				Logs:    true,
				Stop:    true,
				Restart: true,
				Shell:   r.CurrentPath != "",
			},
		}
		items = append(items, item)
	}
	return items, nil
}

func (t *TmuxProvider) Preview(ctx context.Context, item model.ManagedItem, lines int) string {
	if t.binPath == "" {
		return ""
	}
	target := item.Meta["pane_id"]
	if target == "" {
		target = item.NativeID
	}
	out, err := runCmd(ctx, t.binPath, "capture-pane", "-p", "-t", target, "-S", fmt.Sprintf("-%d", lines+10))
	if err != nil {
		return ""
	}
	// Trim trailing blank lines and keep last N non-empty-tail lines
	rawLines := strings.Split(strings.TrimRight(out, "\r\n "), "\n")
	if len(rawLines) > lines {
		rawLines = rawLines[len(rawLines)-lines:]
	}
	return strings.Join(rawLines, "\n")
}

func (t *TmuxProvider) AttachCmd(item model.ManagedItem) *exec.Cmd {
	if t.binPath == "" {
		return nil
	}
	session := item.Meta["session"]
	target := item.Meta["pane_target"]
	if target == "" {
		target = item.NativeID
	}
	// Select target window & pane first, then attach (or switch-client if already inside tmux!)
	if os.Getenv("TMUX") != "" {
		return exec.Command("sh", "-c", fmt.Sprintf("%s select-window -t %s && %s select-pane -t %s && %s switch-client -t %s",
			shellQuote(t.binPath), shellQuote(target), shellQuote(t.binPath), shellQuote(target), shellQuote(t.binPath), shellQuote(session)))
	}
	return exec.Command("sh", "-c", fmt.Sprintf("%s select-window -t %s && %s select-pane -t %s && exec %s attach-session -t %s",
		shellQuote(t.binPath), shellQuote(target), shellQuote(t.binPath), shellQuote(target), shellQuote(t.binPath), shellQuote(session)))
}

func (t *TmuxProvider) LogsCmd(item model.ManagedItem) *exec.Cmd {
	if t.binPath == "" {
		return nil
	}
	target := item.Meta["pane_id"]
	if target == "" {
		target = item.NativeID
	}
	return exec.Command("sh", "-c", fmt.Sprintf("%s capture-pane -p -S -500 -t %s | (command -v less >/dev/null 2>&1 && less +G -R || more)",
		shellQuote(t.binPath), shellQuote(target)))
}

func (t *TmuxProvider) EditTarget(item model.ManagedItem) (string, func(context.Context) string) {
	return item.ConfigPath, nil
}

func (t *TmuxProvider) Stop(ctx context.Context, item model.ManagedItem) error {
	target := item.Meta["pane_id"]
	if target == "" {
		target = item.NativeID
	}
	_, err := runCmd(ctx, t.binPath, "kill-pane", "-t", target)
	return err
}

func (t *TmuxProvider) Restart(ctx context.Context, item model.ManagedItem) error {
	target := item.Meta["pane_id"]
	if target == "" {
		target = item.NativeID
	}
	// Send Ctrl-C to stop current foreground process, wait briefly, then re-run command if known
	_, err := runCmd(ctx, t.binPath, "send-keys", "-t", target, "C-c")
	if err != nil {
		return err
	}
	if item.Command != "" && !isInteractiveShell(item.Command) {
		time.Sleep(400 * time.Millisecond)
		_, err = runCmd(ctx, t.binPath, "send-keys", "-t", target, item.Command, "Enter")
	}
	return err
}

func shellQuote(s string) string {
	return "'" + strings.ReplaceAll(s, "'", `'\''`) + "'"
}

func isInteractiveShell(cmd string) bool {
	fields := strings.Fields(cmd)
	if len(fields) == 0 {
		return false
	}
	base := strings.TrimPrefix(fields[0], "-")
	if idx := strings.LastIndexByte(base, '/'); idx >= 0 {
		base = base[idx+1:]
	}
	switch base {
	case "bash", "sh", "zsh", "fish", "dash", "ash":
		return true
	}
	return false
}
