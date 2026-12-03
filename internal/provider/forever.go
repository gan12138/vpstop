package provider

import (
	"context"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"time"

	"chachanide/internal/model"
	"chachanide/internal/proc"
)

type ForeverProvider struct {
	binPath string
	homeDir string
}

func NewForeverProvider() *ForeverProvider {
	home, _ := os.UserHomeDir()
	return &ForeverProvider{homeDir: home}
}

func (f *ForeverProvider) Type() model.ProviderType { return model.ProviderForever }

func (f *ForeverProvider) Detect() (bool, string) {
	p, err := exec.LookPath("forever")
	if err != nil {
		// Still check if ~/.forever exists with pids
		if f.homeDir != "" {
			if _, serr := os.Stat(filepath.Join(f.homeDir, ".forever")); serr == nil {
				return true, "~/.forever found (forever CLI not in PATH)"
			}
		}
		return false, "forever not installed"
	}
	f.binPath = p
	return true, fmt.Sprintf("forever (%s)", p)
}

// PollInterval is intentionally conservative (45s) because `forever` spawns Node.js.
// Between polls, live CPU/RAM/Ports/Alive state are updated every tick directly from /proc!
func (f *ForeverProvider) PollInterval() time.Duration { return 45 * time.Second }

type foreverEntry struct {
	Index   string
	UID     string
	Command string
	Script  string
	Forever int
	PID     int
	LogFile string
	Uptime  string
	Stopped bool
}

var ansiEscapeRe = regexp.MustCompile(`\x1b\[[0-9;]*[a-zA-Z]`)

// ParseForeverList parses `forever list --plain` output lines.
// Format example:
// data:    [0] ab12 /usr/bin/node /srv/app/index.js 1021 1034 /root/.forever/ab12.log 0:12:34:56.789
func ParseForeverList(out string) []foreverEntry {
	clean := ansiEscapeRe.ReplaceAllString(out, "")
	var entries []foreverEntry
	for _, rawLine := range strings.Split(clean, "\n") {
		line := strings.TrimSpace(rawLine)
		if line == "" || strings.Contains(line, "No forever processes running") {
			continue
		}
		line = strings.TrimPrefix(line, "data:")
		line = strings.TrimSpace(line)
		if !strings.HasPrefix(line, "[") {
			continue
		}
		fields := strings.Fields(line)
		// Minimum fields: [0] uid command script forever_pid pid logfile uptime
		if len(fields) < 7 {
			continue
		}
		idx := strings.Trim(fields[0], "[]")
		uid := fields[1]
		stopped := strings.EqualFold(fields[len(fields)-1], "STOPPED")

		// Walk backwards from the end to reliably handle scripts with spaces/args
		// and optional `--id` column between `pid` and `logfile`:
		// Without id: ... <forever_pid> <pid> <logfile> <uptime|STOPPED>
		// With --id:  ... <forever_pid> <pid> <id> <logfile> <uptime|STOPPED>
		n := len(fields)
		uptime := fields[n-1]
		logFile := fields[n-2]
		foreverIdx := n - 4
		pid, pidErr := strconv.Atoi(fields[n-3])
		foreverPID, fErr := strconv.Atoi(fields[n-4])
		if (pidErr != nil || fErr != nil) && n >= 8 {
			if altPID, err1 := strconv.Atoi(fields[n-4]); err1 == nil {
				if altForever, err2 := strconv.Atoi(fields[n-5]); err2 == nil {
					pid = altPID
					foreverPID = altForever
					foreverIdx = n - 5
				}
			}
		}
		cmdAndScript := fields[2:foreverIdx]
		cmdBin := ""
		script := ""
		if len(cmdAndScript) >= 1 {
			cmdBin = cmdAndScript[0]
		}
		if len(cmdAndScript) >= 2 {
			script = strings.Join(cmdAndScript[1:], " ")
		}

		entries = append(entries, foreverEntry{
			Index:   idx,
			UID:     uid,
			Command: cmdBin,
			Script:  script,
			Forever: foreverPID,
			PID:     pid,
			LogFile: logFile,
			Uptime:  uptime,
			Stopped: stopped,
		})
	}
	return entries
}

