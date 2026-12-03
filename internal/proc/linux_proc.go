package proc

import (
	"bufio"
	"bytes"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"
)

const defaultClockTick = 100.0 // Standard Linux USER_HZ (sysconf(_SC_CLK_TCK) = 100 on almost all Linux VPS)

// Collector reads /proc incrementally and computes delta CPU% without spawning external tools.
type Collector struct {
	mu            sync.Mutex
	procRoot      string
	prevHostTotal uint64
	prevHostIdle  uint64
	prevProcTicks map[int]uint64
	prevTime      time.Time
	bootTime      time.Time
	pageSize      uint64
	numCPU        int
}

// NewCollector creates a /proc reader.
func NewCollector() *Collector {
	ps := os.Getpagesize()
	if ps <= 0 {
		ps = 4096
	}
	ncpu := runtime.NumCPU()
	if ncpu <= 0 {
		ncpu = 1
	}
	c := &Collector{
		procRoot:      "/proc",
		prevProcTicks: make(map[int]uint64),
		pageSize:      uint64(ps),
		numCPU:        ncpu,
	}
	c.bootTime = readBootTime(c.procRoot)
	return c
}

// Collect reads /proc once and produces a full process + socket + host snapshot.
func (c *Collector) Collect() *Snapshot {
	snap := NewEmptySnapshot()
	snap.CollectedAt = time.Now()
	if hostname, err := os.Hostname(); err == nil {
		snap.Host.Hostname = hostname
	}
	if runtime.GOOS != "linux" {
		return snap
	}

	c.mu.Lock()
	defer c.mu.Unlock()

	if c.bootTime.IsZero() {
		c.bootTime = readBootTime(c.procRoot)
	}
	snap.BootTime = c.bootTime

	// 1. Host CPU, Mem, Load, Uptime
	totalTicks, idleTicks := readHostCPUTicks(c.procRoot)
	if c.prevHostTotal > 0 && totalTicks > c.prevHostTotal {
		deltaTotal := float64(totalTicks - c.prevHostTotal)
		deltaIdle := float64(idleTicks - c.prevHostIdle)
		if deltaTotal > 0 {
			snap.Host.CPUPercent = (1.0 - deltaIdle/deltaTotal) * 100.0
			if snap.Host.CPUPercent < 0 {
				snap.Host.CPUPercent = 0
			}
		}
	}
	c.prevHostTotal = totalTicks
	c.prevHostIdle = idleTicks

	snap.Host.MemTotalByte, snap.Host.MemUsedBytes = readMemInfo(c.procRoot)
	snap.Host.Load1, snap.Host.Load5, snap.Host.Load15 = readLoadAvg(c.procRoot)
	snap.Host.Uptime = readHostUptime(c.procRoot)

	// 2. Listening socket inode -> port list (TCP, TCP6, UDP, UDP6)
	inodeToPort := readListeningInodes(c.procRoot)

	// 3. Scan numeric PID directories in /proc
	entries, err := os.ReadDir(c.procRoot)
	if err != nil {
		return snap
	}

	elapsedSec := snap.CollectedAt.Sub(c.prevTime).Seconds()
	newTicks := make(map[int]uint64, len(entries))

	for _, entry := range entries {
		if !entry.IsDir() {
			continue
		}
		pid, err := strconv.Atoi(entry.Name())
		if err != nil || pid <= 0 {
			continue
		}
		pdir := filepath.Join(c.procRoot, entry.Name())
		pinfo, ok := parseProcStat(filepath.Join(pdir, "stat"), pid, c.pageSize)
		if !ok {
			continue
		}
		pinfo.Cmdline = readCmdline(filepath.Join(pdir, "cmdline"), pinfo.Comm)
		if cwd, err := os.Readlink(filepath.Join(pdir, "cwd")); err == nil {
			pinfo.CWD = cwd
		}
		if !c.bootTime.IsZero() && pinfo.StartTicks > 0 {
			startTime := c.bootTime.Add(time.Duration(float64(pinfo.StartTicks)/defaultClockTick*1e9) * time.Nanosecond)
			if snap.CollectedAt.After(startTime) {
				pinfo.Uptime = snap.CollectedAt.Sub(startTime)
			}
		}

		// Delta CPU% since last tick
		newTicks[pid] = pinfo.CPUTicks
		if elapsedSec > 0.1 {
			if prev, exists := c.prevProcTicks[pid]; exists && pinfo.CPUTicks >= prev {
				deltaSec := float64(pinfo.CPUTicks-prev) / defaultClockTick
				pinfo.CPUPercent = (deltaSec / elapsedSec) * 100.0
			}
		}

		// Match listening ports via /proc/<pid>/fd if we have any listening sockets
		if len(inodeToPort) > 0 {
			pinfo.Ports = matchProcPorts(filepath.Join(pdir, "fd"), inodeToPort)
		}

		snap.Procs[pid] = pinfo
		snap.Children[pinfo.PPID] = append(snap.Children[pinfo.PPID], pid)
	}

	c.prevProcTicks = newTicks
	c.prevTime = snap.CollectedAt
	return snap
}

