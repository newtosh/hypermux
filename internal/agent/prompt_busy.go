package agent

import "strings"

// BusyForPrompt reports whether the live agent screen suggests waiting before prompt injection.
func BusyForPrompt(screen string) bool {
	if screen == "" {
		return false
	}
	if TrustPromptVisible(screen) {
		return true
	}
	lower := strings.ToLower(stripBasicANSI(screen))
	for _, hint := range []string{"thinking", "grepping", "compacting", "generating"} {
		if strings.Contains(lower, hint) {
			return true
		}
	}
	return false
}

// LiveScreen returns the current agent frame when the agent implements ScreenSnapshotter.
func LiveScreen(a Agent) string {
	if ss, ok := a.(ScreenSnapshotter); ok {
		return ss.ScreenSnapshot()
	}
	return ""
}

// ParseModeHint extracts a short mode label from agent screen text when detectable.
func ParseModeHint(screen string) string {
	lower := strings.ToLower(stripBasicANSI(screen))
	switch {
	case strings.Contains(lower, "plan mode"):
		return "plan"
	case strings.Contains(lower, "auto mode"):
		return "auto"
	case strings.Contains(lower, "manual mode"):
		return "manual"
	case strings.Contains(lower, "composer"):
		return "composer"
	default:
		return ""
	}
}
