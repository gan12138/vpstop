package tui

import (
	"context"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"

	"github.com/charmbracelet/lipgloss"
	"github.com/mattn/go-runewidth"
)

const (
	maxShellLines   = 300
	maxShellHistory = 100
)

type shellExecFinishedMsg struct {
	cmdLine string
	output  string
	err     error
}

type shellBox struct {
	input     string
	cursorPos int // rune index
	lines     []string
	scroll    int // lines scrolled up from bottom

	history []string
	histIdx int

	running bool
	cancel  context.CancelFunc
}

func newShellBox() *shellBox {
	return &shellBox{
		histIdx: 0,
	}
}

func sanitizeShellLine(s string) string {
	var b strings.Builder
	b.Grow(len(s))
	runes := []rune(s)
	for i := 0; i < len(runes); i++ {
		r := runes[i]
		// Strip ANSI CSI escape sequences (\x1b[...letter)
		if r == 0x1b && i+1 < len(runes) && runes[i+1] == '[' {
			i += 2
			for i < len(runes) && !((runes[i] >= 'A' && runes[i] <= 'Z') || (runes[i] >= 'a' && runes[i] <= 'z')) {
				i++
			}
			continue
		}
		if r == '\t' {
			b.WriteString("    ")
			continue
		}
		if r < 0x20 || r == 0x7f {
			continue
		}
		if r == '\uFFFD' {
			b.WriteByte('?')
			continue
		}
		// Normalize common East-Asian Ambiguous punctuation/arrows that expand to 2 cols on Windows conhost.
		switch r {
		case '…':
			b.WriteString("..")
			continue
		case '—', '–':
			b.WriteByte('-')
			continue
		case '→':
			b.WriteString("->")
			continue
		case '←':
			b.WriteString("<-")
			continue
		case '↑':
			b.WriteByte('^')
			continue
		case '↓':
			b.WriteByte('v')
			continue
		}
		b.WriteRune(r)
	}
	return b.String()
}

func (sb *shellBox) appendLines(newLines ...string) {
	for _, l := range newLines {
		sb.lines = append(sb.lines, sanitizeShellLine(l))
	}
	if len(sb.lines) > maxShellLines {
		sb.lines = sb.lines[len(sb.lines)-maxShellLines:]
	}
	sb.scroll = 0
}

func (sb *shellBox) pushHistory(cmd string) {
	cmd = strings.TrimSpace(cmd)
	if cmd == "" {
		return
	}
	if len(sb.history) == 0 || sb.history[len(sb.history)-1] != cmd {
		sb.history = append(sb.history, cmd)
		if len(sb.history) > maxShellHistory {
			sb.history = sb.history[len(sb.history)-maxShellHistory:]
		}
	}
	sb.histIdx = len(sb.history)
}

func (sb *shellBox) historyUp() {
	if len(sb.history) == 0 {
		return
	}
	if sb.histIdx > 0 {
		sb.histIdx--
		sb.input = sb.history[sb.histIdx]
		sb.cursorPos = len([]rune(sb.input))
	}
}

func (sb *shellBox) historyDown() {
	if sb.histIdx < len(sb.history)-1 {
		sb.histIdx++
		sb.input = sb.history[sb.histIdx]
		sb.cursorPos = len([]rune(sb.input))
	} else {
		sb.histIdx = len(sb.history)
		sb.input = ""
		sb.cursorPos = 0
	}
}

func (sb *shellBox) insertRunes(runes []rune) {
	cur := []rune(sb.input)
	if sb.cursorPos < 0 {
		sb.cursorPos = 0
	}
	if sb.cursorPos > len(cur) {
		sb.cursorPos = len(cur)
	}
	next := make([]rune, 0, len(cur)+len(runes))
	next = append(next, cur[:sb.cursorPos]...)
	next = append(next, runes...)
	next = append(next, cur[sb.cursorPos:]...)
	sb.input = string(next)
	sb.cursorPos += len(runes)
}

func (sb *shellBox) backspace() {
	cur := []rune(sb.input)
	if sb.cursorPos <= 0 || len(cur) == 0 {
		return
	}
	next := append(cur[:sb.cursorPos-1], cur[sb.cursorPos:]...)
	sb.input = string(next)
	sb.cursorPos--
}

func (sb *shellBox) deleteForward() {
	cur := []rune(sb.input)
	if sb.cursorPos >= len(cur) {
		return
	}
	next := append(cur[:sb.cursorPos], cur[sb.cursorPos+1:]...)
	sb.input = string(next)
}

