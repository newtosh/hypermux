package input

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"

	"github.com/charmbracelet/bubbles/cursor"
	"github.com/charmbracelet/bubbles/textarea"
	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"
	"github.com/jonn/hypermux/internal/messages"
	"github.com/jonn/hypermux/internal/styles"
)

// InputMode represents the current input mode
type InputMode int

const (
	ModePrompt      InputMode = iota // Normal prompt mode
	ModeCommand                      // Command mode (like vim's :)
	ModeCommandOnly                  // Command-only mode (no prompts allowed)
)

// historyFile represents the structure of the persisted history file
type historyFile struct {
	PromptHistory  []string `json:"promptHistory"`
	CommandHistory []string `json:"commandHistory"`
}

// getHistoryFilePath returns the path to the history file
func getHistoryFilePath() (string, error) {
	homeDir, err := os.UserHomeDir()
	if err != nil {
		return "", err
	}
	return filepath.Join(homeDir, ".hypermux_history"), nil
}

// loadHistory loads history from the persistent file
func loadHistory() (promptHistory []string, commandHistory []string) {
	filePath, err := getHistoryFilePath()
	if err != nil {
		// Can't get home dir, return empty history
		return []string{}, []string{}
	}

	// Read the file
	data, err := os.ReadFile(filePath)
	if err != nil {
		// File doesn't exist or can't be read, return empty history
		return []string{}, []string{}
	}

	// Parse JSON
	var histFile historyFile
	err = json.Unmarshal(data, &histFile)
	if err != nil {
		// Invalid JSON, return empty history
		return []string{}, []string{}
	}

	return histFile.PromptHistory, histFile.CommandHistory
}

// saveHistory saves history to the persistent file
func saveHistory(promptHistory, commandHistory []string) error {
	filePath, err := getHistoryFilePath()
	if err != nil {
		return err
	}

	// Create history file structure
	histFile := historyFile{
		PromptHistory:  promptHistory,
		CommandHistory: commandHistory,
	}

	// Marshal to JSON
	data, err := json.MarshalIndent(histFile, "", "  ")
	if err != nil {
		return err
	}

	// Write to file with user-only permissions
	err = os.WriteFile(filePath, data, 0600)
	return err
}

// Model represents the prompt input
type Model struct {
	textarea        textarea.Model
	width           int
	focused         bool
	mode            InputMode
	promptHistory   []string // History of prompts
	commandHistory  []string // History of commands
	historyPosition int      // Current position in history (-1 means not navigating)
	tempInput       string   // Temporarily store current input when navigating history
	chordMode       bool     // Whether chord mode is active
	navMode         bool     // Whether nav mode is active
	scrollMode      bool     // Whether scroll mode is active
	linkStates      []bool   // Link status for each pane (true = linked)
}

// New creates a new input model
func New() Model {
	ta := textarea.New()
	ta.Placeholder = "Enter prompt..."
	ta.CharLimit = 5000 // Increased for multi-line
	// Don't set height here - we'll adjust it dynamically based on content
	ta.MaxHeight = 5 // Max 5 lines for compact display
	ta.SetWidth(80)
	ta.Focus()

	// Configure cursor - blinking line cursor
	ta.Cursor.SetMode(cursor.CursorBlink)
	ta.Cursor.Style = lipgloss.NewStyle().
		Foreground(lipgloss.Color("#00BFFF"))

	// Show line numbers is off by default, which is what we want
	ta.ShowLineNumbers = false

	// Enable key map for Shift+Enter to add newlines (Enter will be handled separately)
	ta.KeyMap.InsertNewline.SetEnabled(true)

	// Load persistent history from file
	promptHist, commandHist := loadHistory()

	m := Model{
		textarea:        ta,
		focused:         true,
		mode:            ModePrompt,
		promptHistory:   promptHist,
		commandHistory:  commandHist,
		historyPosition: -1,
	}

	// Set initial height
	m.updateHeight()

	return m
}

