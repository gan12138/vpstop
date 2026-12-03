//go:build !windows

package tui

func consoleViewportSize() (int, int, bool) {
	return 0, 0, false
}
