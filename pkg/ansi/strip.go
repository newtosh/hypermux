package ansi

import (
	"regexp"
)

// Common ANSI escape sequence patterns
var (
	// CSI sequences: ESC [ ... (any parameters including ?, !, etc.) followed by command letter
	// Matches: ESC[?25l, ESC[2J, ESC[1;31m, etc.
	csiPattern = regexp.MustCompile(`\x1b\[[0-9;?!]*[a-zA-Z]`)

	// OSC sequences: ESC ] ... BEL or ESC ] ... ST
	oscPattern = regexp.MustCompile(`\x1b\][^\x07\x1b]*(\x07|\x1b\\)`)

	// DCS sequences: ESC P ... ST
	dcsPattern = regexp.MustCompile(`\x1bP[^\x1b]*\x1b\\`)

	// Simple ESC sequences: ESC followed by single char (not [ or ])
	escPattern = regexp.MustCompile(`\x1b[^\[\]P]`)

	// Control characters (except newline, tab, carriage return)
	controlPattern = regexp.MustCompile(`[\x00-\x08\x0B-\x0C\x0E-\x1F\x7F]`)

	// Special bracketed paste mode sequences
	bracketedPastePattern = regexp.MustCompile(`\x1b\[[0-9]*~`)
)

// Strip removes ANSI escape sequences from text
func Strip(text string) string {
	// Remove CSI sequences (colors, cursor movement, etc.)
	text = csiPattern.ReplaceAllString(text, "")

	// Remove bracketed paste sequences
	text = bracketedPastePattern.ReplaceAllString(text, "")

	// Remove OSC sequences (titles, etc.)
	text = oscPattern.ReplaceAllString(text, "")

	// Remove DCS sequences
	text = dcsPattern.ReplaceAllString(text, "")

	// Remove simple ESC sequences
	text = escPattern.ReplaceAllString(text, "")

	// Remove other control characters (keep \n, \t, \r)
	text = controlPattern.ReplaceAllString(text, "")

	return text
}

// StripCarriageReturns removes carriage returns that can cause line overwrites
func StripCarriageReturns(text string) string {
	// Replace \r\n with \n (Windows line endings)
	text = regexp.MustCompile(`\r\n`).ReplaceAllString(text, "\n")

	// Remove standalone \r (can cause line overwrites)
	text = regexp.MustCompile(`\r`).ReplaceAllString(text, "")

	return text
}

// Clean performs full cleaning of output
func Clean(text string) string {
	text = Strip(text)
	text = StripCarriageReturns(text)
	return text
}
