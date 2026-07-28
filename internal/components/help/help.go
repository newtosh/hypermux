package help

import (
	"strings"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"
)

// Tab represents a help tab
type Tab int

const (
	TabNavigation Tab = iota
	TabChordMode
	TabCommands
	TabActions
	TabWorkspace
)

var tabNames = []string{"Navigation", "Chord Mode", "Commands", "Actions", "Workspace"}

// Model represents the help modal component
type Model struct {
	active     bool
	currentTab Tab
	width      int
	height     int
}

// New creates a new help model
func New() Model {
	return Model{
		active:     false,
		currentTab: TabNavigation,
	}
}

// SetActive sets whether the help is shown
func (m *Model) SetActive(active bool) {
	m.active = active
	if active {
		m.currentTab = TabNavigation
	}
}

// IsActive returns whether the help is shown
func (m Model) IsActive() bool {
	return m.active
}

// SetSize sets the available size for the help modal
func (m *Model) SetSize(width, height int) {
	m.width = width
	m.height = height
}

// Update handles input for the help modal
func (m Model) Update(msg tea.Msg) (Model, tea.Cmd) {
	if !m.active {
		return m, nil
	}

	switch msg := msg.(type) {
	case tea.KeyMsg:
		switch msg.String() {
		case "tab", "l", "right":
			// Next tab
			m.currentTab = Tab((int(m.currentTab) + 1) % len(tabNames))
			return m, nil
		case "shift+tab", "h", "left":
			// Previous tab
			m.currentTab = Tab((int(m.currentTab) - 1 + len(tabNames)) % len(tabNames))
			return m, nil
		default:
			// Any other key closes help
			m.active = false
			return m, nil
		}
	}
	return m, nil
}

// View renders the help modal
func (m Model) View() string {
	if !m.active {
		return ""
	}

	// Calculate modal dimensions - wider to cover background borders
	modalWidth := 90
	if m.width > 0 && m.width < modalWidth+10 {
		modalWidth = m.width - 10
	}
	if modalWidth < 60 {
		modalWidth = 60
	}

	// Render tabs
	tabs := m.renderTabs(modalWidth)

	// Render content for current tab
	content := m.renderTabContent(modalWidth)

	// Footer hint without background
	footerStyle := lipgloss.NewStyle().
		Foreground(lipgloss.Color("#6272A4"))

	footer := footerStyle.Render("Tab/Shift+Tab: switch tabs | Any other key: close")

	// Combine all parts
	helpContent := lipgloss.JoinVertical(lipgloss.Left,
		tabs,
		"",
		content,
		"",
		footer,
	)

	return helpContent
}

// renderTabs renders the tab bar
func (m Model) renderTabs(width int) string {
	activeStyle := lipgloss.NewStyle().
		Foreground(lipgloss.Color("#F8F8F2")).
		Background(lipgloss.Color("#44475A")).
		Bold(true).
		Padding(0, 1)

	inactiveStyle := lipgloss.NewStyle().
		Foreground(lipgloss.Color("#8B9DC3")).
		Padding(0, 1)

	separator := lipgloss.NewStyle().
		Foreground(lipgloss.Color("#44475A")).
		Render(" | ")

	var tabs []string
	for i, name := range tabNames {
		if Tab(i) == m.currentTab {
			tabs = append(tabs, activeStyle.Render(name))
		} else {
			tabs = append(tabs, inactiveStyle.Render(name))
		}
	}

	tabBar := strings.Join(tabs, separator)

	return tabBar
}

