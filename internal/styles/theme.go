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
	ColorAccent     = lipgloss.Color("#BD93F9")
	ColorStatusBar  = lipgloss.Color("#282A36")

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
			BorderForeground(ColorInactive). // Grey for inactive panes
			Padding(0, 1)

	PaneFocusedStyle = lipgloss.NewStyle().
				Border(lipgloss.RoundedBorder()).
				BorderForeground(ColorFocusedPane). // Blue for active pane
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
				BorderForeground(ColorFocusedPrompt). // Orange for prompt focus
				Padding(0, 1)

	InputCommandStyle = lipgloss.NewStyle().
				Border(lipgloss.RoundedBorder()).
				BorderForeground(ColorCommand).
				Padding(0, 1)

	InputCommandUnfocusedStyle = lipgloss.NewStyle().
					Border(lipgloss.RoundedBorder()).
					BorderForeground(ColorCommandDim).
					Padding(0, 1)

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

	// Help text
	HelpStyle = lipgloss.NewStyle().
			Foreground(ColorTextDim)
)
