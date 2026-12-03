package tui

import (
	"context"
	"fmt"
	"strings"
	"time"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"
	"github.com/mattn/go-runewidth"

	"chachanide/internal/model"
	"chachanide/internal/provider"
)

type modalMode int

const (
	modalNone modalMode = iota
	modalConfirmStop
	modalConfirmRestart
	modalConfirmDelete
	modalInputPrompt
	modalDiag
	modalHelp
)

type inputPromptKind int

const (
	inputNone inputPromptKind = iota
	inputRename
	inputNewFile
	inputNewDir
)

type tickMsg time.Time

type refreshResultMsg struct {
	items []model.ManagedItem
	host  model.HostStats
	diags []model.ProviderDiag
}

type previewResultMsg struct {
	itemID  string
	content string
}

type actionDoneMsg struct {
	message string
	isErr   bool
	refresh bool
}

type execFinishedMsg struct {
	err     error
	message string
}

// App is the main Bubble Tea model for chachanide.
type App struct {
	registry *provider.Registry
	demoMode bool
	interval time.Duration
	lang     Lang
	msg      Messages

	width  int
	height int

	allItems []model.ManagedItem
	filtered []model.ManagedItem
	host     model.HostStats
	diags    []model.ProviderDiag

	tabs       []string // "all" plus detected providers
	activeTab  int
	cursor     int
	selectedID string
	scrollOff  int

	searching   bool
	searchQuery string

	previewID   string
	previewText string

	modal       modalMode
	modalTarget model.ManagedItem

	filesMode       bool
	fm              *fileManager
	shell           *shellBox
	deleteTarget    fileEntry
	promptKind      inputPromptKind
	promptValue     string
	promptTargetDir string
	promptOldPath   string

	statusMsg   string
	statusIsErr bool
	loading     bool
}

// NewApp creates the TUI application state.
func NewApp(reg *provider.Registry, demoMode bool, interval time.Duration, lang Lang) *App {
	if interval < time.Second {
		interval = 2 * time.Second
	}
	if lang == "" {
		lang = LangZH
	}
	return &App{
		registry: reg,
		demoMode: demoMode,
		interval: interval,
		lang:     lang,
		msg:      getMessages(lang),
		tabs:     []string{"all"},
		loading:  true,
		width:    100,
		height:   30,
		shell:    newShellBox(),
	}
}

func (a *App) Init() tea.Cmd {
	return tea.Batch(
		a.cmdRefresh(true),
		a.cmdTick(),
	)
}

func (a *App) cmdTick() tea.Cmd {
	return tea.Tick(a.interval, func(t time.Time) tea.Msg {
		return tickMsg(t)
	})
}

func (a *App) cmdRefresh(force bool) tea.Cmd {
	return func() tea.Msg {
		ctx, cancel := context.WithTimeout(context.Background(), 6*time.Second)
		defer cancel()
		items, host, diags := a.registry.Refresh(ctx, force)
		return refreshResultMsg{items: items, host: host, diags: diags}
	}
}

func (a *App) cmdFetchPreview(item model.ManagedItem) tea.Cmd {
	return func() tea.Msg {
		ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
		defer cancel()
		text := a.registry.FetchPreview(ctx, item, 6)
		return previewResultMsg{itemID: item.ID, content: text}
	}
}

