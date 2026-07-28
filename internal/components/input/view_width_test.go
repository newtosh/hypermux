package input

import (
	"strings"
	"testing"

	"github.com/charmbracelet/lipgloss"
	"github.com/newtosh/hypermux/internal/styles"
)

func TestViewMatchesOuterWidth(t *testing.T) {
	m := New()
	m.SetLinkStatus([]bool{true, true})
	outer := 120
	m.SetWidth(outer)
	view := m.View()

	lines := strings.Split(view, "\n")
	if len(lines) < 3 {
		t.Fatalf("expected bordered view, got %d lines", len(lines))
	}

	for i, line := range lines {
		if got := lipgloss.Width(line); got != outer {
			t.Fatalf("line %d width = %d, want %d", i, got, outer)
		}
	}

	contentArea := outer - styles.ChromeHorizontalFrame
	middle := lines[1]
	if !strings.Contains(middle, strings.Repeat(" ", contentArea/2)) {
		t.Fatalf("middle line should include padded chrome fill")
	}
}
