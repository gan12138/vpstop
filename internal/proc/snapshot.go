package proc

import (
	"time"

	"chachanide/internal/model"
)

// ProcessInfo represents a lightweight snapshot of a single Linux process from /proc.
type ProcessInfo struct {
	PID         int
	PPID        int
	Comm        string
	Cmdline     string
	State       byte
	CWD         string
	RSSBytes    uint64
	CPUTicks    uint64
	CPUPercent  float64
	StartTicks  uint64
	Uptime      time.Duration
	Ports       []string
}

// Snapshot holds a point-in-time view of all processes, parent-child relationships,
// listening sockets, and host stats read directly from /proc.
type Snapshot struct {
	CollectedAt time.Time
	Host        model.HostStats
	Procs       map[int]*ProcessInfo
	Children    map[int][]int
	BootTime    time.Time
}

// NewEmptySnapshot returns an initialized empty Snapshot (safe for non-Linux / demo fallback).
func NewEmptySnapshot() *Snapshot {
	return &Snapshot{
		CollectedAt: time.Now(),
		Procs:       make(map[int]*ProcessInfo),
		Children:    make(map[int][]int),
	}
}

// Descendants returns all descendant PIDs (including rootPID itself if present).
func (s *Snapshot) Descendants(rootPID int) []int {
	if s == nil || rootPID <= 0 {
		return nil
	}
	visited := make(map[int]bool, 8)
	queue := []int{rootPID}
	var out []int
	for len(queue) > 0 {
		cur := queue[0]
		queue = queue[1:]
		if visited[cur] {
			continue
		}
		visited[cur] = true
		out = append(out, cur)
		for _, ch := range s.Children[cur] {
			if !visited[ch] {
				queue = append(queue, ch)
			}
		}
	}
	return out
}

// AggregateTree sums CPU%, RSS memory, and merges listening ports across a PID and its descendants.
func (s *Snapshot) AggregateTree(rootPID int) (cpu float64, mem uint64, ports []string, pids []int) {
	pids = s.Descendants(rootPID)
	seenPort := make(map[string]bool)
	for _, pid := range pids {
		p, ok := s.Procs[pid]
		if !ok {
			continue
		}
		cpu += p.CPUPercent
		mem += p.RSSBytes
		for _, port := range p.Ports {
			if !seenPort[port] {
				seenPort[port] = true
				ports = append(ports, port)
			}
		}
	}
	return cpu, mem, ports, pids
}

// FindForegroundChild walks down from a shell PID (such as a tmux pane or screen window)
// to find the most meaningful running child process rather than just showing "bash" or "zsh".
func (s *Snapshot) FindForegroundChild(shellPID int) *ProcessInfo {
	if s == nil || shellPID <= 0 {
		return nil
	}
	root := s.Procs[shellPID]
	cur := shellPID
	for depth := 0; depth < 8; depth++ {
		children := s.Children[cur]
		if len(children) == 0 {
			break
		}
		// Prefer the most recently started child (highest PID), skipping trivial subshells if another exists.
		var chosen *ProcessInfo
		for _, cpid := range children {
			cp := s.Procs[cpid]
			if cp == nil {
				continue
			}
			if chosen == nil || (!isShell(cp.Comm) && isShell(chosen.Comm)) || (isShell(cp.Comm) == isShell(chosen.Comm) && cp.PID > chosen.PID) {
				chosen = cp
			}
		}
		if chosen == nil {
			break
		}
		cur = chosen.PID
		if !isShell(chosen.Comm) {
			// Check one level deeper only if it's a wrapper like sudo/sh/env/npm/nohup
			if !isWrapper(chosen.Comm) {
				return chosen
			}
		}
	}
	if p := s.Procs[cur]; p != nil {
		return p
	}
	return root
}

func isShell(comm string) bool {
	switch comm {
	case "bash", "sh", "zsh", "fish", "dash", "ash", "ksh", "tcsh", "csh", "login":
		return true
	}
	return false
}

func isWrapper(comm string) bool {
	switch comm {
	case "sudo", "su", "env", "nohup", "timeout", "stdbuf", "nice", "ionice", "watch":
		return true
	}
	return false
}
