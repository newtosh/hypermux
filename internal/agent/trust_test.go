package agent

import (
	"os"
	"testing"
	"time"
)

func TestTrustPromptVisible(t *testing.T) {
	cases := []struct {
		screen string
		want   bool
	}{
		{"Workspace Trust Required\n[a] Trust this workspace", true},
		{"Quick safety check before you begin", true},
		{"Welcome to Claude Code", false},
		{"follow-ups\n○ a\n○ a\n→ add a follow-up", false},
		{"scrollback\nWorkspace Trust Required", true},
	}
	for _, tc := range cases {
		if got := TrustPromptVisible(tc.screen); got != tc.want {
			t.Fatalf("TrustPromptVisible(%q) = %v, want %v", tc.screen, got, tc.want)
		}
	}
}

func TestTrustAcceptSequence_workspaceTrust(t *testing.T) {
	seq := TrustAcceptSequence("Workspace Trust Required\n[a] Trust this workspace")
	if string(seq) != "a\r" {
		t.Fatalf("got %q, want %q", seq, "a\r")
	}
}

func TestTrustReset_preservesAutoTrust(t *testing.T) {
	var mixin trustEphemeralMixin
	mixin.setAutoTrust(true)
	mixin.setTrustGrant(&workspaceTrustGrant{})

	mixin.reset()

	if !mixin.autoTrustEnabled() {
		t.Fatal("reset() must preserve autoTrustOn set before Start()")
	}
	if mixin.skipPTYTrust() {
		t.Fatal("reset() must clear trust grant so prepareWorkspaceTrust can re-run")
	}
}

func TestMaybeScheduleAccept_skipsWhenGrantPrepared(t *testing.T) {
	var mixin trustEphemeralMixin
	mixin.setAutoTrust(true)
	mixin.setTrustGrant(&workspaceTrustGrant{})

	if !mixin.skipPTYTrust() {
		t.Fatal("expected PTY trust skipped after grant")
	}

	r, w, err := os.Pipe()
	if err != nil {
		t.Fatal(err)
	}
	defer r.Close()
	defer w.Close()

	mixin.maybeScheduleAccept(w, func() bool { return true }, func() string {
		return "Workspace Trust Required\n[a] Trust this workspace"
	})

	buf := make([]byte, 16)
	_ = r.SetReadDeadline(time.Now().Add(50 * time.Millisecond))
	n, _ := r.Read(buf)
	if n > 0 {
		t.Fatalf("PTY trust should be skipped, wrote %q", buf[:n])
	}
}
