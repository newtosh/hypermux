package app

import (
	"encoding/json"
	"fmt"
	"log"
	"os"
	"path/filepath"
	"strings"
	"time"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"
	"github.com/jonn/hypermux/internal/agent"
	"github.com/jonn/hypermux/internal/components/input"
	"github.com/jonn/hypermux/internal/components/pane"
	"github.com/jonn/hypermux/internal/components/statusbar"
	"github.com/jonn/hypermux/internal/messages"
	"github.com/jonn/hypermux/internal/styles"
)

// debug flag set by New() based on environment
var debugMode bool

func logDebug(format string, args ...interface{}) {
	if debugMode {
		log.Printf(format, args...)
	}
}

// Config represents the HyperMux configuration
type Config struct {
	DefaultAgent string `json:"defaultAgent"` // "claude" or "copilot"
}

// getConfigFilePath returns the path to the config file
func getConfigFilePath() (string, error) {
	homeDir, err := os.UserHomeDir()
	if err != nil {
		return "", err
	}
	return filepath.Join(homeDir, ".hypermux_config"), nil
}

// loadConfig loads configuration from file
func loadConfig() *Config {
	filePath, err := getConfigFilePath()
	if err != nil {
		return &Config{DefaultAgent: "claude"} // Default to Claude
	}

	data, err := os.ReadFile(filePath)
	if err != nil {
		// Config doesn't exist, return default
		return &Config{DefaultAgent: "claude"}
	}

	var config Config
	err = json.Unmarshal(data, &config)
	if err != nil {
		// Invalid config, return default
		return &Config{DefaultAgent: "claude"}
	}

	return &config
}

// saveConfig saves configuration to file
func saveConfig(config *Config) error {
	filePath, err := getConfigFilePath()
	if err != nil {
		return err
	}

	data, err := json.MarshalIndent(config, "", "  ")
	if err != nil {
		return err
	}

	err = os.WriteFile(filePath, data, 0600)
	return err
}

// FocusMode determines which component has keyboard focus
type FocusMode int

const (
	FocusInput FocusMode = iota
	FocusPane
)

// AgentType represents the type of AI agent to use
type AgentType int

const (
	AgentTypeClaude AgentType = iota
	AgentTypeCopilot
	AgentTypeCodex
)

// Model is the root application model
type Model struct {
	// Dimensions
	width  int
	height int

	// Components
	statusBar statusbar.Model
	input     input.Model
	panes     []pane.Model

	// Agents
	agents          []agent.Agent
	focusedPane     int
	selectedAgent   AgentType          // Which agent type is selected
	availableAgents map[AgentType]bool // Which agents are installed

	// State
	workingDir      string
	quitting        bool
	program         *tea.Program
	focusMode       FocusMode
	showHelp        bool
	pendingPrompt   string // Prompt waiting for agent to be ready
	testMode        bool   // Whether we're in test mode
	confirmingQuit  bool   // Whether we're waiting for quit confirmation
	quitConfirmTime int64  // Timestamp when quit confirmation started
	config          *Config // User configuration
}

