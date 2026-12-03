package provider

import (
	"bytes"
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"sort"
	"strings"
	"sync"
	"time"

	"chachanide/internal/model"
	"chachanide/internal/proc"
)

// Provider abstracts a single process or service manager (tmux, screen, systemd, forever, pm2, docker, etc.).
type Provider interface {
	Type() model.ProviderType
	Detect() (available bool, detail string)
	// PollInterval determines how frequently List() actually queries the external tool.
	// Between polls, cached items are updated cheaply using the live /proc snapshot.
	PollInterval() time.Duration
	List(ctx context.Context, snap *proc.Snapshot) ([]model.ManagedItem, error)
	// Preview returns the last N lines of output/logs for the currently selected item only.
	Preview(ctx context.Context, item model.ManagedItem, lines int) string
	// AttachCmd returns an interactive command for TTY handoff (Enter key), or nil if unsupported.
	AttachCmd(item model.ManagedItem) *exec.Cmd
	// LogsCmd returns an interactive fullscreen log viewer command (l key), or nil if unsupported.
	LogsCmd(item model.ManagedItem) *exec.Cmd
	// EditTarget returns a file path to open in $EDITOR and an optional post-save hook (e.g. systemd daemon-reload).
	EditTarget(item model.ManagedItem) (string, func(context.Context) string)
	Stop(ctx context.Context, item model.ManagedItem) error
	Restart(ctx context.Context, item model.ManagedItem) error
}

type providerCache struct {
	provider  Provider
	diag      model.ProviderDiag
	items     []model.ManagedItem
	lastFetch time.Time
}

// Registry coordinates auto-detection, smart low-CPU polling, /proc hydration, and action dispatch.
type Registry struct {
	mu         sync.RWMutex
	collector  *proc.Collector
	entries    map[model.ProviderType]*providerCache
	standalone *StandaloneProvider
	demoMode   bool
}

// NewRegistry initializes all six providers plus standalone listening-process detection.
func NewRegistry(demoMode bool) *Registry {
	r := &Registry{
		collector:  proc.NewCollector(),
		entries:    make(map[model.ProviderType]*providerCache),
		standalone: NewStandaloneProvider(),
		demoMode:   demoMode,
	}
	if demoMode {
		return r
	}
	all := []Provider{
		NewTmuxProvider(),
		NewScreenProvider(),
		NewSystemdProvider(),
		NewForeverProvider(),
		NewPM2Provider(),
		NewDockerProvider(),
	}
	for _, p := range all {
		avail, detail := p.Detect()
		r.entries[p.Type()] = &providerCache{
			provider: p,
			diag: model.ProviderDiag{
				Type:      p.Type(),
				Available: avail,
				Detail:    detail,
			},
		}
	}
	return r
}