func (a *App) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	switch msg := msg.(type) {
	case tea.WindowSizeMsg:
		w, h := msg.Width, msg.Height
		if vw, vh, ok := consoleViewportSize(); ok {
			w, h = vw, vh
		}
		changed := w != a.width || h != a.height
		a.width = w
		a.height = h
		if changed {
			return a, tea.ClearScreen
		}
		return a, nil

	case tickMsg:
		cmds := []tea.Cmd{a.cmdRefresh(false), a.cmdTick()}
		if vw, vh, ok := consoleViewportSize(); ok && (vw != a.width || vh != a.height) {
			a.width = vw
			a.height = vh
			cmds = append(cmds, tea.ClearScreen)
		}
		return a, tea.Batch(cmds...)

	case refreshResultMsg:
		a.loading = false
		a.allItems = msg.items
		a.host = msg.host
		a.diags = msg.diags
		a.rebuildTabs()
		a.applyFilter()
		if sel, ok := a.currentItem(); ok {
			return a, a.cmdFetchPreview(sel)
		}
		return a, nil

	case previewResultMsg:
		if sel, ok := a.currentItem(); ok && sel.ID == msg.itemID {
			a.previewID = msg.itemID
			a.previewText = msg.content
		}
		return a, nil

	case actionDoneMsg:
		a.statusMsg = msg.message
		a.statusIsErr = msg.isErr
		if msg.refresh {
			return a, a.cmdRefresh(true)
		}
		return a, nil

	case execFinishedMsg:
		if msg.err != nil {
			a.statusMsg = fmt.Sprintf(a.msg.MsgReturnedErrFmt, msg.err)
			a.statusIsErr = true
		} else if msg.message != "" {
			a.statusMsg = msg.message
			a.statusIsErr = false
		}
		if a.filesMode && a.fm != nil {
			_ = a.fm.loadDir(a.fm.cwd)
			a.fm.rebuildTree()
		}
		return a, a.cmdRefresh(true)

	case shellExecFinishedMsg:
		return a.handleShellExecFinished(msg)

	case tea.MouseMsg:
		return a.handleMouse(msg)

	case tea.KeyMsg:
		return a.handleKey(msg)
	}
	return a, nil
}

func (a *App) handleKey(msg tea.KeyMsg) (tea.Model, tea.Cmd) {
	key := msg.String()

	if key == "ctrl+c" {
		if a.filesMode && a.shell != nil && a.shell.running && a.shell.cancel != nil {
			a.shell.cancel()
			return a, nil
		}
		return a, tea.Quit
	}

	// 1. Active modal dialogs
	if a.modal != modalNone {
		switch a.modal {
		case modalConfirmStop, modalConfirmRestart:
			switch key {
			case "y", "Y", "enter":
				isStop := a.modal == modalConfirmStop
				target := a.modalTarget
				a.modal = modalNone
				return a, a.runStopOrRestart(target, isStop)
			case "n", "N", "esc", "q":
				a.modal = modalNone
				a.statusMsg = a.msg.MsgCancelled
				a.statusIsErr = false
				return a, nil
			}
			return a, nil

		case modalConfirmDelete:
			return a.handleDeleteModalKey(key)

		case modalInputPrompt:
			return a.handleInputPromptKey(msg)

		case modalDiag, modalHelp:
			if key == "esc" || key == "q" || key == "d" || key == "?" || key == "enter" {
				a.modal = modalNone
			}
			return a, nil
		}
	}

	if a.filesMode {
		return a.handleFilesKey(msg)
	}

	// 2. Inline search mode
	if a.searching {
		switch key {
		case "esc":
			a.searching = false
			a.searchQuery = ""
			a.applyFilter()
			return a, a.fetchSelectedPreview()
		case "enter":
			a.searching = false
			return a, nil
		case "backspace":
			if len(a.searchQuery) > 0 {
				runes := []rune(a.searchQuery)
				a.searchQuery = string(runes[:len(runes)-1])
				a.applyFilter()
				return a, a.fetchSelectedPreview()
			}
			return a, nil
		default:
			if len(msg.Runes) > 0 {
				a.searchQuery += string(msg.Runes)
				a.applyFilter()
				return a, a.fetchSelectedPreview()
			}
		}
		return a, nil
	}

	// 3. Normal navigation & action keys
	switch key {
	case "q":
		return a, tea.Quit
	case "up", "k":
		if a.cursor > 0 {
			a.cursor--
			a.syncSelection()
			return a, a.fetchSelectedPreview()
		}
	case "down", "j":
		if a.cursor < len(a.filtered)-1 {
			a.cursor++
			a.syncSelection()
			return a, a.fetchSelectedPreview()
		}
	case "g", "home":
		a.cursor = 0
		a.syncSelection()
		return a, a.fetchSelectedPreview()
	case "G", "end":
		if len(a.filtered) > 0 {
			a.cursor = len(a.filtered) - 1
			a.syncSelection()
			return a, a.fetchSelectedPreview()
		}
	case "tab", "right":
		if len(a.tabs) > 0 {
			a.activeTab = (a.activeTab + 1) % len(a.tabs)
			a.applyFilter()
			return a, a.fetchSelectedPreview()
		}
	case "shift+tab", "left":
		if len(a.tabs) > 0 {
			a.activeTab = (a.activeTab - 1 + len(a.tabs)) % len(a.tabs)
			a.applyFilter()
			return a, a.fetchSelectedPreview()
		}
	case "/":
		a.searching = true
		a.statusMsg = ""
		return a, nil
	case "esc":
		if a.searchQuery != "" {
			a.searchQuery = ""
			a.applyFilter()
			return a, a.fetchSelectedPreview()
		}
	case "r":
		a.statusMsg = a.msg.MsgRefreshing
		a.statusIsErr = false
		return a, a.cmdRefresh(true)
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
	case "d":
		a.modal = modalDiag
		return a, nil
	case "?":
		a.modal = modalHelp
		return a, nil
	case "enter", "a":
		return a.triggerAttach()
	case "e":
		return a.triggerEdit()
	case "l":
		return a.triggerLogs()
	case "c":
		return a.triggerShell()
	case "f":
		startDir := ""
		if sel, ok := a.currentItem(); ok && sel.CWD != "" {
			startDir = sel.CWD
		}
		a.enterFilesMode(startDir)
		return a, tea.ClearScreen
	case "F":
		a.enterFilesMode("")
		return a, tea.ClearScreen
	case "s":
		if sel, ok := a.currentItem(); ok {
			if !sel.Caps.Stop {
				a.statusMsg = a.msg.MsgStopUnsupported + sel.Name
				a.statusIsErr = true
				return a, nil
			}
			a.modal = modalConfirmStop
			a.modalTarget = sel
		}
		return a, nil
	case "R":
		if sel, ok := a.currentItem(); ok {
			if !sel.Caps.Restart {
				a.statusMsg = a.msg.MsgRstUnsupported + sel.Name
				a.statusIsErr = true
				return a, nil
			}
			a.modal = modalConfirmRestart
			a.modalTarget = sel
		}
		return a, nil
	}

	return a, nil
}

