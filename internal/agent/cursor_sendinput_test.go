package agent

import (
	"os"
	"os/exec"
	"strings"
	"testing"
	"time"

	"github.com/creack/pty"
	"github.com/newtosh/hypermux/pkg/vterm"
)

func startCursorPTYTest(t *testing.T) (*exec.Cmd, *os.File, *vterm.Emulator) {
	t.Helper()
	wd := t.TempDir()
	grant, err := grantCursorWorkspaceTrust(wd)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(grant.runCleanup)

	cmd := exec.Command("cursor-agent")
	cmd.Dir = wd
	cmd.Env = append(os.Environ(), "TERM=xterm-256color")
	ptmx, err := pty.Start(cmd)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		_ = cmd.Process.Kill()
		_ = ptmx.Close()
	})

	em := vterm.New(100, 30)
	go pumpPTYToVTerm(ptmx, em)
	return cmd, ptmx, em
}

func pumpPTYToVTerm(ptmx *os.File, em *vterm.Emulator) {
	buf := make([]byte, 4096)
	for {
		_ = ptmx.SetReadDeadline(time.Now().Add(300 * time.Millisecond))
		n, err := ptmx.Read(buf)
		_ = ptmx.SetReadDeadline(time.Time{})
		if n > 0 {
			_ = em.Write(stripAgentSequences(buf[:n]))
		}
		if err != nil {
			return
		}
	}
}

func waitComposerVTerm(t *testing.T, em *vterm.Emulator) {
	t.Helper()
	deadline := time.Now().Add(30 * time.Second)
	for time.Now().Before(deadline) {
		p := strings.ToLower(em.GetPlainContent())
		if strings.Contains(p, "composer") || strings.Contains(p, "plan, search") {
			return
		}
		time.Sleep(200 * time.Millisecond)
	}
	t.Fatalf("composer not ready:\n%s", em.GetPlainContent())
}

func submitCursorPrompt(t *testing.T, ptmx *os.File, text string) {
	t.Helper()
	_, _ = ptmx.Write([]byte("\x1b[I"))
	time.Sleep(75 * time.Millisecond)
	_, _ = ptmx.Write([]byte("\x01\x0b"))
	time.Sleep(50 * time.Millisecond)
	_, _ = ptmx.Write([]byte(text))
	time.Sleep(50 * time.Millisecond)
	_, _ = ptmx.Write([]byte("\r"))
}

func TestCursorComposerClearSequence(t *testing.T) {
	if _, err := exec.LookPath("cursor-agent"); err != nil {
		t.Skip("cursor-agent not on PATH")
	}

	_, ptmx, em := startCursorPTYTest(t)
	waitComposerVTerm(t, em)

	submitCursorPrompt(t, ptmx, "describe this project")
	time.Sleep(10 * time.Second)
	submitCursorPrompt(t, ptmx, "test")
	time.Sleep(10 * time.Second)

	plain := strings.ToLower(em.GetPlainContent())
	if strings.Contains(plain, "projecttest") || strings.Contains(plain, "describe this projecttest") {
		t.Fatalf("prompts concatenated in composer:\n%s", em.GetPlainContent())
	}
}
