package tui

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"time"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"
)

func (a *App) enterFilesMode(startDir string) {
	if a.fm == nil {
		a.fm = newFileManager(startDir)
	} else if startDir != "" {
		_ = a.fm.setDir(startDir)
	}
	a.filesMode = true
	a.statusMsg = ""
}

func (a *App) renderHeight() int {
	if runtime.GOOS == "windows" && a.height > 16 {
		// Keep 1 safety row above the bottom edge of Windows conhost so the footer
		// is never clipped by console buffer drift or bottom-row cursor handling.
		return a.height - 1
	}
	return a.height
}

func (a *App) filesPaneHeights() (dualH, shellH int) {
	// Reserve 1 header + 1 tabs + 1-2 footer lines
	footerLines := 1
	if a.statusMsg != "" {
		footerLines = 2
	}
	avail := a.renderHeight() - 2 - footerLines
	if avail < 8 {
		avail = 8
	}
	shellH = avail * 30 / 100
	if shellH < 4 {
		shellH = 4
	}
	if shellH > 11 {
		shellH = 11
	}
	dualH = avail - shellH
	if dualH < 4 {
		dualH = 4
		shellH = max(4, avail-dualH)
	}
	return dualH, shellH
}

func (a *App) renderWidth() int {
	if runtime.GOOS == "windows" && a.width > 40 {
		// Leave 1 column right margin so legacy Windows conhost does not auto-wrap at EOL.
		return a.width - 1
	}
	return a.width
}

func (a *App) renderFilesView() string {
	dualH, shellH := a.filesPaneHeights()
	w := a.renderWidth()
	var b strings.Builder
	b.WriteString(a.fm.renderDualPane(w, dualH, a.msg))
	b.WriteByte('\n')
	b.WriteString(a.shell.render(w, shellH, a.fm.cwd, a.host.Hostname, a.fm.focus == focusShell, a.msg))
	b.WriteByte('\n')
	b.WriteString(a.renderFilesFooter())
	return b.String()
}

func (a *App) renderFilesFooter() string {
	safeW := a.renderWidth()
	var lines []string
	if a.statusMsg != "" {
		st := statusMsgStyle
		if a.statusIsErr {
			st = lipgloss.NewStyle().Foreground(colorRed).Bold(true)
		}
		lines = append(lines, " "+st.Render(truncateDisplay(singleLine(a.statusMsg), safeW-2)))
	}
	focusLabel := a.msg.FilesFocusList
	switch a.fm.focus {
	case focusTree:
		focusLabel = a.msg.FilesFocusTree
	case focusShell:
		focusLabel = a.msg.FilesFocusShell
	}
	focusBadge := lipgloss.NewStyle().Foreground(colorPrimary).Bold(true).Render("[" + focusLabel + "]")
	keys := []struct{ k, v string }{
		{"Tab", a.msg.FilesKeyFocus},
		{"Enter", a.msg.FilesKeyOpen},
		{":", a.msg.FilesKeyCmd},
		{"y/x/p", a.msg.FilesKeyCopy + "/" + a.msg.FilesKeyCut + "/" + a.msg.FilesKeyPaste},
		{"F2", a.msg.FilesKeyRename},
		{"n/N", a.msg.FilesKeyNew},
		{"Del", a.msg.FilesKeyDel},
		{"F", a.msg.FilesKeyBack},
		{"L", a.msg.KeyLang},
		{"?", a.msg.KeyHelp},
		{"q", a.msg.KeyQuit},
	}
	var kb []string
	kb = append(kb, focusBadge)
	for _, kv := range keys {
		kb = append(kb, helpKeyStyle.Render("["+kv.k+"]")+kv.v)
	}
	bar := lipgloss.NewStyle().MaxWidth(safeW).Render(" " + strings.Join(kb, " "))
	lines = append(lines, bar)
	return strings.Join(lines, "\n")
}