func (a *App) triggerAttach() (tea.Model, tea.Cmd) {
	sel, ok := a.currentItem()
	if !ok {
		return a, nil
	}
	if a.demoMode {
		a.statusMsg = fmt.Sprintf(a.msg.MsgDemoAttachFmt, sel.Name, sel.SubLabel)
		a.statusIsErr = false
		return a, nil
	}
	p := a.registry.LookupProvider(sel.Provider)
	if p == nil {
		return a, nil
	}
	cmd := p.AttachCmd(sel)
	if cmd == nil {
		if sel.CWD != "" {
			a.statusMsg = fmt.Sprintf(a.msg.MsgNoAttachHintFmt, sel.Name, sel.CWD)
		} else {
			a.statusMsg = fmt.Sprintf(a.msg.MsgNoAttachFmt, sel.Name)
		}
		a.statusIsErr = false
		return a, nil
	}
	return a, tea.ExecProcess(cmd, func(err error) tea.Msg {
		return execFinishedMsg{err: err, message: fmt.Sprintf(a.msg.MsgReturnedFmt, sel.Name)}
	})
}

func (a *App) triggerLogs() (tea.Model, tea.Cmd) {
	sel, ok := a.currentItem()
	if !ok {
		return a, nil
	}
	if a.demoMode {
		a.statusMsg = fmt.Sprintf(a.msg.MsgDemoLogsFmt, sel.Name)
		a.statusIsErr = false
		return a, nil
	}
	p := a.registry.LookupProvider(sel.Provider)
	if p == nil {
		return a, nil
	}
	cmd := p.LogsCmd(sel)
	if cmd == nil {
		a.statusMsg = fmt.Sprintf(a.msg.MsgNoLogsFmt, sel.Name)
		a.statusIsErr = false
		return a, nil
	}
	return a, tea.ExecProcess(cmd, func(err error) tea.Msg {
		return execFinishedMsg{message: fmt.Sprintf(a.msg.MsgClosedLogsFmt, sel.Name)}
	})
}

