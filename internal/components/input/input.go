package input

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"

	"github.com/charmbracelet/bubbles/cursor"
	"github.com/charmbracelet/bubbles/textinput"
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
	textInput       textinput.Model
	width           int
	focused         bool
	mode            InputMode
	promptHistory   []string // History of prompts
	commandHistory  []string // History of commands
	historyPosition int      // Current position in history (-1 means not navigating)
	tempInput       string   // Temporarily store current input when navigating history
}

// New creates a new input model
func New() Model {
	ti := textinput.New()
	ti.Placeholder = "Enter prompt..."
	ti.CharLimit = 500
	ti.Width = 80
	ti.Focus()

	// Configure cursor - use space with underline background to create a subtle line cursor
	// This prevents the cursor from obscuring text
	ti.Cursor.SetChar(" ")
	ti.Cursor.SetMode(cursor.CursorBlink) // Use blinking mode
	// Style for the cursor (when visible) - underline to show position
	ti.Cursor.Style = lipgloss.NewStyle().
		Underline(true).
		Foreground(lipgloss.Color("#00BFFF"))
	// TextStyle for normal text
	ti.Cursor.TextStyle = lipgloss.NewStyle()

	// Load persistent history from file
	promptHist, commandHist := loadHistory()

	return Model{
		textInput:       ti,
		focused:         true,
		mode:            ModePrompt,
		promptHistory:   promptHist,
		commandHistory:  commandHist,
		historyPosition: -1,
	}
}

// SetWidth updates the input width
func (m *Model) SetWidth(width int) {
	m.width = width
	m.textInput.Width = width - 4 // Account for padding/border
}

// Focus sets focus to the input
func (m *Model) Focus() tea.Cmd {
	m.focused = true
	return m.textInput.Focus()
}

// Blur removes focus from the input
func (m *Model) Blur() {
	m.focused = false
	m.textInput.Blur()
}

// Value returns the current input value
func (m Model) Value() string {
	return m.textInput.Value()
}

// Reset clears the input
func (m *Model) Reset() {
	m.textInput.Reset()
}

// SetMode changes the input mode
func (m *Model) SetMode(mode InputMode) {
	m.mode = mode
	switch mode {
	case ModeCommand:
		m.textInput.Placeholder = "Enter command..."
	case ModeCommandOnly:
		m.textInput.Placeholder = "Commands only (type : for help)..."
	default:
		m.textInput.Placeholder = "Enter prompt..."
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
		m.tempInput = m.textInput.Value()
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
		m.textInput.SetValue(m.tempInput)
	} else {
		// Show history entry
		m.textInput.SetValue(history[m.historyPosition])
	}
}

// resetHistoryNavigation resets history navigation state
func (m *Model) resetHistoryNavigation() {
	m.historyPosition = -1
	m.tempInput = ""
}

// SaveHistory saves the current history to persistent storage
func (m *Model) SaveHistory() error {
	return saveHistory(m.promptHistory, m.commandHistory)
}

// Update handles messages
func (m *Model) Update(msg tea.Msg) (*Model, tea.Cmd) {
	var cmd tea.Cmd
	oldValue := m.textInput.Value()

	switch msg := msg.(type) {
	case tea.KeyMsg:
		// Handle Enter key FIRST - block it from reaching textinput
		// Check BOTH msg.Type and msg.String() to catch all Enter key representations
		keyStr := msg.String()
		keyType := msg.Type

		isEnter := keyType == tea.KeyEnter ||
			keyStr == "enter" ||
			keyStr == "return" ||
			keyStr == "\r" ||
			keyStr == "\n"

		if isEnter {
			if m.textInput.Value() != "" {
				value := m.textInput.Value()

				// CRITICAL: Strip any newlines or carriage returns that somehow got into the value
				// This is a safety measure - these should never be in a single-line textinput
				value = strings.ReplaceAll(value, "\n", "")
				value = strings.ReplaceAll(value, "\r", "")
				value = strings.TrimSpace(value)

				// Skip if value is now empty after cleanup
				if value == "" {
					m.textInput.Reset()
					return m, nil
				}

				// Add to history before resetting
				m.AddToHistory(value)

				m.textInput.Reset()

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
			// Always return here - never pass Enter to textinput
			return m, nil
		}

		// Handle up/down for history navigation
		switch msg.String() {
		case "up":
			// Navigate backward in history (older entries)
			m.navigateHistory(-1)
			return m, nil

		case "down":
			// Navigate forward in history (newer entries)
			m.navigateHistory(1)
			return m, nil
		}
	}

	// CRITICAL: Double-check we're not passing Enter to textinput
	// This is a safety net in case the above logic didn't catch it
	if keyMsg, ok := msg.(tea.KeyMsg); ok {
		if keyMsg.Type == tea.KeyEnter {
			// Enter somehow got here - block it
			return m, nil
		}
	}

	// Update the text input (Enter should be blocked above)
	m.textInput, cmd = m.textInput.Update(msg)

	// If the user typed something (value changed), reset history navigation
	if m.textInput.Value() != oldValue && m.historyPosition != -1 {
		m.resetHistoryNavigation()
	}

	return m, cmd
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

	label := lipgloss.NewStyle().
		Foreground(labelColor).
		Render(labelText)

	content := label + m.textInput.View()

	// Width should match pane width (m.width - 2 for outer margin, then -2 for borders)
	// This aligns the input box with the pane box above it
	boxWidth := m.width - 2
	if boxWidth < 20 {
		boxWidth = 20
	}

	return style.
		Width(boxWidth - 2). // -2 for the border characters
		Render(content)
}