// SetWidth updates the input width
func (m *Model) SetWidth(width int) {
	m.width = width

	// Calculate prefix width that will be added in View()
	// Note: Unicode chars and nerd fonts may have variable width, so add buffer

	// State indicator: "▌X▐ " where ▌/▐ are wide chars
	stateIndicatorWidth := 4

	// Label: "Prompt: " = 8, "Command: " = 9 - use max
	labelWidth := 9

	// Link indicator: only shown when multiple panes exist
	// Format: "\uf0c1 ●○ " (nerd font icon + space + dots + space)
	linkIndicatorWidth := 0
	if len(m.linkStates) > 1 {
		// Nerd font icon (2 visual width) + space (1) + dots (N) + space (1)
		// Wide chars like ● and ○ may be 2 chars each
		linkIndicatorWidth = 4 + (len(m.linkStates) * 2)
	}

	totalPrefixWidth := linkIndicatorWidth + stateIndicatorWidth + labelWidth

	// Available content width = total width - 2 (for left/right borders)
	contentWidth := width - 2
	if contentWidth < 20 {
		contentWidth = 20
	}

	// Textarea width = content width - prefix width
	// Subtract a bit more for safety margin with Unicode rendering
	textareaWidth := contentWidth - totalPrefixWidth - 2
	if textareaWidth < 10 {
		textareaWidth = 10
	}

	m.textarea.SetWidth(textareaWidth)
}

// SetChordMode updates the chord mode state
func (m *Model) SetChordMode(active bool) {
	m.chordMode = active
}

// SetNavMode updates the nav mode state
func (m *Model) SetNavMode(active bool) {
	m.navMode = active
}

// SetScrollMode updates the scroll mode state
func (m *Model) SetScrollMode(active bool) {
	m.scrollMode = active
}

// SetLinkStatus updates the link status for each pane
func (m *Model) SetLinkStatus(linkStates []bool) {
	m.linkStates = linkStates
	// Update width to account for new link indicator space
	m.SetWidth(m.width)
}

// Focus sets focus to the input
func (m *Model) Focus() tea.Cmd {
	m.focused = true
	return m.textarea.Focus()
}

// Blur removes focus from the input
func (m *Model) Blur() {
	m.focused = false
	m.textarea.Blur()
}

// Value returns the current input value
func (m Model) Value() string {
	return m.textarea.Value()
}

// Reset clears the input
func (m *Model) Reset() {
	m.textarea.Reset()
	m.updateHeight()
}

// SetMode changes the input mode
func (m *Model) SetMode(mode InputMode) {
	m.mode = mode
	switch mode {
	case ModeCommand:
		m.textarea.Placeholder = "Enter command..."
	case ModeCommandOnly:
		m.textarea.Placeholder = "Commands only (type : for help)..."
	default:
		m.textarea.Placeholder = "Enter prompt..."
	}
}

// Mode returns the current input mode
func (m Model) Mode() InputMode {
	return m.mode
}

// AddToHistory adds an entry to the appropriate history
func (m *Model) AddToHistory(value string) {
	if value == "" {
		return
	}

	const maxHistory = 100

	if m.mode == ModeCommand {
		// Add to command history
		// Don't add duplicates if it's the same as the last entry
		if len(m.commandHistory) == 0 || m.commandHistory[len(m.commandHistory)-1] != value {
			m.commandHistory = append(m.commandHistory, value)
			// Trim to max size
			if len(m.commandHistory) > maxHistory {
				m.commandHistory = m.commandHistory[1:]
			}
		}
	} else {
		// Add to prompt history
		if len(m.promptHistory) == 0 || m.promptHistory[len(m.promptHistory)-1] != value {
			m.promptHistory = append(m.promptHistory, value)
			if len(m.promptHistory) > maxHistory {
				m.promptHistory = m.promptHistory[1:]
			}
		}
	}

	// Reset history navigation
	m.historyPosition = -1
	m.tempInput = ""
}

// navigateHistory moves through history with up/down arrows
func (m *Model) navigateHistory(direction int) {
	// Get appropriate history based on current mode
	var history []string
	if m.mode == ModeCommand {
		history = m.commandHistory
	} else {
		history = m.promptHistory
	}

	if len(history) == 0 {
		return
	}

	// If starting to navigate, save current input
	if m.historyPosition == -1 {
		m.tempInput = m.textarea.Value()
		m.historyPosition = len(history)
	}

	// Navigate
	m.historyPosition += direction

	// Clamp to valid range
	if m.historyPosition < 0 {
		m.historyPosition = 0
	} else if m.historyPosition > len(history) {
		m.historyPosition = len(history)
	}

	// Set input value
	if m.historyPosition == len(history) {
		// Back to original input
		m.textarea.SetValue(m.tempInput)
	} else {
		// Show history entry
		m.textarea.SetValue(history[m.historyPosition])
	}

	// Update height for new content
	m.updateHeight()
}

