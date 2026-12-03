package model

import (
	"fmt"
	"time"
)

// ProviderType identifies the underlying process/service manager.
type ProviderType string

const (
	ProviderTmux       ProviderType = "tmux"
	ProviderScreen     ProviderType = "screen"
	ProviderSystemd    ProviderType = "systemd"
	ProviderForever    ProviderType = "forever"
	ProviderPM2        ProviderType = "pm2"
	ProviderDocker     ProviderType = "docker"
	ProviderStandalone ProviderType = "ports"
)

// AllProviders defines the display order of tabs and diagnostics.
var AllProviders = []ProviderType{
	ProviderTmux,
	ProviderScreen,
	ProviderSystemd,
	ProviderForever,
	ProviderPM2,
	ProviderDocker,
	ProviderStandalone,
}

// Status represents normalized runtime status across all managers.
type Status string

const (
	StatusRunning  Status = "RUNNING"
	StatusSleeping Status = "IDLE"
	StatusStopped  Status = "STOPPED"
	StatusFailed   Status = "FAILED"
	StatusUnknown  Status = "UNKNOWN"
)

// Capabilities describes which interactive actions an item supports.
type Capabilities struct {
	Attach  bool // Can attach/jump to interactive TTY (tmux, screen, docker exec, etc.)
	Edit    bool // Has a known script, unit file, or compose file to open in $EDITOR
	Logs    bool // Can show live log preview or follow logs
	Stop    bool // Can stop/kill cleanly
	Restart bool // Can restart/respawn
	Shell   bool // Has a working directory to open a shell in
}

// ManagedItem is the unified representation of any running service, session, container, or process.
type ManagedItem struct {
	ID          string       // Globally unique stable key: "<provider>:<native-id>"
	NativeID    string       // Provider-specific identifier (e.g. "work:0.1", "nginx.service", container ID)
	Name        string       // Short human-friendly name
	Command     string       // Actual running command line
	Provider    ProviderType // Which manager owns this item
	SubLabel    string       // Extra badge info, e.g. "tmux:0.1", "systemd(user)", "pm2#0"
	Status      Status       // Normalized status
	RawStatus   string       // Original status string from manager
	PID         int          // Primary process PID (0 if stopped or container-only)
	ChildPIDs   []int        // Associated process tree PIDs (used to avoid duplicating in standalone list)
	CPUPercent  float64      // Current CPU usage percentage
	MemoryBytes uint64       // Resident Set Size (RSS) in bytes
	Uptime      time.Duration
	Ports       []string     // Listening ports, e.g. ":3000", ":8080"
	CWD         string       // Working directory if known
	ConfigPath  string       // Script / systemd unit / docker-compose path for editing
	LogPath     string       // Log file path if file-backed (forever / pm2)
	Preview     string       // Cached tail preview (e.g. last few lines of log or tmux pane)
	Meta        map[string]string
	Caps        Capabilities
}

// ProviderDiag reports auto-detection status for each manager.
type ProviderDiag struct {
	Type      ProviderType
	Available bool
	Active    bool   // True if detected AND has active daemon/items
	Detail    string // e.g. "tmux 3.3a (/usr/bin/tmux)", "socket not found"
	ItemCount int
	LastError string
	LastSync  time.Time
}

// HostStats summarizes overall VPS CPU, memory, and load.
type HostStats struct {
	Hostname     string
	CPUPercent   float64
	MemUsedBytes uint64
	MemTotalByte uint64
	Load1        float64
	Load5        float64
	Load15       float64
	Uptime       time.Duration
}

// FormatBytes renders bytes compactly (e.g. 42.1M, 1.2G).
func FormatBytes(b uint64) string {
	const (
		KB = 1024
		MB = 1024 * KB
		GB = 1024 * MB
	)
	switch {
	case b >= GB:
		return fmt.Sprintf("%.1fG", float64(b)/float64(GB))
	case b >= MB:
		return fmt.Sprintf("%.1fM", float64(b)/float64(MB))
	case b >= KB:
		return fmt.Sprintf("%.0fK", float64(b)/float64(KB))
	case b == 0:
		return "-"
	default:
		return fmt.Sprintf("%dB", b)
	}
}

// FormatDuration renders an uptime duration compactly (e.g. 14d03h, 2h15m, 45s).
func FormatDuration(d time.Duration) string {
	if d <= 0 {
		return "-"
	}
	secs := int64(d.Seconds())
	days := secs / 86400
	hours := (secs % 86400) / 3600
	mins := (secs % 3600) / 60
	rem := secs % 60
	switch {
	case days > 0:
		return fmt.Sprintf("%dd%02dh", days, hours)
	case hours > 0:
		return fmt.Sprintf("%dh%02dm", hours, mins)
	case mins > 0:
		return fmt.Sprintf("%dm%02ds", mins, rem)
	default:
		return fmt.Sprintf("%ds", rem)
	}
}
