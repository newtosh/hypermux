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
	"github.com/newtosh/hypermux/internal/messages"
	"github.com/newtosh/hypermux/internal/styles"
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
	ta.Placeholder = "Ask anything..."
	ta.CharLimit = 5000 // Increased for multi-line
	// Don't set height here - we'll adjust it dynamically based on content
	ta.MaxHeight = 5 // Max 5 lines for compact display
	ta.SetWidth(80)
	ta.Focus()

	// Configure cursor - blinking line cursor
	ta.Cursor.SetMode(cursor.CursorBlink)
	ta.Cursor.Style = lipgloss.NewStyle().
		Foreground(lipgloss.Color("#00BFFF"))

	// Match chrome band; default textarea uses black CursorLine / thick-border prompt.
	ta.Prompt = ""
	applyChromeTextareaStyles(&ta)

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

func applyChromeTextareaStyles(ta *textarea.Model) {
	base := lipgloss.NewStyle().Foreground(styles.ColorText)
	placeholder := lipgloss.NewStyle().Foreground(styles.ColorTextDim)
	eob := lipgloss.NewStyle().Foreground(styles.ColorTextDim)

	style := textarea.Style{
		Base:             base,
		CursorLine:       base,
		CursorLineNumber: placeholder,
		EndOfBuffer:      eob,
		LineNumber:       placeholder,
		Placeholder:      placeholder,
		Prompt:           base,
		Text:             base,
	}
	ta.FocusedStyle = style
	ta.BlurredStyle = style
}

// SetWidth sets the outer visual width of the prompt bar in terminal cells.
func (m *Model) SetWidth(outerWidth int) {
	m.width = outerWidth
	if outerWidth < 10 {
		outerWidth = 10
	}

	// Rounded border (2) + horizontal padding (2) — must match styles.ChromeHorizontalFrame.
	const chromeOverhead = styles.ChromeHorizontalFrame
	contentArea := outerWidth - chromeOverhead
	if contentArea < 20 {
		contentArea = 20
	}

	prefixWidth := m.prefixWidth()
	textareaWidth := contentArea - prefixWidth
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
		m.textarea.Placeholder = "help"
		m.textarea.Prompt = ":"
	case ModeCommandOnly:
		m.textarea.Placeholder = "commands only"
		m.textarea.Prompt = ":"
	default:
		m.textarea.Placeholder = "Ask anything..."
		m.textarea.Prompt = ""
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

	// Update height based on content (1-5 lines)
	m.updateHeight()

	// If the user typed something (value changed), reset history navigation
	if m.textarea.Value() != oldValue && m.historyPosition != -1 {
		m.resetHistoryNavigation()
	}

	return m, cmd
}

// renderPrefix returns link dots and optional mode indicator (no text label).
func (m Model) renderPrefix() string {
	prefix := m.renderLinkIndicator()
	if m.scrollMode || m.navMode || m.chordMode || m.mode == ModeCommand || m.mode == ModeCommandOnly {
		prefix += m.renderStateIndicator()
	}
	return prefix
}

// prefixWidth measures the rendered prefix in cells.
func (m Model) prefixWidth() int {
	return lipgloss.Width(m.renderPrefix())
}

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
	return m.viewWithOuterWidth(m.width)
}

// viewWithOuterWidth renders the prompt bar at a specific outer width in cells.
func (m Model) viewWithOuterWidth(outerWidth int) string {
	var style lipgloss.Style

	switch m.mode {
	case ModeCommand, ModeCommandOnly:
		if m.focused {
			style = styles.InputCommandStyle
		} else {
			style = styles.InputCommandUnfocusedStyle
		}
	default:
		if m.focused {
			style = styles.InputFocusedStyle
		} else {
			style = styles.InputStyle
		}
	}

	if m.scrollMode {
		style = style.BorderForeground(lipgloss.Color("#FFEB3B"))
	} else if m.navMode {
		style = style.BorderForeground(lipgloss.Color("#4CAF50"))
	} else if m.chordMode {
		style = style.BorderForeground(lipgloss.Color("#00D9FF"))
	}

	prefix := m.renderPrefix()
	prefixWidth := lipgloss.Width(prefix)

	contentArea := outerWidth - styles.ChromeHorizontalFrame
	if contentArea < 20 {
		contentArea = 20
	}
	editorWidth := contentArea - prefixWidth
	if editorWidth < 10 {
		editorWidth = 10
	}

	editor := m.renderEditorContent()
	editorFg := styles.ColorTextDim
	if m.mode == ModeCommand || m.mode == ModeCommandOnly {
		editorFg = styles.ColorCommand
	}
	editorLines := strings.Split(editor, "\n")

	var lines []string
	for i, editorLine := range editorLines {
		var line string
		if i == 0 {
			editorStyled := lipgloss.NewStyle().
				Foreground(editorFg).
				Width(editorWidth).
				Render(editorLine)
			line = prefix + editorStyled
		} else {
			line = lipgloss.NewStyle().
				Foreground(editorFg).
				Width(contentArea).
				Render(strings.Repeat(" ", prefixWidth) + editorLine)
		}
		if pad := contentArea - lipgloss.Width(line); pad > 0 {
			line += strings.Repeat(" ", pad)
		}
		lines = append(lines, line)
	}
	if len(lines) == 0 {
		lines = append(lines, prefix)
	}

	return style.Render(strings.Join(lines, "\n"))
}

// renderEditorContent draws the editable region. Empty state avoids bubbles/textarea
// placeholder rendering (adaptive black CursorLine background in browser viewers).
func (m Model) renderEditorContent() string {
	if m.textarea.Value() != "" {
		return m.textarea.View()
	}

	text := m.textarea.Placeholder
	if m.mode == ModeCommand || m.mode == ModeCommandOnly {
		text = m.textarea.Prompt + text
	}
	return text
}

// Height returns the current height of the input component (including border)
func (m Model) Height() int {
	// Height is: border top (1) + textarea line count + border bottom (1)
	return m.textarea.LineCount() + 2
}
