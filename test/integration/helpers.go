//go:build integration

package integration_test

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

func hypermuxProjectDir(t *testing.T) string {
	t.Helper()
	dir, err := os.Getwd()
	if err != nil {
		t.Fatal(err)
	}
	for {
		data, err := os.ReadFile(filepath.Join(dir, "go.mod"))
		if err == nil && strings.Contains(string(data), "module github.com/newtosh/hypermux") {
			return dir
		}
		parent := filepath.Dir(dir)
		if parent == dir {
			t.Fatal("could not find hypermux module root")
		}
		dir = parent
	}
}

func hypermuxBinary(t *testing.T) string {
	t.Helper()
	if p := os.Getenv("HYPERMUX_BIN"); p != "" {
		if _, err := os.Stat(p); err == nil {
			abs, err := filepath.Abs(p)
			if err != nil {
				return p
			}
			return abs
		}
	}
	root := hypermuxProjectDir(t)
	bin := filepath.Join(root, "hypermux")
	if _, err := os.Stat(bin); err != nil {
		t.Skip("hypermux binary not found (run make build or set HYPERMUX_BIN)")
	}
	abs, err := filepath.Abs(bin)
	if err != nil {
		return bin
	}
	return abs
}

func requireAgentsOnPATH(t *testing.T, names ...string) {
	t.Helper()
	for _, name := range names {
		if _, err := exec.LookPath(name); err != nil {
			t.Skipf("%s not on PATH", name)
		}
	}
}

func normalizeScreenLines(text string) []string {
	lines := strings.Split(text, "\n")
	out := make([]string, 0, len(lines))
	for _, line := range lines {
		out = append(out, strings.TrimRight(line, " \t"))
	}
	return out
}

func screenHasIntactBorders(text string) bool {
	return screenHasPaneBorders(text, "Claude Code", "GitHub Copilot CLI")
}

func min(a, b int) int {
	if a < b {
		return a
	}
	return b
}