// Refresh collects a fresh /proc snapshot and polls only detected providers whose cache expired (or all if force==true).
func (r *Registry) Refresh(ctx context.Context, force bool) ([]model.ManagedItem, model.HostStats, []model.ProviderDiag) {
	if r.demoMode {
		return DemoSnapshot()
	}

	snap := r.collector.Collect()
	now := time.Now()

	// Refresh detected providers concurrently with short per-provider timeout so nothing ever freezes the TUI.
	var wg sync.WaitGroup
	r.mu.RLock()
	caches := make([]*providerCache, 0, len(r.entries))
	for _, c := range r.entries {
		if c.diag.Available {
			caches = append(caches, c)
		}
	}
	r.mu.RUnlock()

	type fetchRes struct {
		ptype model.ProviderType
		items []model.ManagedItem
		err   error
	}
	resCh := make(chan fetchRes, len(caches))

	for _, c := range caches {
		needFetch := force || c.lastFetch.IsZero() || now.Sub(c.lastFetch) >= c.provider.PollInterval()
		if !needFetch {
			continue
		}
		wg.Add(1)
		go func(pc *providerCache) {
			defer wg.Done()
			pctx, cancel := context.WithTimeout(ctx, 4*time.Second)
			defer cancel()
			items, err := pc.provider.List(pctx, snap)
			resCh <- fetchRes{ptype: pc.provider.Type(), items: items, err: err}
		}(c)
	}
	wg.Wait()
	close(resCh)

	r.mu.Lock()
	for res := range resCh {
		pc := r.entries[res.ptype]
		pc.lastFetch = now
		pc.diag.LastSync = now
		if res.err != nil {
			pc.diag.LastError = res.err.Error()
		} else {
			pc.diag.LastError = ""
			pc.items = res.items
		}
	}

	claimedPIDs := make(map[int]bool, 64)
	var allItems []model.ManagedItem
	diags := make([]model.ProviderDiag, 0, len(model.AllProviders))

	for _, pt := range model.AllProviders {
		if pt == model.ProviderStandalone {
			continue
		}
		pc, ok := r.entries[pt]
		if !ok {
			continue
		}
		// Re-hydrate cached items (especially slow Node providers forever/pm2) with live /proc CPU/RAM/ports!
		hydrated := make([]model.ManagedItem, 0, len(pc.items))
		for _, it := range pc.items {
			it = hydrateFromProc(it, snap)
			if it.PID > 0 {
				claimedPIDs[it.PID] = true
			}
			for _, cpid := range it.ChildPIDs {
				claimedPIDs[cpid] = true
			}
			hydrated = append(hydrated, it)
		}
		pc.diag.ItemCount = len(hydrated)
		pc.diag.Active = pc.diag.Available && len(hydrated) > 0
		diags = append(diags, pc.diag)
		allItems = append(allItems, hydrated...)
	}
	r.mu.Unlock()

	// Standalone listening-port processes not already claimed by any of the 6 managers
	standaloneItems := r.standalone.ListUnclaimed(snap, claimedPIDs)
	allItems = append(allItems, standaloneItems...)
	diags = append(diags, model.ProviderDiag{
		Type:      model.ProviderStandalone,
		Available: true,
		Active:    len(standaloneItems) > 0,
		Detail:    "/proc listening sockets & unclaimed daemons",
		ItemCount: len(standaloneItems),
		LastSync:  now,
	})

	sortItems(allItems)
	return allItems, snap.Host, diags
}

// LookupProvider returns the Provider implementation for an item.
func (r *Registry) LookupProvider(pt model.ProviderType) Provider {
	if r.demoMode {
		return nil
	}
	if pt == model.ProviderStandalone {
		return r.standalone
	}
	r.mu.RLock()
	defer r.mu.RUnlock()
	if pc, ok := r.entries[pt]; ok {
		return pc.provider
	}
	return nil
}

// FetchPreview retrieves on-demand tail preview for the currently selected item.
func (r *Registry) FetchPreview(ctx context.Context, item model.ManagedItem, lines int) string {
	if r.demoMode {
		return item.Preview
	}
	p := r.LookupProvider(item.Provider)
	if p == nil {
		return ""
	}
	pctx, cancel := context.WithTimeout(ctx, 2*time.Second)
	defer cancel()
	return p.Preview(pctx, item, lines)
}

func hydrateFromProc(it model.ManagedItem, snap *proc.Snapshot) model.ManagedItem {
	if snap == nil || it.PID <= 0 {
		return it
	}
	pinfo, exists := snap.Procs[it.PID]
	if !exists {
		// Process disappeared between slow polls (e.g. forever/pm2 crashed)
		if it.Provider == model.ProviderForever || it.Provider == model.ProviderPM2 {
			it.Status = model.StatusStopped
			it.CPUPercent = 0
			it.MemoryBytes = 0
		}
		return it
	}
	cpu, mem, ports, pids := snap.AggregateTree(it.PID)
	it.CPUPercent = cpu
	if mem > 0 {
		it.MemoryBytes = mem
	}
	if len(ports) > 0 {
		it.Ports = mergeUnique(it.Ports, ports)
	}
	if len(it.ChildPIDs) == 0 {
		it.ChildPIDs = pids
	} else {
		seenPID := make(map[int]bool, len(it.ChildPIDs)+len(pids))
		merged := make([]int, 0, len(it.ChildPIDs)+len(pids))
		for _, p := range it.ChildPIDs {
			if p > 0 && !seenPID[p] {
				seenPID[p] = true
				merged = append(merged, p)
			}
		}
		for _, p := range pids {
			if p > 0 && !seenPID[p] {
				seenPID[p] = true
				merged = append(merged, p)
			}
		}
		it.ChildPIDs = merged
	}
	if it.CWD == "" && pinfo.CWD != "" {
		it.CWD = pinfo.CWD
		it.Caps.Shell = true
	}
	if it.Uptime == 0 && pinfo.Uptime > 0 {
		it.Uptime = pinfo.Uptime
	}
	if it.ConfigPath == "" {
		if script := guessScriptPath(it.Command, it.CWD); script != "" {
			it.ConfigPath = script
			it.Caps.Edit = true
		}
	}
	return it
}

