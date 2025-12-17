package statusbar

import (
	"fmt"

	"github.com/charmbracelet/lipgloss"
	"github.com/jonn/hypermux/internal/styles"
)

// Model represents the status bar state
type Model struct {
	Width        int
	SessionID    string
	ActiveAgents int
	TotalAgents  int
}

// New creates a new status bar model
func New() Model {
	return Model{
		SessionID:    generateSessionID(),
		ActiveAgents: 0,
		TotalAgents:  0,
	}
}

// SetWidth updates the status bar width
func (m *Model) SetWidth(width int) {
	m.Width = width
}

// SetAgentCount updates the agent counts
func (m *Model) SetAgentCount(active, total int) {
	m.ActiveAgents = active
	m.TotalAgents = total
}

// View renders the status bar
func (m Model) View() string {
	// Left side: App name
	left := lipgloss.NewStyle().
		Bold(true).
		Foreground(styles.ColorAccent).
		Render("HyperMux")

	// Center: Session info
	center := fmt.Sprintf("Session: %s", m.SessionID)

	// Right side: Agent status
	right := fmt.Sprintf("Agents: %d/%d", m.ActiveAgents, m.TotalAgents)

	// Calculate spacing
	leftWidth := lipgloss.Width(left)
	centerWidth := lipgloss.Width(center)
	rightWidth := lipgloss.Width(right)

	// Padding between sections
	totalContent := leftWidth + centerWidth + rightWidth
	availableSpace := m.Width - totalContent - 4 // -4 for padding

	if availableSpace < 0 {
		availableSpace = 0
	}

	leftPad := availableSpace / 2
	rightPad := availableSpace - leftPad

	spacerLeft := lipgloss.NewStyle().Width(leftPad).Render("")
	spacerRight := lipgloss.NewStyle().Width(rightPad).Render("")

	content := left + spacerLeft + center + spacerRight + right

	return styles.StatusBarStyle.
		Width(m.Width).
		Render(content)
}

// generateSessionID creates a short session identifier
func generateSessionID() string {
	// Simple session ID for now
	return "hmx-001"
}
