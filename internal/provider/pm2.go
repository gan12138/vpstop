package provider

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"chachanide/internal/model"
	"chachanide/internal/proc"
)

type PM2Provider struct {
	binPath string
	pm2Home string
}

func NewPM2Provider() *PM2Provider {
	pm2Home := os.Getenv("PM2_HOME")
	if pm2Home == "" {
		if home, err := os.UserHomeDir(); err == nil {
			pm2Home = filepath.Join(home, ".pm2")
		}
	}
	return &PM2Provider{pm2Home: pm2Home}
}

func (p *PM2Provider) Type() model.ProviderType { return model.ProviderPM2 }

func (p *PM2Provider) Detect() (bool, string) {
	bin, err := exec.LookPath("pm2")
	if err != nil {
		return false, "pm2 not installed"
	}
	p.binPath = bin
	// Fast zero-CPU check: if rpc.sock does not exist, PM2 daemon isn't even running!
	if p.pm2Home != "" {
		if _, serr := os.Stat(filepath.Join(p.pm2Home, "rpc.sock")); serr != nil {
			return true, fmt.Sprintf("pm2 installed (%s), daemon idle", bin)
		}
	}
	return true, fmt.Sprintf("pm2 active (%s)", bin)
}

// PollInterval is 45s so we never spam Node.js `pm2 jlist` on a low-CPU VPS.
// Between polls, live CPU/RAM/Ports/Alive state come straight from /proc!
func (p *PM2Provider) PollInterval() time.Duration { return 45 * time.Second }

type pm2ProcJSON struct {
	PID    int    `json:"pid"`
	Name   string `json:"name"`
	PMId   int    `json:"pm_id"`
	Monit  struct {
		Memory uint64  `json:"memory"`
		CPU    float64 `json:"cpu"`
	} `json:"monit"`
	PM2Env struct {
		Status      string `json:"status"`
		ExecPath    string `json:"pm_exec_path"`
		CWD         string `json:"pm_cwd"`
		OutLogPath  string `json:"pm_out_log_path"`
		ErrLogPath  string `json:"pm_err_log_path"`
		ExecMode    string `json:"exec_mode"`
		RestartTime int    `json:"restart_time"`
		PMUptime    int64  `json:"pm_uptime"`
	} `json:"pm2_env"`
}

// ParsePM2JList parses JSON output of `pm2 jlist` (handling any Node/PM2 warning lines printed before the JSON array).
func ParsePM2JList(out string) ([]pm2ProcJSON, error) {
	var lastErr error
	for i := 0; i < len(out); i++ {
		if out[i] != '[' {
			continue
		}
		rest := strings.TrimSpace(out[i+1:])
		if len(rest) == 0 || (rest[0] != ']' && rest[0] != '{') {
			continue
		}
		trimmed := strings.TrimSpace(out[i:])
		var list []pm2ProcJSON
		if err := json.Unmarshal([]byte(trimmed), &list); err == nil {
			return list, nil
		} else {
			lastErr = err
		}
	}
	return nil, lastErr
}

