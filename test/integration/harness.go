//go:build integration

package integration_test

import (
	"fmt"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/newtosh/hypermux/internal/agent"
	"github.com/newtosh/tuile/testkit"
)

const (
	agentStartupTimeout = 90 * time.Second
	explainTimeout      = 90 * time.Second
	pairCooldown        = 3 * time.Second
)

var explainReplyKeywords = []string{
	"parallel", "simultaneous", "concurrent", "workflow", "productivity", "compare", "context",
}

type hypermuxSession struct {
	srv         *testkit.Server
	sess        *testkit.Session
	proj        string
	binary      string
	hypermuxDir string
}

func newHypermuxSession(t *testing.T) *hypermuxSession {
	t.Helper()
	binary := hypermuxBinary(t)
	hypermuxDir := filepath.Dir(binary)
	srv := testkit.NewServer(t)
	proj := t.TempDir()

	return &hypermuxSession{
		srv:         srv,
		sess:        srv.NewSession(t, hypermuxDir),
		proj:        proj,
		binary:      binary,
		hypermuxDir: hypermuxDir,
	}
}

func (h *hypermuxSession) spawn(t *testing.T) {
	t.Helper()
	h.sess.WaitForShell(t)
	spawn := fmt.Sprintf("./hypermux -d %s\n", h.proj)
	h.sess.Input(t, spawn)
	h.sess.WaitContainsTimeout(t, "Ask anything", 30*time.Second)
}

func (h *hypermuxSession) runCommand(t *testing.T, cmd string) {
	t.Helper()
	h.sess.Input(t, ":")
	time.Sleep(200 * time.Millisecond)
	h.sess.Input(t, cmd)
	time.Sleep(200 * time.Millisecond)
	h.sess.Input(t, "\n")
	time.Sleep(500 * time.Millisecond)
	h.ensureGlobalPromptFocused(t)
}

func (h *hypermuxSession) ensureGlobalPromptFocused(t *testing.T) {
	t.Helper()
	screen := h.sess.PlainScreen(t, 40)
	if strings.Contains(screen, "Ask anything") {
		return
	}
	h.sess.Input(t, "\x1b")
	time.Sleep(400 * time.Millisecond)
	screen = h.sess.PlainScreen(t, 40)
	if strings.Contains(screen, "▌C▐") && strings.Contains(screen, ":help") {
		h.sess.Input(t, "\x1b")
		time.Sleep(400 * time.Millisecond)
	}
	h.sess.WaitContainsTimeout(t, "Ask anything", 15*time.Second)
}

func (h *hypermuxSession) startDualAgents(t *testing.T, a, b agentSpec) {
	t.Helper()
	h.runCommand(t, fmt.Sprintf("start %s %s", a.startName, b.startName))
	h.sess.WaitContainsTimeout(t, "Agents: 2/2", agentStartupTimeout)
	h.assertNoFatalAgentErrors(t, "after agent startup")
}

func (h *hypermuxSession) ensureTrustCleared(t *testing.T) {
	t.Helper()
	screen := h.sess.PlainScreen(t, 40)
	if !trustStillBlocking(screen) {
		return
	}
	deadline := time.Now().Add(45 * time.Second)
	for time.Now().Before(deadline) {
		screen = h.sess.PlainScreen(t, 40)
		if !trustStillBlocking(screen) {
			time.Sleep(2 * time.Second)
			if !trustStillBlocking(h.sess.PlainScreen(t, 40)) {
				return
			}
		}
		h.runCommand(t, "trust")
		time.Sleep(5 * time.Second)
	}
	screen = h.sess.PlainScreen(t, 40)
	if trustStillBlocking(screen) {
		if screenIndicatesQuotaOrAuthBlock(screen) {
			t.Skip("trust blocked by agent quota/auth state")
		}
		t.Fatalf("trust prompt still visible after :trust:\n%s", screen[:min(600, len(screen))])
	}
}

