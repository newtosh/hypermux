package vterm

import (
	"fmt"
	"strings"

	"github.com/hinshun/vt10x"
)

// Attribute mode flags (must match vt10x internal constants)
const (
	attrReverse   = 1 << 0
	attrUnderline = 1 << 1
	attrBold      = 1 << 2
	attrGfx       = 1 << 3
	attrItalic    = 1 << 4
	attrBlink     = 1 << 5
)

// Emulator wraps a VT100/VT220 terminal emulator
type Emulator struct {
	term   vt10x.Terminal
	width  int
	height int
}

// New creates a new virtual terminal emulator
func New(width, height int) *Emulator {
	term := vt10x.New(vt10x.WithSize(width, height))

	return &Emulator{
		term:   term,
		width:  width,
		height: height,
	}
}

// Write feeds data to the virtual terminal
func (e *Emulator) Write(data []byte) error {
	_, err := e.term.Write(data)
	return err
}

// GetContent extracts the current screen content with ANSI colors
func (e *Emulator) GetContent() string {
	lines := e.GetLines()
	return strings.Join(lines, "\n")
}

// GetDisplayContent returns screen content suitable for embedding in HyperMux panes.
// Background colors are omitted to prevent bleed/grey-bar artifacts in lipgloss viewports.
func (e *Emulator) GetDisplayContent() string {
	return strings.Join(e.GetDisplayLines(), "\n")
}

// GetDisplayLines is like GetLines but omits background colors and cursor styling artifacts.
func (e *Emulator) GetDisplayLines() []string {
	var lines []string

	cursor := e.term.Cursor()
	cursorVisible := e.term.CursorVisible()

	for row := 0; row < e.height; row++ {
		var line strings.Builder
		var lastFG vt10x.Color = vt10x.DefaultFG
		var lastMode int16 = 0

		for col := 0; col < e.width; col++ {
			cell := e.term.Cell(col, row)

			cellMode := cell.Mode
			if cursorVisible && cursor.Y == row && cursor.X == col {
				cellMode = cellMode &^ attrReverse
			}

			if cell.FG != lastFG || cellMode != lastMode {
				line.WriteString(e.buildDisplayANSISequence(cell.FG, cellMode))
				lastFG = cell.FG
				lastMode = cellMode
			}

			line.WriteRune(cell.Char)
		}

		if lastFG != vt10x.DefaultFG || lastMode != 0 {
			line.WriteString("\x1b[0m")
		}

		lineStr := strings.TrimRight(line.String(), " ")
		lines = append(lines, lineStr)
	}

	for len(lines) > 0 && lines[len(lines)-1] == "" {
		lines = lines[:len(lines)-1]
	}

	return lines
}

// buildDisplayANSISequence creates foreground-only ANSI (no background colors).
func (e *Emulator) buildDisplayANSISequence(fg vt10x.Color, mode int16) string {
	var parts []string
	parts = append(parts, "0")

	if mode&attrBold != 0 {
		parts = append(parts, "1")
	}
	if mode&attrItalic != 0 {
		parts = append(parts, "3")
	}
	if mode&attrUnderline != 0 {
		parts = append(parts, "4")
	}
	if mode&attrBlink != 0 {
		parts = append(parts, "5")
	}
	if mode&attrReverse != 0 {
		parts = append(parts, "7")
	}

	if fg != vt10x.DefaultFG {
		parts = append(parts, e.colorToANSI(fg, true))
	}

	return fmt.Sprintf("\x1b[%sm", strings.Join(parts, ";"))
}

// GetLines extracts the current screen content as individual lines with ANSI colors
func (e *Emulator) GetLines() []string {
	var lines []string

	// Get cursor position to avoid rendering intrusive cursor blocks
	cursor := e.term.Cursor()
	cursorVisible := e.term.CursorVisible()

	// Extract each line from the virtual screen
	for row := 0; row < e.height; row++ {
		var line strings.Builder
		var lastFG, lastBG vt10x.Color = vt10x.DefaultFG, vt10x.DefaultBG
		var lastMode int16 = 0

		for col := 0; col < e.width; col++ {
			cell := e.term.Cell(col, row)

			// Get cell attributes, but remove reverse video at cursor position
			// The cursor block is created by the reverse video attribute
			cellMode := cell.Mode
			if cursorVisible && cursor.Y == row && cursor.X == col {
				// Clear the reverse video attribute to prevent cursor block
				cellMode = cellMode &^ attrReverse
			}

			// Check if style changed
			if cell.FG != lastFG || cell.BG != lastBG || cellMode != lastMode {
				// Reset and apply new styles
				line.WriteString(e.buildANSISequence(cell.FG, cell.BG, cellMode))
				lastFG = cell.FG
				lastBG = cell.BG
				lastMode = cellMode
			}

			line.WriteRune(cell.Char)
		}

		// Reset at end of line
		if lastFG != vt10x.DefaultFG || lastBG != vt10x.DefaultBG || lastMode != 0 {
			line.WriteString("\x1b[0m")
		}

		// Trim trailing spaces but preserve the line
		lineStr := strings.TrimRight(line.String(), " ")
		lines = append(lines, lineStr)
	}

	// Trim trailing empty lines
	for len(lines) > 0 && lines[len(lines)-1] == "" {
		lines = lines[:len(lines)-1]
	}

	return lines
}