// parseBuiltinCD checks whether cmdLine is a pure "cd ..." command and resolves the target directory.
func parseBuiltinCD(cmdLine, cwd string) (string, bool) {
	trimmed := strings.TrimSpace(cmdLine)
	if trimmed != "cd" && !strings.HasPrefix(trimmed, "cd ") && !strings.HasPrefix(trimmed, "cd\t") {
		return "", false
	}
	// If chained with && or ;, let the shell handle it instead of treating as simple cd.
	if strings.ContainsAny(trimmed, ";&|") {
		return "", false
	}
	arg := strings.TrimSpace(strings.TrimPrefix(trimmed, "cd"))
	arg = strings.Trim(arg, `"'`)
	if arg == "" || arg == "~" {
		if home, err := os.UserHomeDir(); err == nil {
			return home, true
		}
		return cwd, true
	}
	if strings.HasPrefix(arg, "~/") || strings.HasPrefix(arg, `~\`) {
		if home, err := os.UserHomeDir(); err == nil {
			arg = filepath.Join(home, arg[2:])
		}
	}
	if !filepath.IsAbs(arg) {
		arg = filepath.Join(cwd, arg)
	}
	return filepath.Clean(arg), true
}

// isInteractiveCmd returns true for fullscreen or interactive programs that should run via tea.ExecProcess.
func isInteractiveCmd(cmdLine string) bool {
	fields := strings.Fields(cmdLine)
	if len(fields) == 0 {
		return false
	}
	idx := 0
	// Skip leading env assignments (FOO=bar) or sudo
	for idx < len(fields) {
		tok := fields[idx]
		if tok == "sudo" || (strings.Contains(tok, "=") && !strings.HasPrefix(tok, "-")) {
			idx++
			continue
		}
		break
	}
	if idx >= len(fields) {
		return false
	}
	bin := strings.ToLower(filepath.Base(fields[idx]))
	switch bin {
	case "vi", "vim", "nvim", "nano", "emacs", "htop", "top", "btop",
		"less", "more", "man", "tmux", "screen", "ssh", "sftp", "ftp",
		"bash", "zsh", "sh", "fish", "powershell", "pwsh", "cmd":
		return len(fields) == idx+1 || bin != "bash" && bin != "sh" && bin != "zsh"
	default:
		return false
	}
}

func buildShellExecCmd(ctx context.Context, cmdLine, cwd string) *exec.Cmd {
	var cmd *exec.Cmd
	if runtime.GOOS == "windows" {
		cmd = exec.CommandContext(ctx, "cmd", "/C", cmdLine)
	} else {
		shell := os.Getenv("SHELL")
		if shell == "" {
			shell = "/bin/sh"
		}
		cmd = exec.CommandContext(ctx, shell, "-c", cmdLine)
	}
	if cwd != "" {
		cmd.Dir = cwd
	}
	return cmd
}

// completePath performs lightweight Tab completion on the last token of sb.input.
func (sb *shellBox) completePath(cwd string) {
	if sb.input == "" {
		return
	}
	lastSpace := strings.LastIndexAny(sb.input, " \t")
	prefixPart := ""
	token := sb.input
	if lastSpace >= 0 {
		prefixPart = sb.input[:lastSpace+1]
		token = sb.input[lastSpace+1:]
	}

	searchDir := cwd
	basePrefix := token
	dirPrefix := ""
	if strings.ContainsAny(token, `/\`) {
		dirPrefix = filepath.Dir(token)
		basePrefix = filepath.Base(token)
		if strings.HasSuffix(token, "/") || strings.HasSuffix(token, `\`) {
			dirPrefix = token
			basePrefix = ""
		}
		if filepath.IsAbs(dirPrefix) {
			searchDir = dirPrefix
		} else {
			searchDir = filepath.Join(cwd, dirPrefix)
		}
	}

	des, err := os.ReadDir(searchDir)
	if err != nil {
		return
	}
	var matches []os.DirEntry
	for _, de := range des {
		if strings.HasPrefix(strings.ToLower(de.Name()), strings.ToLower(basePrefix)) {
			matches = append(matches, de)
		}
	}
	if len(matches) == 0 {
		return
	}

	var completed string
	if len(matches) == 1 {
		completed = matches[0].Name()
		if matches[0].IsDir() {
			completed += string(filepath.Separator)
		}
	} else {
		completed = commonPrefix(matches)
	}
	if completed == "" {
		return
	}

	var newToken string
	if dirPrefix == "" {
		newToken = completed
	} else if strings.HasSuffix(dirPrefix, "/") || strings.HasSuffix(dirPrefix, `\`) {
		newToken = dirPrefix + completed
	} else {
		newToken = dirPrefix + string(filepath.Separator) + completed
	}
	sb.input = prefixPart + newToken
	sb.cursorPos = len([]rune(sb.input))
}

func commonPrefix(entries []os.DirEntry) string {
	if len(entries) == 0 {
		return ""
	}
	first := []rune(entries[0].Name())
	for _, e := range entries[1:] {
		cur := []rune(e.Name())
		limit := min(len(first), len(cur))
		i := 0
		for i < limit && strings.EqualFold(string(first[i]), string(cur[i])) {
			i++
		}
		first = first[:i]
	}
	return string(first)
}

func (sb *shellBox) render(width, height int, cwd, host string, focused bool, msg Messages) string {
	if height < 4 {
		height = 4
	}
	innerW := max(20, width-4)
	innerH := max(2, height-2)

	titleText := fmt.Sprintf(msg.FilesShellTitleFmt, truncateDisplay(cwd, max(10, innerW-30)))
	if sb.running {
		titleText += msg.FilesShellRunning
	}
	title := headerRowStyle.Render(padRightDisplay(truncateDisplay(titleText, innerW), innerW))

	outputRows := max(0, innerH-2)
	var lines []string
	lines = append(lines, title)

	if len(sb.lines) == 0 {
		if outputRows > 0 {
			lines = append(lines, mutedStyle.Render(padRightDisplay(truncateDisplay(msg.FilesShellEmpty, innerW), innerW)))
		}
	} else if outputRows > 0 {
		end := max(0, len(sb.lines)-sb.scroll)
		start := max(0, end-outputRows)
		for i := start; i < end; i++ {
			lines = append(lines, padRightDisplay(truncateDisplay(sb.lines[i], innerW), innerW))
		}
	}
	for len(lines) < innerH-1 {
		lines = append(lines, "")
	}

	if host == "" {
		host = "localhost"
	}
	promptPrefix := fmt.Sprintf("%s:%s $ ", host, filepath.Base(cwd))
	truncPrefix := truncateDisplay(promptPrefix, max(8, innerW/3))
	prefixW := runewidth.StringWidth(truncPrefix)
	availInputW := max(4, innerW-prefixW)

	runes := []rune(sb.input)
	pos := max(0, min(sb.cursorPos, len(runes)))

	// Window plain runes first (never run truncateDisplay on ANSI-styled text).
	startIdx := 0
	for startIdx < pos && runewidth.StringWidth(string(runes[startIdx:pos])) >= availInputW-1 {
		startIdx++
	}
	endIdx := startIdx
	usedW := 0
	for endIdx < len(runes) {
		rw := runewidth.RuneWidth(runes[endIdx])
		if usedW+rw > availInputW-1 {
			break
		}
		usedW += rw
		endIdx++
	}

	var inputDisplay string
	if focused {
		visPos := max(0, min(pos-startIdx, endIdx-startIdx))
		visRunes := runes[startIdx:endIdx]
		before := string(visRunes[:visPos])
		curChar := " "
		after := ""
		if visPos < len(visRunes) {
			curChar = string(visRunes[visPos])
			after = string(visRunes[visPos+1:])
		}
		cursorStyle := lipgloss.NewStyle().Background(colorPrimary).Foreground(lipgloss.Color("#1A1B26")).Bold(true)
		inputDisplay = before + cursorStyle.Render(curChar) + after
	} else {
		inputDisplay = truncateDisplay(sb.input, availInputW)
	}

	promptLine := lipgloss.NewStyle().Foreground(colorGreen).Bold(true).Render(truncPrefix) + inputDisplay
	lines = append(lines, promptLine)
	if len(lines) > innerH {
		lines = lines[:innerH]
	}

	borderColor := colorBorder
	if focused {
		borderColor = colorPrimary
	}
	st := panelBorderStyle
	return st.
		BorderForeground(borderColor).
		Width(width - 2).
		Height(innerH).
		MaxWidth(width).
		MaxHeight(height).
		Render(strings.Join(lines, "\n"))
}