// New creates a new application model
func New(testMode bool) Model {
	// Set debug mode based on environment
	debugMode = os.Getenv("DEBUG") != ""

	// Load user configuration
	config := loadConfig()
	logDebug("[HyperMux] Loaded config: defaultAgent=%s", config.DefaultAgent)

	// Get working directory
	wd, err := os.Getwd()
	if err != nil {
		wd = "."
	}

	var agentInstance agent.Agent
	var paneName string
	var selectedAgent AgentType

	// Check which agents are available
	availableAgents := make(map[AgentType]bool)

	if testMode {
		// Use mock agent in test mode
		paneName = "Mock Agent (Test Mode)"
		agentInstance = agent.NewMockAgent()
		logDebug("[HyperMux] Starting in TEST MODE with mock agent")
		availableAgents[AgentTypeClaude] = true
		availableAgents[AgentTypeCopilot] = true
		availableAgents[AgentTypeCodex] = true
	} else {
		// Check for available agents
		claudeAgent := agent.NewClaudeAgent()
		copilotAgent := agent.NewCopilotAgent()
		codexAgent := agent.NewCodexAgent()

		claudeAvailable, _ := claudeAgent.Detect()
		copilotAvailable, _ := copilotAgent.Detect()
		codexAvailable, _ := codexAgent.Detect()

		availableAgents[AgentTypeClaude] = claudeAvailable
		availableAgents[AgentTypeCopilot] = copilotAvailable
		availableAgents[AgentTypeCodex] = codexAvailable

		// Use preferred agent from config if available
		preferredAgent := strings.ToLower(config.DefaultAgent)
		if preferredAgent == "codex" && codexAvailable {
			paneName = "OpenAI Codex"
			agentInstance = codexAgent
			selectedAgent = AgentTypeCodex
			logDebug("[HyperMux] Starting with OpenAI Codex agent (from config)")
		} else if preferredAgent == "copilot" && copilotAvailable {
			paneName = "GitHub Copilot CLI"
			agentInstance = copilotAgent
			selectedAgent = AgentTypeCopilot
			logDebug("[HyperMux] Starting with GitHub Copilot CLI agent (from config)")
		} else if preferredAgent == "claude" && claudeAvailable {
			paneName = "Claude Code"
			agentInstance = claudeAgent
			selectedAgent = AgentTypeClaude
			logDebug("[HyperMux] Starting with Claude Code agent (from config)")
		} else if claudeAvailable {
			// Fallback to Claude if available
			paneName = "Claude Code"
			agentInstance = claudeAgent
			selectedAgent = AgentTypeClaude
			logDebug("[HyperMux] Starting with Claude Code agent (fallback)")
		} else if copilotAvailable {
			// Fallback to Copilot if Claude not available
			paneName = "GitHub Copilot CLI"
			agentInstance = copilotAgent
			selectedAgent = AgentTypeCopilot
			logDebug("[HyperMux] Starting with GitHub Copilot CLI agent (fallback)")
		} else if codexAvailable {
			// Fallback to Codex if neither Claude nor Copilot available
			paneName = "OpenAI Codex"
			agentInstance = codexAgent
			selectedAgent = AgentTypeCodex
			logDebug("[HyperMux] Starting with OpenAI Codex agent (fallback)")
		} else {
			// No agents available, default to Claude (will fail on start)
			paneName = "No Agent (install claude, copilot, or codex)"
			agentInstance = claudeAgent
			selectedAgent = AgentTypeClaude
			logDebug("[HyperMux] WARNING: No agents detected")
		}
	}

	// Create pane
	agentPane := pane.New(paneName)

	return Model{
		statusBar:       statusbar.New(),
		input:           input.New(),
		panes:           []pane.Model{agentPane},
		agents:          []agent.Agent{agentInstance},
		focusedPane:     0,
		selectedAgent:   selectedAgent,
		availableAgents: availableAgents,
		workingDir:      wd,
		focusMode:       FocusInput,
		showHelp:        false,
		testMode:        testMode,
		config:          config,
	}
}

// SetProgram sets the tea.Program reference (needed for agent communication)
func (m *Model) SetProgram(p *tea.Program) {
	m.program = p
}

// Init initializes the application
func (m *Model) Init() tea.Cmd {
	return tea.Batch(
		m.input.Focus(),
	)
}

