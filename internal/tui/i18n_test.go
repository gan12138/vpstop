package tui

import (
	"testing"

	"github.com/mattn/go-runewidth"
)

func TestCJKDisplayWidthAlignment(t *testing.T) {
	padded := padRightDisplay("運行中", 8)
	if w := runewidth.StringWidth(padded); w != 8 {
		t.Errorf("expected display width 8 for '運行中', got %d (%q)", w, padded)
	}
	trunc := truncateDisplay("超長的中文服務名稱測試", 10)
	if w := runewidth.StringWidth(trunc); w > 10 {
		t.Errorf("expected truncated width <= 10, got %d (%q)", w, trunc)
	}
}
