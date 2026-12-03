package tui

import (
	"fmt"
	"io"
	"os"
	"path/filepath"
	"runtime"
	"sort"
	"strings"
	"time"

	"github.com/charmbracelet/lipgloss"

	"chachanide/internal/model"
)

type fileFocus int

const (
	focusList fileFocus = iota
	focusTree
	focusShell
)

type fileEntry struct {
	name      string
	path      string
	isParent  bool
	isDir     bool
	isSymlink bool
	isExec    bool
	size      int64
	modeStr   string
	modTime   time.Time
}

type treeNode struct {
	label    string
	path     string
	depth    int
	expanded bool
	isPin    bool
}

type clipboardItem struct {
	path  string
	name  string
	isCut bool
}

// fileManager holds the state for the Windows-style dual-pane file browser.
// All directory reads are lazy (only the currently open folder and expanded tree nodes).
type fileManager struct {
	cwd   string
	focus fileFocus

	tree       []treeNode
	treeCursor int
	treeScroll int
	expanded   map[string]bool

	entries     []fileEntry
	filtered    []fileEntry
	listCursor  int
	listScroll  int
	searching   bool
	searchQuery string

	clip *clipboardItem
}

func newFileManager(startDir string) *fileManager {
	dir := resolveStartDir(startDir)
	fm := &fileManager{
		cwd:      dir,
		focus:    focusList,
		expanded: make(map[string]bool),
	}
	fm.expandAncestors(dir)
	fm.loadDir(dir)
	fm.rebuildTree()
	return fm
}

func resolveStartDir(startDir string) string {
	if startDir != "" {
		if info, err := os.Stat(startDir); err == nil && info.IsDir() {
			if abs, err := filepath.Abs(startDir); err == nil {
				return abs
			}
			return startDir
		}
	}
	if wd, err := os.Getwd(); err == nil {
		return wd
	}
	if home, err := os.UserHomeDir(); err == nil {
		return home
	}
	return string(filepath.Separator)
}

// expandAncestors marks the root and all parent folders of dir as expanded in the tree.
func (fm *fileManager) expandAncestors(dir string) {
	clean := filepath.Clean(dir)
	parts := splitPathChain(clean)
	for _, p := range parts {
		fm.expanded[p] = true
	}
}

func splitPathChain(dir string) []string {
	var chain []string
	cur := filepath.Clean(dir)
	for {
		chain = append(chain, cur)
		parent := filepath.Dir(cur)
		if parent == cur {
			break
		}
		cur = parent
	}
	return chain
}

func (fm *fileManager) setDir(dir string) error {
	abs, err := filepath.Abs(dir)
	if err != nil {
		return err
	}
	info, err := os.Stat(abs)
	if err != nil {
		return err
	}
	if !info.IsDir() {
		return fmt.Errorf("not a directory: %s", abs)
	}
	fm.cwd = abs
	fm.searchQuery = ""
	fm.searching = false
	fm.expandAncestors(abs)
	if err := fm.loadDir(abs); err != nil {
		return err
	}
	fm.rebuildTree()
	return nil
}

func (fm *fileManager) loadDir(dir string) error {
	des, err := os.ReadDir(dir)
	if err != nil {
		return err
	}

	entries := make([]fileEntry, 0, len(des)+1)
	parent := filepath.Dir(dir)
	if parent != dir {
		entries = append(entries, fileEntry{
			name:     "..",
			path:     parent,
			isParent: true,
			isDir:    true,
			modeStr:  "drwxr-xr-x",
		})
	}

	var dirs, files []fileEntry
	for _, de := range des {
		full := filepath.Join(dir, de.Name())
		info, infoErr := de.Info()
		isDir := de.IsDir()
		isSymlink := de.Type()&os.ModeSymlink != 0
		var size int64
		var modeStr = "----------"
		var modTime time.Time

		if isSymlink {
			if targetInfo, err := os.Stat(full); err == nil {
				isDir = targetInfo.IsDir()
				info = targetInfo
			}
		}
		if infoErr == nil && info != nil {
			size = info.Size()
			modeStr = info.Mode().String()
			modTime = info.ModTime()
		}

		isExec := !isDir && infoErr == nil && info != nil && info.Mode()&0o111 != 0
		item := fileEntry{
			name:      de.Name(),
			path:      full,
			isDir:     isDir,
			isSymlink: isSymlink,
			isExec:    isExec,
			size:      size,
			modeStr:   modeStr,
			modTime:   modTime,
		}
		if isDir {
			dirs = append(dirs, item)
		} else {
			files = append(files, item)
		}
	}

	sortByName := func(slice []fileEntry) {
		sort.Slice(slice, func(i, j int) bool {
			return strings.ToLower(slice[i].name) < strings.ToLower(slice[j].name)
		})
	}
	sortByName(dirs)
	sortByName(files)

	entries = append(entries, dirs...)
	entries = append(entries, files...)
	fm.entries = entries
	fm.applyFilter()
	return nil
}

