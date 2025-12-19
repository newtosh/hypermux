package styles

import "github.com/charmbracelet/lipgloss"

// Color palette
var (
	// Status colors
	ColorIdle       = lipgloss.Color("#888888")
	ColorProcessing = lipgloss.Color("#FFA500")
	ColorWaiting    = lipgloss.Color("#FFFF00")
	ColorCompleted  = lipgloss.Color("#00FF00")
	ColorError      = lipgloss.Color("#FF0000")
	ColorFocused    = lipgloss.Color("#00BFFF")
	ColorCommand    = lipgloss.Color("#F1FA8C") // Yellow for command mode
	ColorCommandDim = lipgloss.Color("#8B8B5A") // Dim yellow for unfocused command mode

	// UI colors
	ColorBackground  = lipgloss.Color("#1E1E1E")
	ColorBorder      = lipgloss.Color("#444444")
	ColorText        = lipgloss.Color("#FFFFFF")
	ColorTextDim     = lipgloss.Color("#888888")
	ColorAccent      = lipgloss.Color("#BD93F9")
	ColorStatusBar   = lipgloss.Color("#282A36")

	// Diff viewer colors
	ColorDiffViewerFocused   = lipgloss.Color("#BD93F9") // Bright purple when focused
	ColorDiffViewerUnfocused = lipgloss.Color("#6E5494") // Dim purple when unfocused
)

// Styles
var (
	// Base style
	BaseStyle = lipgloss.NewStyle()

	// Status bar
	StatusBarStyle = lipgloss.NewStyle().
		Background(ColorStatusBar).
		Foreground(ColorText).
		Padding(0, 1)

	// Pane styles
	PaneStyle = lipgloss.NewStyle().
		Border(lipgloss.RoundedBorder()).
		BorderForeground(ColorBorder).
		Padding(0, 1)

	PaneFocusedStyle = lipgloss.NewStyle().
		Border(lipgloss.RoundedBorder()).
		BorderForeground(ColorFocused).
		Padding(0, 1)

	PaneHeaderStyle = lipgloss.NewStyle().
		Bold(true).
		Foreground(ColorAccent)

	// Input styles
	InputStyle = lipgloss.NewStyle().
		Border(lipgloss.RoundedBorder()).
		BorderForeground(ColorBorder).
		Padding(0, 1)

	InputFocusedStyle = lipgloss.NewStyle().
		Border(lipgloss.RoundedBorder()).
		BorderForeground(ColorFocused).
		Padding(0, 1)

	InputCommandStyle = lipgloss.NewStyle().
		Border(lipgloss.RoundedBorder()).
		BorderForeground(ColorCommand).
		Padding(0, 1)

	InputCommandUnfocusedStyle = lipgloss.NewStyle().
		Border(lipgloss.RoundedBorder()).
		BorderForeground(ColorCommandDim).
		Padding(0, 1)

	// Status indicator styles
	StatusIdle = lipgloss.NewStyle().
		Foreground(ColorIdle).
		SetString("○")

	StatusProcessing = lipgloss.NewStyle().
		Foreground(ColorProcessing).
		SetString("●")

	StatusWaiting = lipgloss.NewStyle().
		Foreground(ColorWaiting).
		SetString("◐")

	StatusCompleted = lipgloss.NewStyle().
		Foreground(ColorCompleted).
		SetString("✓")

	StatusError = lipgloss.NewStyle().
		Foreground(ColorError).
		SetString("✗")

	// Help text
	HelpStyle = lipgloss.NewStyle().
		Foreground(ColorTextDim)
)