func (a *App) triggerEdit() (tea.Model, tea.Cmd) {
	sel, ok := a.currentItem()
	if !ok {
		return a, nil
	}
	if a.demoMode {
		if sel.ConfigPath != "" {
			a.statusMsg = fmt.Sprintf(a.msg.MsgDemoEditFmt, sel.ConfigPath)
		} else {
			a.statusMsg = fmt.Sprintf(a.msg.MsgDemoNoEditFmt, sel.Name)
		}
		a.statusIsErr = false
		return a, nil
	}
	p := a.registry.LookupProvider(sel.Provider)
	if p == nil {
		return a, nil
	}
	path, postHook := p.EditTarget(sel)
	if path == "" {
		a.statusMsg = fmt.Sprintf(a.msg.MsgNoEditFmt, sel.Name)
		a.statusIsErr = true
		return a, nil
	}
	cmd := buildEditorCmd(path)
	return a, tea.ExecProcess(cmd, func(err error) tea.Msg {
		if err != nil {
			return execFinishedMsg{err: err}
		}
		msg := fmt.Sprintf(a.msg.MsgEditedFmt, path)
		if postHook != nil {
			ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
			defer cancel()
			if hookMsg := postHook(ctx); hookMsg != "" {
				msg = hookMsg
			}
		}
		return execFinishedMsg{message: msg}
	})
}

func (a *App) triggerShell() (tea.Model, tea.Cmd) {
	sel, ok := a.currentItem()
	if !ok {
		return a, nil
	}
	if sel.CWD == "" {
		a.statusMsg = fmt.Sprintf(a.msg.MsgNoCWDFmt, sel.Name)
		a.statusIsErr = true
		return a, nil
	}
	if a.demoMode {
		a.statusMsg = fmt.Sprintf(a.msg.MsgDemoShellFmt, sel.CWD)
		a.statusIsErr = false
		return a, nil
	}
	cmd := buildShellInDirCmd(sel.CWD)
	return a, tea.ExecProcess(cmd, func(err error) tea.Msg {
		return execFinishedMsg{err: err, message: a.msg.MsgReturnedShell + sel.CWD}
	})
}

func (a *App) runStopOrRestart(target model.ManagedItem, isStop bool) tea.Cmd {
	verb := a.msg.WordRestart
	if isStop {
		verb = a.msg.WordStop
	}
	if a.demoMode {
		return func() tea.Msg {
			return actionDoneMsg{
				message: fmt.Sprintf(a.msg.MsgDemoActionFmt, verb, target.Name, target.SubLabel),
				refresh: false,
			}
		}
	}
	return func() tea.Msg {
		p := a.registry.LookupProvider(target.Provider)
		if p == nil {
			return actionDoneMsg{message: "Provider not available", isErr: true}
		}
		ctx, cancel := context.WithTimeout(context.Background(), 8*time.Second)
		defer cancel()
		var err error
		if isStop {
			err = p.Stop(ctx, target)
		} else {
			err = p.Restart(ctx, target)
		}
		if err != nil {
			return actionDoneMsg{message: fmt.Sprintf(a.msg.MsgActionFailFmt, verb, target.Name, err), isErr: true, refresh: true}
		}
		return actionDoneMsg{message: fmt.Sprintf(a.msg.MsgActionOKFmt, verb, target.Name), refresh: true}
	}
}

func (a *App) rebuildTabs() {
	prevTabName := "all"
	if a.activeTab >= 0 && a.activeTab < len(a.tabs) {
		prevTabName = a.tabs[a.activeTab]
	}
	tabs := []string{"all"}
	for _, d := range a.diags {
		if d.Available && (d.ItemCount > 0 || d.Type != model.ProviderStandalone) {
			tabs = append(tabs, string(d.Type))
		}
	}
	a.tabs = tabs
	a.activeTab = 0
	for i, t := range tabs {
		if t == prevTabName {
			a.activeTab = i
			break
		}
	}
}

