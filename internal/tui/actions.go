package tui

import (
	"os"
	"os/exec"
	"strings"
)

// resolveEditor picks the user's preferred terminal editor ($VISUAL -> $EDITOR -> nano -> vim -> vi).
func resolveEditor() string {
	for _, env := range []string{"VISUAL", "EDITOR"} {
		if v := os.Getenv(env); v != "" {
			return v
		}
	}
	for _, candidate := range []string{"nano", "vim", "vi"} {
		if p, err := exec.LookPath(candidate); err == nil {
			return p
		}
	}
	return "vi"
}

// buildEditorCmd constructs an exec.Cmd to edit a file in the user's terminal editor.
// Supports editors with extra flags in $EDITOR/$VISUAL (e.g. "nano -w", "code --wait").
func buildEditorCmd(filePath string) *exec.Cmd {
	editor := resolveEditor()
	parts := strings.Fields(editor)
	if len(parts) == 0 {
		return exec.Command("vi", filePath)
	}
	args := append(parts[1:], filePath)
	return exec.Command(parts[0], args...)
}

// buildShellInDirCmd opens an interactive login shell inside the target working directory.
func buildShellInDirCmd(cwd string) *exec.Cmd {
	shell := os.Getenv("SHELL")
	if shell == "" {
		for _, candidate := range []string{"bash", "zsh", "sh"} {
			if p, err := exec.LookPath(candidate); err == nil {
				shell = p
				break
			}
		}
	}
	if shell == "" {
		shell = "/bin/sh"
	}
	cmd := exec.Command(shell)
	if cwd != "" {
		cmd.Dir = cwd
	}
	return cmd
}
