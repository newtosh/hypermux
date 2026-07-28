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

func TestCursorAgentThinkingRedrawNoStack(t *testing.T) {
	if _, err := exec.LookPath("cursor-agent"); err != nil {
		t.Skip("cursor-agent not on PATH")
	}

	wd := t.TempDir()
	grant, err := grantCursorWorkspaceTrust(wd)
	if err != nil {
		t.Fatal(err)
	}
	defer grant.runCleanup()

	cmd := exec.Command("cursor-agent")
	cmd.Dir = wd
	cmd.Env = append(os.Environ(), "TERM=xterm-256color")
	ptmx, err := pty.Start(cmd)
	if err != nil {
		t.Fatal(err)
	}
	defer ptmx.Close()
	defer func() { _ = cmd.Process.Kill() }()

	em := vterm.New(80, 22)
	agent := &CursorAgent{
		vterm: em,
	}
	buf := make([]byte, 4096)
	done := make(chan struct{})
	go func() {
		defer close(done)
		for {
			_ = ptmx.SetReadDeadline(time.Now().Add(300 * time.Millisecond))
			n, err := ptmx.Read(buf)
			_ = ptmx.SetReadDeadline(time.Time{})
			if n > 0 {
				agent.vtermMu.Lock()
				agent.appendPTYOutput(buf[:n])
				agent.vtermMu.Unlock()
			}
			if err != nil {
				return
			}
		}
	}()

	waitReady := func() {
		deadline := time.Now().Add(30 * time.Second)
		for time.Now().Before(deadline) {
			plain := agent.plainScreen()
			if strings.Contains(plain, "Workspace Trust Required") {
				_, _ = ptmx.Write([]byte("a\r"))
				time.Sleep(1 * time.Second)
				continue
			}
			if strings.Contains(plain, "Composer") || strings.Contains(plain, "Plan, search") {
				return
			}
			time.Sleep(200 * time.Millisecond)
		}
		t.Fatalf("cursor-agent not ready, screen:\n%s", agent.plainScreen())
	}
	waitReady()

	send := func(s string) {
		_, _ = ptmx.Write([]byte("\x1b[I"))
		_, _ = ptmx.Write([]byte(s + "\r"))
		time.Sleep(10 * time.Second)
	}
	send("describe the project")
	afterFirst := agent.plainScreen()
	send("explain")

	plain := agent.plainScreen()
	lines := strings.Split(plain, "\n")
	arrowPrompts := 0
	merged := false
	for _, line := range lines {
		if strings.Contains(line, "→") {
			arrowPrompts++
		}
		if strings.Contains(line, "describe the project") && strings.Contains(line, "explain") {
			merged = true
		}
	}
	composerCount := strings.Count(plain, "Composer 2.5")
	composerAfterFirst := strings.Count(afterFirst, "Composer 2.5")
	thinkingCount := strings.Count(plain, "Thinking")
	greppingCount := strings.Count(plain, "Grepping")

	t.Logf("arrow prompts=%d composer=%d (after first=%d) thinking=%d grepping=%d merged=%v",
		arrowPrompts, composerCount, composerAfterFirst, thinkingCount, greppingCount, merged)
	t.Logf("screen tail:\n%s", plain[max(0, len(plain)-800):])

	if merged {
		t.Fatal("prompts merged on one line")
	}
	if composerCount > 2 {
		t.Fatalf("stacked Composer headers (%d)", composerCount)
	}
	if thinkingCount+greppingCount > 2 {
		t.Fatalf("stacked status lines (thinking=%d grepping=%d)", thinkingCount, greppingCount)
	}

	_ = cmd.Process.Kill()
	<-done
}

func max(a, b int) int {
	if a > b {
		return a
	}
	return b
}
