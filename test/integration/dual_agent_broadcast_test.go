//go:build integration

package integration_test

import (
	"fmt"
	"strings"
	"testing"
	"time"
)

// TestHypermuxDualAgentBroadcastPrompts verifies linked global prompts reach both panes.
func TestHypermuxDualAgentBroadcastPrompts(t *testing.T) {
	requireAgentsOnPATH(t, "claude", "cursor")

	h := newHypermuxSession(t)
	h.spawn(t)
	h.startDualAgents(t, agentSpec{startName: "claude", paneTitle: "Claude Code"}, agentSpec{startName: "cursor", paneTitle: "Cursor Agent"})
	h.ensureTrustCleared(t)
	h.assertNoFatalAgentErrors(t, "after trust")
	h.waitForAgentsReady(t)

	h.broadcastPrompt(t, "describe the project")
	time.Sleep(15 * time.Second)
	h.broadcastPrompt(t, "test")
	time.Sleep(15 * time.Second)

	screen := strings.ToLower(h.sess.PlainScreen(t, 40))
	if !strings.Contains(screen, "describe") {
		t.Fatalf("first prompt not reflected on screen:\n%s", screen[:min(800, len(screen))])
	}
	if !strings.Contains(screen, "test") {
		t.Fatalf("second prompt not reflected on screen:\n%s", screen[:min(800, len(screen))])
	}
	if strings.Contains(screen, "projecttest") || strings.Contains(screen, "describe the projecttest") {
		t.Fatalf("cursor composer concatenated prompts:\n%s", screen[:min(1000, len(screen))])
	}
	fmt.Printf("broadcast screen tail: %s\n", screen[max(0, len(screen)-400):])
}

func max(a, b int) int {
	if a > b {
		return a
	}
	return b
}