// buildANSISequence creates an ANSI escape sequence for the given colors and mode
func (e *Emulator) buildANSISequence(fg, bg vt10x.Color, mode int16) string {
	var parts []string

	// Start with reset
	parts = append(parts, "0")

	// Add mode attributes
	if mode&attrBold != 0 {
		parts = append(parts, "1")
	}
	if mode&attrItalic != 0 {
		parts = append(parts, "3")
	}
	if mode&attrUnderline != 0 {
		parts = append(parts, "4")
	}
	if mode&attrBlink != 0 {
		parts = append(parts, "5")
	}
	if mode&attrReverse != 0 {
		parts = append(parts, "7")
	}

	// Add foreground color
	if fg != vt10x.DefaultFG {
		parts = append(parts, e.colorToANSI(fg, true))
	} else {
		// Explicitly set default foreground to light gray (matches terminal text)
		// This prevents the cursor from appearing black
		parts = append(parts, "38;2;200;200;200") // Light gray RGB
	}

	// Add background color
	if bg != vt10x.DefaultBG {
		parts = append(parts, e.colorToANSI(bg, false))
	}

	return fmt.Sprintf("\x1b[%sm", strings.Join(parts, ";"))
}

// colorToANSI converts a vt10x.Color to ANSI escape code
func (e *Emulator) colorToANSI(c vt10x.Color, foreground bool) string {
	if c.ANSI() {
		// Standard ANSI colors 0-15
		colorNum := uint32(c)
		if foreground {
			// Override ANSI color 0 (black) to light gray for better visibility
			// This fixes the Copilot cursor appearing black
			if colorNum == 0 {
				return "38;2;200;200;200" // Light gray RGB
			}
			if colorNum < 8 {
				return fmt.Sprintf("%d", 30+colorNum)
			}
			return fmt.Sprintf("%d", 90+(colorNum-8))
		} else {
			if colorNum < 8 {
				return fmt.Sprintf("%d", 40+colorNum)
			}
			return fmt.Sprintf("%d", 100+(colorNum-8))
		}
	}

	// Check if it's a 256-color or RGB
	colorVal := uint32(c)
	if colorVal < 256 {
		// 256 color palette
		if foreground {
			return fmt.Sprintf("38;5;%d", colorVal)
		}
		return fmt.Sprintf("48;5;%d", colorVal)
	}

	// RGB color (stored as r<<16 | g<<8 | b)
	r := (colorVal >> 16) & 0xFF
	g := (colorVal >> 8) & 0xFF
	b := colorVal & 0xFF
	if foreground {
		return fmt.Sprintf("38;2;%d;%d;%d", r, g, b)
	}
	return fmt.Sprintf("48;2;%d;%d;%d", r, g, b)
}

// GetPlainContent extracts the current screen content as plain text (no colors)
func (e *Emulator) GetPlainContent() string {
	lines := e.GetPlainLines()
	return strings.Join(lines, "\n")
}

// GetPlainLines extracts the current screen content as individual lines (no colors)
func (e *Emulator) GetPlainLines() []string {
	var lines []string

	for row := 0; row < e.height; row++ {
		var line strings.Builder

		for col := 0; col < e.width; col++ {
			cell := e.term.Cell(col, row)

			// If this is the cursor position, just render the character (no special cursor)
			// The cursor will be handled by the rendering layer
			line.WriteRune(cell.Char)
		}

		lineStr := strings.TrimRight(line.String(), " ")
		lines = append(lines, lineStr)
	}

	for len(lines) > 0 && lines[len(lines)-1] == "" {
		lines = lines[:len(lines)-1]
	}

	return lines
}

// Resize changes the terminal dimensions
func (e *Emulator) Resize(width, height int) {
	e.width = width
	e.height = height
	e.term.Resize(width, height)
}

// Clear resets the terminal screen
func (e *Emulator) Clear() {
	// Create a new terminal with the same dimensions
	e.term = vt10x.New(vt10x.WithSize(e.width, e.height))
}

// GetCursor returns the current cursor position
func (e *Emulator) GetCursor() (x, y int) {
	cursor := e.term.Cursor()
	return cursor.X, cursor.Y
}
