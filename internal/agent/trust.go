package agent

import (
	"os"
	"strings"
	"sync"
	"time"
)

// EphemeralTrustConfigurer enables automatic trust acceptance for ephemeral workspaces.
type EphemeralTrustConfigurer interface {
	SetAutoTrustEphemeral(enabled bool)
}

// TrustPromptAcceptor accepts folder/workspace trust prompts on demand (:trust).
type TrustPromptAcceptor interface {
	AcceptTrustPrompt()
}

// TrustPromptVisible reports whether the live screen shows a known trust dialog.
// Keep patterns specific — loose matches like "[a] trust" false-positive on agent UIs.
func TrustPromptVisible(output string) bool {
	lower := strings.ToLower(output)
	return strings.Contains(lower, "workspace trust required") ||
		strings.Contains(lower, "trust this folder") ||
		strings.Contains(lower, "confirm folder trust") ||
		strings.Contains(lower, "quick safety check") ||
		strings.Contains(lower, "yes, i trust this folder") ||
		strings.Contains(lower, "do you trust the files") ||
		strings.Contains(lower, "[a] trust this workspace")
}

// TrustAcceptSequence returns PTY input that accepts the default trust option.
func TrustAcceptSequence(output string) []byte {
	lower := strings.ToLower(output)
	if strings.Contains(lower, "workspace trust required") ||
		strings.Contains(lower, "[a] trust this workspace") {
		return []byte("a\r")
	}
	return []byte("\r")
}

func writeTrustAccept(pty *os.File, output string) {
	if pty == nil {
		return
	}
	_, _ = pty.Write(TrustAcceptSequence(output))
}

type trustEphemeralMixin struct {
	autoTrustOn  bool
	trustHandled bool
	autoRunning  bool
	trustGrant   *workspaceTrustGrant
	mu           sync.Mutex
}

func (t *trustEphemeralMixin) reset() {
	t.mu.Lock()
	autoTrust := t.autoTrustOn
	if t.trustGrant != nil {
		t.trustGrant.runCleanup()
		t.trustGrant = nil
	}
	t.autoTrustOn = autoTrust
	t.trustHandled = false
	t.autoRunning = false
	t.mu.Unlock()
}

func (t *trustEphemeralMixin) wasHandled() bool {
	t.mu.Lock()
	defer t.mu.Unlock()
	return t.trustHandled
}

func (t *trustEphemeralMixin) setAutoTrust(enabled bool) {
	t.mu.Lock()
	t.autoTrustOn = enabled
	t.mu.Unlock()
}

func (t *trustEphemeralMixin) autoTrustEnabled() bool {
	t.mu.Lock()
	defer t.mu.Unlock()
	return t.autoTrustOn
}

func (t *trustEphemeralMixin) setTrustGrant(grant *workspaceTrustGrant) {
	t.mu.Lock()
	defer t.mu.Unlock()
	if t.trustGrant != nil {
		t.trustGrant.runCleanup()
	}
	t.trustGrant = grant
	if grant != nil {
		// CLI-documented trust was granted before launch; do not PTY-inject keys.
		t.trustHandled = true
	}
}

func (t *trustEphemeralMixin) stopTrustGrant() {
	t.mu.Lock()
	if t.trustGrant != nil {
		t.trustGrant.runCleanup()
		t.trustGrant = nil
	}
	t.mu.Unlock()
}

func (t *trustEphemeralMixin) skipPTYTrust() bool {
	t.mu.Lock()
	defer t.mu.Unlock()
	return t.trustHandled || t.trustGrant != nil
}

// maybeScheduleAccept is a PTY fallback when CLI trust prep did not run.
// Only inspects the live screen frame — never scrollback/output buffers.
func (t *trustEphemeralMixin) maybeScheduleAccept(
	pty *os.File,
	isRunning func() bool,
	liveScreen func() string,
) {
	if !t.autoTrustEnabled() || t.skipPTYTrust() || !TrustPromptVisible(liveScreen()) {
		return
	}

	t.mu.Lock()
	if t.autoRunning {
		t.mu.Unlock()
		return
	}
	t.autoRunning = true
	t.mu.Unlock()

	go func() {
		defer func() {
			t.mu.Lock()
			t.autoRunning = false
			t.mu.Unlock()
		}()
		t.acceptLoop(pty, isRunning, liveScreen, 1)
	}()
}

// forceAccept is the manual :trust path — single live-screen check, limited retries.
func (t *trustEphemeralMixin) forceAccept(
	pty *os.File,
	isRunning func() bool,
	liveScreen func() string,
) {
	go t.acceptLoop(pty, isRunning, liveScreen, 3)
}

func (t *trustEphemeralMixin) acceptLoop(
	pty *os.File,
	isRunning func() bool,
	liveScreen func() string,
	maxPasses int,
) {
	for pass := 0; pass < maxPasses; pass++ {
		if !isRunning() || pty == nil {
			return
		}
		if pass > 0 {
			time.Sleep(400 * time.Millisecond)
		}
		out := liveScreen()
		if !TrustPromptVisible(out) {
			t.mu.Lock()
			t.trustHandled = true
			t.mu.Unlock()
			return
		}
		writeTrustAccept(pty, out)
	}
}
