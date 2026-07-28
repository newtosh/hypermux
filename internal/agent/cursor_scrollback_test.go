package agent

import (
	"strings"
	"testing"
)

func TestCursorScrollbackTextEmpty(t *testing.T) {
	a := NewCursorAgent()
	a.outputBuffer = strings.Repeat("Composer 2.5\nThinking 4.34k tokens\n", 5)
	if got := a.ScrollbackText(); got != "" {
		t.Fatalf("CursorAgent scrollback must be empty for nested TUI; got %q", got)
	}
}
