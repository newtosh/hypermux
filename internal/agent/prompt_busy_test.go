package agent

import "testing"

func TestBusyForPrompt_trustDialog(t *testing.T) {
	if !BusyForPrompt("Workspace Trust Required\n[a] Trust this workspace") {
		t.Fatal("expected busy when trust visible")
	}
}

func TestBusyForPrompt_thinking(t *testing.T) {
	if !BusyForPrompt("Composer 2.5\nThinking 4k tokens") {
		t.Fatal("expected busy when thinking")
	}
}

func TestBusyForPrompt_readyComposer(t *testing.T) {
	if BusyForPrompt("Composer 2.5\nPlan, search, build anything") {
		t.Fatal("composer ready should not be busy")
	}
}

func TestParseModeHint(t *testing.T) {
	if got := ParseModeHint("Plan mode enabled"); got != "plan" {
		t.Fatalf("got %q", got)
	}
}