func (a *App) applyFilter() {
	tab := "all"
	if a.activeTab >= 0 && a.activeTab < len(a.tabs) {
		tab = a.tabs[a.activeTab]
	}
	q := strings.ToLower(strings.TrimSpace(a.searchQuery))
	filtered := make([]model.ManagedItem, 0, len(a.allItems))
	for _, it := range a.allItems {
		if tab != "all" && string(it.Provider) != tab {
			continue
		}
		if q != "" {
			haystack := strings.ToLower(it.Name + " " + it.Command + " " + it.SubLabel + " " + strings.Join(it.Ports, " ") + " " + it.CWD)
			if !strings.Contains(haystack, q) {
				continue
			}
		}
		filtered = append(filtered, it)
	}
	a.filtered = filtered

	if a.selectedID != "" {
		for i, it := range a.filtered {
			if it.ID == a.selectedID {
				a.cursor = i
				a.clampScroll()
				return
			}
		}
	}
	if a.cursor >= len(a.filtered) {
		a.cursor = len(a.filtered) - 1
	}
	if a.cursor < 0 {
		a.cursor = 0
	}
	a.syncSelection()
}

func (a *App) syncSelection() {
	if sel, ok := a.currentItem(); ok {
		a.selectedID = sel.ID
	} else {
		a.selectedID = ""
		a.previewText = ""
	}
	a.clampScroll()
}

func (a *App) clampScroll() {
	listH := a.listHeight()
	if listH < 1 {
		listH = 1
	}
	if a.cursor < a.scrollOff {
		a.scrollOff = a.cursor
	}
	if a.cursor >= a.scrollOff+listH {
		a.scrollOff = a.cursor - listH + 1
	}
	if a.scrollOff < 0 {
		a.scrollOff = 0
	}
}

func (a *App) currentItem() (model.ManagedItem, bool) {
	if a.cursor >= 0 && a.cursor < len(a.filtered) {
		return a.filtered[a.cursor], true
	}
	return model.ManagedItem{}, false
}

func (a *App) fetchSelectedPreview() tea.Cmd {
	if sel, ok := a.currentItem(); ok {
		return a.cmdFetchPreview(sel)
	}
	return nil
}

func (a *App) listHeight() int {
	h := a.height - 16
	if h < 5 {
		h = 5
	}
	return h
}

func (a *App) View() string {
	if a.width < 40 || a.height < 14 {
		return a.msg.TooSmall
	}

	if a.modal != modalNone {
		return a.renderModal()
	}

	var b strings.Builder
	b.WriteString(a.renderHeader())
	b.WriteByte('\n')
	b.WriteString(a.renderTabs())
	b.WriteByte('\n')
	if a.filesMode {
		b.WriteString(a.renderFilesView())
		return b.String()
	}
	b.WriteString(a.renderTable())
	b.WriteByte('\n')
	b.WriteString(a.renderDetailPanel())
	b.WriteByte('\n')
	b.WriteString(a.renderFooter())

	return b.String()
}

func (a *App) renderHeader() string {
	brand := titleStyle.Render(" chachanide ")
	if a.demoMode {
		brand += " " + lipgloss.NewStyle().Foreground(colorYellow).Bold(true).Render(a.msg.DemoTag)
	}
	host := a.host.Hostname
	if host == "" {
		host = "linux"
	}
	memStr := fmt.Sprintf("%s/%s", model.FormatBytes(a.host.MemUsedBytes), model.FormatBytes(a.host.MemTotalByte))
	stats := hostStatStyle.Render(fmt.Sprintf(" %s  %s %.1f%%  %s %s  %s %.2f  %s %s",
		host, a.msg.HostCPU, a.host.CPUPercent, a.msg.HostRAM, memStr, a.msg.HostLoad, a.host.Load1, a.msg.HostUp, model.FormatDuration(a.host.Uptime)))

	detectedCount := 0
	for _, d := range a.diags {
		if d.Available && d.Type != model.ProviderStandalone {
			detectedCount++
		}
	}
	right := mutedStyle.Render(fmt.Sprintf(a.msg.DetectedFmt, detectedCount))
	safeW := a.renderWidth()
	gap := safeW - lipgloss.Width(brand) - lipgloss.Width(stats) - lipgloss.Width(right)
	var line string
	if gap < 1 {
		line = brand + stats
	} else {
		line = brand + stats + strings.Repeat(" ", gap) + right
	}
	return lipgloss.NewStyle().MaxWidth(safeW).Render(line)
}

