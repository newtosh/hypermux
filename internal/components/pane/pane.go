package pane

import (
	"fmt"
	"strings"
	"time"

	"github.com/charmbracelet/bubbles/viewport"
	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"
	"github.com/jonn/hypermux/internal/messages"
	"github.com/jonn/hypermux/internal/styles"
)

// Model represents a single agent pane
type Model struct {
	AgentName string
	Status    messages.AgentStatus
	Output    strings.Builder
	viewport  viewport.Model
	width     int
	height    int
	focused   bool
	startTime time.Time
	duration  time.Duration
}

// New creates a new pane model
func New(agentName string) Model {
	vp := viewport.New(80, 20)
	vp.SetContent("")

	return Model{
		AgentName: agentName,
		Status:    messages.StatusIdle,
		viewport:  vp,
	}
}

// SetSize updates the pane dimensions
func (m *Model) SetSize(width, height int) {
	m.width = width
	m.height = height

	// Account for borders and header
	contentWidth := width - 4
	contentHeight := height - 4

	if contentWidth < 1 {
		contentWidth = 1
	}
	if contentHeight < 1 {
		contentHeight = 1
	}

	m.viewport.Width = contentWidth
	m.viewport.Height = contentHeight
}

// Focus sets focus to this pane
func (m *Model) Focus() {
	m.focused = true
}

// Blur removes focus from this pane
func (m *Model) Blur() {
	m.focused = false
}

// IsFocused returns whether the pane is focused
func (m Model) IsFocused() bool {
	return m.focused
}

// SetStatus updates the agent status
func (m *Model) SetStatus(status messages.AgentStatus) {
	if status == messages.StatusProcessing && m.Status != messages.StatusProcessing {
		m.startTime = time.Now()
	}
	if status == messages.StatusCompleted || status == messages.StatusError {
		m.duration = time.Since(m.startTime)
	}
	m.Status = status
}

// SetTitle updates the pane title/agent name
func (m *Model) SetTitle(title string) {
	m.AgentName = title
}

// AppendOutput adds output to the pane
func (m *Model) AppendOutput(output string) {
	m.Output.WriteString(output)
	m.viewport.SetContent(m.Output.String())
	m.viewport.GotoBottom()
}

// SetContent replaces the entire pane content (for TUI screen refresh)
func (m *Model) SetContent(content string) {
	// Check if user was at (or near) the bottom before update
	wasAtBottom := m.viewport.AtBottom() || m.viewport.ScrollPercent() >= 0.95
	
	m.Output.Reset()
	m.Output.WriteString(content)
	m.viewport.SetContent(content)
	
	// Auto-scroll to bottom if user was following the output
	if wasAtBottom {
		m.viewport.GotoBottom()
	}
}

// ClearOutput clears the pane output
func (m *Model) ClearOutput() {
	m.Output.Reset()
	m.viewport.SetContent("")
}

// Update handles messages
func (m Model) Update(msg tea.Msg) (Model, tea.Cmd) {
	var cmd tea.Cmd

	switch msg := msg.(type) {
	case tea.KeyMsg:
		if m.focused {
			// Allow scrolling in focused pane
			m.viewport, cmd = m.viewport.Update(msg)
		}
	}

	return m, cmd
}

