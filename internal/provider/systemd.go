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

type SystemdProvider struct {
	systemctlBin  string
	journalctlBin string
}

func NewSystemdProvider() *SystemdProvider {
	return &SystemdProvider{}
}

func (s *SystemdProvider) Type() model.ProviderType { return model.ProviderSystemd }

func (s *SystemdProvider) Detect() (bool, string) {
	if _, err := os.Stat("/run/systemd/system"); err != nil {
		return false, "systemd not active (/run/systemd/system missing)"
	}
	p, err := exec.LookPath("systemctl")
	if err != nil {
		return false, "systemctl not installed"
	}
	s.systemctlBin = p
	s.journalctlBin, _ = exec.LookPath("journalctl")
	return true, fmt.Sprintf("systemd active (%s)", p)
}

func (s *SystemdProvider) PollInterval() time.Duration { return 6 * time.Second }

type systemdUnitRow struct {
	Unit        string
	LoadState   string
	ActiveState string
	SubState    string
	Description string
	IsUser      bool
}

// ParseSystemctlListUnits parses `systemctl list-units --type=service --no-legend --no-pager --plain`.
func ParseSystemctlListUnits(out string, isUser bool) []systemdUnitRow {
	var rows []systemdUnitRow
	for _, line := range strings.Split(out, "\n") {
		line = strings.TrimSpace(line)
		if line == "" {
			continue
		}
		fields := strings.Fields(line)
		// `systemctl list-units --plain` prefixes failed units with "*" (or "●" without --plain)
		if len(fields) > 0 && (fields[0] == "*" || fields[0] == "●") {
			fields = fields[1:]
		}
		if len(fields) < 4 {
			continue
		}
		desc := ""
		if len(fields) > 4 {
			desc = strings.Join(fields[4:], " ")
		}
		rows = append(rows, systemdUnitRow{
			Unit:        fields[0],
			LoadState:   fields[1],
			ActiveState: fields[2],
			SubState:    fields[3],
			Description: desc,
			IsUser:      isUser,
		})
	}
	return rows
}

// isCoreOSUnit filters out noisy low-level kernel/OS plumbing units so user apps & VPS services stand out cleanly.
func isCoreOSUnit(unit string) bool {
	noisyPrefixes := []string{
		"systemd-", "dbus", "getty@", "serial-getty@", "user@", "user-runtime-dir@",
		"kmod-", "udev", "polkit", "accounts-daemon", "irqbalance", "multipathd",
		"ModemManager", "udisks2", "upower", "thermald", "unattended-upgrades",
		"rsyslog", "syslog", "auditd", "apparmor", "snapd", "networkd-dispatcher",
		"cloud-init", "cloud-config", "cloud-final", "lvm2-", "dm-event",
		"plymouth-", "console-setup", "keyboard-setup", "setvtrgb", "blk-availability",
		"packagekit", "fwupd", "wpa_supplicant", "NetworkManager", "chrony", "ntpd",
	}
	for _, p := range noisyPrefixes {
		if strings.HasPrefix(unit, p) {
			return true
		}
	}
	return false
}

func (s *SystemdProvider) List(ctx context.Context, snap *proc.Snapshot) ([]model.ManagedItem, error) {
	if s.systemctlBin == "" {
		return nil, nil
	}

	var rows []systemdUnitRow
	// 1. System services (running + failed, filtering noisy OS plumbing)
	if out, err := runCmd(ctx, s.systemctlBin, "list-units", "--type=service", "--state=running,failed,activating", "--no-legend", "--no-pager", "--plain"); err == nil {
		for _, r := range ParseSystemctlListUnits(out, false) {
			if !isCoreOSUnit(r.Unit) {
				rows = append(rows, r)
			}
		}
	}
	// 2. User services (keep all — user explicitly configured these!)
	if out, err := runCmd(ctx, s.systemctlBin, "--user", "list-units", "--type=service", "--state=running,failed,activating", "--no-legend", "--no-pager", "--plain"); err == nil {
		rows = append(rows, ParseSystemctlListUnits(out, true)...)
	}
	if len(rows) == 0 {
		return nil, nil
	}

	// Batch-query MainPID & FragmentPath in a single systemctl show call per scope (1 subprocess, not N!)
	sysMeta := s.batchUnitProps(ctx, rows, false)
	usrMeta := s.batchUnitProps(ctx, rows, true)

	items := make([]model.ManagedItem, 0, len(rows))
	for _, r := range rows {
		metaMap := sysMeta
		scope := "system"
		subLabel := "systemd"
		if r.IsUser {
			metaMap = usrMeta
			scope = "user"
			subLabel = "systemd(user)"
		}
		props := metaMap[r.Unit]
		pid, _ := strconv.Atoi(props["MainPID"])
		fragPath := props["FragmentPath"]
		cwd := props["WorkingDirectory"]

		status := model.StatusRunning
		if r.ActiveState == "failed" {
			status = model.StatusFailed
		} else if r.ActiveState != "active" {
			status = model.StatusStopped
		}

		cmdLine := r.Description
		if snap != nil && pid > 0 {
			if pinfo, ok := snap.Procs[pid]; ok {
				if pinfo.Cmdline != "" {
					cmdLine = pinfo.Cmdline
				}
				if cwd == "" {
					cwd = pinfo.CWD
				}
			}
		}

		items = append(items, model.ManagedItem{
			ID:         fmt.Sprintf("systemd:%s:%s", scope, r.Unit),
			NativeID:   r.Unit,
			Name:       strings.TrimSuffix(r.Unit, ".service"),
			Command:    cmdLine,
			Provider:   model.ProviderSystemd,
			SubLabel:   subLabel,
			Status:     status,
			RawStatus:  fmt.Sprintf("%s (%s)", r.ActiveState, r.SubState),
			PID:        pid,
			CWD:        cwd,
			ConfigPath: fragPath,
			Meta: map[string]string{
				"scope": scope,
				"unit":  r.Unit,
			},
			Caps: model.Capabilities{
				Attach:  s.journalctlBin != "",
				Edit:    fragPath != "",
				Logs:    s.journalctlBin != "",
				Stop:    true,
				Restart: true,
				Shell:   cwd != "",
			},
		})
	}
	return items, nil
}