func (a *App) renderTabs() string {
	counts := make(map[string]int)
	counts["all"] = len(a.allItems)
	for _, it := range a.allItems {
		counts[string(it.Provider)]++
	}
	var parts []string
	for i, t := range a.tabs {
		label := fmt.Sprintf("%s(%d)", a.msg.TabLabel(t), counts[t])
		if !a.filesMode && i == a.activeTab {
			parts = append(parts, tabActiveStyle.Render(label))
		} else {
			parts = append(parts, tabInactiveStyle.Render(label))
		}
	}
	filesLabel := "[F]" + a.msg.TabLabel("files")
	if a.filesMode {
		parts = append(parts, tabActiveStyle.Render(filesLabel))
	} else {
		parts = append(parts, tabInactiveStyle.Render(filesLabel))
	}
	row := strings.Join(parts, " ")
	if a.searching || a.searchQuery != "" {
		cursor := ""
		if a.searching {
			cursor = "_"
		}
		searchBox := lipgloss.NewStyle().Foreground(colorYellow).Bold(true).Render(fmt.Sprintf("  /%s%s", a.searchQuery, cursor))
		row += searchBox
	}
	return lipgloss.NewStyle().MaxWidth(a.renderWidth()).Render(row)
}

func (a *App) renderTable() string {
	safeW := a.renderWidth()
	innerW := safeW - 4
	if innerW < 50 {
		innerW = 50
	}
	colType := 16
	colState := 8
	colCPU := 6
	colMem := 7
	colPort := 14
	colName := innerW - colType - colState - colCPU - colMem - colPort - 8
	if colName < 18 {
		colName = 18
	}

	header := "  " +
		padRightDisplay(truncateDisplay(a.msg.ColName, colName), colName) + " " +
		padRightDisplay(truncateDisplay(a.msg.ColManager, colType), colType) + " " +
		padRightDisplay(truncateDisplay(a.msg.ColState, colState), colState) + " " +
		padLeftDisplay(truncateDisplay(a.msg.ColCPU, colCPU), colCPU) + " " +
		padLeftDisplay(truncateDisplay(a.msg.ColMem, colMem), colMem) + " " +
		padRightDisplay(truncateDisplay(a.msg.ColPorts, colPort), colPort)

	var lines []string
	lines = append(lines, headerRowStyle.Render(truncateDisplay(header, innerW)))

	listH := a.listHeight()
	if a.loading && len(a.filtered) == 0 {
		lines = append(lines, mutedStyle.Render(a.msg.Scanning))
	} else if len(a.filtered) == 0 {
		lines = append(lines, mutedStyle.Render(a.msg.EmptyList))
	} else {
		end := a.scrollOff + listH
		if end > len(a.filtered) {
			end = len(a.filtered)
		}
		for i := a.scrollOff; i < end; i++ {
			it := a.filtered[i]
			prefix := "  "
			if i == a.cursor {
				prefix = "> "
			}
			ports := "-"
			if len(it.Ports) > 0 {
				ports = strings.Join(it.Ports, ",")
			}
			cpuStr := fmt.Sprintf("%.1f%%", it.CPUPercent)
			if it.PID == 0 && it.CPUPercent == 0 {
				cpuStr = "-"
			}
			nameCol := it.Name
			if it.Command != "" && !strings.Contains(nameCol, it.Command) && colName > 32 {
				nameCol = it.Name + " - " + it.Command
			}
			stateLabel := a.msg.StatusLabel(it.Status)

			nameCell := padRightDisplay(truncateDisplay(nameCol, colName), colName)
			typeCell := padRightDisplay(truncateDisplay(it.SubLabel, colType), colType)
			stateCell := padRightDisplay(truncateDisplay(stateLabel, colState), colState)
			cpuCell := padLeftDisplay(truncateDisplay(cpuStr, colCPU), colCPU)
			memCell := padLeftDisplay(truncateDisplay(model.FormatBytes(it.MemoryBytes), colMem), colMem)
			portCell := padRightDisplay(truncateDisplay(ports, colPort), colPort)

			if i == a.cursor {
				rowStr := prefix + nameCell + " " + typeCell + " " + stateCell + " " + cpuCell + " " + memCell + " " + portCell
				lines = append(lines, selectedRowStyle.Render(padRightDisplay(truncateDisplay(rowStr, innerW), innerW)))
			} else {
				rowStr := prefix +
					nameCell + " " +
					providerBadgeStyle(it.Provider).Render(typeCell) + " " +
					statusStyle(it.Status).Render(stateCell) + " " +
					cpuCell + " " +
					memCell + " " +
					portCell
				lines = append(lines, rowStr)
			}
		}
	}

	for len(lines) < listH+1 {
		lines = append(lines, "")
	}

	return panelBorderStyle.Width(safeW - 2).MaxWidth(safeW).Render(strings.Join(lines, "\n"))
}

