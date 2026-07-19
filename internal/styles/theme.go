package styles

import "github.com/charmbracelet/lipgloss"

// LayoutMarginLeft is applied to the full TUI stack in app.View.
const LayoutMarginLeft = 1

// UsableWidth returns terminal columns available after the left margin.
func UsableWidth(termWidth int) int {
	if termWidth <= LayoutMarginLeft {
		return 1
	}
	return termWidth - LayoutMarginLeft
}

// ChromeHorizontalFrame is border + horizontal padding on rounded chrome boxes.
const ChromeHorizontalFrame = 4

// Color palette
var (
	// Status colors
	ColorIdle       = lipgloss.Color("#888888")
	ColorProcessing = lipgloss.Color("#FFA500")
	ColorWaiting    = lipgloss.Color("#FFFF00")
	ColorCompleted  = lipgloss.Color("#00FF00")
	ColorError      = lipgloss.Color("#FF0000")

	// Focus colors (multi-pane UX)
	ColorFocusedPrompt = lipgloss.Color("#FFA500") // Orange - global prompt will receive input
	ColorFocusedPane   = lipgloss.Color("#00BFFF") // Blue - pane is active, shortcuts go here
	ColorInactive      = lipgloss.Color("#888888") // Grey - pane is inactive/idle

	ColorCommand    = lipgloss.Color("#00FF00") // Green for command mode
	ColorCommandDim = lipgloss.Color("#006400") // Dark green for unfocused command mode
	ColorChordMode  = lipgloss.Color("#00D9FF") // Bright cyan-blue for chord mode

	// UI colors
	ColorBackground = lipgloss.Color("#1E1E1E")
	ColorBorder     = lipgloss.Color("#444444")
	ColorText       = lipgloss.Color("#FFFFFF")
	ColorTextDim    = lipgloss.Color("#888888")
	ColorHelp       = lipgloss.Color("#6272A4") // Subtle help hints (no chrome band)
	ColorAccent     = lipgloss.Color("#BD93F9")
	ColorStatusBar  = lipgloss.Color("#282A36")
	ColorChrome     = ColorStatusBar // Unified header/prompt/footer band
	ColorChromeEdge = lipgloss.Color("#44475A")

	// Diff viewer colors
	ColorDiffViewerFocused   = lipgloss.Color("#BD93F9") // Bright purple when focused
	ColorDiffViewerUnfocused = lipgloss.Color("#6E5494") // Dim purple when unfocused
)

// Styles
var (
	// Base style
	BaseStyle = lipgloss.NewStyle()

	// Status bar — plain text, no background band
	StatusBarStyle = lipgloss.NewStyle().
			Foreground(ColorText).
			Padding(0, 1)

	ChromeBarStyle = StatusBarStyle

	// Prompt bar — border signals focus/mode; interior stays transparent
	inputChromeBase = lipgloss.NewStyle().
			Foreground(ColorText).
			Padding(0, 1)

	InputStyle = inputChromeBase.Copy().
			Border(lipgloss.RoundedBorder()).
			BorderForeground(ColorChromeEdge)

	InputFocusedStyle = inputChromeBase.Copy().
				Border(lipgloss.RoundedBorder()).
				BorderForeground(ColorFocusedPrompt)

	InputCommandStyle = inputChromeBase.Copy().
				Border(lipgloss.RoundedBorder()).
				BorderForeground(ColorCommand)

	InputCommandUnfocusedStyle = inputChromeBase.Copy().
					Border(lipgloss.RoundedBorder()).
					BorderForeground(ColorCommandDim)
	PaneStyle = lipgloss.NewStyle().
			Border(lipgloss.RoundedBorder()).
			BorderForeground(ColorInactive). // Grey for inactive panes
			Padding(0, 1)

	PaneFocusedStyle = lipgloss.NewStyle().
				Border(lipgloss.RoundedBorder()).
				BorderForeground(ColorFocusedPane). // Blue for active pane
				Padding(0, 1)

	PaneHeaderStyle = lipgloss.NewStyle().
			Bold(true).
			Foreground(ColorAccent)

	// Status indicator styles (using Nerd Font icons)
	StatusIdle = lipgloss.NewStyle().
			Foreground(ColorIdle).
			SetString("\uf111") // nf-fa-circle

	StatusProcessing = lipgloss.NewStyle().
				Foreground(ColorProcessing).
				SetString("\uf013") // nf-fa-gear

	StatusWaiting = lipgloss.NewStyle().
			Foreground(ColorWaiting).
			SetString("\uf017") // nf-fa-clock_o

	StatusCompleted = lipgloss.NewStyle().
			Foreground(ColorCompleted).
			SetString("\uf00c") // nf-fa-check

	StatusError = lipgloss.NewStyle().
			Foreground(ColorError).
			SetString("\uf00d") // nf-fa-times

	// Help text — plain subtle hints, no background band
	HelpStyle = lipgloss.NewStyle().
			Foreground(ColorHelp)
)
