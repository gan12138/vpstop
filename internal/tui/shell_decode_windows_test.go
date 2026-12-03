//go:build windows

package tui

import "testing"

func TestDecodeShellOutputGBK(t *testing.T) {
	// GBK bytes for "来自 103.235.47.188 的回复"
	gbkBytes := []byte{0xC0, 0xB4, 0xD7, 0xD4, ' ', '1', '0', '3', '.', '2', '3', '5', '.', '4', '7', '.', '1', '8', '8', ' ', 0xB5, 0xC4, 0xBB, 0xD8, 0xB8, 0xB4}
	got, ok := multiByteToUTF8(936, gbkBytes)
	if !ok {
		t.Fatalf("multiByteToUTF8(936) failed")
	}
	want := "来自 103.235.47.188 的回复"
	if got != want {
		t.Fatalf("expected %q, got %q", want, got)
	}
}