func (a *App) renderDetailPanel() string {
	safeW := a.renderWidth()
	innerW := safeW - 4
	sel, ok := a.currentItem()
	if !ok {
		return panelBorderStyle.Width(safeW - 2).MaxWidth(safeW).Render(mutedStyle.Render(a.msg.NoSelected))
	}

	pidStr := "-"
	if sel.PID > 0 {
		pidStr = fmt.Sprintf("%d", sel.PID)
	}
	cwdStr := sel.CWD
	if cwdStr == "" {
		cwdStr = "-"
	}
	cfgStr := sel.ConfigPath
	if cfgStr == "" {
		cfgStr = "-"
	}

	meta1 := fmt.Sprintf("%s: %s | %s: %s | %s: %s | %s: %s",
		a.msg.MetaPID, pidStr,
		a.msg.MetaUp, model.FormatDuration(sel.Uptime),
		a.msg.MetaStatus, sel.RawStatus,
		a.msg.MetaCWD, cwdStr)
	meta2 := fmt.Sprintf("%s: %s | %s: %s", a.msg.MetaCmd, sel.Command, a.msg.MetaEdit, cfgStr)

	var previewLines []string
	previewLines = append(previewLines, headerRowStyle.Render(truncateDisplay(meta1, innerW)))
	previewLines = append(previewLines, mutedStyle.Render(truncateDisplay(meta2, innerW)))

	rawPreview := a.previewText
	if rawPreview == "" {
		rawPreview = sel.Preview
	}
	if rawPreview == "" {
		previewLines = append(previewLines, mutedStyle.Render(a.msg.NoPreview))
	} else {
		pLines := strings.Split(rawPreview, "\n")
		maxPreview := 5
		if len(pLines) > maxPreview {
			pLines = pLines[len(pLines)-maxPreview:]
		}
		for _, pl := range pLines {
			previewLines = append(previewLines, truncateDisplay(strings.TrimRight(pl, "\r"), innerW))
		}
	}
	for len(previewLines) < 7 {
		previewLines = append(previewLines, "")
	}

	return panelBorderStyle.Width(safeW - 2).MaxWidth(safeW).Render(strings.Join(previewLines, "\n"))
}

func (a *App) renderFooter() string {
	safeW := a.renderWidth()
	var lines []string
	if a.statusMsg != "" {
		st := statusMsgStyle
		if a.statusIsErr {
			st = lipgloss.NewStyle().Foreground(colorRed).Bold(true)
		}
		lines = append(lines, " "+st.Render(truncateDisplay(singleLine(a.statusMsg), safeW-2)))
	}
	keys := []struct{ k, v string }{
		{"Enter", a.msg.KeyJump},
		{"e", a.msg.KeyEdit},
		{"l", a.msg.KeyLogs},
		{"c", a.msg.KeyShell},
		{"f", a.msg.KeyFiles},
		{"s", a.msg.KeyStop},
		{"R", a.msg.KeyRestart},
		{"Tab", a.msg.KeyFilter},
		{"/", a.msg.KeySearch},
		{"r", a.msg.KeyRefresh},
		{"d", a.msg.KeyDetect},
		{"L", a.msg.KeyLang},
		{"?", a.msg.KeyHelp},
		{"q", a.msg.KeyQuit},
	}
	var kb []string
	for _, kv := range keys {
		kb = append(kb, helpKeyStyle.Render("["+kv.k+"]")+kv.v)
	}
	lines = append(lines, lipgloss.NewStyle().MaxWidth(safeW).Render(" "+strings.Join(kb, " ")))
	return strings.Join(lines, "\n")
}