// renderTabContent renders the content for the current tab
func (m Model) renderTabContent(width int) string {
	keyStyle := lipgloss.NewStyle().
		Foreground(lipgloss.Color("#50FA7B")).
		Width(18)

	descStyle := lipgloss.NewStyle().
		Foreground(lipgloss.Color("#F8F8F2"))

	sectionStyle := lipgloss.NewStyle().
		Foreground(lipgloss.Color("#F8F8F2")).
		Background(lipgloss.Color("#44475A")).
		Bold(true).
		Width(width).
		Padding(0, 1)

	renderEntry := func(key, desc string) string {
		return keyStyle.Render(key) + descStyle.Render(desc)
	}

	var lines []string

	switch m.currentTab {
	case TabNavigation:
		lines = append(lines, sectionStyle.Render("Getting Started"))
		lines = append(lines, "")
		lines = append(lines, descStyle.Render("First run: :start → :trust → type a prompt at the bottom bar."))
		lines = append(lines, descStyle.Render("Linked panes (orange border) receive global prompts."))
		lines = append(lines, "")
		lines = append(lines, sectionStyle.Render("Focus & Movement"))
		lines = append(lines, "")
		lines = append(lines, renderEntry("Tab", "Toggle focus between input and pane"))
		lines = append(lines, renderEntry("Esc", "Return to input / Exit modes"))
		lines = append(lines, renderEntry("Ctrl+Left/Right", "Switch between panes"))
		lines = append(lines, renderEntry("Cmd+Left/Right", "Switch between panes (macOS)"))
		lines = append(lines, renderEntry("j / k", "Scroll line up/down (pane focused)"))
		lines = append(lines, renderEntry("Ctrl+D / Ctrl+U", "Page down/up in pane"))
		lines = append(lines, "")
		lines = append(lines, sectionStyle.Render("History"))
		lines = append(lines, "")
		lines = append(lines, renderEntry("Up / Down", "Navigate prompt/command history"))
		lines = append(lines, descStyle.Render("  (Separate history for prompts and commands)"))

	case TabChordMode:
		lines = append(lines, sectionStyle.Render("Chord Mode (Ctrl+B prefix, tmux-style)"))
		lines = append(lines, "")
		lines = append(lines, renderEntry("Ctrl+B (Cmd+B)", "Enter chord mode (2 second timeout)"))
		lines = append(lines, renderEntry("Ctrl+B, m", "Maximize/minimize focused pane"))
		lines = append(lines, renderEntry("Ctrl+B, l", "Toggle link for focused pane"))
		lines = append(lines, renderEntry("Ctrl+B, L", "Toggle link for ALL panes"))
		lines = append(lines, renderEntry("Ctrl+B, S", "Toggle scroll mode"))
		lines = append(lines, renderEntry("Ctrl+B, n", "Toggle nav mode"))
		lines = append(lines, "")
		lines = append(lines, sectionStyle.Render("Nav Mode (Vim-Style Pane Switching)"))
		lines = append(lines, "")
		lines = append(lines, renderEntry("Ctrl+B, n", "Enter nav mode"))
		lines = append(lines, renderEntry("Esc", "Exit nav mode"))
		lines = append(lines, renderEntry("h / l", "Switch to previous / next pane"))
		lines = append(lines, renderEntry("←/→ arrows", "Switch to previous / next pane"))
		lines = append(lines, descStyle.Render("  Green border indicates nav mode is active"))
		lines = append(lines, "")
		lines = append(lines, sectionStyle.Render("Scroll Mode (View Output History)"))
		lines = append(lines, "")
		lines = append(lines, renderEntry("Ctrl+B, S", "Enter/exit scroll mode"))
		lines = append(lines, renderEntry("g / G", "Jump to top / bottom"))
		lines = append(lines, renderEntry("j / k", "Scroll line down / up"))
		lines = append(lines, renderEntry("h / l", "Page scroll (5 lines)"))
		lines = append(lines, renderEntry("←/→ arrows", "Page scroll (5 lines)"))
		lines = append(lines, descStyle.Render("  Yellow border indicates scroll mode is active"))
		lines = append(lines, "")
		lines = append(lines, sectionStyle.Render("Pane Linking"))
		lines = append(lines, "")
		lines = append(lines, descStyle.Render("Control which panes receive global prompts:"))
		lines = append(lines, "")
		lines = append(lines, renderEntry("Orange border", "Linked - receives prompts"))
		lines = append(lines, renderEntry("Grey border", "Unlinked - ignores prompts"))
		lines = append(lines, renderEntry("Blue border", "Active pane"))
		lines = append(lines, renderEntry("Ctrl+B, l", "Toggle link for focused pane"))
		lines = append(lines, renderEntry("Ctrl+B, L", "Toggle link for all panes"))
		lines = append(lines, descStyle.Render("  Maximize (Ctrl+B, m) unlinks background panes from broadcast"))

	case TabCommands:
		lines = append(lines, sectionStyle.Render("Command Mode (vim-style)"))
		lines = append(lines, "")
		lines = append(lines, renderEntry(":", "Enter command mode"))
		lines = append(lines, renderEntry(":start", "Start agent with ephemeral workspace"))
		lines = append(lines, renderEntry(":stop", "Stop agent and cleanup workspace"))
		lines = append(lines, renderEntry(":restart", "Restart agent with fresh workspace"))
		lines = append(lines, renderEntry(":agent <name>", "Switch agent (claude, copilot, codex, cursor)"))
		lines = append(lines, renderEntry(":default <name>", "Set default agent"))
		lines = append(lines, renderEntry(":diff", "Show diff viewer for file changes"))
		lines = append(lines, renderEntry(":apply", "Apply all pending changes"))
		lines = append(lines, renderEntry(":drop", "Drop all pending changes"))
		lines = append(lines, renderEntry(":trust", "Accept folder-trust prompts (all panes; auto on ephemeral)"))
		lines = append(lines, renderEntry(":tab [n|all]", "Send Tab to agent (mode cycle); default=focused pane"))
		lines = append(lines, renderEntry("Esc", "Exit command mode"))

	case TabActions:
		lines = append(lines, sectionStyle.Render("Agent Interaction"))
		lines = append(lines, "")
		lines = append(lines, renderEntry("Enter", "Submit prompt to agent"))
		lines = append(lines, renderEntry("Arrow keys", "Send to agent (when pane focused)"))
		lines = append(lines, renderEntry("Tab", "Focus pane (from prompt) or send Tab to agent (pane focused)"))
		lines = append(lines, renderEntry("Shift+Tab", "Send Tab to focused agent (mode cycle) without leaving prompt"))
		lines = append(lines, renderEntry("Ctrl+[", "Send Esc to agent (cancel)"))
		lines = append(lines, renderEntry("1-9", "Send number to agent (menu select)"))
		lines = append(lines, "")
		lines = append(lines, sectionStyle.Render("hypermux Actions"))
		lines = append(lines, "")
		lines = append(lines, renderEntry("Ctrl+C", "Interrupt agent / Quit (in input)"))
		lines = append(lines, renderEntry("Ctrl+Q", "Always quit hypermux"))
		lines = append(lines, renderEntry("?", "Toggle this help screen"))

	case TabWorkspace:
		lines = append(lines, sectionStyle.Render("Trust and safety"))
		lines = append(lines, "")
		lines = append(lines, descStyle.Render("hypermux is not a sandbox. It orchestrates external agent CLIs in PTY panes."))
		lines = append(lines, descStyle.Render(":trust and auto-trust are conveniences for CLI trust dialogs only."))
		lines = append(lines, descStyle.Render(":trust also enables always-trust-ephemeral for this session (HYPERMUX_AUTO_TRUST=0 wins)."))
		lines = append(lines, "")
		lines = append(lines, sectionStyle.Render("Ephemeral Workspace"))
		lines = append(lines, "")

		// Description text without background
		lines = append(lines, descStyle.Render("Agents work in isolated temp directories."))
		lines = append(lines, descStyle.Render("Changes are tracked and can be reviewed"))
		lines = append(lines, descStyle.Render("before applying to your original project."))
		lines = append(lines, "")
		lines = append(lines, sectionStyle.Render("Diff Viewer Controls"))
		lines = append(lines, "")
		lines = append(lines, renderEntry("j / k", "Navigate file list"))
		lines = append(lines, renderEntry("a", "Apply current file"))
		lines = append(lines, renderEntry("d", "Drop current file"))
		lines = append(lines, renderEntry("A", "Apply all pending files"))
		lines = append(lines, renderEntry("D", "Drop all pending files"))
		lines = append(lines, renderEntry("n / p", "Next/prev pending file"))
		lines = append(lines, renderEntry("q / Esc", "Close diff viewer"))
		lines = append(lines, "")
		lines = append(lines, sectionStyle.Render("Rollback"))
		lines = append(lines, "")
		lines = append(lines, descStyle.Render(":drop discards ephemeral workspace changes."))
		lines = append(lines, descStyle.Render(":apply may write .bak backups beside originals before applying."))
	}

	return strings.Join(lines, "\n")
}