func (s *SystemdProvider) batchUnitProps(ctx context.Context, rows []systemdUnitRow, isUser bool) map[string]map[string]string {
	var unitNames []string
	for _, r := range rows {
		if r.IsUser == isUser {
			unitNames = append(unitNames, r.Unit)
		}
	}
	res := make(map[string]map[string]string)
	if len(unitNames) == 0 {
		return res
	}
	args := []string{}
	if isUser {
		args = append(args, "--user")
	}
	args = append(args, "show", "--property=Id,MainPID,FragmentPath,WorkingDirectory")
	args = append(args, unitNames...)

	out, err := runCmd(ctx, s.systemctlBin, args...)
	if err != nil {
		return res
	}
	cur := make(map[string]string)
	flush := func() {
		if id := cur["Id"]; id != "" {
			res[id] = cur
		}
		cur = make(map[string]string)
	}
	for _, line := range strings.Split(out, "\n") {
		line = strings.TrimSpace(line)
		if line == "" {
			flush()
			continue
		}
		if k, v, ok := strings.Cut(line, "="); ok {
			cur[k] = v
		}
	}
	flush()
	return res
}

func (s *SystemdProvider) Preview(ctx context.Context, item model.ManagedItem, lines int) string {
	if s.journalctlBin == "" {
		return ""
	}
	args := []string{"-u", item.NativeID, "-n", strconv.Itoa(lines), "--no-pager", "-o", "short-iso"}
	if item.Meta["scope"] == "user" {
		args = append([]string{"--user"}, args...)
	}
	out, err := runCmd(ctx, s.journalctlBin, args...)
	if err != nil {
		return "journalctl: " + err.Error()
	}
	return strings.TrimSpace(out)
}

func (s *SystemdProvider) AttachCmd(item model.ManagedItem) *exec.Cmd {
	// For systemd daemons, Enter jumps straight into live journalctl follow
	return s.LogsCmd(item)
}

func (s *SystemdProvider) LogsCmd(item model.ManagedItem) *exec.Cmd {
	if s.journalctlBin == "" {
		return nil
	}
	args := []string{"-u", item.NativeID, "-n", "100", "-f"}
	if item.Meta["scope"] == "user" {
		args = append([]string{"--user"}, args...)
	}
	return exec.Command(s.journalctlBin, args...)
}

func (s *SystemdProvider) EditTarget(item model.ManagedItem) (string, func(context.Context) string) {
	if item.ConfigPath == "" {
		return "", nil
	}
	isUser := item.Meta["scope"] == "user"
	hook := func(ctx context.Context) string {
		args := []string{"daemon-reload"}
		if isUser {
			args = append([]string{"--user"}, args...)
		}
		if _, err := runCmd(ctx, s.systemctlBin, args...); err != nil {
			return "Edited unit (run systemctl daemon-reload as root if needed)"
		}
		return "Edited unit & ran systemctl daemon-reload (press R to restart)"
	}
	return item.ConfigPath, hook
}

func (s *SystemdProvider) Stop(ctx context.Context, item model.ManagedItem) error {
	args := []string{"stop", item.NativeID}
	if item.Meta["scope"] == "user" {
		args = append([]string{"--user"}, args...)
	}
	_, err := runCmd(ctx, s.systemctlBin, args...)
	return err
}

func (s *SystemdProvider) Restart(ctx context.Context, item model.ManagedItem) error {
	args := []string{"restart", item.NativeID}
	if item.Meta["scope"] == "user" {
		args = append([]string{"--user"}, args...)
	}
	_, err := runCmd(ctx, s.systemctlBin, args...)
	return err
}