func (fm *fileManager) applyFilter() {
	q := strings.ToLower(strings.TrimSpace(fm.searchQuery))
	if q == "" {
		fm.filtered = append(fm.filtered[:0], fm.entries...)
	} else {
		fm.filtered = fm.filtered[:0]
		for _, e := range fm.entries {
			if e.isParent || strings.Contains(strings.ToLower(e.name), q) {
				fm.filtered = append(fm.filtered, e)
			}
		}
	}
	if fm.listCursor >= len(fm.filtered) {
		fm.listCursor = max(0, len(fm.filtered)-1)
	}
	if fm.listScroll > fm.listCursor {
		fm.listScroll = fm.listCursor
	}
}

func (fm *fileManager) currentEntry() (fileEntry, bool) {
	if len(fm.filtered) == 0 || fm.listCursor < 0 || fm.listCursor >= len(fm.filtered) {
		return fileEntry{}, false
	}
	return fm.filtered[fm.listCursor], true
}

func (fm *fileManager) rebuildTree() {
	var nodes []treeNode

	// Quick-access pins at the top (Windows Explorer style)
	var pins []struct{ label, path string }
	if home, err := os.UserHomeDir(); err == nil && home != "" {
		pins = append(pins, struct{ label, path string }{"~ Home", home})
	}
	if runtime.GOOS == "windows" {
		vol := filepath.VolumeName(fm.cwd)
		if vol == "" {
			vol = "C:"
		}
		pins = append(pins, struct{ label, path string }{vol + "\\", vol + "\\"})
	} else {
		for _, p := range []string{"/", "/etc", "/srv", "/var/log", "/opt"} {
			if info, err := os.Stat(p); err == nil && info.IsDir() {
				pins = append(pins, struct{ label, path string }{p, p})
			}
		}
	}

	for _, pin := range pins {
		nodes = append(nodes, treeNode{
			label: pin.label,
			path:  filepath.Clean(pin.path),
			depth: 0,
			isPin: true,
		})
	}

	// Lazy directory tree rooted at the volume/filesystem root of cwd
	root := filepath.VolumeName(fm.cwd) + string(filepath.Separator)
	fm.appendTreeChildren(&nodes, root, root, 0, 4)

	fm.tree = nodes
	for i, n := range fm.tree {
		if !n.isPin && n.path == fm.cwd {
			fm.treeCursor = i
			break
		}
	}
	if fm.treeCursor >= len(fm.tree) {
		fm.treeCursor = max(0, len(fm.tree)-1)
	}
}

func (fm *fileManager) appendTreeChildren(nodes *[]treeNode, label, dir string, depth, maxDepth int) {
	expanded := fm.expanded[dir]
	*nodes = append(*nodes, treeNode{
		label:    label,
		path:     dir,
		depth:    depth,
		expanded: expanded,
	})
	if !expanded || depth >= maxDepth {
		return
	}

	des, err := os.ReadDir(dir)
	if err != nil {
		return
	}
	var subdirs []string
	for _, de := range des {
		if de.IsDir() {
			subdirs = append(subdirs, de.Name())
		}
	}
	sort.Slice(subdirs, func(i, j int) bool {
		return strings.ToLower(subdirs[i]) < strings.ToLower(subdirs[j])
	})

	// Cap per-node children in tree view so huge dirs (like /usr/bin) stay snappy.
	const maxTreeChildren = 80
	if len(subdirs) > maxTreeChildren {
		subdirs = subdirs[:maxTreeChildren]
	}
	for _, name := range subdirs {
		child := filepath.Join(dir, name)
		fm.appendTreeChildren(nodes, name, child, depth+1, maxDepth)
	}
}

func (fm *fileManager) toggleTreeExpand(idx int) error {
	if idx < 0 || idx >= len(fm.tree) {
		return nil
	}
	node := fm.tree[idx]
	if node.isPin {
		return fm.setDir(node.path)
	}
	if fm.expanded[node.path] {
		delete(fm.expanded, node.path)
	} else {
		fm.expanded[node.path] = true
	}
	fm.rebuildTree()
	return nil
}

// --- File Operations ---

