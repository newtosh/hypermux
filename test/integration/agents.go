//go:build integration

package integration_test

import (
	"os"
	"os/exec"
	"strings"
	"testing"
)

// agentSpec describes a HyperMux :start agent name and expected pane title.
type agentSpec struct {
	startName string
	paneTitle string
}

var allAgentSpecs = []agentSpec{
	{startName: "claude", paneTitle: "Claude Code"},
	{startName: "copilot", paneTitle: "GitHub Copilot CLI"},
	{startName: "codex", paneTitle: "OpenAI Codex"},
	{startName: "cursor", paneTitle: "Cursor Agent"},
}

func (a agentSpec) available(t *testing.T) bool {
	t.Helper()
	switch a.startName {
	case "cursor":
		if _, err := exec.LookPath("cursor-agent"); err == nil {
			return true
		}
		path, err := exec.LookPath("agent")
		if err != nil {
			return false
		}
		return strings.Contains(path, "cursor-agent") || strings.Contains(path, "Cursor")
	default:
		_, err := exec.LookPath(a.startName)
		return err == nil
	}
}

func availableAgentPairs(t *testing.T) [][2]agentSpec {
	t.Helper()
	var available []agentSpec
	for _, spec := range allAgentSpecs {
		if spec.available(t) {
			available = append(available, spec)
		}
	}
	if len(available) < 2 {
		t.Skip("need at least two agent CLIs on PATH for dual-agent e2e")
	}

	filter := os.Getenv("HYPERMUX_E2E_AGENTS") // optional: "claude,copilot"
	var pairs [][2]agentSpec
	for i := 0; i < len(available); i++ {
		for j := i + 1; j < len(available); j++ {
			a, b := available[i], available[j]
			if filter != "" && !pairMatchesFilter(filter, a.startName, b.startName) {
				continue
			}
			pairs = append(pairs, [2]agentSpec{a, b})
		}
	}
	if len(pairs) == 0 {
		t.Skip("no agent pairs matched HYPERMUX_E2E_AGENTS filter")
	}
	return pairs
}

func pairMatchesFilter(filter, a, b string) bool {
	parts := strings.Split(filter, ",")
	want := map[string]bool{}
	for _, p := range parts {
		p = strings.TrimSpace(p)
		if p != "" {
			want[p] = true
		}
	}
	return want[a] && want[b]
}