func (a *App) handleFilesKey(msg tea.KeyMsg) (tea.Model, tea.Cmd) {
	key := msg.String()

	// Inline search inside file list
	if a.fm.searching {
		switch key {
		case "esc":
			a.fm.searching = false
			a.fm.searchQuery = ""
			a.fm.applyFilter()
		case "enter":
			a.fm.searching = false
		case "backspace":
			if len(a.fm.searchQuery) > 0 {
				r := []rune(a.fm.searchQuery)
				a.fm.searchQuery = string(r[:len(r)-1])
				a.fm.applyFilter()
			}
		default:
			if len(msg.Runes) > 0 {
				a.fm.searchQuery += string(msg.Runes)
				a.fm.applyFilter()
			}
		}
		return a, nil
	}

	// Focus-specific handling for bottom terminal session box
	if a.fm.focus == focusShell {
		return a.handleShellKey(msg)
	}

	// Global keys when focus is on Tree or List
	switch key {
	case "q":
		return a, tea.Quit
	case "F":
		a.filesMode = false
		return a, tea.ClearScreen
	case "L":
		if a.lang == LangZH {
			a.lang = LangEN
		} else {
			a.lang = LangZH
		}
		a.msg = getMessages(a.lang)
		a.statusMsg = a.msg.MsgLangSwitched
		a.statusIsErr = false
		return a, nil
	case "?":
		a.modal = modalHelp
		return a, nil
	case ":":
		a.fm.focus = focusShell
		return a, nil
	case "tab":
		a.fm.focus = (a.fm.focus + 1) % 3
		return a, nil
	case "shift+tab":
		a.fm.focus = (a.fm.focus + 2) % 3
		return a, nil
	}

	if a.fm.focus == focusTree {
		return a.handleTreeKey(key)
	}
	return a.handleListKey(msg)
}

func (a *App) handleTreeKey(key string) (tea.Model, tea.Cmd) {
	switch key {
	case "up", "k":
		if a.fm.treeCursor > 0 {
			a.fm.treeCursor--
		}
	case "down", "j":
		if a.fm.treeCursor < len(a.fm.tree)-1 {
			a.fm.treeCursor++
		}
	case "right", "l":
		if a.fm.treeCursor >= 0 && a.fm.treeCursor < len(a.fm.tree) {
			n := a.fm.tree[a.fm.treeCursor]
			if !n.isPin && !a.fm.expanded[n.path] {
				_ = a.fm.toggleTreeExpand(a.fm.treeCursor)
			} else {
				a.fm.focus = focusList
			}
		}
	case "left", "h":
		if a.fm.treeCursor >= 0 && a.fm.treeCursor < len(a.fm.tree) {
			n := a.fm.tree[a.fm.treeCursor]
			if !n.isPin && a.fm.expanded[n.path] {
				_ = a.fm.toggleTreeExpand(a.fm.treeCursor)
			}
		}
	case "enter", " ":
		if a.fm.treeCursor >= 0 && a.fm.treeCursor < len(a.fm.tree) {
			n := a.fm.tree[a.fm.treeCursor]
			if err := a.fm.setDir(n.path); err != nil {
				a.setFilesErr(err)
			} else {
				a.fm.focus = focusList
			}
		}
	}
	return a, nil
}