// ParseProcStatLine parses the raw contents of /proc/<pid>/stat.
// Exported for deterministic unit testing across platforms.
func ParseProcStatLine(raw string, pid int, pageSize uint64) (*ProcessInfo, bool) {
	openParen := strings.IndexByte(raw, '(')
	closeParen := strings.LastIndexByte(raw, ')')
	if openParen < 0 || closeParen <= openParen || closeParen+2 >= len(raw) {
		return nil, false
	}
	comm := raw[openParen+1 : closeParen]
	fields := strings.Fields(raw[closeParen+2:])
	// fields[0]=state(3), [1]=ppid(4), [11]=utime(14), [12]=stime(15), [19]=starttime(22), [21]=rss(24)
	if len(fields) < 22 {
		return nil, false
	}
	state := byte('?')
	if len(fields[0]) > 0 {
		state = fields[0][0]
	}
	ppid, _ := strconv.Atoi(fields[1])
	utime, _ := strconv.ParseUint(fields[11], 10, 64)
	stime, _ := strconv.ParseUint(fields[12], 10, 64)
	startTicks, _ := strconv.ParseUint(fields[19], 10, 64)
	rssPages, _ := strconv.ParseInt(fields[21], 10, 64)
	if rssPages < 0 {
		rssPages = 0
	}
	return &ProcessInfo{
		PID:        pid,
		PPID:       ppid,
		Comm:       comm,
		State:      state,
		CPUTicks:   utime + stime,
		StartTicks: startTicks,
		RSSBytes:   uint64(rssPages) * pageSize,
	}, true
}

func parseProcStat(path string, pid int, pageSize uint64) (*ProcessInfo, bool) {
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, false
	}
	return ParseProcStatLine(string(data), pid, pageSize)
}

func readCmdline(path, fallback string) string {
	data, err := os.ReadFile(path)
	if err != nil || len(data) == 0 {
		return fallback
	}
	data = bytes.TrimRight(data, "\x00")
	parts := bytes.Split(data, []byte{0})
	cleaned := make([]string, 0, len(parts))
	for _, p := range parts {
		if len(p) > 0 {
			cleaned = append(cleaned, string(p))
		}
	}
	if len(cleaned) == 0 {
		return fallback
	}
	return strings.Join(cleaned, " ")
}

func readHostCPUTicks(procRoot string) (total, idle uint64) {
	f, err := os.Open(filepath.Join(procRoot, "stat"))
	if err != nil {
		return 0, 0
	}
	defer f.Close()
	sc := bufio.NewScanner(f)
	if sc.Scan() {
		fields := strings.Fields(sc.Text())
		if len(fields) >= 5 && fields[0] == "cpu" {
			for i := 1; i < len(fields); i++ {
				v, _ := strconv.ParseUint(fields[i], 10, 64)
				total += v
				if i == 4 || i == 5 { // idle + iowait
					idle += v
				}
			}
		}
	}
	return total, idle
}

func readBootTime(procRoot string) time.Time {
	f, err := os.Open(filepath.Join(procRoot, "stat"))
	if err != nil {
		return time.Time{}
	}
	defer f.Close()
	sc := bufio.NewScanner(f)
	for sc.Scan() {
		line := sc.Text()
		if strings.HasPrefix(line, "btime ") {
			fields := strings.Fields(line)
			if len(fields) >= 2 {
				if sec, err := strconv.ParseInt(fields[1], 10, 64); err == nil {
					return time.Unix(sec, 0)
				}
			}
		}
	}
	return time.Time{}
}