// resetHistoryNavigation resets history navigation state
func (m *Model) resetHistoryNavigation() {
	m.historyPosition = -1
	m.tempInput = ""
}

// updateHeight adjusts textarea height based on content (1-5 lines)
func (m *Model) updateHeight() {
	lineCount := m.textarea.LineCount()
	if lineCount < 1 {
		lineCount = 1
	}
	if lineCount > 5 {
		lineCount = 5
	}
	m.textarea.SetHeight(lineCount)
}

// SaveHistory saves the current history to persistent storage
func (m *Model) SaveHistory() error {
	return saveHistory(m.promptHistory, m.commandHistory)
}

// Update handles messages
func (m *Model) Update(msg tea.Msg) (*Model, tea.Cmd) {
	var cmd tea.Cmd
	oldValue := m.textarea.Value()

	switch msg := msg.(type) {
	case tea.KeyMsg:
		// Handle Enter key (without Shift) for submission
		// Shift+Enter is handled by textarea for adding newlines
		keyStr := msg.String()
		keyType := msg.Type

		// Only intercept plain Enter, not Shift+Enter
		isPlainEnter := (keyType == tea.KeyEnter || keyStr == "enter") &&
			!msg.Alt // Not Alt+Enter

		if isPlainEnter {
			if m.textarea.Value() != "" {
				value := m.textarea.Value()

				// Trim leading/trailing whitespace but preserve internal newlines
				value = strings.TrimSpace(value)

				// Skip if value is now empty after cleanup
				if value == "" {
					m.textarea.Reset()
					return m, nil
				}

				// Add to history before resetting
				m.AddToHistory(value)

				m.textarea.Reset()

				// Route based on current mode
				if m.mode == ModeCommand || m.mode == ModeCommandOnly {
					// In command mode, send as CommandMsg
					return m, func() tea.Msg {
						return messages.CommandMsg{Command: value}
					}
				} else {
					// In prompt mode, send as PromptSubmitMsg
					return m, func() tea.Msg {
						return messages.PromptSubmitMsg{Prompt: value}
					}
				}
			}
			// Always return here - never pass plain Enter to textarea
			return m, nil
		}

		// Handle up/down for history navigation (only when not on first/last line)
		switch msg.String() {
		case "up":
			// Only navigate history if cursor is on first line
			if m.textarea.Line() == 0 {
				m.navigateHistory(-1)
				return m, nil
			}

		case "down":
			// Only navigate history if cursor is on last line
			if m.textarea.Line() == m.textarea.LineCount()-1 {
				m.navigateHistory(1)
				return m, nil
			}
		}
	}

	// Update the textarea (plain Enter is blocked above, Shift+Enter passes through)
	m.textarea, cmd = m.textarea.Update(msg)

	// Update height based on content (1-10 lines)
	m.updateHeight()

	// If the user typed something (value changed), reset history navigation
	if m.textarea.Value() != oldValue && m.historyPosition != -1 {
		m.resetHistoryNavigation()
	}

	return m, cmd
}

// getStateIndicator returns the symbol and color for the current state
func (m Model) getStateIndicator() (symbol string, color lipgloss.Color) {
	// Priority order: scroll > nav > chord > command > prompt
	if m.scrollMode {
		return "S", lipgloss.Color("#FFEB3B") // Yellow
	}
	if m.navMode {
		return "N", lipgloss.Color("#4CAF50") // Green
	}
	if m.chordMode {
		return "⌘", lipgloss.Color("#00D9FF") // Bright cyan
	}
	if m.mode == ModeCommand || m.mode == ModeCommandOnly {
		return "C", lipgloss.Color("#00FF00") // Green
	}
	return "P", lipgloss.Color("#FFA500") // Orange (default prompt)
}