func (a *App) handleListKey(msg tea.KeyMsg) (tea.Model, tea.Cmd) {
	key := msg.String()
	switch key {
	case "up", "k":
		if a.fm.listCursor > 0 {
			a.fm.listCursor--
		}
	case "down", "j":
		if a.fm.listCursor < len(a.fm.filtered)-1 {
			a.fm.listCursor++
		}
	case "g", "home":
		a.fm.listCursor = 0
	case "G", "end":
		if len(a.fm.filtered) > 0 {
			a.fm.listCursor = len(a.fm.filtered) - 1
		}
	case "/":
		a.fm.searching = true
	case "esc":
		if a.fm.searchQuery != "" {
			a.fm.searchQuery = ""
			a.fm.applyFilter()
		}
	case "backspace", "left", "h":
		parent := filepath.Dir(a.fm.cwd)
		if parent != a.fm.cwd {
			if err := a.fm.setDir(parent); err != nil {
				a.setFilesErr(err)
			}
		}
	case "enter", "right", "l":
		if sel, ok := a.fm.currentEntry(); ok {
			if sel.isDir {
				if err := a.fm.setDir(sel.path); err != nil {
					a.setFilesErr(err)
				}
				return a, nil
			}
			// Open file with $EDITOR
			cmd := buildEditorCmd(sel.path)
			target := sel.path
			return a, tea.ExecProcess(cmd, func(err error) tea.Msg {
				if err != nil {
					return execFinishedMsg{err: err}
				}
				return execFinishedMsg{message: fmt.Sprintf(a.msg.MsgEditedFmt, target)}
			})
		}
	case "y":
		if sel, ok := a.fm.currentEntry(); ok && !sel.isParent {
			a.fm.clip = &clipboardItem{path: sel.path, name: sel.name, isCut: false}
			a.statusMsg = fmt.Sprintf(a.msg.FilesCopiedFmt, sel.name)
			a.statusIsErr = false
		}
	case "x", "ctrl+x":
		if sel, ok := a.fm.currentEntry(); ok && !sel.isParent {
			a.fm.clip = &clipboardItem{path: sel.path, name: sel.name, isCut: true}
			a.statusMsg = fmt.Sprintf(a.msg.FilesCutFmt, sel.name)
			a.statusIsErr = false
		}
	case "p", "ctrl+v":
		if a.fm.clip == nil {
			a.statusMsg = a.msg.FilesClipEmpty
			a.statusIsErr = true
			return a, nil
		}
		name, err := a.fm.pasteClipboard()
		if err != nil {
			a.setFilesErr(err)
		} else {
			a.statusMsg = fmt.Sprintf(a.msg.FilesPastedFmt, name)
			a.statusIsErr = false
		}
	case "f2", "r":
		if sel, ok := a.fm.currentEntry(); ok && !sel.isParent {
			a.promptKind = inputRename
			a.promptValue = sel.name
			a.promptOldPath = sel.path
			a.promptTargetDir = a.fm.cwd
			a.modal = modalInputPrompt
		}
	case "n":
		a.promptKind = inputNewFile
		a.promptValue = ""
		a.promptTargetDir = a.fm.cwd
		a.modal = modalInputPrompt
	case "N":
		a.promptKind = inputNewDir
		a.promptValue = ""
		a.promptTargetDir = a.fm.cwd
		a.modal = modalInputPrompt
	case "delete", "d":
		if sel, ok := a.fm.currentEntry(); ok && !sel.isParent {
			a.deleteTarget = sel
			a.modal = modalConfirmDelete
		}
	}
	return a, nil
}

func (a *App) handleShellKey(msg tea.KeyMsg) (tea.Model, tea.Cmd) {
	key := msg.String()
	switch key {
	case "esc":
		a.fm.focus = focusList
		return a, nil
	case "tab":
		if a.shell.input != "" {
			a.shell.completePath(a.fm.cwd)
		} else {
			a.fm.focus = focusList
		}
		return a, nil
	case "shift+tab":
		a.fm.focus = focusTree
		return a, nil
	case "ctrl+l":
		a.shell.lines = nil
		a.shell.scroll = 0
		return a, nil
	case "pgup":
		a.shell.scroll = min(max(0, len(a.shell.lines)-1), a.shell.scroll+3)
		return a, nil
	case "pgdown":
		a.shell.scroll = max(0, a.shell.scroll-3)
		return a, nil
	case "up":
		a.shell.historyUp()
		return a, nil
	case "down":
		a.shell.historyDown()
		return a, nil
	case "left":
		if a.shell.cursorPos > 0 {
			a.shell.cursorPos--
		}
		return a, nil
	case "right":
		if a.shell.cursorPos < len([]rune(a.shell.input)) {
			a.shell.cursorPos++
		}
		return a, nil
	case "home", "ctrl+a":
		a.shell.cursorPos = 0
		return a, nil
	case "end", "ctrl+e":
		a.shell.cursorPos = len([]rune(a.shell.input))
		return a, nil
	case "backspace":
		a.shell.backspace()
		return a, nil
	case "delete":
		a.shell.deleteForward()
		return a, nil
	case "enter":
		cmdLine := strings.TrimSpace(a.shell.input)
		a.shell.input = ""
		a.shell.cursorPos = 0
		if cmdLine == "" {
			return a, nil
		}
		return a, a.runShellCommand(cmdLine)
	default:
		if len(msg.Runes) > 0 {
			a.shell.insertRunes(msg.Runes)
		}
		return a, nil
	}
}

