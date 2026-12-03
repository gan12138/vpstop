package tui

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"
	"github.com/charmbracelet/x/ansi"
	"github.com/mattn/go-runewidth"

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

	cleaned := sanitizeShellLine("\x1b[32mOK\x1b[0m\tval\r\uFFFD")
	if cleaned != "OK    val?" {
		t.Fatalf("sanitizeShellLine mismatch: got %q", cleaned)
	}
}

func TestAppFilesViewRender(t *testing.T) {
	tmp := t.TempDir()
	_ = os.MkdirAll(filepath.Join(tmp, "中文資料夾名稱很長測試"), 0o755)
	_ = os.WriteFile(filepath.Join(tmp, "超長中文檔案名稱測試文件.txt"), []byte("hello"), 0o644)

	reg := provider.NewRegistry(true)
	app := NewApp(reg, true, 2*time.Second, LangZH)
	app.enterFilesMode(tmp)
	app.fm.focus = focusShell
	app.shell.input = "echo 中文輸入測試內容非常長以驗證游標視窗裁切不會破壞版面"
	app.shell.cursorPos = len([]rune(app.shell.input))

	sizes := []struct{ w, h int }{
		{80, 24},
		{100, 30},
		{140, 40},
		{200, 50},
	}
	forbidden := []string{"▸", "▾", "★", "●", "…"}

	ea := &runewidth.Condition{EastAsianWidth: true}
	for _, sz := range sizes {
		app.width = sz.w
		app.height = sz.h
		out := app.View()
		if !strings.Contains(out, "chachanide") {
			t.Fatalf("%dx%d: expected rendered view to contain brand title", sz.w, sz.h)
		}
		for _, bad := range forbidden {
			if strings.Contains(out, bad) {
				t.Fatalf("%dx%d: rendered output contains ambiguous-width glyph %q", sz.w, sz.h, bad)
			}
		}
		lines := strings.Split(out, "\n")
		if len(lines) > sz.h {
			t.Fatalf("%dx%d: rendered height %d exceeds terminal height %d", sz.w, sz.h, len(lines), sz.h)
		}
		for idx, ln := range lines {
			if lw := lipgloss.Width(ln); lw > sz.w {
				t.Fatalf("%dx%d: line %d width %d exceeds terminal width %d", sz.w, sz.h, idx, lw, sz.w)
			}
			for _, r := range ansi.Strip(ln) {
				if r >= 0x2500 && r <= 0x257F {
					continue // box-drawing border runes
				}
				if ea.RuneWidth(r) != runewidth.RuneWidth(r) {
					t.Fatalf("%dx%d: line %d contains East-Asian ambiguous rune %q (U+%04X)", sz.w, sz.h, idx, r, r)
				}
			}
		}
		if !strings.Contains(lines[len(lines)-1], "[Tab]") {
			t.Fatalf("%dx%d: expected bottom footer line to remain visible, got %q", sz.w, sz.h, lines[len(lines)-1])
		}
	}

	// Verify repeated Tab focus switches and F mode toggles keep the footer visible and cycle all 3 panes.
	app.width = 120
	app.height = 30
	app.fm.focus = focusList
	app.shell.input = ""
	expectedFocus := []fileFocus{focusTree, focusShell, focusList, focusTree, focusShell, focusList}
	for step, want := range expectedFocus {
		app.Update(tea.KeyMsg{Type: tea.KeyTab})
		if app.fm.focus != want {
			t.Fatalf("tab step %d: expected focus %v, got %v", step, want, app.fm.focus)
		}
		out := app.View()
		if !strings.Contains(out, "[Tab]") {
			t.Fatalf("tab step %d: footer missing from rendered view", step)
		}
	}
}
