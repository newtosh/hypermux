package statusbar

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/charmbracelet/lipgloss"
	"github.com/newtosh/hypermux/internal/styles"
	"github.com/newtosh/hypermux/internal/version"
)

// Model represents the status bar state
type Model struct {
	Width         int
	SessionID     string
	WorkDir       string
	ActiveAgents  int
	TotalAgents   int
	FocusedPane   int
	PaneNames     []string
	PaneLinked    []bool
	ViewMode      string // "normal" or "maximized"
	MaximizedPane int
	AttentionNote string // Background pane attention hint for status bar
}

// New creates a new status bar model
func New() Model {
	return Model{
		SessionID:     generateSessionID(),
		ActiveAgents:  0,
		TotalAgents:   0,
		FocusedPane:   0,
		PaneNames:     []string{},
		PaneLinked:    []bool{},
		ViewMode:      "normal",
		MaximizedPane: -1,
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

// SetPaneInfo updates pane display information
func (m *Model) SetPaneInfo(focusedPane int, paneNames []string, paneLinked []bool, viewMode string, maximizedPane int) {
	m.FocusedPane = focusedPane
	m.PaneNames = paneNames
	m.PaneLinked = paneLinked
	m.ViewMode = viewMode
	m.MaximizedPane = maximizedPane
}

// SetAttentionNote sets a short background-pane attention hint (empty clears).
func (m *Model) SetAttentionNote(note string) {
	m.AttentionNote = note
}

// SetWorkDir updates the working directory path
func (m *Model) SetWorkDir(workDir string) {
	m.WorkDir = workDir
}

// View renders the status bar
func (m Model) View() string {
	// Left side: App name with version
	left := lipgloss.NewStyle().
		Bold(true).
		Foreground(styles.ColorAccent).
		Render(fmt.Sprintf("hypermux %s", version.Version))

	// Center: Session info or maximized window info
	var center string
	if m.ViewMode == "maximized" && m.MaximizedPane >= 0 {
		// Show maximized window info
		activeName := "Empty"
		if m.MaximizedPane < len(m.PaneNames) {
			activeName = m.PaneNames[m.MaximizedPane]
		}

		center = lipgloss.NewStyle().
			Foreground(styles.ColorTextDim).
			Render(fmt.Sprintf("Window %d: %s", m.MaximizedPane+1, activeName))
	} else {
		// Format working directory path - show basename or home-relative path
		pathDisplay := m.WorkDir

		// Always show path if we have one
		if pathDisplay != "" {
			// Ensure we have absolute path
			if !filepath.IsAbs(pathDisplay) {
				if absPath, err := filepath.Abs(pathDisplay); err == nil {
					pathDisplay = absPath
				}
			}

			// Replace home directory with ~
			if homeDir, err := os.UserHomeDir(); err == nil {
				if strings.HasPrefix(pathDisplay, homeDir) {
					pathDisplay = "~" + strings.TrimPrefix(pathDisplay, homeDir)
				}
			}

			// If path is still very long, show just the basename
			if len(pathDisplay) > 40 {
				pathDisplay = ".../" + filepath.Base(pathDisplay)
			}

			center = fmt.Sprintf("Session: %s • %s", m.SessionID, pathDisplay)
		} else {
			// Fallback: try to get current directory
			if cwd, err := os.Getwd(); err == nil && cwd != "" {
				pathDisplay = cwd
				if homeDir, err := os.UserHomeDir(); err == nil {
					if strings.HasPrefix(pathDisplay, homeDir) {
						pathDisplay = "~" + strings.TrimPrefix(pathDisplay, homeDir)
					}
				}
				if len(pathDisplay) > 40 {
					pathDisplay = ".../" + filepath.Base(pathDisplay)
				}
				center = fmt.Sprintf("Session: %s • %s", m.SessionID, pathDisplay)
			} else {
				center = fmt.Sprintf("Session: %s", m.SessionID)
			}
		}
		center = lipgloss.NewStyle().
			Foreground(styles.ColorTextDim).
			Render(center)
	}

	// Right side: optional attention + agent status
	rightText := fmt.Sprintf("Agents: %d/%d", m.ActiveAgents, m.TotalAgents)
	if m.AttentionNote != "" {
		rightText = m.AttentionNote + " • " + rightText
	}
	right := lipgloss.NewStyle().
		Foreground(styles.ColorTextDim).
		Render(rightText)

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
