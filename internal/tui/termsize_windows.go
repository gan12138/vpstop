//go:build windows

package tui

import (
	"os"

	"golang.org/x/sys/windows"
)

// consoleViewportSize returns the actual visible console viewport (srWindow) on Windows.
// Bubble Tea's Windows input reader reports WindowBufferSizeEventRecord (dwSize), which
// can be taller than the visible viewport and push the bottom footer off-screen.
func consoleViewportSize() (int, int, bool) {
	var info windows.ConsoleScreenBufferInfo
	if err := windows.GetConsoleScreenBufferInfo(windows.Handle(os.Stdout.Fd()), &info); err != nil {
		return 0, 0, false
	}
	w := int(info.Window.Right - info.Window.Left + 1)
	h := int(info.Window.Bottom - info.Window.Top + 1)
	if w <= 0 || h <= 0 {
		return 0, 0, false
	}
	return w, h, true
}
