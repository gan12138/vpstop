//go:build !windows

package tui

func decodeShellOutput(raw []byte) string {
	return string(raw)
}