func readMemInfo(procRoot string) (total, used uint64) {
	f, err := os.Open(filepath.Join(procRoot, "meminfo"))
	if err != nil {
		return 0, 0
	}
	defer f.Close()
	var memTotal, memAvail, memFree uint64
	sc := bufio.NewScanner(f)
	for sc.Scan() {
		fields := strings.Fields(sc.Text())
		if len(fields) < 2 {
			continue
		}
		v, _ := strconv.ParseUint(fields[1], 10, 64)
		switch fields[0] {
		case "MemTotal:":
			memTotal = v * 1024
		case "MemAvailable:":
			memAvail = v * 1024
		case "MemFree:":
			memFree = v * 1024
		}
	}
	if memAvail == 0 {
		memAvail = memFree
	}
	if memTotal > memAvail {
		used = memTotal - memAvail
	}
	return memTotal, used
}

func readLoadAvg(procRoot string) (l1, l5, l15 float64) {
	data, err := os.ReadFile(filepath.Join(procRoot, "loadavg"))
	if err != nil {
		return 0, 0, 0
	}
	fields := strings.Fields(string(data))
	if len(fields) >= 3 {
		l1, _ = strconv.ParseFloat(fields[0], 64)
		l5, _ = strconv.ParseFloat(fields[1], 64)
		l15, _ = strconv.ParseFloat(fields[2], 64)
	}
	return l1, l5, l15
}

func readHostUptime(procRoot string) time.Duration {
	data, err := os.ReadFile(filepath.Join(procRoot, "uptime"))
	if err != nil {
		return 0
	}
	fields := strings.Fields(string(data))
	if len(fields) >= 1 {
		if sec, err := strconv.ParseFloat(fields[0], 64); err == nil {
			return time.Duration(sec * float64(time.Second))
		}
	}
	return 0
}

// ParseProcNetTable extracts listening socket inode -> ":port" (or "udp:port") from /proc/net/{tcp,tcp6,udp,udp6}.
// Exported for unit testing.
func ParseProcNetTable(content string, proto string) map[string]string {
	out := make(map[string]string)
	sc := bufio.NewScanner(strings.NewReader(content))
	first := true
	for sc.Scan() {
		if first {
			first = false
			continue
		}
		fields := strings.Fields(sc.Text())
		if len(fields) < 10 {
			continue
		}
		// TCP LISTEN state is "0A". For UDP, "07" (CLOSE/unconnected bind) is typical listening state.
		state := fields[3]
		if strings.HasPrefix(proto, "tcp") && state != "0A" {
			continue
		}
		if strings.HasPrefix(proto, "udp") && state != "07" {
			continue
		}
		localAddr := fields[1]
		colon := strings.LastIndexByte(localAddr, ':')
		if colon < 0 {
			continue
		}
		portNum, err := strconv.ParseUint(localAddr[colon+1:], 16, 16)
		if err != nil || portNum == 0 {
			continue
		}
		inode := fields[9]
		if inode == "" || inode == "0" {
			continue
		}
		if strings.HasPrefix(proto, "udp") {
			out[inode] = fmt.Sprintf("udp:%d", portNum)
		} else {
			out[inode] = fmt.Sprintf(":%d", portNum)
		}
	}
	return out
}

func readListeningInodes(procRoot string) map[string]string {
	result := make(map[string]string)
	files := []struct {
		name  string
		proto string
	}{
		{"net/tcp", "tcp"},
		{"net/tcp6", "tcp6"},
		{"net/udp", "udp"},
		{"net/udp6", "udp6"},
	}
	for _, f := range files {
		data, err := os.ReadFile(filepath.Join(procRoot, f.name))
		if err != nil {
			continue
		}
		for inode, port := range ParseProcNetTable(string(data), f.proto) {
			result[inode] = port
		}
	}
	return result
}

func matchProcPorts(fdDir string, inodeToPort map[string]string) []string {
	entries, err := os.ReadDir(fdDir)
	if err != nil {
		return nil
	}
	seen := make(map[string]bool)
	var ports []string
	for _, e := range entries {
		target, err := os.Readlink(filepath.Join(fdDir, e.Name()))
		if err != nil {
			continue
		}
		if strings.HasPrefix(target, "socket:[") && strings.HasSuffix(target, "]") {
			inode := target[len("socket:[") : len(target)-1]
			if port, ok := inodeToPort[inode]; ok && !seen[port] {
				seen[port] = true
				ports = append(ports, port)
			}
		}
	}
	sort.Strings(ports)
	return ports
}