func (a *App) renderModal() string {
	var content string
	switch a.modal {
	case modalConfirmStop:
		content = fmt.Sprintf("%s\n\n%s: %s (%s)\n%s: %s\n\n%s",
			lipgloss.NewStyle().Foreground(colorRed).Bold(true).Render(a.msg.ConfirmStopTitle),
			a.msg.ModalTarget, a.modalTarget.Name, a.modalTarget.SubLabel,
			a.msg.ModalCmd, truncateDisplay(a.modalTarget.Command, 64),
			a.msg.ConfirmStopHint)
	case modalConfirmRestart:
		content = fmt.Sprintf("%s\n\n%s: %s (%s)\n%s: %s\n\n%s",
			lipgloss.NewStyle().Foreground(colorYellow).Bold(true).Render(a.msg.ConfirmRstTitle),
			a.msg.ModalTarget, a.modalTarget.Name, a.modalTarget.SubLabel,
			a.msg.ModalCmd, truncateDisplay(a.modalTarget.Command, 64),
			a.msg.ConfirmRstHint)
	case modalConfirmDelete:
		content = fmt.Sprintf("%s\n\n%s: %s\n\n%s",
			lipgloss.NewStyle().Foreground(colorRed).Bold(true).Render(a.msg.FilesConfirmDel),
			a.msg.ModalTarget, truncateDisplay(a.deleteTarget.path, 64),
			a.msg.FilesConfirmDelYes)
	case modalInputPrompt:
		content = a.renderInputPromptModal()
	case modalDiag:
		var b strings.Builder
		b.WriteString(headerRowStyle.Render(a.msg.DiagTitle) + "\n\n")
		for _, d := range a.diags {
			badge := lipgloss.NewStyle().Foreground(colorMuted).Render("NO ")
			if d.Available {
				badge = lipgloss.NewStyle().Foreground(colorGreen).Bold(true).Render("OK ")
			}
			itemsTxt := fmt.Sprintf(a.msg.DiagItemsFmt, d.ItemCount)
			line := fmt.Sprintf("%s %-9s %s  %s", badge, string(d.Type), itemsTxt, d.Detail)
			if d.LastError != "" {
				line += "  [err: " + d.LastError + "]"
			}
			b.WriteString(truncateDisplay(line, a.width-12) + "\n")
		}
		b.WriteString("\n" + mutedStyle.Render(a.msg.DiagCloseHint))
		content = b.String()
	case modalHelp:
		lines := make([]string, 0, len(a.msg.HelpLines)+4)
		lines = append(lines, headerRowStyle.Render(a.msg.HelpTitle), "")
		lines = append(lines, a.msg.HelpLines...)
		lines = append(lines, "", mutedStyle.Render(a.msg.HelpCloseHint))
		content = strings.Join(lines, "\n")
	}

	box := modalBorderStyle.Render(content)
	return lipgloss.Place(a.width, a.height, lipgloss.Center, lipgloss.Center, box)
}

// singleLine collapses CR/LF so status banners never wrap onto extra terminal rows.
func singleLine(s string) string {
	s = strings.ReplaceAll(s, "\r\n", " ")
	s = strings.ReplaceAll(s, "\n", " ")
	s = strings.ReplaceAll(s, "\r", " ")
	return s
}

// truncateDisplay truncates a string by terminal display columns (handling CJK wide runes accurately).
// Uses ASCII ".." instead of Unicode "…" to avoid East-Asian Ambiguous width drift on Windows conhost.
func truncateDisplay(s string, maxCols int) string {
	if maxCols <= 0 {
		return ""
	}
	if runewidth.StringWidth(s) <= maxCols {
		return s
	}
	if maxCols <= 2 {
		return runewidth.Truncate(s, maxCols, "")
	}
	return runewidth.Truncate(s, maxCols, "..")
}

// padRightDisplay right-pads a string to exact terminal display columns.
func padRightDisplay(s string, cols int) string {
	w := runewidth.StringWidth(s)
	if w >= cols {
		return s
	}
	return s + strings.Repeat(" ", cols-w)
}

// padLeftDisplay left-pads a string to exact terminal display columns.
func padLeftDisplay(s string, cols int) string {
	w := runewidth.StringWidth(s)
	if w >= cols {
		return s
	}
	return strings.Repeat(" ", cols-w) + s
}