// getWelcomeMessage returns a Neovim-style welcome message
func (m Model) getWelcomeMessage() string {
	version := "v0.1.0"

	welcomeStyle := lipgloss.NewStyle().
		Foreground(styles.ColorTextDim).
		Align(lipgloss.Center)

	titleStyle := lipgloss.NewStyle().
		Foreground(styles.ColorFocused).
		Bold(true).
		Align(lipgloss.Center)

	linkStyle := lipgloss.NewStyle().
		Foreground(lipgloss.Color("#00BFFF")).
		Align(lipgloss.Center)

	commandStyle := lipgloss.NewStyle().
		Foreground(lipgloss.Color("#50FA7B")).
		Bold(true)

	lines := []string{
		"",
		"",
		titleStyle.Render(fmt.Sprintf("HYPERMUX %s", version)),
		"",
		welcomeStyle.Render("Terminal multiplexer for AI agents"),
		linkStyle.Render("https://github.com/jonn/hypermux"),
		"",
		"",
		welcomeStyle.Render(fmt.Sprintf("type  %s          to start agent", commandStyle.Render(":start<Enter>"))),
		welcomeStyle.Render(fmt.Sprintf("type  %s           to switch agent", commandStyle.Render(":agent <name>"))),
		welcomeStyle.Render(fmt.Sprintf("type  %s       to set default agent", commandStyle.Render(":default <name>"))),
		welcomeStyle.Render(fmt.Sprintf("type  %s      to quit HyperMux", commandStyle.Render("Ctrl+Q"))),
		"",
		"",
		welcomeStyle.Render(fmt.Sprintf("type  %s            for help", commandStyle.Render(":help<Enter>"))),
		welcomeStyle.Render(fmt.Sprintf("type  %s              for command list", commandStyle.Render("?"))),
		"",
	}

	// Center each line in the viewport width
	centeredLines := make([]string, len(lines))
	contentWidth := m.viewport.Width
	for i, line := range lines {
		// Strip ANSI codes to measure actual visible length
		visibleLen := lipgloss.Width(line)
		if visibleLen < contentWidth {
			padding := (contentWidth - visibleLen) / 2
			centeredLines[i] = strings.Repeat(" ", padding) + line
		} else {
			centeredLines[i] = line
		}
	}

	return strings.Join(centeredLines, "\n")
}

// View renders the pane
func (m Model) View() string {
	// Choose style based on focus
	var borderStyle lipgloss.Style
	if m.focused {
		borderStyle = styles.PaneFocusedStyle
	} else {
		borderStyle = styles.PaneStyle
	}

	// Set border color based on status
	borderColor := m.statusColor()
	if m.focused {
		borderColor = styles.ColorFocused
	}
	borderStyle = borderStyle.BorderForeground(borderColor)

	// Header with agent name and status
	statusIcon := m.statusIcon()
	header := fmt.Sprintf("%s %s", statusIcon, styles.PaneHeaderStyle.Render(m.AgentName))

	// Duration display
	var durationStr string
	if m.Status == messages.StatusProcessing {
		elapsed := time.Since(m.startTime)
		durationStr = fmt.Sprintf(" (%.1fs)", elapsed.Seconds())
	} else if m.duration > 0 {
		durationStr = fmt.Sprintf(" (%.1fs)", m.duration.Seconds())
	}

	statusText := lipgloss.NewStyle().
		Foreground(styles.ColorTextDim).
		Render(m.Status.String() + durationStr)

	headerLine := header + " " + statusText

	// Content - show welcome message if idle and empty, otherwise show viewport
	var viewportContent string
	if m.Status == messages.StatusIdle && m.Output.Len() == 0 {
		viewportContent = m.getWelcomeMessage()
	} else {
		viewportContent = m.viewport.View()
	}

	// Content - account for border width when rendering separator
	separatorWidth := m.width - 4
	if separatorWidth < 0 {
		separatorWidth = 0
	}

	content := lipgloss.JoinVertical(lipgloss.Left,
		headerLine,
		strings.Repeat("─", separatorWidth),
		viewportContent,
	)

	// Set explicit width to match the pane's allocated width minus borders
	return borderStyle.
		Width(m.width - 2). // -2 for border characters
		Height(m.height).
		Render(content)
}

// statusIcon returns the status indicator icon
func (m Model) statusIcon() string {
	switch m.Status {
	case messages.StatusIdle:
		return styles.StatusIdle.String()
	case messages.StatusProcessing:
		return styles.StatusProcessing.String()
	case messages.StatusWaitingInput:
		return styles.StatusWaiting.String()
	case messages.StatusCompleted:
		return styles.StatusCompleted.String()
	case messages.StatusError:
		return styles.StatusError.String()
	default:
		return "?"
	}
}

// statusColor returns the border color for the current status
func (m Model) statusColor() lipgloss.Color {
	switch m.Status {
	case messages.StatusIdle:
		return styles.ColorIdle
	case messages.StatusProcessing:
		return styles.ColorProcessing
	case messages.StatusWaitingInput:
		return styles.ColorWaiting
	case messages.StatusCompleted:
		return styles.ColorCompleted
	case messages.StatusError:
		return styles.ColorError
	default:
		return styles.ColorBorder
	}
}