func uniqueDestPath(dir, name string) string {
	candidate := filepath.Join(dir, name)
	if _, err := os.Lstat(candidate); os.IsNotExist(err) {
		return candidate
	}
	ext := filepath.Ext(name)
	base := strings.TrimSuffix(name, ext)
	for i := 1; i < 1000; i++ {
		suffix := "_copy"
		if i > 1 {
			suffix = fmt.Sprintf("_copy%d", i)
		}
		next := filepath.Join(dir, base+suffix+ext)
		if _, err := os.Lstat(next); os.IsNotExist(err) {
			return next
		}
	}
	return filepath.Join(dir, fmt.Sprintf("%s_%d%s", base, time.Now().Unix(), ext))
}

func copyFileStream(src, dst string, mode os.FileMode) error {
	in, err := os.Open(src)
	if err != nil {
		return err
	}
	defer in.Close()

	out, err := os.OpenFile(dst, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, mode.Perm())
	if err != nil {
		return err
	}
	defer out.Close()

	buf := make([]byte, 32*1024)
	if _, err := io.CopyBuffer(out, in, buf); err != nil {
		return err
	}
	return out.Sync()
}

func copyPathRecursive(src, dst string) error {
	info, err := os.Lstat(src)
	if err != nil {
		return err
	}
	if !info.IsDir() {
		return copyFileStream(src, dst, info.Mode())
	}
	if err := os.MkdirAll(dst, info.Mode().Perm()); err != nil {
		return err
	}
	des, err := os.ReadDir(src)
	if err != nil {
		return err
	}
	for _, de := range des {
		if err := copyPathRecursive(filepath.Join(src, de.Name()), filepath.Join(dst, de.Name())); err != nil {
			return err
		}
	}
	return nil
}

func movePath(src, dst string) error {
	if err := os.Rename(src, dst); err == nil {
		return nil
	}
	// Fallback for cross-device moves
	if err := copyPathRecursive(src, dst); err != nil {
		return err
	}
	return os.RemoveAll(src)
}

func (fm *fileManager) pasteClipboard() (string, error) {
	if fm.clip == nil {
		return "", fmt.Errorf("clipboard empty")
	}
	dst := uniqueDestPath(fm.cwd, fm.clip.name)
	if fm.clip.isCut {
		if err := movePath(fm.clip.path, dst); err != nil {
			return "", err
		}
		fm.clip = nil
	} else {
		if err := copyPathRecursive(fm.clip.path, dst); err != nil {
			return "", err
		}
	}
	_ = fm.loadDir(fm.cwd)
	fm.rebuildTree()
	return filepath.Base(dst), nil
}

// --- Rendering ---

func (fm *fileManager) renderDualPane(totalWidth, paneHeight int, msg Messages) string {
	if paneHeight < 6 {
		paneHeight = 6
	}
	treeW := max(22, totalWidth*26/100)
	if treeW > 36 {
		treeW = 36
	}
	listW := totalWidth - treeW
	if listW < 24 {
		listW = 24
		treeW = max(16, totalWidth-listW)
	}

	left := fm.renderTreePane(treeW, paneHeight, msg)
	right := fm.renderListPane(listW, paneHeight, msg)
	return lipgloss.JoinHorizontal(lipgloss.Top, left, right)
}

func (fm *fileManager) renderTreePane(boxW, boxH int, msg Messages) string {
	innerW := max(10, boxW-4)
	innerH := max(3, boxH-2)

	title := headerRowStyle.Render(padRightDisplay(truncateDisplay(msg.FilesTreeTitle, innerW), innerW))
	visibleRows := max(1, innerH-1)

	if fm.treeCursor < fm.treeScroll {
		fm.treeScroll = fm.treeCursor
	} else if fm.treeCursor >= fm.treeScroll+visibleRows {
		fm.treeScroll = fm.treeCursor - visibleRows + 1
	}

	var lines []string
	lines = append(lines, title)

	end := min(len(fm.tree), fm.treeScroll+visibleRows)
	for i := fm.treeScroll; i < end; i++ {
		n := fm.tree[i]
		indent := strings.Repeat("  ", n.depth)
		// Pure ASCII icons avoid East-Asian Ambiguous width / missing glyph issues on Windows conhost.
		icon := "+ "
		if n.isPin {
			icon = "* "
		} else if n.expanded {
			icon = "- "
		}
		if !n.isPin && n.path == fm.cwd {
			icon = "> "
		}
		raw := indent + icon + n.label
		cell := padRightDisplay(truncateDisplay(raw, innerW), innerW)
		if i == fm.treeCursor {
			if fm.focus == focusTree {
				cell = selectedRowStyle.Render(cell)
			} else {
				cell = lipgloss.NewStyle().Foreground(colorCyan).Bold(true).Render(cell)
			}
		} else if n.path == fm.cwd {
			cell = lipgloss.NewStyle().Foreground(colorGreen).Render(cell)
		}
		lines = append(lines, cell)
	}
	for len(lines) < innerH {
		lines = append(lines, "")
	}
	if len(lines) > innerH {
		lines = lines[:innerH]
	}

	borderColor := colorBorder
	if fm.focus == focusTree {
		borderColor = colorPrimary
	}
	st := panelBorderStyle
	return st.
		BorderForeground(borderColor).
		Width(boxW - 2).
		Height(innerH).
		MaxWidth(boxW).
		MaxHeight(boxH).
		Render(strings.Join(lines, "\n"))
}

