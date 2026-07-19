//go:build integration

package integration_test

import (
	"context"
	"fmt"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/chromedp/chromedp"
	"github.com/jonn/hypermux/internal/version"
	"github.com/newtosh/tuile/testkit"
)

func TestHypermuxBrowserMatchesPlainScreen(t *testing.T) {
	binary := hypermuxBinary(t)
	hypermuxDir := filepath.Dir(binary)
	versionMarker := "HyperMux " + version.Version

	srv := testkit.NewServer(t)
	proj := t.TempDir()
	sess := srv.NewSession(t, hypermuxDir)

	sess.WaitForShell(t)
	spawn := fmt.Sprintf("HYPERMUX_TEST=1 %s -d %s\n", binary, proj)
	sess.Input(t, spawn)
	sess.WaitContainsTimeout(t, "HyperMux", 30*time.Second)

	apiText := sess.PlainScreen(t, 36)
	if !strings.Contains(apiText, versionMarker) && !strings.Contains(apiText, "HYPERMUX "+version.Version) {
		t.Fatalf("API screen missing version header: %q", apiText[:min(200, len(apiText))])
	}
	apiLines := normalizeScreenLines(apiText)
	if len(apiLines) != 36 {
		t.Fatalf("api line count = %d, want 36", len(apiLines))
	}

	ctx, cancel := chromedp.NewContext(context.Background())
	defer cancel()
	ctx, cancel = context.WithTimeout(ctx, 45*time.Second)
	defer cancel()

	viewURL := sess.ViewURL()
	var browserText string
	var fitsInViewport bool
	err := chromedp.Run(ctx,
		chromedp.Navigate(sess.ServerURL()+"/view"),
		chromedp.Evaluate(`localStorage.setItem('tuile_webgl', '0');`, nil),
		chromedp.EmulateViewport(1440, 900),
		chromedp.Navigate(viewURL),
		chromedp.WaitVisible(".xterm-rows", chromedp.ByQuery),
		chromedp.Sleep(3*time.Second),
		chromedp.Evaluate(`document.querySelector('.xterm-rows')?.innerText ?? ''`, &browserText),
		chromedp.Evaluate(`(() => {
			const wrap = document.getElementById('terminal-wrap');
			const term = document.querySelector('.xterm');
			if (!wrap || !term) return false;
			const wr = wrap.getBoundingClientRect();
			const tr = term.getBoundingClientRect();
			return tr.right <= wr.right + 2 && tr.bottom <= wr.bottom + 2;
		})()`, &fitsInViewport),
	)
	if err != nil {
		t.Skipf("browser automation unavailable: %v", err)
	}

	for _, marker := range []string{versionMarker, "HYPERMUX " + version.Version, "Ask anything", "Terminal multiplexer"} {
		if !strings.Contains(browserText, marker) {
			t.Fatalf("browser missing %q", marker)
		}
	}

	browserLines := normalizeScreenLines(browserText)
	if len(browserLines) != 36 {
		t.Fatalf("browser line count = %d, want 36", len(browserLines))
	}
	if apiLines[0] != browserLines[0] {
		t.Fatalf("title line mismatch\napi: %q\nbrowser: %q", apiLines[0], browserLines[0])
	}
	for _, marker := range []string{"HYPERMUX " + version.Version, "Terminal multiplexer", "Ask anything"} {
		apiHas := false
		browserHas := false
		for _, line := range apiLines {
			if strings.Contains(line, marker) {
				apiHas = true
				break
			}
		}
		for _, line := range browserLines {
			if strings.Contains(line, marker) {
				browserHas = true
				break
			}
		}
		if !apiHas || !browserHas {
			t.Fatalf("marker %q missing (api=%v browser=%v)", marker, apiHas, browserHas)
		}
	}
	if !fitsInViewport {
		t.Fatal("terminal grid overflows observe viewport (right/bottom border clipped)")
	}
}

