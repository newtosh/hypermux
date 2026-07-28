package pane

import (
	"fmt"
	"strings"
	"time"

	"github.com/charmbracelet/bubbles/viewport"
	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"
	"github.com/newtosh/hypermux/internal/messages"
	"github.com/newtosh/hypermux/internal/styles"
	"github.com/newtosh/hypermux/internal/version"
)

// Model represents a single agent pane
type Model struct {
	AgentName  string
	Status     messages.AgentStatus
	Output     strings.Builder
	viewport   viewport.Model
	width      int
	height     int
	focused    bool
	linked     bool // Linked to global prompt (receives broadcast messages)
	scrollMode bool // Scroll mode active (overrides focused styling)
	paneIndex  int  // Pane number for display (0-based)
	startTime  time.Time
	duration   time.Duration
	// Workspace stats for file change footer
	workspaceStats *messages.WorkspaceStats
	workspaceID    string
	// Background agents when in maximized mode
	backgroundAgents       []string
	backgroundAgentIndices []int // Window indices of background agents
	// All panes info for rendering indicators
	allPanesInfo []PaneInfo
	// Attention badge when linked pane needs user action (trust, error, done)
	attentionBadge string
	// Best-effort agent mode hint after :tab or screen parse
	modeHint string
}

// SetAttentionBadge sets a short attention marker shown in the pane header (e.g. trust, error).
func (m *Model) SetAttentionBadge(badge string) {
	m.attentionBadge = badge
}

// SetModeHint sets a best-effort agent mode label for the pane header.
func (m *Model) SetModeHint(hint string) {
	m.modeHint = hint
}