func (a *App) runShellCommand(cmdLine string) tea.Cmd {
	a.shell.pushHistory(cmdLine)
	a.shell.appendLines("$ " + cmdLine)

	if cmdLine == "clear" || cmdLine == "cls" {
		a.shell.lines = nil
		a.shell.scroll = 0
		return nil
	}

	if target, isCD := parseBuiltinCD(cmdLine, a.fm.cwd); isCD {
		if err := a.fm.setDir(target); err != nil {
			a.shell.appendLines("cd: " + err.Error())
		}
		return nil
	}

	if isInteractiveCmd(cmdLine) {
		ctx := context.Background()
		cmd := buildShellExecCmd(ctx, cmdLine, a.fm.cwd)
		return tea.ExecProcess(cmd, func(err error) tea.Msg {
			if err != nil {
				return execFinishedMsg{err: err}
			}
			return execFinishedMsg{message: fmt.Sprintf(a.msg.MsgReturnedFmt, cmdLine)}
		})
	}

	if a.shell.running {
		a.shell.appendLines("(previous command still running; press Ctrl+C to cancel)")
		return nil
	}

	ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
	a.shell.running = true
	a.shell.cancel = cancel
	cwd := a.fm.cwd

	return func() tea.Msg {
		defer cancel()
		cmd := buildShellExecCmd(ctx, cmdLine, cwd)
		out, err := cmd.CombinedOutput()
		return shellExecFinishedMsg{
			cmdLine: cmdLine,
			output:  decodeShellOutput(out),
			err:     err,
		}
	}
}

func (a *App) handleShellExecFinished(msg shellExecFinishedMsg) (tea.Model, tea.Cmd) {
	a.shell.running = false
	a.shell.cancel = nil
	if msg.output != "" {
		lines := strings.Split(strings.TrimRight(msg.output, "\n"), "\n")
		a.shell.appendLines(lines...)
	}
	if msg.err != nil {
		a.shell.appendLines("[exit] " + msg.err.Error())
	}
	if a.fm != nil {
		_ = a.fm.loadDir(a.fm.cwd)
		a.fm.rebuildTree()
	}
	return a, nil
}

func (a *App) handleDeleteModalKey(key string) (tea.Model, tea.Cmd) {
	switch key {
	case "y", "Y", "enter":
		target := a.deleteTarget
		a.modal = modalNone
		if err := os.RemoveAll(target.path); err != nil {
			a.setFilesErr(err)
		} else {
			a.statusMsg = fmt.Sprintf(a.msg.FilesDeletedFmt, target.name)
			a.statusIsErr = false
			_ = a.fm.loadDir(a.fm.cwd)
			a.fm.rebuildTree()
		}
	case "n", "N", "esc", "q":
		a.modal = modalNone
		a.statusMsg = a.msg.MsgCancelled
		a.statusIsErr = false
	}
	return a, nil
}

