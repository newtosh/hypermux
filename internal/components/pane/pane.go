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
	// Workspace stats for file change footer
	workspaceStats *messages.WorkspaceStats
	workspaceID    string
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

	// Account for borders, header, and footer (if workspace is active)
	contentWidth := width - 4
	contentHeight := height - 4

	// Reserve space for footer if workspace is active
	if m.workspaceID != "" {
		contentHeight -= 2 // Separator + footer line
	}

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

// SetWorkspaceStats updates the workspace statistics for the footer
func (m *Model) SetWorkspaceStats(stats *messages.WorkspaceStats, workspaceID string) {
	oldWorkspaceActive := m.workspaceID != ""
	newWorkspaceActive := workspaceID != ""

	m.workspaceStats = stats
	m.workspaceID = workspaceID

	// Recalculate viewport size if workspace activation changed
	if oldWorkspaceActive != newWorkspaceActive {
		m.SetSize(m.width, m.height)
	}
}

// GetWorkspaceID returns the workspace ID associated with this pane
func (m Model) GetWorkspaceID() string {
	return m.workspaceID
}

// HasWorkspaceChanges returns true if the workspace has uncommitted changes
func (m Model) HasWorkspaceChanges() bool {
	return m.workspaceStats != nil && m.workspaceStats.HasChanges()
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

	// Content width inside border and padding: width - 2 (border) - 2 (padding)
	contentWidth := m.width - 4
	if contentWidth < 0 {
		contentWidth = 0
	}

	// Calculate available height for content inside the border
	// m.height is the total pane height including borders
	// We subtract 2 for top/bottom borders
	innerHeight := m.height - 2
	if innerHeight < 0 {
		innerHeight = 0
	}

	// Build the main content (header + separator + viewport)
	mainContent := lipgloss.JoinVertical(lipgloss.Left,
		headerLine,
		strings.Repeat("─", contentWidth),
		viewportContent,
	)

	// Show footer if workspace is active (workspaceID is set)
	if m.workspaceID != "" {
		footer := m.renderWorkspaceFooter(contentWidth, borderColor)
		
		// Calculate how many lines the main content takes
		mainLines := strings.Count(mainContent, "\n") + 1
		footerLines := 1
		
		// Calculate padding needed to push footer to the very bottom
		// innerHeight is what we have inside the border
		paddingLines := innerHeight - mainLines - footerLines
		if paddingLines < 0 {
			paddingLines = 0
		}
		
		// Build padding
		padding := ""
		if paddingLines > 0 {
			padding = strings.Repeat("\n", paddingLines)
		}
		
		mainContent = mainContent + padding + "\n" + footer
	}

	// Set explicit width and height for the content area (inside border)
	return borderStyle.
		Width(m.width - 2). // -2 for border characters
		Height(innerHeight).
		Render(mainContent)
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

// renderWorkspaceFooter renders the workspace file change footer with powerline styling
func (m Model) renderWorkspaceFooter(width int, borderColor lipgloss.Color) string {
	// Background color for the main section
	bgColor := lipgloss.Color("#44475A") // Dracula comment color
	
	// Style for the HyperMux label section (uses border color as background)
	labelStyle := lipgloss.NewStyle().
		Background(borderColor).
		Foreground(lipgloss.Color("#282A36")). // Dark text on colored bg
		Bold(true)

	// Separator between label and content
	sepStyle := lipgloss.NewStyle().
		Background(bgColor).
		Foreground(borderColor)

	// Main content section style
	contentStyle := lipgloss.NewStyle().
		Background(bgColor).
		Foreground(lipgloss.Color("#F8F8F2")) // Light text

	// Colored text styles (on the bg)
	addedStyle := lipgloss.NewStyle().
		Background(bgColor).
		Foreground(lipgloss.Color("#50FA7B")). // Green
		Bold(true)

	removedStyle := lipgloss.NewStyle().
		Background(bgColor).
		Foreground(lipgloss.Color("#FF5555")). // Red
		Bold(true)

	modifiedStyle := lipgloss.NewStyle().
		Background(bgColor).
		Foreground(lipgloss.Color("#FFB86C")). // Orange
		Bold(true)

	// Hint style - use a visible cyan color
	hintStyle := lipgloss.NewStyle().
		Background(bgColor).
		Foreground(lipgloss.Color("#8BE9FD")) // Cyan - readable

	// Build the label section
	label := labelStyle.Render(" HyperMux ")
	sep := sepStyle.Render(" ")

	// Handle case where we have workspace but no stats yet or no changes
	if m.workspaceStats == nil || !m.workspaceStats.HasChanges() {
		// Show "Workspace active" with no changes
		statusText := contentStyle.Render("Workspace active - No changes yet")
		content := label + sep + statusText
		
		// Calculate padding to fill the width exactly
		contentWidth := lipgloss.Width(content)
		paddingNeeded := width - contentWidth
		if paddingNeeded > 0 {
			padding := lipgloss.NewStyle().
				Background(bgColor).
				Render(strings.Repeat(" ", paddingNeeded))
			content += padding
		}
		return content
	}

	stats := m.workspaceStats

	// Build file summary
	total := stats.Total()
	
	var changeParts []string
	if stats.FilesAdded > 0 {
		changeParts = append(changeParts, addedStyle.Render(fmt.Sprintf("+%d", stats.FilesAdded)))
	}
	if stats.FilesModified > 0 {
		changeParts = append(changeParts, modifiedStyle.Render(fmt.Sprintf("~%d", stats.FilesModified)))
	}
	if stats.FilesDeleted > 0 {
		changeParts = append(changeParts, removedStyle.Render(fmt.Sprintf("-%d", stats.FilesDeleted)))
	}

	fileSection := contentStyle.Render(fmt.Sprintf("Files: %d ", total))
	if len(changeParts) > 0 {
		fileSection += contentStyle.Render("(") + strings.Join(changeParts, contentStyle.Render(" ")) + contentStyle.Render(")")
	}

	// Line stats
	lineSection := ""
	if stats.LinesAdded > 0 || stats.LinesRemoved > 0 {
		lineSection = contentStyle.Render(" | Lines: ") +
			addedStyle.Render(fmt.Sprintf("+%d", stats.LinesAdded)) +
			contentStyle.Render(" ") +
			removedStyle.Render(fmt.Sprintf("-%d", stats.LinesRemoved))
	}

	// Hint - more visible
	hint := contentStyle.Render(" | ") + hintStyle.Render(":diff") + contentStyle.Render(" to review")

	// Combine all parts
	content := label + sep + fileSection + lineSection + hint

	// Calculate padding to fill the width exactly
	contentWidth := lipgloss.Width(content)
	paddingNeeded := width - contentWidth
	if paddingNeeded > 0 {
		padding := lipgloss.NewStyle().
			Background(bgColor).
			Render(strings.Repeat(" ", paddingNeeded))
		content += padding
	}

	return content
}
