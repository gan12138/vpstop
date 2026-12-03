package proc

import (
	"testing"
)

func TestParseProcStatLine(t *testing.T) {
	// Include spaces and parentheses inside comm to verify LastIndexByte(')') handling!
	raw := "1234 (my (worker) 1) S 100 1234 100 0 -1 4194304 123 0 0 0 150 45 0 0 20 0 1 0 55000 1000000 2560 18446744073709551615"
	p, ok := ParseProcStatLine(raw, 1234, 4096)
	if !ok {
		t.Fatalf("expected ParseProcStatLine to succeed")
	}
	if p.Comm != "my (worker) 1" {
		t.Errorf("unexpected comm: %q", p.Comm)
	}
	if p.PPID != 100 {
		t.Errorf("expected ppid 100, got %d", p.PPID)
	}
	if p.CPUTicks != 195 {
		t.Errorf("expected CPUTicks 195, got %d", p.CPUTicks)
	}
	if p.RSSBytes != 2560*4096 {
		t.Errorf("expected RSSBytes %d, got %d", 2560*4096, p.RSSBytes)
	}
	if p.StartTicks != 55000 {
		t.Errorf("expected StartTicks 55000, got %d", p.StartTicks)
	}
}

func TestParseProcNetTable(t *testing.T) {
	sampleTCP := `  sl  local_address rem_address   st tx_queue rx_queue tr tm->when retrnsmt   uid  timeout inode
   0: 00000000:0BB8 00000000:0000 0A 00000000:00000000 00:00000000 00000000     0        0 99881 1 0000000000000000 100 0 0 10 0
   1: 0100007F:1F90 00000000:0000 0A 00000000:00000000 00:00000000 00000000  1000        0 99882 1 0000000000000000 100 0 0 10 0
   2: 0100007F:9999 0100007F:0050 01 00000000:00000000 00:00000000 00000000  1000        0 99883 1 0000000000000000 100 0 0 10 0`

	got := ParseProcNetTable(sampleTCP, "tcp")
	if got["99881"] != ":3000" {
		t.Errorf("expected inode 99881 -> :3000, got %q", got["99881"])
	}
	if got["99882"] != ":8080" {
		t.Errorf("expected inode 99882 -> :8080, got %q", got["99882"])
	}
	if _, exists := got["99883"]; exists {
		t.Errorf("expected non-LISTEN (state 01) socket to be excluded")
	}
}

func TestFindForegroundChildAndAggregateTree(t *testing.T) {
	snap := NewEmptySnapshot()
	snap.Procs[100] = &ProcessInfo{PID: 100, PPID: 1, Comm: "bash", Cmdline: "-bash", CPUPercent: 0.1, RSSBytes: 4000}
	snap.Procs[200] = &ProcessInfo{PID: 200, PPID: 100, Comm: "sudo", Cmdline: "sudo python3 app.py", CPUPercent: 0.2, RSSBytes: 2000}
	snap.Procs[300] = &ProcessInfo{PID: 300, PPID: 200, Comm: "python3", Cmdline: "python3 /srv/app.py", CPUPercent: 1.5, RSSBytes: 30000, Ports: []string{":8000"}}
	snap.Children[100] = []int{200}
	snap.Children[200] = []int{300}

	fg := snap.FindForegroundChild(100)
	if fg == nil || fg.PID != 300 {
		t.Fatalf("expected foreground child PID 300, got %+v", fg)
	}
	cpu, mem, ports, pids := snap.AggregateTree(100)
	if cpu < 1.79 || cpu > 1.81 {
		t.Errorf("expected aggregated CPU ~1.8, got %.2f", cpu)
	}
	if mem != 36000 {
		t.Errorf("expected aggregated mem 36000, got %d", mem)
	}
	if len(ports) != 1 || ports[0] != ":8000" {
		t.Errorf("expected ports [:8000], got %v", ports)
	}
	if len(pids) != 3 {
		t.Errorf("expected 3 pids in tree, got %v", pids)
	}
}