// Update handles all messages
func (m *Model) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	var cmds []tea.Cmd

	switch msg := msg.(type) {
	case tea.WindowSizeMsg:
		m.width = msg.Width
		m.height = msg.Height
		m.updateLayout()

	case messages.QuitTimeoutMsg:
		// Quit confirmation timed out
		if m.confirmingQuit {
			logDebug("[Update] Quit confirmation timed out")
			m.confirmingQuit = false
			m.quitConfirmTime = 0
		}
		return m, nil

	case tea.KeyMsg:
		// Handle help toggle first
		if msg.String() == "?" && m.focusMode == FocusInput && m.input.Value() == "" {
			m.showHelp = !m.showHelp
			return m, nil
		}

		// Close help on any key if open
		if m.showHelp {
			m.showHelp = false
			return m, nil
		}

		// Handle : to enter command mode (like vim)
		if msg.String() == ":" && m.focusMode == FocusInput && m.input.Value() == "" && m.input.Mode() == input.ModePrompt {
			m.input.SetMode(input.ModeCommand)
			return m, nil
		}

		// Global shortcuts (context-dependent)
		switch msg.String() {
		case "ctrl+c":
			// If pane is focused, pass Ctrl+C to the agent (interrupt)
			if m.focusMode == FocusPane && m.focusedPane < len(m.agents) {
				logDebug("[Update] Sending Ctrl+C to agent")
				a := m.agents[m.focusedPane]
				err := a.SendRawInput([]byte{3}) // ASCII 3 is Ctrl+C
				if err != nil {
					logDebug("[Update] Error sending Ctrl+C: %v", err)
				}
				return m, nil
			}
			// Otherwise, start quit confirmation or quit if already confirming
			if m.confirmingQuit {
				// Second Ctrl+C within timeout - actually quit
				m.quitting = true
				for _, a := range m.agents {
					a.Stop()
				}
				// Save history before quitting
				if err := m.input.SaveHistory(); err != nil {
					logDebug("[Quit] Error saving history: %v", err)
				}
				return m, tea.Quit
			} else {
				// First Ctrl+C - ask for confirmation
				m.confirmingQuit = true
				m.quitConfirmTime = time.Now().Unix()
				// Start timeout timer (10 seconds)
				return m, tea.Tick(10*time.Second, func(t time.Time) tea.Msg {
					return messages.QuitTimeoutMsg{}
				})
			}

		case "ctrl+q":
			// Ctrl+Q always quits HyperMux
			m.quitting = true
			for _, a := range m.agents {
				a.Stop()
			}
			// Save history before quitting
			if err := m.input.SaveHistory(); err != nil {
				logDebug("[Quit] Error saving history: %v", err)
			}
			return m, tea.Quit

		case "ctrl+l":
			// Clear focused pane
			if m.focusedPane < len(m.panes) {
				m.panes[m.focusedPane].ClearOutput()
			}
			return m, nil

		case "tab":
			// When input focused: switch to pane
			// When pane focused: send Tab to agent
			if m.focusMode == FocusInput {
				m.focusMode = FocusPane
				m.input.Blur()
				if m.focusedPane < len(m.panes) {
					m.panes[m.focusedPane].Focus()
				}
				return m, tea.Batch(cmds...)
			}
			// Pane focused: send Tab to agent
			if m.focusedPane < len(m.agents) {
				logDebug("[Update] Sending Tab to agent")
				a := m.agents[m.focusedPane]
				a.SendRawInput([]byte("\t"))
			}
			return m, nil

		case "esc":
			// If confirming quit, cancel it
			if m.confirmingQuit {
				m.confirmingQuit = false
				m.quitConfirmTime = 0
				return m, nil
			}
			// If in command mode, exit to prompt mode
			if m.focusMode == FocusInput && m.input.Mode() == input.ModeCommand {
				m.input.SetMode(input.ModePrompt)
				m.input.Reset() // Clear any typed command
				return m, nil
			}
			// Return focus to input (HyperMux control takes priority)
			if m.focusMode == FocusPane {
				m.focusMode = FocusInput
				if m.focusedPane < len(m.panes) {
					m.panes[m.focusedPane].Blur()
				}
				cmds = append(cmds, m.input.Focus())
				return m, tea.Batch(cmds...)
			}

		case "ctrl+[":
			// Alternative Esc that sends to agent when pane focused
			if m.focusMode == FocusPane && m.focusedPane < len(m.agents) {
				logDebug("[Update] Sending Esc to agent (Ctrl+[)")
				a := m.agents[m.focusedPane]
				a.SendRawInput([]byte("\x1b"))
				return m, nil
			}

		case "up", "down", "left", "right":
			// When pane focused: send arrow keys to agent
			if m.focusMode == FocusPane && m.focusedPane < len(m.agents) {
				a := m.agents[m.focusedPane]
				var escapeSeq []byte
				switch msg.String() {
				case "up":
					escapeSeq = []byte("\x1b[A")
					logDebug("[Update] Sending Up arrow to agent")
				case "down":
					escapeSeq = []byte("\x1b[B")
					logDebug("[Update] Sending Down arrow to agent")
				case "right":
					escapeSeq = []byte("\x1b[C")
					logDebug("[Update] Sending Right arrow to agent")
				case "left":
					escapeSeq = []byte("\x1b[D")
					logDebug("[Update] Sending Left arrow to agent")
				}
				a.SendRawInput(escapeSeq)
				return m, nil
			}
			// When input focused: pass to input (for cursor movement)

		case "enter":
			// When pane focused: send Enter to agent
			if m.focusMode == FocusPane && m.focusedPane < len(m.agents) {
				logDebug("[Update] Sending Enter to agent")
				a := m.agents[m.focusedPane]
				a.SendRawInput([]byte("\r"))
				return m, nil
			}
			// When input focused: handled by input component

		case "1", "2", "3", "4", "5", "6", "7", "8", "9", "0":
			// When pane focused: send number keys to agent (for menu selection)
			if m.focusMode == FocusPane && m.focusedPane < len(m.agents) {
				logDebug("[Update] Sending number key '%s' to agent", msg.String())
				a := m.agents[m.focusedPane]
				a.SendRawInput([]byte(msg.String()))
				return m, nil
			}
			// When input focused: pass to input component
		}

		// Route key events based on focus mode
		if m.focusMode == FocusInput {
			logDebug("[Update] Routing key to input: %s", msg.String())
			var inputCmd tea.Cmd
			var updatedInput *input.Model
			updatedInput, inputCmd = m.input.Update(msg)
			m.input = *updatedInput
			logDebug("[Update] Input updated, cmd: %v", inputCmd != nil)
			cmds = append(cmds, inputCmd)
		} else if m.focusMode == FocusPane {
			// Arrow keys already handled above, pass other keys to pane for scrolling
			// (This handles PageUp/PageDown, Home/End, etc.)
			if m.focusedPane < len(m.panes) {
				var paneCmd tea.Cmd
				m.panes[m.focusedPane], paneCmd = m.panes[m.focusedPane].Update(msg)
				cmds = append(cmds, paneCmd)
			}
		}
		return m, tea.Batch(cmds...)

	case messages.CommandMsg:
		logDebug("[Update] CommandMsg received: %q", msg.Command)
		// Exit command mode after executing command
		m.input.SetMode(input.ModePrompt)
		m.handleCommand(msg.Command)
		return m, nil

	case messages.PromptSubmitMsg:
		logDebug("[Update] PromptSubmitMsg received: %q", msg.Prompt)
		// Send prompt to focused agent (agent must be started first)
		if m.focusedPane < len(m.agents) {
			a := m.agents[m.focusedPane]

			// Try to send the prompt - if agent isn't running, it will error
			err := a.SendInput(msg.Prompt)
			if err != nil {
				logDebug("[Update] SendInput failed: %v", err)
				m.panes[m.focusedPane].AppendOutput("\n[Agent not running. Use :start to begin]\n")
			}
		}

	case messages.AgentReadyMsg:
		// Agent is now ready - send pending prompt if we have one
		logDebug("[Update] Agent ready message received for %s", msg.AgentName)
		if m.pendingPrompt != "" {
			logDebug("[Update] Sending pending prompt: %q", m.pendingPrompt)
			for i, a := range m.agents {
				if a.Name() == msg.AgentName {
					prompt := m.pendingPrompt
					m.pendingPrompt = "" // Clear pending prompt

					// Send the prompt
					logDebug("[Update] Calling SendInput for agent %s", a.Name())
					err := a.SendInput(prompt)
					if err != nil {
						logDebug("[Update] SendInput failed: %v", err)
						m.panes[i].AppendOutput("\n[Error sending prompt: " + err.Error() + "]\n")
					} else {
						logDebug("[Update] SendInput succeeded")
					}
					break
				}
			}
		} else {
			logDebug("[Update] No pending prompt to send")
		}

	case messages.AgentOutputMsg:
		// Find pane for this agent and append output
		for i, a := range m.agents {
			if a.Name() == msg.AgentName {
				m.panes[i].AppendOutput(msg.Output)
				break
			}
		}

	case messages.AgentScreenRefreshMsg:
		// Find pane for this agent and replace content (for TUI apps)
		for i, a := range m.agents {
			if a.Name() == msg.AgentName {
				m.panes[i].SetContent(msg.Content)
				break
			}
		}

	case messages.AgentStatusChangedMsg:
		// Update pane status
		for i, a := range m.agents {
			if a.Name() == msg.AgentName {
				m.panes[i].SetStatus(msg.Status)
				break
			}
		}
		// Update status bar agent count
		m.updateAgentCount()

	case messages.AgentFinishedMsg:
		// Agent finished
		for i, a := range m.agents {
			if a.Name() == msg.AgentName {
				m.panes[i].SetStatus(messages.StatusCompleted)
				break
			}
		}
		m.updateAgentCount()

	case messages.AgentErrorMsg:
		// Show error in pane
		for i, a := range m.agents {
			if a.Name() == msg.AgentName {
				m.panes[i].AppendOutput("\n[Error: " + msg.Error.Error() + "]\n")
				m.panes[i].SetStatus(messages.StatusError)
				break
			}
		}
	}

	return m, tea.Batch(cmds...)
}