// PaneInfo contains display information about a pane
type PaneInfo struct {
	Index  int
	Active bool
	Linked bool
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
	if m.workspaceID != "" {
		contentHeight -= 2 // workspace footer
	}
	contentHeight -= 2 // pane header + separator above viewport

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

// Link marks this pane as linked to global prompt
func (m *Model) Link() {
	m.linked = true
}

// Unlink marks this pane as unlinked from global prompt
func (m *Model) Unlink() {
	m.linked = false
}

// IsLinked returns whether the pane is linked to global prompt
func (m Model) IsLinked() bool {
	return m.linked
}

// SetScrollMode sets whether scroll mode is active for this pane
func (m *Model) SetScrollMode(scrollMode bool) {
	m.scrollMode = scrollMode
}

// SetBackgroundAgents sets the list of background agent names and their indices (for maximized mode)
func (m *Model) SetBackgroundAgents(agents []string, indices []int) {
	m.backgroundAgents = agents
	m.backgroundAgentIndices = indices
}

// SetAllPanesInfo sets information about all panes for rendering indicators
func (m *Model) SetAllPanesInfo(panes []PaneInfo) {
	m.allPanesInfo = panes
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

// SetIndex updates the pane index for display
func (m *Model) SetIndex(index int) {
	m.paneIndex = index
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

// trimTrailingEmptyLines removes blank lines from the end of agent screen output.
func trimTrailingEmptyLines(content string) string {
	lines := strings.Split(content, "\n")
	for len(lines) > 0 && lines[len(lines)-1] == "" {
		lines = lines[:len(lines)-1]
	}
	return strings.Join(lines, "\n")
}

// alignScreenToBottom pads short content so agent prompts anchor at the pane foot.
func alignScreenToBottom(content string, viewportHeight int) string {
	if viewportHeight < 1 {
		viewportHeight = 1
	}

	lines := strings.Split(content, "\n")
	for len(lines) > 0 && lines[len(lines)-1] == "" {
		lines = lines[:len(lines)-1]
	}

	if len(lines) < viewportHeight {
		pad := make([]string, viewportHeight-len(lines))
		lines = append(pad, lines...)
	}

	return strings.Join(lines, "\n")
}

func joinScreenContent(scrollback, live string) string {
	live = trimTrailingEmptyLines(live)
	scrollback = strings.TrimRight(scrollback, "\n")

	// Interactive prompts must show only the live frame — scrollback duplicates menus.
	if isInteractivePrompt(live) {
		return live
	}

	// After trust is accepted the live frame moves on, but scrollback still holds the
	// dialog text — strip it so panes and Tuile screen reads don't false-positive.
	scrollback = scrubTrustScrollback(scrollback)

	switch {
	case scrollback == "":
		return live
	case live == "":
		return scrollback
	default:
		return scrollback + "\n" + live
	}
}

func scrubTrustScrollback(scrollback string) string {
	if scrollback == "" {
		return scrollback
	}
	lines := strings.Split(scrollback, "\n")
	kept := lines[:0]
	for _, line := range lines {
		if isTrustPromptLine(line) {
			continue
		}
		kept = append(kept, line)
	}
	return strings.TrimRight(strings.Join(kept, "\n"), "\n")
}

func isTrustPromptLine(line string) bool {
	plain := strings.ToLower(line)
	return strings.Contains(plain, "trust this folder") ||
		strings.Contains(plain, "quick safety check") ||
		strings.Contains(plain, "yes, i trust") ||
		strings.Contains(plain, "workspace trust required") ||
		strings.Contains(plain, "trust this workspace") ||
		strings.Contains(plain, "[a] trust this workspace") ||
		strings.Contains(plain, "do you trust the files") ||
		strings.Contains(plain, "enter to confirm")
}

func isInteractivePrompt(content string) bool {
	return isTrustPromptLine(content)
}

// SetAgentScreenContent replaces pane content for nested agent TUIs.
// Scrollback holds prior session output; live is the current nested TUI frame.
func (m *Model) SetAgentScreenContent(live, scrollback string) {
	wasAtBottom := m.viewport.AtBottom() || m.viewport.ScrollPercent() >= 0.95

	content := joinScreenContent(scrollback, live)
	content = alignScreenToBottom(content, m.viewport.Height)

	m.Output.Reset()
	m.Output.WriteString(content)
	m.viewport.SetContent(content)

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
			m.viewport, cmd = m.viewport.Update(msg)
		}
	case tea.MouseMsg:
		if m.focused {
			switch msg.Button {
			case tea.MouseButtonWheelUp:
				m.viewport.LineUp(3)
			case tea.MouseButtonWheelDown:
				m.viewport.LineDown(3)
			}
		}
	}

	return m, cmd
}

// getWelcomeMessage returns a Neovim-style welcome message
func (m Model) getWelcomeMessage() string {
	welcomeStyle := lipgloss.NewStyle().
		Foreground(styles.ColorTextDim).
		Align(lipgloss.Center)

	titleStyle := lipgloss.NewStyle().
		Foreground(styles.ColorFocusedPane). // Use blue for title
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
		titleStyle.Render(fmt.Sprintf("hypermux %s", version.Version)),
		"",
		welcomeStyle.Render("Terminal multiplexer for AI agents"),
		welcomeStyle.Render("First run:  :start  →  :trust  →  type a prompt"),
		linkStyle.Render("https://github.com/newtosh/hypermux"),
		"",
		"",
		welcomeStyle.Render(fmt.Sprintf("type  %s          to start agent", commandStyle.Render(":start<Enter>"))),
		welcomeStyle.Render(fmt.Sprintf("type  %s           to switch agent", commandStyle.Render(":agent <name>"))),
		welcomeStyle.Render(fmt.Sprintf("type  %s       to set default agent", commandStyle.Render(":default <name>"))),
		welcomeStyle.Render(fmt.Sprintf("type  %s      to quit hypermux", commandStyle.Render("Ctrl+Q"))),
		"",
		"",
		welcomeStyle.Render(fmt.Sprintf("type  %s            for help", commandStyle.Render(":help<Enter>"))),
		welcomeStyle.Render(fmt.Sprintf("type  %s              for command list", commandStyle.Render("?"))),
		welcomeStyle.Render(fmt.Sprintf("chords: %s then %s to link panes", commandStyle.Render("Ctrl+B"), commandStyle.Render("l"))),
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

// formatDuration converts a duration to a human-readable string
// Examples: 234ms, 5.2s, 2m 30s, 1h 15m
func formatDuration(d time.Duration) string {
	if d < time.Second {
		// Show milliseconds for sub-second durations
		return fmt.Sprintf("%dms", d.Milliseconds())
	} else if d < time.Minute {
		// Show seconds with one decimal place for under a minute
		return fmt.Sprintf("%.1fs", d.Seconds())
	} else if d < time.Hour {
		// Show minutes and seconds for under an hour
		minutes := int(d.Minutes())
		seconds := int(d.Seconds()) % 60
		if seconds > 0 {
			return fmt.Sprintf("%dm %ds", minutes, seconds)
		}
		return fmt.Sprintf("%dm", minutes)
	} else {
		// Show hours and minutes for an hour or more
		hours := int(d.Hours())
		minutes := int(d.Minutes()) % 60
		if minutes > 0 {
			return fmt.Sprintf("%dh %dm", hours, minutes)
		}
		return fmt.Sprintf("%dh", hours)
	}
}

// View renders the pane
func (m Model) View() string {
	// Choose style based on scroll mode, focus and link state
	var borderStyle lipgloss.Style
	var borderColor lipgloss.Color
	if m.scrollMode && m.focused {
		// Bright yellow border for scroll mode
		borderColor = lipgloss.Color("#FFEB3B")
		borderStyle = lipgloss.NewStyle().
			Border(lipgloss.RoundedBorder()).
			BorderForeground(borderColor).
			Padding(0, 1)
	} else if m.focused {
		// Blue border for focused pane
		borderColor = styles.ColorFocusedPane
		borderStyle = styles.PaneFocusedStyle
	} else if m.linked {
		// Orange border for linked panes (global prompt)
		borderColor = styles.ColorFocusedPrompt
		borderStyle = lipgloss.NewStyle().
			Border(lipgloss.RoundedBorder()).
			BorderForeground(borderColor).
			Padding(0, 1)
	} else {
		// Grey border for inactive panes
		borderColor = styles.ColorInactive
		borderStyle = styles.PaneStyle
	}

	// Header with pane indicators, agent name, and status
	statusIcon := m.statusIcon()

	// Build pane indicator - only show THIS pane's window number
	// Color indicates status: blue for active, orange for linked, grey for inactive
	var paneIndicators string
	var color lipgloss.Color

	if m.focused {
		color = styles.ColorFocusedPane // Blue for active/focused
	} else if m.linked {
		color = styles.ColorFocusedPrompt // Orange for linked
	} else {
		color = styles.ColorInactive // Grey for inactive
	}

	// Create a square box with the number inside
	// Using filled blocks with contrasting number
	boxBg := lipgloss.NewStyle().
		Foreground(color).
		Background(color)

	numberStyle := lipgloss.NewStyle().
		Foreground(lipgloss.Color("#000000")).
		Background(color).
		Bold(true)

	numberStr := fmt.Sprintf("%d", m.paneIndex+1)

	// Create a square: left block, number with background, right block
	paneIndicators = boxBg.Render("▌") + numberStyle.Render(numberStr) + boxBg.Render("▐") + "  "

	// Add background agent window icons if in maximized mode
	if len(m.backgroundAgentIndices) > 0 {
		inactiveBg := lipgloss.NewStyle().
			Foreground(styles.ColorInactive).
			Background(styles.ColorInactive)
		inactiveNumStyle := lipgloss.NewStyle().
			Foreground(lipgloss.Color("#000000")).
			Background(styles.ColorInactive).
			Bold(true)

		for _, idx := range m.backgroundAgentIndices {
			bgNumStr := fmt.Sprintf("%d", idx+1)
			paneIndicators += inactiveBg.Render("▌") + inactiveNumStyle.Render(bgNumStr) + inactiveBg.Render("▐") + "  "
		}
	}

	// Link icon if linked to global prompt (using Nerd Font icon)
	linkIcon := ""
	if m.linked {
		linkIcon = lipgloss.NewStyle().
			Foreground(styles.ColorFocusedPrompt).
			Render(" \uf0c1") // nf-fa-link
	}

	attention := ""
	if m.attentionBadge != "" {
		attention = lipgloss.NewStyle().
			Foreground(lipgloss.Color("#FFB86C")).
			Bold(true).
			Render(" [" + strings.ToUpper(m.attentionBadge) + "]")
	}

	modeHint := ""
	if m.modeHint != "" {
		modeHint = lipgloss.NewStyle().
			Foreground(styles.ColorTextDim).
			Render(" [" + m.modeHint + "]")
	}

	// Show "No Agent" for empty panes
	displayName := m.AgentName
	if displayName == "" {
		displayName = "No Agent"
	}

	agentName := styles.PaneHeaderStyle.Render(displayName)
	header := fmt.Sprintf("%s%s %s%s%s%s", paneIndicators, statusIcon, agentName, linkIcon, attention, modeHint)

	// Duration display
	var durationStr string
	if m.Status == messages.StatusProcessing {
		elapsed := time.Since(m.startTime)
		durationStr = fmt.Sprintf(" (%s)", formatDuration(elapsed))
	} else if m.duration > 0 {
		durationStr = fmt.Sprintf(" (%s)", formatDuration(m.duration))
	}

	// Background agents notice (inline with status)
	var bgAgentsNotice string
	if len(m.backgroundAgents) > 0 {
		bgNoticeStyle := lipgloss.NewStyle().
			Foreground(styles.ColorInactive).
			Italic(true)
		bgAgentsNotice = " " + bgNoticeStyle.Render(fmt.Sprintf("[Background: %s]", strings.Join(m.backgroundAgents, ", ")))
	}

	// Conflict badge if workspace has conflicts
	conflictBadge := ""
	if m.workspaceStats != nil && m.workspaceID != "" {
		// This will be populated by the sync system when conflicts are detected
		// For now, we'll add a placeholder that can be updated later
	}

	statusText := lipgloss.NewStyle().
		Foreground(styles.ColorTextDim).
		Render(m.Status.String() + durationStr)

	headerLine := header + " " + statusText + bgAgentsNotice + conflictBadge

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
		// Use the actual border color for footer to match the pane border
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
	labelText := " hypermux "
	if m.scrollMode && m.focused {
		labelText = " hypermux [SCROLL] "
	}
	label := labelStyle.Render(labelText)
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

// ScrollUp scrolls the viewport up by n lines
func (m *Model) ScrollUp(lines int) {
	m.viewport.LineUp(lines)
}

// ScrollDown scrolls the viewport down by n lines
func (m *Model) ScrollDown(lines int) {
	m.viewport.LineDown(lines)
}

// ScrollToTop jumps to the top of the viewport
func (m *Model) ScrollToTop() {
	m.viewport.GotoTop()
}

// ScrollToBottom jumps to the bottom of the viewport
func (m *Model) ScrollToBottom() {
	m.viewport.GotoBottom()
}

// ViewportAtBottom reports whether the viewport is following the latest output.
func (m Model) ViewportAtBottom() bool {
	return m.viewport.AtBottom() || m.viewport.ScrollPercent() >= 0.95
}
