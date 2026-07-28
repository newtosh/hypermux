package agent

import (
	"strings"
	"testing"

	"github.com/newtosh/hypermux/pkg/vterm"
)

func TestCursorReplayVTerm_singleComposerFrame(t *testing.T) {
	a := &CursorAgent{
		vterm: vterm.New(80, 12),
	}
	frame1 := []byte("\x1b[2J\x1b[HComposer 2.5\nThinking 1k tokens\n")
	frame2 := []byte("\x1b[2J\x1b[HComposer 2.5\nThinking 2k tokens\n")
	a.appendPTYOutput(frame1)
	a.appendPTYOutput(frame2)
	a.replayVTermLocked()

	got := a.vterm.GetPlainContent()
	if strings.Count(got, "Composer") != 1 {
		t.Fatalf("expected one Composer header after replay, got:\n%q", got)
	}
	if strings.Contains(got, "1k") {
		t.Fatalf("stale thinking line should not remain after full redraw:\n%q", got)
	}
}

func TestCursorReplayVTerm_carriageReturnUpdate(t *testing.T) {
	a := &CursorAgent{
		vterm: vterm.New(80, 12),
	}
	a.appendPTYOutput([]byte("Thinking 4.34k tokens\r"))
	a.appendPTYOutput([]byte("Thinking 5.00k tokens"))
	a.replayVTermLocked()

	got := a.vterm.GetPlainContent()
	if strings.Count(got, "Thinking") != 1 {
		t.Fatalf("expected one thinking line, got:\n%q", got)
	}
}