func TestHypermuxDualAgentTrustAndBorders(t *testing.T) {
	requireAgentsOnPATH(t, "claude", "copilot")

	h := newHypermuxSession(t)
	h.spawn(t)
	h.startDualAgents(t, agentSpec{startName: "claude", paneTitle: "Claude Code"}, agentSpec{startName: "copilot", paneTitle: "GitHub Copilot CLI"})
	h.ensureTrustCleared(t)

	apiText := h.sess.PlainScreen(t, 36)
	if strings.Contains(strings.ToLower(apiText), "trust this folder") {
		t.Fatalf("trust prompt still visible after :trust:\n%s", apiText[:min(600, len(apiText))])
	}
	if !strings.Contains(apiText, "Agents: 2/2") {
		t.Fatalf("expected Agents: 2/2, got:\n%s", apiText[:min(400, len(apiText))])
	}
	if !screenHasPaneBorders(apiText, "Claude Code", "GitHub Copilot CLI") {
		t.Fatalf("dual-pane borders missing box-drawing chars:\n%s", apiText[:min(600, len(apiText))])
	}
	h.assertNoFatalAgentErrors(t, "final")

	ctx, cancel := chromedp.NewContext(context.Background())
	defer cancel()
	ctx, cancel = context.WithTimeout(ctx, 60*time.Second)
	defer cancel()

	viewURL := h.sess.ViewURL()
	var browserText string
	err := chromedp.Run(ctx,
		chromedp.Navigate(h.sess.ServerURL()+"/view"),
		chromedp.Evaluate(`localStorage.setItem('tuile_webgl', '0');`, nil),
		chromedp.EmulateViewport(1440, 900),
		chromedp.Navigate(viewURL),
		chromedp.WaitVisible(".xterm-rows", chromedp.ByQuery),
		chromedp.Sleep(4*time.Second),
		chromedp.Evaluate(`document.querySelector('.xterm-rows')?.innerText ?? ''`, &browserText),
	)
	if err != nil {
		t.Skipf("browser automation unavailable: %v", err)
	}
	if strings.Contains(browserText, "input/output error") {
		t.Fatalf("browser shows PTY I/O error")
	}
	if !strings.Contains(browserText, "Agents: 2/2") {
		t.Fatalf("browser missing Agents: 2/2")
	}
	if !screenHasPaneBorders(browserText, "Claude Code", "GitHub Copilot CLI") {
		t.Fatalf("browser dual-pane borders broken")
	}
}

func TestHypermuxClaudeCursorTrustNoKeySpam(t *testing.T) {
	requireAgentsOnPATH(t, "claude", "cursor")

	h := newHypermuxSession(t)
	h.spawn(t)
	h.startDualAgents(t, agentSpec{startName: "claude", paneTitle: "Claude Code"}, agentSpec{startName: "cursor", paneTitle: "Cursor Agent"})
	h.ensureTrustCleared(t)
	h.assertNoFatalAgentErrors(t, "after trust")

	time.Sleep(3 * time.Second)
	apiText := h.sess.PlainScreen(t, 40)
	assertNoCursorKeySpam(t, apiText)
	if !strings.Contains(apiText, "Agents: 2/2") {
		t.Fatalf("expected Agents: 2/2, got:\n%s", apiText[:min(400, len(apiText))])
	}
	if !screenHasPaneBorders(apiText, "Claude Code", "Cursor Agent") {
		t.Fatalf("dual-pane borders missing:\n%s", apiText[:min(600, len(apiText))])
	}

	ctx, cancel := chromedp.NewContext(context.Background())
	defer cancel()
	ctx, cancel = context.WithTimeout(ctx, 90*time.Second)
	defer cancel()

	viewURL := h.sess.ViewURL()
	var browserText string
	err := chromedp.Run(ctx,
		chromedp.Navigate(h.sess.ServerURL()+"/view"),
		chromedp.Evaluate(`localStorage.setItem('tuile_webgl', '0');`, nil),
		chromedp.EmulateViewport(1440, 900),
		chromedp.Navigate(viewURL),
		chromedp.WaitVisible(".xterm-rows", chromedp.ByQuery),
		chromedp.Sleep(4*time.Second),
		chromedp.Evaluate(`document.querySelector('.xterm-rows')?.innerText ?? ''`, &browserText),
	)
	if err != nil {
		t.Skipf("browser automation unavailable: %v", err)
	}
	assertNoCursorKeySpam(t, browserText)
	if strings.Contains(browserText, "input/output error") {
		t.Fatalf("browser shows PTY I/O error")
	}
	if !strings.Contains(browserText, "Agents: 2/2") {
		t.Fatalf("browser missing Agents: 2/2")
	}
	if !screenHasPaneBorders(browserText, "Claude Code", "Cursor Agent") {
		t.Fatalf("browser dual-pane borders broken")
	}
}