// View renders the application
func (m *Model) View() string {
	if m.quitting {
		return "Goodbye!\n"
	}

	if m.width == 0 || m.height == 0 {
		return "Loading..."
	}

	// Status bar at top
	statusBar := m.statusBar.View()

	// Panes in middle
	var panesView string
	if len(m.panes) > 0 {
		// Render the focused pane (focus is managed in Update, not View)
		panesView = m.panes[0].View()
	}

	// Input at bottom
	inputView := m.input.View()

	// Help text with focus indicator (context-dependent)
	var help string
	if m.confirmingQuit {
		// Show quit confirmation message
		quitStyle := lipgloss.NewStyle().
			Foreground(lipgloss.Color("#FF5555")).
			Bold(true)
		help = quitStyle.Render("[!] Press Ctrl+C again to quit, or Esc to cancel (10s timeout)")
	} else if m.focusMode == FocusInput {
		help = styles.HelpStyle.Render("?: help | Tab: focus pane | Ctrl+L: clear | Ctrl+C: quit")
	} else {
		help = styles.HelpStyle.Render("Tab/Esc: input | ↑↓: scroll | Ctrl+C: interrupt agent | Ctrl+Q: quit")
	}

	// Combine vertically
	mainView := lipgloss.JoinVertical(lipgloss.Left,
		statusBar,
		panesView,
		inputView,
		help,
	)

	// Overlay help if shown
	if m.showHelp {
		return m.renderHelpOverlay(mainView)
	}

	return mainView
}