func (a *App) handleInputPromptKey(msg tea.KeyMsg) (tea.Model, tea.Cmd) {
	key := msg.String()
	switch key {
	case "esc":
		a.modal = modalNone
		a.promptKind = inputNone
		a.statusMsg = a.msg.MsgCancelled
		a.statusIsErr = false
	case "backspace":
		if len(a.promptValue) > 0 {
			r := []rune(a.promptValue)
			a.promptValue = string(r[:len(r)-1])
		}
	case "enter":
		name := strings.TrimSpace(a.promptValue)
		kind := a.promptKind
		a.modal = modalNone
		a.promptKind = inputNone
		if name == "" {
			a.statusMsg = a.msg.MsgCancelled
			a.statusIsErr = false
			return a, nil
		}
		var err error
		switch kind {
		case inputRename:
			dst := filepath.Join(a.promptTargetDir, name)
			err = os.Rename(a.promptOldPath, dst)
			if err == nil {
				a.statusMsg = fmt.Sprintf(a.msg.FilesRenamedFmt, name)
			}
		case inputNewFile:
			dst := filepath.Join(a.promptTargetDir, name)
			var f *os.File
			f, err = os.OpenFile(dst, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0o644)
			if f != nil {
				_ = f.Close()
			}
			if err == nil {
				a.statusMsg = fmt.Sprintf(a.msg.FilesCreatedFmt, name)
			}
		case inputNewDir:
			dst := filepath.Join(a.promptTargetDir, name)
			err = os.MkdirAll(dst, 0o755)
			if err == nil {
				a.statusMsg = fmt.Sprintf(a.msg.FilesCreatedFmt, name)
			}
		}
		if err != nil {
			a.setFilesErr(err)
		} else {
			a.statusIsErr = false
			_ = a.fm.loadDir(a.fm.cwd)
			a.fm.rebuildTree()
		}
	default:
		if len(msg.Runes) > 0 {
			a.promptValue += string(msg.Runes)
		}
	}
	return a, nil
}

func (a *App) renderInputPromptModal() string {
	var title string
	switch a.promptKind {
	case inputRename:
		title = a.msg.FilesPromptRename
	case inputNewFile:
		title = a.msg.FilesPromptNewFile
	case inputNewDir:
		title = a.msg.FilesPromptNewDir
	}
	return fmt.Sprintf("%s\n\n  %s_\n\n%s",
		headerRowStyle.Render(title),
		a.promptValue,
		mutedStyle.Render(a.msg.FilesPromptHint))
}

func (a *App) handleMouse(msg tea.MouseMsg) (tea.Model, tea.Cmd) {
	if !a.filesMode || a.fm == nil || a.modal != modalNone {
		return a, nil
	}
	dualH, _ := a.filesPaneHeights()
	// Top 2 lines are header + tabs
	relY := msg.Y - 2
	treeW := max(22, a.width*26/100)
	if treeW > 36 {
		treeW = 36
	}

	switch msg.Button {
	case tea.MouseButtonWheelUp:
		if relY >= dualH {
			a.shell.scroll = min(max(0, len(a.shell.lines)-1), a.shell.scroll+2)
		} else if msg.X < treeW && a.fm.treeCursor > 0 {
			a.fm.treeCursor--
		} else if a.fm.listCursor > 0 {
			a.fm.listCursor--
		}
	case tea.MouseButtonWheelDown:
		if relY >= dualH {
			a.shell.scroll = max(0, a.shell.scroll-2)
		} else if msg.X < treeW && a.fm.treeCursor < len(a.fm.tree)-1 {
			a.fm.treeCursor++
		} else if a.fm.listCursor < len(a.fm.filtered)-1 {
			a.fm.listCursor++
		}
	case tea.MouseButtonLeft:
		if msg.Action != tea.MouseActionPress {
			return a, nil
		}
		if relY >= dualH {
			a.fm.focus = focusShell
		} else if msg.X < treeW {
			a.fm.focus = focusTree
		} else {
			a.fm.focus = focusList
		}
	}
	return a, nil
}

func (a *App) setFilesErr(err error) {
	a.statusMsg = fmt.Sprintf(a.msg.FilesErrFmt, err)
	a.statusIsErr = true
}