func (fm *fileManager) renderListPane(boxW, boxH int, msg Messages) string {
	innerW := max(20, boxW-4)
	innerH := max(3, boxH-2)

	count := len(fm.filtered)
	titleStr := fmt.Sprintf(msg.FilesListTitleFmt, fm.cwd, count)
	if fm.searching || fm.searchQuery != "" {
		cursor := ""
		if fm.searching {
			cursor = "_"
		}
		titleStr += fmt.Sprintf("  /%s%s", fm.searchQuery, cursor)
	}
	title := headerRowStyle.Render(padRightDisplay(truncateDisplay(titleStr, innerW), innerW))

	sizeW, permW, modW := 7, 10, 11
	// Total row width = 2 (prefix) + nameW + 1 + sizeW + 1 + permW + 1 + modW == innerW
	nameW := max(8, innerW-sizeW-permW-modW-5)

	colHdrRaw := fmt.Sprintf("  %s %s %s %s",
		padRightDisplay(truncateDisplay(msg.FilesColName, nameW), nameW),
		padLeftDisplay(truncateDisplay(msg.FilesColSize, sizeW), sizeW),
		padRightDisplay(truncateDisplay(msg.FilesColPerm, permW), permW),
		padRightDisplay(truncateDisplay(msg.FilesColMod, modW), modW),
	)
	colHdr := mutedStyle.Render(padRightDisplay(truncateDisplay(colHdrRaw, innerW), innerW))

	visibleRows := max(1, innerH-2)
	if fm.listCursor < fm.listScroll {
		fm.listScroll = fm.listCursor
	} else if fm.listCursor >= fm.listScroll+visibleRows {
		fm.listScroll = fm.listCursor - visibleRows + 1
	}

	var lines []string
	lines = append(lines, title, colHdr)

	if len(fm.filtered) == 0 {
		lines = append(lines, mutedStyle.Render(truncateDisplay(msg.FilesEmptyDir, innerW)))
	} else {
		end := min(len(fm.filtered), fm.listScroll+visibleRows)
		for i := fm.listScroll; i < end; i++ {
			e := fm.filtered[i]
			prefix := "  "
			if i == fm.listCursor {
				prefix = "> "
			}
			glyph := "  "
			switch {
			case e.isDir:
				glyph = "+ "
			case e.isSymlink:
				glyph = "@ "
			case e.isExec:
				glyph = "* "
			}
			sizeStr := "-"
			if !e.isDir {
				sizeStr = model.FormatBytes(uint64(e.size))
			}
			modStr := "-"
			if !e.modTime.IsZero() {
				modStr = e.modTime.Format("01-02 15:04")
			}

			nameCell := padRightDisplay(truncateDisplay(glyph+e.name, nameW), nameW)
			row := fmt.Sprintf("%s%s %s %s %s",
				prefix,
				nameCell,
				padLeftDisplay(truncateDisplay(sizeStr, sizeW), sizeW),
				padRightDisplay(truncateDisplay(e.modeStr, permW), permW),
				padRightDisplay(truncateDisplay(modStr, modW), modW),
			)
			row = padRightDisplay(truncateDisplay(row, innerW), innerW)

			if i == fm.listCursor {
				if fm.focus == focusList {
					row = selectedRowStyle.Render(row)
				} else {
					row = lipgloss.NewStyle().Foreground(colorCyan).Bold(true).Render(row)
				}
			} else if e.isDir {
				row = lipgloss.NewStyle().Foreground(colorPrimary).Render(row)
			} else if e.isExec {
				row = lipgloss.NewStyle().Foreground(colorGreen).Render(row)
			}
			lines = append(lines, row)
		}
	}
	for len(lines) < innerH {
		lines = append(lines, "")
	}
	if len(lines) > innerH {
		lines = lines[:innerH]
	}

	borderColor := colorBorder
	if fm.focus == focusList {
		borderColor = colorPrimary
	}
	st := panelBorderStyle
	return st.
		BorderForeground(borderColor).
		Width(boxW - 2).
		Height(innerH).
		MaxWidth(boxW).
		MaxHeight(boxH).
		Render(strings.Join(lines, "\n"))
}
