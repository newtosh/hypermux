package vterm

import (
	"strings"
	"testing"
)

func TestCarriageReturnOverwritesLine(t *testing.T) {
	em := New(80, 10)
	_ = em.Write([]byte("Thinking 4.34k tokens\r"))
	_ = em.Write([]byte("Thinking 5.00k tokens"))
	got := em.GetPlainContent()
	if strings.Count(got, "Thinking") != 1 {
		t.Fatalf("expected one Thinking line, got:\n%q", got)
	}
	if strings.Contains(got, "4.34k") {
		t.Fatalf("stale token count should be overwritten, got:\n%q", got)
	}
}

func TestFullClearRedraw(t *testing.T) {
	em := New(80, 10)
	_ = em.Write([]byte("Composer 2.5\nThinking 1k\n"))
	em.Clear()
	_ = em.Write([]byte("Composer 2.5\nThinking 2k\n"))
	got := em.GetPlainContent()
	if strings.Count(got, "Composer") != 1 {
		t.Fatalf("expected one composer block after clear, got:\n%q", got)
	}
}