// renderStateIndicator renders the powerline-style state indicator box
func (m Model) renderStateIndicator() string {
	symbol, color := m.getStateIndicator()

	boxStyle := lipgloss.NewStyle().
		Foreground(color).
		Background(color)

	symbolStyle := lipgloss.NewStyle().
		Foreground(lipgloss.Color("#000000")). // Black text for contrast
		Background(color).
		Bold(true)

	return boxStyle.Render("▌") + symbolStyle.Render(symbol) + boxStyle.Render("▐") + " "
}

// renderLinkIndicator renders the link status dots at the end of the input bar
func (m Model) renderLinkIndicator() string {
	// Only show if we have multiple panes
	if len(m.linkStates) <= 1 {
		return ""
	}

	// Link icon style
	iconStyle := lipgloss.NewStyle().
		Foreground(lipgloss.Color("#6272A4")) // Dim color for icon

	linkedStyle := lipgloss.NewStyle().
		Foreground(lipgloss.Color("#FFA500")) // Orange for linked
	unlinkedStyle := lipgloss.NewStyle().
		Foreground(lipgloss.Color("#888888")) // Grey for unlinked

	var dots []string
	for _, isLinked := range m.linkStates {
		if isLinked {
			dots = append(dots, linkedStyle.Render("●")) // Filled circle
		} else {
			dots = append(dots, unlinkedStyle.Render("○")) // Empty circle
		}
	}

	// Link icon (nerd font) + dots + spacing
	return iconStyle.Render("\uf0c1") + " " + strings.Join(dots, "") + " "
}

// View renders the input
func (m Model) View() string {
	var style lipgloss.Style
	var labelText string
	var labelColor lipgloss.Color

	// Choose style and label based on mode
	switch m.mode {
	case ModeCommand, ModeCommandOnly:
		if m.focused {
			style = styles.InputCommandStyle
		} else {
			style = styles.InputCommandUnfocusedStyle
		}
		labelText = "Command: "
		labelColor = styles.ColorCommand
	default:
		if m.focused {
			style = styles.InputFocusedStyle
		} else {
			style = styles.InputStyle
		}
		labelText = "Prompt: "
		labelColor = styles.ColorTextDim
	}

	// Override border color for special modes (priority: scroll > nav > chord)
	if m.scrollMode {
		style = style.BorderForeground(lipgloss.Color("#FFEB3B")) // Yellow
	} else if m.navMode {
		style = style.BorderForeground(lipgloss.Color("#4CAF50")) // Green
	} else if m.chordMode {
		style = style.BorderForeground(lipgloss.Color("#00D9FF")) // Bright cyan
	}

	stateIndicator := m.renderStateIndicator()
	label := lipgloss.NewStyle().
		Foreground(labelColor).
		Render(labelText)

	linkIndicator := m.renderLinkIndicator()
	textareaView := m.textarea.View()

	// The width we receive (m.width) already accounts for the left margin
	// We just need to account for the border itself (which lipgloss applies)
	// The style.Width() sets the CONTENT width, and lipgloss adds border on top
	contentWidth := m.width - 2 // -2 for left/right borders
	if contentWidth < 20 {
		contentWidth = 20
	}

	// Build content with link indicator on the LEFT side (before state indicator)
	textareaLines := strings.Split(textareaView, "\n")

	// Calculate prefix width (link indicator + state indicator + label)
	fullPrefixWidth := lipgloss.Width(linkIndicator + stateIndicator + label)

	var lines []string
	for i, taLine := range textareaLines {
		if i == 0 {
			// First line: link indicator + state indicator + label + textarea
			lineContent := linkIndicator + stateIndicator + label + taLine
			lines = append(lines, lineContent)
		} else {
			// Subsequent lines: indent to align with textarea content
			indent := strings.Repeat(" ", fullPrefixWidth)
			lines = append(lines, indent+taLine)
		}
	}

	// If no lines, just show the prefix
	if len(lines) == 0 {
		lines = append(lines, linkIndicator+stateIndicator+label)
	}

	content := strings.Join(lines, "\n")

	return style.
		Width(contentWidth).
		Render(content)
}

// Height returns the current height of the input component (including border)
func (m Model) Height() int {
	// Height is: border top (1) + textarea line count + border bottom (1)
	return m.textarea.LineCount() + 2
}
