//go:build integration

package integration_test

import (
	"fmt"
	"os"
	"testing"
	"time"
)

// TestHypermuxDualAgentTrustPermutations runs side-by-side dual-agent trust + border
// checks for every available CLI pair on PATH.
//
//	HYPERMUX_E2E_AGENTS=claude,copilot go test -tags=integration ./test/integration/... -run TrustPermutations -v
func TestHypermuxDualAgentTrustPermutations(t *testing.T) {
	pairs := availableAgentPairs(t)
	for i, pair := range pairs {
		pair := pair
		name := fmt.Sprintf("%s_%s", pair[0].startName, pair[1].startName)
		t.Run(name, func(t *testing.T) {
			if i > 0 {
				time.Sleep(pairCooldown)
			}
			runDualAgentTrustE2E(t, pair[0], pair[1])
		})
	}
}

// TestHypermuxDualAgentExplainPermutations broadcasts a global explain prompt after trust.
// Skips when agents are quota-blocked or stuck in manual mode. Not run in CI (no agent CLIs).
//
//	go test -tags=integration ./test/integration/... -run ExplainPermutations -timeout 45m -v
func TestHypermuxDualAgentExplainPermutations(t *testing.T) {
	if testing.Short() {
		t.Skip("skipping dual-agent explain e2e in short mode")
	}
	if os.Getenv("HYPERMUX_CI") == "1" {
		t.Skip("explain permutations are local-only (quota/manual mode); use integration-agents workflow")
	}

	pairs := availableAgentPairs(t)
	for i, pair := range pairs {
		pair := pair
		name := fmt.Sprintf("%s_%s", pair[0].startName, pair[1].startName)
		t.Run(name, func(t *testing.T) {
			if i > 0 {
				time.Sleep(pairCooldown)
			}
			runDualAgentExplainE2E(t, pair[0], pair[1])
		})
	}
}