func (p *PM2Provider) List(ctx context.Context, snap *proc.Snapshot) ([]model.ManagedItem, error) {
	if p.binPath == "" {
		return nil, nil
	}
	// Do NOT accidentally boot up the PM2 daemon if rpc.sock does not exist!
	if p.pm2Home != "" {
		if _, err := os.Stat(filepath.Join(p.pm2Home, "rpc.sock")); err != nil {
			return nil, nil
		}
	}

	out, err := runCmd(ctx, p.binPath, "jlist")
	if err != nil {
		return nil, err
	}
	procs, err := ParsePM2JList(out)
	if err != nil {
		return nil, err
	}

	items := make([]model.ManagedItem, 0, len(procs))
	for _, pp := range procs {
		st := model.StatusStopped
		switch strings.ToLower(pp.PM2Env.Status) {
		case "online":
			st = model.StatusRunning
		case "errored":
			st = model.StatusFailed
		case "launching", "waiting restart":
			st = model.StatusSleeping
		}

		var uptime time.Duration
		if pp.PM2Env.PMUptime > 0 && st == model.StatusRunning {
			uptime = time.Since(time.UnixMilli(pp.PM2Env.PMUptime))
		}
		logPath := pp.PM2Env.OutLogPath
		if logPath == "" {
			logPath = pp.PM2Env.ErrLogPath
		}
		cmdLine := pp.PM2Env.ExecPath
		if snap != nil && pp.PID > 0 {
			if pinfo, ok := snap.Procs[pp.PID]; ok && pinfo.Cmdline != "" {
				cmdLine = pinfo.Cmdline
			}
		}

		pmIDStr := strconv.Itoa(pp.PMId)
		items = append(items, model.ManagedItem{
			ID:          "pm2:" + pmIDStr,
			NativeID:    pmIDStr,
			Name:        pp.Name,
			Command:     cmdLine,
			Provider:    model.ProviderPM2,
			SubLabel:    fmt.Sprintf("pm2#%d", pp.PMId),
			Status:      st,
			RawStatus:   fmt.Sprintf("%s (restarts:%d)", pp.PM2Env.Status, pp.PM2Env.RestartTime),
			PID:         pp.PID,
			CPUPercent:  pp.Monit.CPU,
			MemoryBytes: pp.Monit.Memory,
			Uptime:      uptime,
			CWD:         pp.PM2Env.CWD,
			ConfigPath:  pp.PM2Env.ExecPath,
			LogPath:     logPath,
			Meta: map[string]string{
				"err_log":   pp.PM2Env.ErrLogPath,
				"exec_mode": pp.PM2Env.ExecMode,
			},
			Caps: model.Capabilities{
				Attach:  logPath != "",
				Edit:    pp.PM2Env.ExecPath != "",
				Logs:    logPath != "",
				Stop:    true,
				Restart: true,
				Shell:   pp.PM2Env.CWD != "",
			},
		})
	}
	return items, nil
}

func (p *PM2Provider) Preview(ctx context.Context, item model.ManagedItem, lines int) string {
	// Directly read log file on disk — zero Node.js overhead!
	if out := tailFile(item.LogPath, lines); out != "" {
		return out
	}
	if errLog := item.Meta["err_log"]; errLog != "" {
		if out := tailFile(errLog, lines); out != "" {
			return out
		}
	}
	return fmt.Sprintf("PM2 app #%s (%s) — no log output yet", item.NativeID, item.Name)
}

func (p *PM2Provider) AttachCmd(item model.ManagedItem) *exec.Cmd {
	return p.LogsCmd(item)
}

func (p *PM2Provider) LogsCmd(item model.ManagedItem) *exec.Cmd {
	// Prefer `tail -f` directly on log files instead of spawning heavy `pm2 logs` Node process
	var files []string
	if item.LogPath != "" {
		files = append(files, item.LogPath)
	}
	if errLog := item.Meta["err_log"]; errLog != "" && errLog != item.LogPath {
		files = append(files, errLog)
	}
	if len(files) > 0 {
		args := append([]string{"-n", "80", "-f"}, files...)
		return exec.Command("tail", args...)
	}
	if p.binPath != "" {
		return exec.Command(p.binPath, "logs", item.NativeID, "--lines", "80")
	}
	return nil
}

func (p *PM2Provider) EditTarget(item model.ManagedItem) (string, func(context.Context) string) {
	return item.ConfigPath, nil
}

func (p *PM2Provider) Stop(ctx context.Context, item model.ManagedItem) error {
	_, err := runCmd(ctx, p.binPath, "stop", item.NativeID)
	return err
}

func (p *PM2Provider) Restart(ctx context.Context, item model.ManagedItem) error {
	_, err := runCmd(ctx, p.binPath, "restart", item.NativeID)
	return err
}