func sortItems(items []model.ManagedItem) {
	order := map[model.ProviderType]int{
		model.ProviderTmux:       1,
		model.ProviderScreen:     2,
		model.ProviderSystemd:    3,
		model.ProviderForever:    4,
		model.ProviderPM2:        5,
		model.ProviderDocker:     6,
		model.ProviderStandalone: 7,
	}
	sort.SliceStable(items, func(i, j int) bool {
		// Running items first, then by provider order, then by name
		ri := items[i].Status == model.StatusRunning
		rj := items[j].Status == model.StatusRunning
		if ri != rj {
			return ri
		}
		if order[items[i].Provider] != order[items[j].Provider] {
			return order[items[i].Provider] < order[items[j].Provider]
		}
		return strings.ToLower(items[i].Name) < strings.ToLower(items[j].Name)
	})
}

func mergeUnique(a, b []string) []string {
	seen := make(map[string]bool, len(a)+len(b))
	out := make([]string, 0, len(a)+len(b))
	for _, s := range a {
		if !seen[s] {
			seen[s] = true
			out = append(out, s)
		}
	}
	for _, s := range b {
		if !seen[s] {
			seen[s] = true
			out = append(out, s)
		}
	}
	sort.Strings(out)
	return out
}

// runCmd runs an external command with timeout and returns trimmed stdout.
func runCmd(ctx context.Context, name string, args ...string) (string, error) {
	cmd := exec.CommandContext(ctx, name, args...)
	var out, stderr bytes.Buffer
	cmd.Stdout = &out
	cmd.Stderr = &stderr
	err := cmd.Run()
	if err != nil {
		msg := strings.TrimSpace(stderr.String())
		if msg != "" {
			return out.String(), &cmdError{cmd: name, msg: msg, err: err}
		}
		return out.String(), err
	}
	return out.String(), nil
}

type cmdError struct {
	cmd string
	msg string
	err error
}

func (e *cmdError) Error() string {
	return e.cmd + ": " + e.msg
}

// tailFile reads the last N lines of a file cheaply (reads at most the last 16KB).
func tailFile(path string, lines int) string {
	if path == "" || lines <= 0 {
		return ""
	}
	f, err := os.Open(path)
	if err != nil {
		return ""
	}
	defer f.Close()
	st, err := f.Stat()
	if err != nil || st.Size() == 0 {
		return ""
	}
	const maxRead = 16 * 1024
	offset := st.Size() - maxRead
	if offset < 0 {
		offset = 0
	}
	buf := make([]byte, st.Size()-offset)
	n, err := f.ReadAt(buf, offset)
	if err != nil && n == 0 {
		return ""
	}
	all := strings.Split(strings.TrimRight(string(buf[:n]), "\r\n"), "\n")
	if len(all) > lines {
		all = all[len(all)-lines:]
	}
	return strings.Join(all, "\n")
}

// guessScriptPath inspects a command line and working directory to locate an editable script/config file.
func guessScriptPath(cmdline, cwd string) string {
	if cmdline == "" {
		return ""
	}
	fields := strings.Fields(cmdline)
	exts := []string{".js", ".ts", ".mjs", ".cjs", ".py", ".sh", ".rb", ".php", ".go", ".yaml", ".yml", ".toml", ".json", ".conf", ".ini", ".env"}
	for idx, tok := range fields {
		if idx == 0 && !strings.Contains(tok, "/") {
			continue
		}
		if strings.HasPrefix(tok, "-") {
			continue
		}
		matchedExt := false
		for _, ext := range exts {
			if strings.HasSuffix(strings.ToLower(tok), ext) {
				matchedExt = true
				break
			}
		}
		if !matchedExt {
			continue
		}
		candidate := tok
		if !filepath.IsAbs(candidate) && cwd != "" {
			candidate = filepath.Join(cwd, candidate)
		}
		if info, err := os.Stat(candidate); err == nil && !info.IsDir() {
			return candidate
		}
	}
	return ""
}
