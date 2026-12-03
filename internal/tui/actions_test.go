package tui

import (
	"testing"
)

func TestBuildEditorCmdWithArgs(t *testing.T) {
	t.Setenv("VISUAL", "")
	t.Setenv("EDITOR", "nano -w --softwrap")

	cmd := buildEditorCmd("/etc/caddy/Caddyfile")
	want := []string{"nano", "-w", "--softwrap", "/etc/caddy/Caddyfile"}
	if len(cmd.Args) != len(want) {
		t.Fatalf("expected args %v, got %v", want, cmd.Args)
	}
	for i := range want {
		if cmd.Args[i] != want[i] {
			t.Errorf("arg[%d]: expected %q, got %q", i, want[i], cmd.Args[i])
		}
	}
}