// trustStillBlocking reports whether a live trust dialog is blocking agents.
// When both panes show Running, only the viewport tail is checked so scrollback
// remnants from an already-accepted dialog do not false-positive.
func trustStillBlocking(screen string) bool {
	if agentPaneRunningCount(screen) >= 2 {
		return agent.TrustPromptVisible(trustViewportTail(screen))
	}
	return agent.TrustPromptVisible(screen)
}

func agentPaneRunningCount(screen string) int {
	count := 0
	for _, line := range strings.Split(screen, "\n") {
		if strings.Contains(line, "Running") && strings.Contains(line, "▌") {
			count++
		}
	}
	return count
}

func trustViewportTail(screen string) string {
	lines := strings.Split(screen, "\n")
	start := 0
	if len(lines) > 18 {
		start = len(lines) - 18
	}
	return strings.Join(lines[start:], "\n")
}

func (h *hypermuxSession) waitForAgentsReady(t *testing.T) {
	t.Helper()
	h.sess.WaitContainsTimeout(t, "Running", 60*time.Second)
	time.Sleep(5 * time.Second)
	screen := strings.ToLower(h.sess.PlainScreen(t, 40))
	if strings.Contains(screen, "context limit reached") {
		t.Skip("agent context/quota limit reached before explain prompt")
	}
	if screenIndicatesQuotaOrAuthBlock(screen) {
		t.Skip("agent quota/auth block before explain prompt")
	}
	// Cycle agent CLIs toward auto mode; :tab refocuses global prompt after each command.
	for pass := 0; pass < 4; pass++ {
		screen := strings.ToLower(h.sess.PlainScreen(t, 40))
		if strings.Contains(screen, "auto mode") || strings.Contains(screen, "autonomous") {
			break
		}
		if !strings.Contains(screen, "manual mode") && pass >= 2 {
			break
		}
		h.runCommand(t, "tab all")
		time.Sleep(1500 * time.Millisecond)
	}
}

func (h *hypermuxSession) broadcastPrompt(t *testing.T, prompt string) {
	t.Helper()
	h.ensureGlobalPromptFocused(t)
	h.sess.Input(t, prompt+"\n")
}

func (h *hypermuxSession) waitForExplainReply(t *testing.T, timeout time.Duration) {
	t.Helper()
	baseline := strings.ToLower(h.sess.PlainScreen(t, 40))
	baselineMatches := countKeywordMatches(baseline)
	deadline := time.Now().Add(timeout)
	minReplyAt := time.Now().Add(8 * time.Second)
	for time.Now().Before(deadline) {
		screen := strings.ToLower(h.sess.PlainScreen(t, 40))
		matches := countKeywordMatches(screen)
		if time.Now().After(minReplyAt) &&
			len(screen) > len(baseline)+80 &&
			matches >= baselineMatches+2 {
			return
		}
		time.Sleep(3 * time.Second)
	}
	screen := h.sess.PlainScreen(t, 40)
	if strings.Contains(strings.ToLower(screen), "manual mode") {
		t.Skip("agents in manual mode — explain prompt needs auto mode or quota headroom")
	}
	if screenIndicatesQuotaOrAuthBlock(screen) {
		t.Skip("agent quota/auth block during explain prompt (timeout)")
	}
	t.Fatalf("timed out waiting for explain reply (want 2+ new keywords from %v)\n%s",
		explainReplyKeywords, screen[:min(1200, len(screen))])
}

func countKeywordMatches(screen string) int {
	matches := 0
	for _, kw := range explainReplyKeywords {
		if strings.Contains(screen, kw) {
			matches++
		}
	}
	return matches
}

func screenIndicatesQuotaOrAuthBlock(text string) bool {
	lower := strings.ToLower(text)
	blocks := []string{
		"quota exceeded",
		"rate limit exceeded",
		"rate-limit exceeded",
		"usage limit exceeded",
		"you've exceeded your",
		"you have exceeded your",
		"exceeded your limit",
		"exceeded the limit",
		"out of credits",
		"too many requests",
		"context limit reached",
		"error 429",
		"http 429",
	}
	for _, b := range blocks {
		if strings.Contains(lower, b) {
			return true
		}
	}
	return false
}

