package agent

import (
	"os"
	"path/filepath"
	"testing"
)

func TestCursorProjectKey(t *testing.T) {
	got := cursorProjectKey("/tmp/hypermux-Cursor Agent-123")
	want := "tmp-hypermux-Cursor-Agent-123"
	if got != want {
		t.Fatalf("cursorProjectKey = %q, want %q", got, want)
	}
}

func TestGrantCursorWorkspaceTrust(t *testing.T) {
	dir := t.TempDir()
	grant, err := grantCursorWorkspaceTrust(dir)
	if err != nil {
		t.Fatal(err)
	}
	defer grant.runCleanup()

	home, err := os.UserHomeDir()
	if err != nil {
		t.Fatal(err)
	}
	trustFile := filepath.Join(home, ".cursor", "projects", cursorProjectKey(dir), ".workspace-trusted")
	if _, err := os.Stat(trustFile); err != nil {
		t.Fatalf("expected trust marker at %s: %v", trustFile, err)
	}
}

func TestGrantCopilotWorkspaceTrust(t *testing.T) {
	dir := t.TempDir()
	home, grant, err := grantCopilotWorkspaceTrust(dir)
	if err != nil {
		t.Fatal(err)
	}
	defer grant.runCleanup()

	cfgPath := filepath.Join(home, "config.json")
	if _, err := os.Stat(cfgPath); err != nil {
		t.Fatalf("missing copilot config: %v", err)
	}
}
