package tui

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"chachanide/internal/provider"
)

func TestFileManagerBrowseCopyMove(t *testing.T) {
	tmp := t.TempDir()
	sub := filepath.Join(tmp, "sub")
	if err := os.MkdirAll(sub, 0o755); err != nil {
		t.Fatal(err)
	}
	srcFile := filepath.Join(tmp, "hello.txt")
	if err := os.WriteFile(srcFile, []byte("chachanide"), 0o644); err != nil {
		t.Fatal(err)
	}

	fm := newFileManager(tmp)
	if fm.cwd != tmp {
		t.Fatalf("expected cwd %s, got %s", tmp, fm.cwd)
	}

	// Copy hello.txt into same directory -> hello_copy.txt
	fm.clip = &clipboardItem{path: srcFile, name: "hello.txt", isCut: false}
	pasted, err := fm.pasteClipboard()
	if err != nil {
		t.Fatalf("paste copy failed: %v", err)
	}
	if pasted != "hello_copy.txt" {
		t.Fatalf("expected hello_copy.txt, got %s", pasted)
	}
	data, err := os.ReadFile(filepath.Join(tmp, "hello_copy.txt"))
	if err != nil || string(data) != "chachanide" {
		t.Fatalf("copied file content mismatch: %v %q", err, string(data))
	}

	// Cut hello_copy.txt into sub/
	if err := fm.setDir(sub); err != nil {
		t.Fatalf("setDir failed: %v", err)
	}
	fm.clip = &clipboardItem{
		path:  filepath.Join(tmp, "hello_copy.txt"),
		name:  "hello_copy.txt",
		isCut: true,
	}
	moved, err := fm.pasteClipboard()
	if err != nil {
		t.Fatalf("paste cut failed: %v", err)
	}
	if moved != "hello_copy.txt" {
		t.Fatalf("expected hello_copy.txt, got %s", moved)
	}
	if _, err := os.Stat(filepath.Join(tmp, "hello_copy.txt")); !os.IsNotExist(err) {
		t.Fatalf("expected original cut file to be removed")
	}
	if _, err := os.Stat(filepath.Join(sub, "hello_copy.txt")); err != nil {
		t.Fatalf("expected moved file in sub: %v", err)
	}

	// Filter test
	fm.searchQuery = "hello"
	fm.applyFilter()
	if len(fm.filtered) == 0 {
		t.Fatalf("expected filtered entries to match hello")
	}
}

func TestShellBoxCDCompletionAndRingBuffer(t *testing.T) {
	tmp := t.TempDir()
	alphaDir := filepath.Join(tmp, "alpha_folder")
	if err := os.MkdirAll(alphaDir, 0o755); err != nil {
		t.Fatal(err)
	}

	if target, ok := parseBuiltinCD("cd alpha_folder", tmp); !ok || target != alphaDir {
		t.Fatalf("parseBuiltinCD mismatch: ok=%v target=%s", ok, target)
	}
	if _, ok := parseBuiltinCD("cd foo && ls", tmp); ok {
		t.Fatalf("chained cd should not be treated as builtin cd")
	}
	if !isInteractiveCmd("vim config.yaml") {
		t.Fatalf("expected vim to be detected as interactive")
	}
	if isInteractiveCmd("git status -s") {
		t.Fatalf("expected git status not to be interactive")
	}

	sb := newShellBox()
	sb.input = "ls alp"
	sb.cursorPos = len([]rune(sb.input))
	sb.completePath(tmp)
	expected := "ls alpha_folder" + string(filepath.Separator)
	if sb.input != expected {
		t.Fatalf("expected %q, got %q", expected, sb.input)
	}

	for i := 0; i < maxShellLines+50; i++ {
		sb.appendLines("line")
	}
	if len(sb.lines) != maxShellLines {
		t.Fatalf("expected ring buffer capped at %d, got %d", maxShellLines, len(sb.lines))
	}
}

func TestAppFilesViewRender(t *testing.T) {
	reg := provider.NewRegistry(true)
	app := NewApp(reg, true, 2*time.Second, LangZH)
	app.width = 110
	app.height = 32
	app.enterFilesMode(t.TempDir())
	out := app.View()
	if !strings.Contains(out, "chachanide") {
		t.Fatalf("expected rendered view to contain brand title")
	}
}