func (h *hypermuxSession) assertNoFatalAgentErrors(t *testing.T, phase string) {
	t.Helper()
	screen := h.sess.PlainScreen(t, 40)
	if phase != "after explain prompt" && screenIndicatesQuotaOrAuthBlock(screen) {
		t.Skipf("agent quota/auth block %s", phase)
	}
	if strings.Contains(screen, "input/output error") {
		t.Fatalf("PTY I/O error %s:\n%s", phase, screen[:min(600, len(screen))])
	}
	if strings.Contains(screen, "Error (") {
		t.Fatalf("agent error state %s:\n%s", phase, screen[:min(600, len(screen))])
	}
}

func screenHasPaneBorders(text string, titles ...string) bool {
	found := 0
	lines := strings.Split(text, "\n")
	for _, title := range titles {
		for _, line := range lines {
			if strings.Contains(line, title) && strings.ContainsAny(line, "│╭╮╰╯") {
				found++
				break
			}
		}
	}
	return found >= len(titles)
}

func runDualAgentTrustE2E(t *testing.T, a, b agentSpec) {
	t.Helper()
	if !a.available(t) || !b.available(t) {
		t.Skipf("agents not available: %s, %s", a.startName, b.startName)
	}

	h := newHypermuxSession(t)
	h.spawn(t)
	h.startDualAgents(t, a, b)
	h.ensureTrustCleared(t)
	h.assertNoFatalAgentErrors(t, "after trust")

	// Let any mistaken PTY trust injection show up in the Cursor follow-ups list.
	time.Sleep(3 * time.Second)
	screen := h.sess.PlainScreen(t, 40)
	if a.startName == "cursor" || b.startName == "cursor" {
		assertNoCursorKeySpam(t, screen)
	}

	if !strings.Contains(screen, "Agents: 2/2") {
		t.Fatalf("expected Agents: 2/2, got:\n%s", screen[:min(400, len(screen))])
	}
	if !screenHasPaneBorders(screen, a.paneTitle, b.paneTitle) {
		t.Fatalf("dual-pane borders missing for %s + %s:\n%s", a.startName, b.startName, screen[:min(600, len(screen))])
	}
}

// assertNoCursorKeySpam fails when repeated lone "a" lines appear — a symptom of
// PTY trust accept injecting "a" into Cursor's follow-up UI.
func assertNoCursorKeySpam(t *testing.T, screen string) {
	t.Helper()
	spam := 0
	for _, line := range strings.Split(screen, "\n") {
		trimmed := strings.TrimSpace(line)
		if trimmed == "○ a" || trimmed == "a" {
			spam++
		}
	}
	if spam >= 3 {
		t.Fatalf("cursor pane has repeated 'a' key spam (%d lines); PTY trust may still be firing:\n%s",
			spam, screen[:min(800, len(screen))])
	}
}

func runDualAgentExplainE2E(t *testing.T, a, b agentSpec) {
	t.Helper()
	if !a.available(t) || !b.available(t) {
		t.Skipf("agents not available: %s, %s", a.startName, b.startName)
	}

	h := newHypermuxSession(t)
	h.spawn(t)
	h.startDualAgents(t, a, b)
	h.ensureTrustCleared(t)
	h.assertNoFatalAgentErrors(t, "after trust")

	screen := h.sess.PlainScreen(t, 40)
	if !strings.Contains(screen, "Agents: 2/2") {
		t.Fatalf("expected Agents: 2/2, got:\n%s", screen[:min(400, len(screen))])
	}

	prompt := "In one short sentence, explain why running two AI agent CLIs side by side in split panes is useful."
	h.waitForAgentsReady(t)
	h.broadcastPrompt(t, prompt)
	h.waitForExplainReply(t, explainTimeout)
	h.assertNoFatalAgentErrors(t, "after explain prompt")
}