func (f *ForeverProvider) List(ctx context.Context, snap *proc.Snapshot) ([]model.ManagedItem, error) {
	if f.binPath == "" {
		return f.listFromPidFiles(snap), nil
	}
	out, err := runCmd(ctx, f.binPath, "list", "--plain")
	if err != nil {
		// Fall back cleanly to reading ~/.forever/pids
		if fb := f.listFromPidFiles(snap); len(fb) > 0 {
			return fb, nil
		}
		return nil, err
	}

	entries := ParseForeverList(out)
	items := make([]model.ManagedItem, 0, len(entries))
	for _, e := range entries {
		status := model.StatusRunning
		if e.Stopped || e.PID <= 0 {
			status = model.StatusStopped
		}
		scriptFile := ""
		if e.Script != "" {
			scriptFile = strings.Fields(e.Script)[0]
		}
		name := filepath.Base(scriptFile)
		if name == "" || name == "." {
			name = e.UID
		}
		fullCmd := strings.TrimSpace(e.Command + " " + e.Script)
		cwd := ""
		if snap != nil && e.PID > 0 {
			if pinfo, ok := snap.Procs[e.PID]; ok {
				cwd = pinfo.CWD
				if fullCmd == "" {
					fullCmd = pinfo.Cmdline
				}
			}
		}
		configPath := scriptFile
		if configPath != "" && !filepath.IsAbs(configPath) && cwd != "" {
			configPath = filepath.Join(cwd, configPath)
		}
		if _, err := os.Stat(configPath); err != nil {
			configPath = guessScriptPath(fullCmd, cwd)
		}

		items = append(items, model.ManagedItem{
			ID:         "forever:" + e.UID,
			NativeID:   e.UID,
			Name:       name,
			Command:    fullCmd,
			Provider:   model.ProviderForever,
			SubLabel:   fmt.Sprintf("forever[%s]", e.Index),
			Status:     status,
			RawStatus:  e.Uptime,
			PID:        e.PID,
			ChildPIDs:  []int{e.Forever, e.PID},
			CWD:        cwd,
			ConfigPath: configPath,
			LogPath:    e.LogFile,
			Meta: map[string]string{
				"index":       e.Index,
				"uid":         e.UID,
				"forever_pid": strconv.Itoa(e.Forever),
			},
			Caps: model.Capabilities{
				Attach:  e.LogFile != "",
				Edit:    configPath != "",
				Logs:    e.LogFile != "",
				Stop:    f.binPath != "",
				Restart: f.binPath != "",
				Shell:   cwd != "",
			},
		})
	}
	return items, nil
}

// listFromPidFiles inspects ~/.forever/pids directly with zero Node.js overhead.
func (f *ForeverProvider) listFromPidFiles(snap *proc.Snapshot) []model.ManagedItem {
	if f.homeDir == "" || snap == nil {
		return nil
	}
	pidDir := filepath.Join(f.homeDir, ".forever", "pids")
	entries, err := os.ReadDir(pidDir)
	if err != nil {
		return nil
	}
	var items []model.ManagedItem
	for _, de := range entries {
		if de.IsDir() || !strings.HasSuffix(de.Name(), ".pid") {
			continue
		}
		uid := strings.TrimSuffix(de.Name(), ".pid")
		raw, err := os.ReadFile(filepath.Join(pidDir, de.Name()))
		if err != nil {
			continue
		}
		pid, err := strconv.Atoi(strings.TrimSpace(string(raw)))
		if err != nil || pid <= 0 {
			continue
		}
		pinfo, alive := snap.Procs[pid]
		if !alive {
			continue
		}
		logPath := filepath.Join(f.homeDir, ".forever", uid+".log")
		if _, err := os.Stat(logPath); err != nil {
			logPath = ""
		}
		script := guessScriptPath(pinfo.Cmdline, pinfo.CWD)
		name := uid
		if script != "" {
			name = filepath.Base(script)
		}
		items = append(items, model.ManagedItem{
			ID:         "forever:" + uid,
			NativeID:   uid,
			Name:       name,
			Command:    pinfo.Cmdline,
			Provider:   model.ProviderForever,
			SubLabel:   "forever(pid)",
			Status:     model.StatusRunning,
			RawStatus:  "running",
			PID:        pid,
			CWD:        pinfo.CWD,
			ConfigPath: script,
			LogPath:    logPath,
			Caps: model.Capabilities{
				Attach:  logPath != "",
				Edit:    script != "",
				Logs:    logPath != "",
				Stop:    f.binPath != "",
				Restart: f.binPath != "",
				Shell:   pinfo.CWD != "",
			},
		})
	}
	return items
}

func (f *ForeverProvider) Preview(ctx context.Context, item model.ManagedItem, lines int) string {
	if item.LogPath != "" {
		if out := tailFile(item.LogPath, lines); out != "" {
			return out
		}
	}
	return fmt.Sprintf("Forever process %s (PID %d)\nLog: %s", item.NativeID, item.PID, item.LogPath)
}

func (f *ForeverProvider) AttachCmd(item model.ManagedItem) *exec.Cmd {
	return f.LogsCmd(item)
}

func (f *ForeverProvider) LogsCmd(item model.ManagedItem) *exec.Cmd {
	if item.LogPath != "" {
		return exec.Command("tail", "-n", "100", "-f", item.LogPath)
	}
	if f.binPath != "" {
		return exec.Command(f.binPath, "logs", item.NativeID, "-f")
	}
	return nil
}

func (f *ForeverProvider) EditTarget(item model.ManagedItem) (string, func(context.Context) string) {
	return item.ConfigPath, nil
}

func (f *ForeverProvider) Stop(ctx context.Context, item model.ManagedItem) error {
	if f.binPath == "" {
		return fmt.Errorf("forever binary not in PATH")
	}
	_, err := runCmd(ctx, f.binPath, "stop", item.NativeID)
	return err
}

func (f *ForeverProvider) Restart(ctx context.Context, item model.ManagedItem) error {
	if f.binPath == "" {
		return fmt.Errorf("forever binary not in PATH")
	}
	_, err := runCmd(ctx, f.binPath, "restart", item.NativeID)
	return err
}