// handleCommand processes commands entered in command mode
func (m *Model) handleCommand(command string) {
	cmd := strings.TrimSpace(command)
	parts := strings.Fields(cmd)
	if len(parts) == 0 {
		return
	}

	commandName := strings.ToLower(parts[0])

	switch commandName {
	case "start", "init", "begin":
		// Start the agent
		if m.focusedPane < len(m.agents) && m.program != nil {
			a := m.agents[m.focusedPane]

			// Start the agent
			m.panes[m.focusedPane].AppendOutput(fmt.Sprintf("\n[Starting %s...]\n", a.Name()))
			err := a.Start(m.workingDir, m.program)
			if err != nil {
				m.panes[m.focusedPane].AppendOutput(fmt.Sprintf("\n[Error: %v]\n", err))
			}
		}

	case "stop", "quit", "exit":
		// Stop the agent
		if m.focusedPane < len(m.agents) {
			a := m.agents[m.focusedPane]
			err := a.Stop()
			if err != nil {
				m.panes[m.focusedPane].AppendOutput(fmt.Sprintf("\n[Error stopping agent: %v]\n", err))
			} else {
				m.panes[m.focusedPane].AppendOutput("\n[Agent stopped]\n")
			}
		}

	case "restart":
		// Restart the agent
		if m.focusedPane < len(m.agents) && m.program != nil {
			a := m.agents[m.focusedPane]
			a.Stop()
			m.panes[m.focusedPane].AppendOutput(fmt.Sprintf("\n[Restarting %s...]\n", a.Name()))
			err := a.Start(m.workingDir, m.program)
			if err != nil {
				m.panes[m.focusedPane].AppendOutput(fmt.Sprintf("\n[Error: %v]\n", err))
			}
		}

	case "help":
		// Show help for commands
		// Build agent availability info
		claudeStatus := "not installed"
		copilotStatus := "not installed"
		codexStatus := "not installed"
		if m.availableAgents[AgentTypeClaude] {
			claudeStatus = "available"
		}
		if m.availableAgents[AgentTypeCopilot] {
			copilotStatus = "available"
		}
		if m.availableAgents[AgentTypeCodex] {
			codexStatus = "available"
		}

		currentAgent := "Claude Code"
		if m.selectedAgent == AgentTypeCopilot {
			currentAgent = "GitHub Copilot CLI"
		} else if m.selectedAgent == AgentTypeCodex {
			currentAgent = "OpenAI Codex"
		}
		if m.testMode {
			currentAgent = "Mock Agent (Test Mode)"
		}

		helpText := fmt.Sprintf(`
HyperMux Commands (press : to enter command mode):
  start, init       - Start the selected agent
  stop, quit        - Stop the agent
  restart           - Restart the agent
  agent <name>      - Switch agent (claude, copilot, or codex)
  default <name>    - Set default agent for next session
  help              - Show this help

Available Agents:
  claude            - Claude Code (%s)
  copilot           - GitHub Copilot CLI (%s)
  codex             - OpenAI Codex (%s)

Current agent: %s
Default agent: %s

Tip: Press : to enter command mode, then type a command and press Enter.
     Press Esc to exit command mode without executing.
`, claudeStatus, copilotStatus, codexStatus, currentAgent, m.config.DefaultAgent)
		m.panes[m.focusedPane].AppendOutput(helpText)

	case "agent":
		// Switch agent type
		if len(parts) < 2 {
			m.panes[m.focusedPane].AppendOutput("\n[Usage: agent <claude|copilot|codex>]\n")
			return
		}

		agentName := strings.ToLower(parts[1])
		var newAgentType AgentType
		var newAgent agent.Agent
		var paneName string

		switch agentName {
		case "claude", "claude-code", "cc":
			if !m.availableAgents[AgentTypeClaude] {
				m.panes[m.focusedPane].AppendOutput("\n[Claude Code is not installed. Install with: npm install -g @anthropic-ai/claude-code]\n")
				return
			}
			newAgentType = AgentTypeClaude
			newAgent = agent.NewClaudeAgent()
			paneName = "Claude Code"
		case "copilot", "github-copilot", "ghcs", "gh":
			if !m.availableAgents[AgentTypeCopilot] {
				m.panes[m.focusedPane].AppendOutput("\n[GitHub Copilot CLI is not installed. Install with: npm install -g @github/copilot]\n")
				return
			}
			newAgentType = AgentTypeCopilot
			newAgent = agent.NewCopilotAgent()
			paneName = "GitHub Copilot CLI"
		case "codex", "openai-codex", "oai":
			if !m.availableAgents[AgentTypeCodex] {
				m.panes[m.focusedPane].AppendOutput("\n[OpenAI Codex is not installed. Install with: npm install -g @openai/codex]\n")
				return
			}
			newAgentType = AgentTypeCodex
			newAgent = agent.NewCodexAgent()
			paneName = "OpenAI Codex"
		default:
			m.panes[m.focusedPane].AppendOutput(fmt.Sprintf("\n[Unknown agent: %s. Use 'claude', 'copilot', or 'codex']\n", agentName))
			return
		}

		// Stop current agent if running
		if m.focusedPane < len(m.agents) {
			m.agents[m.focusedPane].Stop()
		}

		// Switch to new agent
		m.selectedAgent = newAgentType
		m.agents[m.focusedPane] = newAgent
		m.panes[m.focusedPane].SetTitle(paneName)
		m.panes[m.focusedPane].ClearOutput()
		m.panes[m.focusedPane].AppendOutput(fmt.Sprintf("\n[Switched to %s. Use :start to begin]\n", paneName))

	case "default", "setdefault":
		// Set default agent preference
		if len(parts) < 2 {
			current := m.config.DefaultAgent
			m.panes[m.focusedPane].AppendOutput(fmt.Sprintf("\n[Current default agent: %s]\n[Usage: default <claude|copilot|codex>]\n", current))
			return
		}

		agentName := strings.ToLower(parts[1])
		switch agentName {
		case "claude", "claude-code", "cc":
			m.config.DefaultAgent = "claude"
			err := saveConfig(m.config)
			if err != nil {
				m.panes[m.focusedPane].AppendOutput(fmt.Sprintf("\n[Error saving config: %v]\n", err))
			} else {
				m.panes[m.focusedPane].AppendOutput("\n[Default agent set to Claude Code]\n")
				logDebug("[Config] Default agent set to claude")
			}
		case "copilot", "github-copilot", "ghcs", "gh":
			m.config.DefaultAgent = "copilot"
			err := saveConfig(m.config)
			if err != nil {
				m.panes[m.focusedPane].AppendOutput(fmt.Sprintf("\n[Error saving config: %v]\n", err))
			} else {
				m.panes[m.focusedPane].AppendOutput("\n[Default agent set to GitHub Copilot CLI]\n")
				logDebug("[Config] Default agent set to copilot")
			}
		case "codex", "openai-codex", "oai":
			m.config.DefaultAgent = "codex"
			err := saveConfig(m.config)
			if err != nil {
				m.panes[m.focusedPane].AppendOutput(fmt.Sprintf("\n[Error saving config: %v]\n", err))
			} else {
				m.panes[m.focusedPane].AppendOutput("\n[Default agent set to OpenAI Codex]\n")
				logDebug("[Config] Default agent set to codex")
			}
		default:
			m.panes[m.focusedPane].AppendOutput(fmt.Sprintf("\n[Unknown agent: %s. Use 'claude', 'copilot', or 'codex']\n", agentName))
		}

	default:
		m.panes[m.focusedPane].AppendOutput(fmt.Sprintf("\n[Unknown command: %s. Use :help for available commands]\n", commandName))
	}
}

// renderHelpOverlay creates the help overlay view
func (m *Model) renderHelpOverlay(base string) string {
	// Create help content without conflicting backgrounds
	titleStyle := lipgloss.NewStyle().
		Foreground(styles.ColorFocused).
		Bold(true)

	dimStyle := lipgloss.NewStyle().
		Foreground(styles.ColorTextDim)

	helpText := lipgloss.JoinVertical(lipgloss.Left,
		titleStyle.Render("HyperMux Help"),
		"",
		"Navigation:",
		"  Tab             Switch focus to pane (or send to agent)",
		"  Esc             Return focus to input / Exit command mode",
		"",
		"History (when input focused):",
		"  ↑/↓             Navigate command/prompt history",
		"  (separate history for prompts and commands)",
		"",
		"Command Mode (like vim's :):",
		"  :               Enter command mode",
		"  :start          Start the selected agent",
		"  :agent <name>   Switch agent (claude, copilot, or codex)",
		"  :help           Show command help",
		"  Esc             Exit command mode",
		"",
		"Actions:",
		"  Enter           Submit prompt to agent",
		"  Ctrl+L          Clear pane output",
		"  Ctrl+C          Interrupt agent (when pane focused)",
		"                  Quit HyperMux (when input focused)",
		"",
		"Agent Interaction (when pane focused):",
		"  ↑/↓/←/→         Send arrow keys to agent",
		"  j/k             Scroll pane",
		"  Tab             Send Tab to agent (autocomplete)",
		"  Ctrl+[          Send Esc to agent (cancel action)",
		"",
		"Help:",
		"  ?               Toggle this help screen",
		"",
		"Exit:",
		"  Ctrl+Q          Always quit HyperMux",
		"",
		dimStyle.Render("Press any key to close"),
	)

	// Create modal box with consistent background
	helpBox := lipgloss.NewStyle().
		Border(lipgloss.RoundedBorder()).
		BorderForeground(styles.ColorFocused).
		Background(lipgloss.Color("#282a36")).
		Foreground(lipgloss.Color("#f8f8f2")).
		Padding(1, 2).
		Width(60).
		Render(helpText)

	// Create dimmed overlay effect
	overlay := lipgloss.Place(
		m.width,
		m.height,
		lipgloss.Center,
		lipgloss.Center,
		helpBox,
		lipgloss.WithWhitespaceChars("░"),
		lipgloss.WithWhitespaceForeground(lipgloss.Color("#44475a")),
	)

	return overlay
}

// updateLayout recalculates component sizes based on window dimensions
func (m *Model) updateLayout() {
	// Status bar: 1 line
	statusBarHeight := 1
	// Input: 3 lines (with border)
	inputHeight := 3
	// Help: 1 line
	helpHeight := 1
	// Pane gets remaining space
	paneHeight := m.height - statusBarHeight - inputHeight - helpHeight - 2

	if paneHeight < 5 {
		paneHeight = 5
	}

	m.statusBar.SetWidth(m.width)
	m.input.SetWidth(m.width)

	// Pane width should account for the terminal width minus 2 for borders
	paneWidth := m.width
	if paneWidth > 4 {
		paneWidth = m.width - 2
	}

	for i := range m.panes {
		m.panes[i].SetSize(paneWidth, paneHeight)
	}
}

// updateAgentCount updates the status bar with agent counts
func (m *Model) updateAgentCount() {
	active := 0
	for i := range m.panes {
		if m.panes[i].Status == messages.StatusProcessing {
			active++
		}
	}
	m.statusBar.SetAgentCount(active, len(m.agents))
}

