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
	"github.com/jonn/hypermux/internal/components/diffviewer"
	"github.com/jonn/hypermux/internal/components/help"
	"github.com/jonn/hypermux/internal/components/input"
	"github.com/jonn/hypermux/internal/components/pane"
	"github.com/jonn/hypermux/internal/components/statusbar"
	"github.com/jonn/hypermux/internal/messages"
	"github.com/jonn/hypermux/internal/styles"
	"github.com/jonn/hypermux/internal/workspace"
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

	// Ephemeral Workspace
	workspaces     []*workspace.EphemeralWorkspace // One per agent
	watchers       []*workspace.Watcher            // File watchers for each workspace
	diffViewer     diffviewer.Model                // Diff viewer component
	showDiffViewer bool                            // Whether diff viewer is visible

	// Help modal
	helpModal help.Model // Tabbed help component

	// State
	workingDir      string
	quitting        bool
	program         *tea.Program
	focusMode       FocusMode
	showHelp        bool
	pendingPrompt   string // Prompt waiting for agent to be ready
	testMode        bool   // Whether we're in test mode
	devMode         bool   // Whether we're in dev mode (with mock workspace)
	confirmingQuit  bool   // Whether we're waiting for quit confirmation
	quitConfirmTime int64  // Timestamp when quit confirmation started
	config          *Config // User configuration
}

// New creates a new application model
func New(testMode bool) Model {
	// Set debug mode based on environment
	debugMode = os.Getenv("DEBUG") != ""

	// Check for dev mode
	devMode := os.Getenv("DEV_MODE") != ""
	if devMode {
		logDebug("[HyperMux] DEV_MODE enabled - will create mock workspace")
	}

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
		workspaces:      make([]*workspace.EphemeralWorkspace, 1), // One per agent
		watchers:        make([]*workspace.Watcher, 1),            // One per agent
		diffViewer:      diffviewer.New(),
		showDiffViewer:  false,
		helpModal:       help.New(),
		workingDir:      wd,
		focusMode:       FocusInput,
		showHelp:        false,
		testMode:        testMode,
		devMode:         devMode,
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
		// If diff viewer is active and has focus, route keys to it (except Tab/Esc for focus switching)
		if m.showDiffViewer && m.focusMode == FocusPane {
			// Allow Tab and Esc to handle focus switching back to input
			if msg.String() != "tab" && msg.String() != "esc" {
				var cmd tea.Cmd
				m.diffViewer, cmd = m.diffViewer.Update(msg)

				// Check if diff viewer wants to close
				if !m.diffViewer.IsActive() {
					m.showDiffViewer = false
					// Restore prompt mode and focus input for seamless transition back
					m.input.SetMode(input.ModePrompt)
					m.focusMode = FocusInput
					cmds = append(cmds, m.input.Focus())
				}

				// Check if diff viewer has actions to perform
				for _, action := range m.diffViewer.GetPendingActions() {
					if m.focusedPane < len(m.workspaces) && m.workspaces[m.focusedPane] != nil {
						ws := m.workspaces[m.focusedPane]
						dc := workspace.NewDiffComputer(ws)
						switch action.Type {
						case diffviewer.ActionApply:
							result, err := dc.ApplyChange(action.RelPath)
							if err != nil {
								m.panes[m.focusedPane].AppendOutput(fmt.Sprintf("\n[Apply error for %s: %v]\n", action.RelPath, err))
							} else if result.Error != nil {
								m.panes[m.focusedPane].AppendOutput(fmt.Sprintf("\n[Apply error for %s: %v]\n", action.RelPath, result.Error))
							}
						case diffviewer.ActionDrop:
							err := dc.DropChange(action.RelPath)
							if err != nil {
								m.panes[m.focusedPane].AppendOutput(fmt.Sprintf("\n[Drop error for %s: %v]\n", action.RelPath, err))
							}
						}
					}
				}
				m.diffViewer.ClearPendingActions()

				if cmd != nil {
					cmds = append(cmds, cmd)
				}
				return m, tea.Batch(cmds...)
			}
		}
		
		// Handle help modal input when active
		if m.showHelp {
			var helpCmd tea.Cmd
			m.helpModal, helpCmd = m.helpModal.Update(msg)
			// Check if help was closed
			if !m.helpModal.IsActive() {
				m.showHelp = false
			}
			if helpCmd != nil {
				cmds = append(cmds, helpCmd)
			}
			return m, tea.Batch(cmds...)
		}

		// Handle help toggle
		if msg.String() == "?" && m.focusMode == FocusInput && m.input.Value() == "" {
			m.showHelp = true
			m.helpModal.SetActive(true)
			m.helpModal.SetSize(m.width, m.height)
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
				// Stop all watchers and cleanup workspaces
				for i := range m.watchers {
					if m.watchers[i] != nil {
						m.watchers[i].Stop()
					}
				}
				for i := range m.workspaces {
					if m.workspaces[i] != nil {
						m.workspaces[i].Cleanup()
					}
				}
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
			// Stop all watchers and cleanup workspaces
			for i := range m.watchers {
				if m.watchers[i] != nil {
					m.watchers[i].Stop()
				}
			}
			for i := range m.workspaces {
				if m.workspaces[i] != nil {
					m.workspaces[i].Cleanup()
				}
			}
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
		// Handle command
		m.handleCommand(msg.Command)
		// Set appropriate mode after command - if diff viewer is active, use command-only mode
		if m.showDiffViewer {
			m.input.SetMode(input.ModeCommandOnly)
		} else {
			m.input.SetMode(input.ModePrompt)
		}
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

	// Workspace messages
	case messages.WorkspaceCreatedMsg:
		// Workspace was created successfully
		logDebug("[Update] Workspace created: %s at %s", msg.WorkspaceID, msg.WorkDir)
		if m.focusedPane < len(m.panes) {
			m.panes[m.focusedPane].AppendOutput(fmt.Sprintf("\n[Ephemeral workspace created: %s]\n", msg.WorkDir))
		}

	case workspace.FileChangedMsg:
		// Files changed in workspace, update pane footer
		logDebug("[Update] File changes detected: %d files, +%d/-%d", msg.Stats.Total(), msg.Stats.LinesAdded, msg.Stats.LinesRemoved)
		if m.focusedPane < len(m.panes) {
			m.panes[m.focusedPane].SetWorkspaceStats(&messages.WorkspaceStats{
				FilesModified: msg.Stats.FilesModified,
				FilesAdded:    msg.Stats.FilesAdded,
				FilesDeleted:  msg.Stats.FilesDeleted,
				LinesAdded:    msg.Stats.LinesAdded,
				LinesRemoved:  msg.Stats.LinesRemoved,
			}, msg.WorkspaceID)
		}

	case workspace.DiffReadyMsg:
		// Diff computation complete, show in diff viewer
		logDebug("[Update] Diff ready with %d files", len(msg.Diffs))
		m.diffViewer.SetDiffs(msg.Diffs)
		// Set agent name for the diff viewer
		if m.focusedPane < len(m.agents) {
			m.diffViewer.SetAgentName(m.agents[m.focusedPane].Name())
		}
		m.showDiffViewer = true
		m.diffViewer.SetActive(true)
		// Set input to command-only mode since prompts can't be sent to diff viewer
		m.input.SetMode(input.ModeCommandOnly)
		m.input.Blur() // Blur the input since focus is on diff viewer
		// Size will be set in renderDiffViewerPane to match pane dimensions

	case workspace.ChangeAppliedMsg:
		// A change was applied
		if msg.Result != nil && msg.Result.Error != nil {
			if m.focusedPane < len(m.panes) {
				m.panes[m.focusedPane].AppendOutput(fmt.Sprintf("\n[Apply error: %v]\n", msg.Result.Error))
			}
		} else {
			logDebug("[Update] Applied change for %s", msg.RelPath)
			if m.focusedPane < len(m.panes) {
				m.panes[m.focusedPane].AppendOutput(fmt.Sprintf("\n[Applied: %s]\n", msg.RelPath))
			}
		}

	case messages.CloseDiffViewerMsg:
		// Close the diff viewer
		m.showDiffViewer = false
		m.diffViewer.SetActive(false)
		// Restore prompt mode and focus input for seamless transition back
		m.input.SetMode(input.ModePrompt)
		m.focusMode = FocusInput
		cmds = append(cmds, m.input.Focus())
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

	// Panes in middle - show diff viewer if active, otherwise show agent pane
	var panesView string
	if m.showDiffViewer {
		// Render diff viewer in place of agent pane with matching border
		panesView = m.renderDiffViewerPane()
	} else if len(m.panes) > 0 {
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

	// Add left margin to the entire UI for better spacing
	mainViewWithMargin := lipgloss.NewStyle().
		MarginLeft(1).
		Render(mainView)

	// Overlay help if shown
	if m.showHelp {
		return m.renderHelpOverlay(mainViewWithMargin)
	}

	return mainViewWithMargin
}

// handleCommand processes commands entered in command mode
func (m *Model) handleCommand(command string) {
	cmd := strings.TrimSpace(command)
	parts := strings.Fields(cmd)
	if len(parts) == 0 {
		return
	}

	commandName := strings.ToLower(parts[0])

	// Block dev-only commands if dev mode is not enabled
	devOnlyCommands := map[string]bool{
		"startdev": true,
		"devdiff":  true,
		"dev":      true,
	}
	if devOnlyCommands[commandName] && !m.devMode {
		m.panes[m.focusedPane].AppendOutput("\n[Unknown command: " + commandName + ". Use :help for available commands]\n")
		m.panes[m.focusedPane].AppendOutput("\n[Hint: Dev commands require DEV_MODE=1]\n")
		return
	}

	switch commandName {
	case "start", "init", "begin":
		// Start the agent with ephemeral workspace
		if m.focusedPane < len(m.agents) && m.program != nil {
			a := m.agents[m.focusedPane]

			// Create ephemeral workspace
			m.panes[m.focusedPane].AppendOutput(fmt.Sprintf("\n[Creating ephemeral workspace for %s...]\n", a.Name()))
			
			wsConfig := workspace.DefaultConfig()
			ws, err := workspace.NewEphemeralWorkspace(m.workingDir, a.Name(), wsConfig)
			if err != nil {
				m.panes[m.focusedPane].AppendOutput(fmt.Sprintf("\n[Error creating workspace: %v]\n", err))
				return
			}
			
			// Store workspace reference
			m.workspaces[m.focusedPane] = ws
			m.panes[m.focusedPane].AppendOutput(fmt.Sprintf("\n[Workspace created: %s]\n", ws.WorkDir))
			
			// Start file watcher
			watcher := workspace.NewWatcher(ws, m.program)
			m.watchers[m.focusedPane] = watcher
			watcher.Start()
			m.panes[m.focusedPane].AppendOutput("\n[File watcher started (500ms polling)]\n")
			
			// Update pane to show workspace is active
			m.panes[m.focusedPane].SetWorkspaceStats(&messages.WorkspaceStats{
				FilesModified: 0,
				FilesAdded:    0,
				FilesDeleted:  0,
				LinesAdded:    0,
				LinesRemoved:  0,
			}, ws.ID)

			// Start the agent in the ephemeral workspace
			m.panes[m.focusedPane].AppendOutput(fmt.Sprintf("\n[Starting %s in workspace...]\n", a.Name()))
			err = a.Start(ws.WorkDir, m.program)
			if err != nil {
				m.panes[m.focusedPane].AppendOutput(fmt.Sprintf("\n[Error: %v]\n", err))
			}
		}

	case "stop", "quit", "exit":
		// Stop the agent and cleanup workspace
		if m.focusedPane < len(m.agents) {
			a := m.agents[m.focusedPane]
			
			// Stop file watcher if running
			if m.focusedPane < len(m.watchers) && m.watchers[m.focusedPane] != nil {
				m.watchers[m.focusedPane].Stop()
				m.watchers[m.focusedPane] = nil
				m.panes[m.focusedPane].AppendOutput("\n[File watcher stopped]\n")
			}
			
			// Cleanup workspace if exists
			if m.focusedPane < len(m.workspaces) && m.workspaces[m.focusedPane] != nil {
				ws := m.workspaces[m.focusedPane]
				// Check for unapplied changes
				if ws.HasChanges() {
					m.panes[m.focusedPane].AppendOutput("\n[Warning: Workspace has unapplied changes! Use :diff to review or :apply to apply all]\n")
				}
				ws.Cleanup()
				m.workspaces[m.focusedPane] = nil
				m.panes[m.focusedPane].AppendOutput("\n[Workspace cleaned up]\n")
			}
			
			// Clear workspace stats
			m.panes[m.focusedPane].SetWorkspaceStats(nil, "")
			
			err := a.Stop()
			if err != nil {
				m.panes[m.focusedPane].AppendOutput(fmt.Sprintf("\n[Error stopping agent: %v]\n", err))
			} else {
				m.panes[m.focusedPane].AppendOutput("\n[Agent stopped]\n")
			}
		}

	case "restart":
		// Restart the agent with fresh workspace
		if m.focusedPane < len(m.agents) && m.program != nil {
			a := m.agents[m.focusedPane]
			
			// Stop watcher and cleanup old workspace
			if m.focusedPane < len(m.watchers) && m.watchers[m.focusedPane] != nil {
				m.watchers[m.focusedPane].Stop()
				m.watchers[m.focusedPane] = nil
			}
			if m.focusedPane < len(m.workspaces) && m.workspaces[m.focusedPane] != nil {
				m.workspaces[m.focusedPane].Cleanup()
				m.workspaces[m.focusedPane] = nil
			}
			
			a.Stop()
			m.panes[m.focusedPane].AppendOutput(fmt.Sprintf("\n[Restarting %s with fresh workspace...]\n", a.Name()))
			
			// Create new ephemeral workspace
			wsConfig := workspace.DefaultConfig()
			ws, err := workspace.NewEphemeralWorkspace(m.workingDir, a.Name(), wsConfig)
			if err != nil {
				m.panes[m.focusedPane].AppendOutput(fmt.Sprintf("\n[Error creating workspace: %v]\n", err))
				return
			}
			
			m.workspaces[m.focusedPane] = ws
			
			// Start file watcher
			watcher := workspace.NewWatcher(ws, m.program)
			m.watchers[m.focusedPane] = watcher
			watcher.Start()
			
			// Update pane stats
			m.panes[m.focusedPane].SetWorkspaceStats(&messages.WorkspaceStats{
				FilesModified: 0,
				FilesAdded:    0,
				FilesDeleted:  0,
				LinesAdded:    0,
				LinesRemoved:  0,
			}, ws.ID)
			
			err = a.Start(ws.WorkDir, m.program)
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

		devModeInfo := ""
		if m.devMode {
			devModeInfo = "\n\nDevelopment Commands:\n  startdev          - Quick start: create mock workspace and open diff viewer\n  devdiff, dev      - Same as startdev (alias)"
		}

		helpText := fmt.Sprintf(`
HyperMux Commands (press : to enter command mode):
  start, init       - Start agent in ephemeral workspace
  stop, quit        - Stop agent and cleanup workspace
  restart           - Restart agent with fresh workspace
  agent <name>      - Switch agent (claude, copilot, or codex)
  default <name>    - Set default agent for next session
  help              - Show this help

Workspace Commands:
  diff, d           - Open diff viewer to review changes
  apply, a [file]   - Apply changes (all or specific file)
  drop, x [file]    - Drop changes (all or specific file)
  refresh, r        - Force refresh workspace state
  workspace, ws     - Show workspace info%s

Available Agents:
  claude            - Claude Code (%s)
  copilot           - GitHub Copilot CLI (%s)
  codex             - OpenAI Codex (%s)

Current agent: %s
Default agent: %s

Tip: Press : to enter command mode, then type a command and press Enter.
     Press Esc to exit command mode without executing.
`, devModeInfo, claudeStatus, copilotStatus, codexStatus, currentAgent, m.config.DefaultAgent)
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

	case "diff", "d":
		// Show diff viewer with all changes
		if m.focusedPane < len(m.workspaces) && m.workspaces[m.focusedPane] != nil {
			ws := m.workspaces[m.focusedPane]
			changes := ws.GetChangedFiles()
			if len(changes) == 0 {
				m.panes[m.focusedPane].AppendOutput("\n[No changes detected in workspace]\n")
				return
			}

			// Compute diffs for all changed files
			diffComputer := workspace.NewDiffComputer(ws)
			diffs, err := diffComputer.ComputeAllDiffs()
			if err != nil {
				m.panes[m.focusedPane].AppendOutput(fmt.Sprintf("\n[Error computing diffs: %v]\n", err))
				return
			}

			// Open diff viewer and automatically focus it
			m.diffViewer.SetDiffs(diffs)
			// Size will be set in renderDiffViewerPane to match pane dimensions
			m.showDiffViewer = true
			m.diffViewer.SetActive(true)
			m.focusMode = FocusPane // Automatically focus the diff viewer
			// Set input to command-only mode since prompts can't be sent to diff viewer
			m.input.SetMode(input.ModeCommandOnly)
			m.input.Blur() // Blur the input since focus is on diff viewer
		} else {
			m.panes[m.focusedPane].AppendOutput("\n[No active workspace. Use :start to create one]\n")
		}

	case "apply", "a":
		// Apply changes from workspace to source
		if m.focusedPane < len(m.workspaces) && m.workspaces[m.focusedPane] != nil {
			ws := m.workspaces[m.focusedPane]
			dc := workspace.NewDiffComputer(ws)
			
			if len(parts) > 1 {
				// Apply specific file
				relPath := parts[1]
				result, err := dc.ApplyChange(relPath)
				if err != nil {
					m.panes[m.focusedPane].AppendOutput(fmt.Sprintf("\n[Error applying %s: %v]\n", relPath, err))
				} else if result.Error != nil {
					m.panes[m.focusedPane].AppendOutput(fmt.Sprintf("\n[Error applying %s: %v]\n", relPath, result.Error))
				} else {
					if result.BackupPath != "" {
						m.panes[m.focusedPane].AppendOutput(fmt.Sprintf("\n[Applied %s (backup: %s)]\n", relPath, result.BackupPath))
					} else {
						m.panes[m.focusedPane].AppendOutput(fmt.Sprintf("\n[Applied %s]\n", relPath))
					}
				}
			} else {
				// Apply all changes
				changes := ws.GetChangedFiles()
				if len(changes) == 0 {
					m.panes[m.focusedPane].AppendOutput("\n[No changes to apply]\n")
					return
				}
				
				applied := 0
				errors := 0
				for _, change := range changes {
					result, err := dc.ApplyChange(change.RelPath)
					if err != nil || (result != nil && result.Error != nil) {
						errMsg := err
						if errMsg == nil {
							errMsg = result.Error
						}
						m.panes[m.focusedPane].AppendOutput(fmt.Sprintf("\n[Error applying %s: %v]\n", change.RelPath, errMsg))
						errors++
					} else {
						applied++
					}
				}
				m.panes[m.focusedPane].AppendOutput(fmt.Sprintf("\n[Applied %d files, %d errors]\n", applied, errors))
			}
			
			// Refresh file watcher stats
			if m.focusedPane < len(m.watchers) && m.watchers[m.focusedPane] != nil {
				m.watchers[m.focusedPane].ForceCheck()
			}
		} else {
			m.panes[m.focusedPane].AppendOutput("\n[No active workspace. Use :start to create one]\n")
		}

	case "drop", "x":
		// Drop changes in workspace (revert to source)
		if m.focusedPane < len(m.workspaces) && m.workspaces[m.focusedPane] != nil {
			ws := m.workspaces[m.focusedPane]
			dc := workspace.NewDiffComputer(ws)
			
			if len(parts) > 1 {
				// Drop specific file
				relPath := parts[1]
				err := dc.DropChange(relPath)
				if err != nil {
					m.panes[m.focusedPane].AppendOutput(fmt.Sprintf("\n[Error dropping %s: %v]\n", relPath, err))
				} else {
					m.panes[m.focusedPane].AppendOutput(fmt.Sprintf("\n[Dropped changes to %s]\n", relPath))
				}
			} else {
				// Drop all changes
				changes := ws.GetChangedFiles()
				if len(changes) == 0 {
					m.panes[m.focusedPane].AppendOutput("\n[No changes to drop]\n")
					return
				}
				
				dropped := 0
				errors := 0
				for _, change := range changes {
					err := dc.DropChange(change.RelPath)
					if err != nil {
						m.panes[m.focusedPane].AppendOutput(fmt.Sprintf("\n[Error dropping %s: %v]\n", change.RelPath, err))
						errors++
					} else {
						dropped++
					}
				}
				m.panes[m.focusedPane].AppendOutput(fmt.Sprintf("\n[Dropped %d files, %d errors]\n", dropped, errors))
			}
			
			// Refresh file watcher stats
			if m.focusedPane < len(m.watchers) && m.watchers[m.focusedPane] != nil {
				m.watchers[m.focusedPane].ForceCheck()
			}
		} else {
			m.panes[m.focusedPane].AppendOutput("\n[No active workspace. Use :start to create one]\n")
		}

	case "refresh", "r":
		// Force refresh workspace state
		if m.focusedPane < len(m.watchers) && m.watchers[m.focusedPane] != nil {
			m.watchers[m.focusedPane].ForceCheck()
			m.panes[m.focusedPane].AppendOutput("\n[Workspace refreshed]\n")
		} else {
			m.panes[m.focusedPane].AppendOutput("\n[No active workspace watcher]\n")
		}

	case "workspace", "ws":
		// Show workspace info
		if m.focusedPane < len(m.workspaces) && m.workspaces[m.focusedPane] != nil {
			ws := m.workspaces[m.focusedPane]
			changes := ws.GetChangedFiles()
			m.panes[m.focusedPane].AppendOutput(fmt.Sprintf(`
Workspace Info:
  ID:        %s
  Source:    %s
  WorkDir:   %s
  Agent:     %s
  Changed:   %d files
`, ws.ID, ws.SourceDir, ws.WorkDir, ws.AgentName, len(changes)))
		} else {
			m.panes[m.focusedPane].AppendOutput("\n[No active workspace. Use :start to create one]\n")
		}

	case "startdev":
		// Dev mode: set up mock workspace with test files
		// (Dev mode check already done above)
		m.panes[m.focusedPane].AppendOutput("\n[🚀 Starting dev mode...]\n")
		m.panes[m.focusedPane].AppendOutput("\n[Creating mock workspace with test files...]\n")

		// Set up mock workspace with test files
		if err := m.setupDevModeWorkspace(); err != nil {
			m.panes[m.focusedPane].AppendOutput(fmt.Sprintf("\n[❌ Error: %v]\n", err))
			logDebug("[DevMode] Error: %v", err)
			return
		}

		m.panes[m.focusedPane].AppendOutput("\n[✓ Mock workspace created]\n")

		// Verify workspace and show stats
		ws := m.workspaces[m.focusedPane]
		if ws == nil {
			m.panes[m.focusedPane].AppendOutput("\n[❌ Error: No workspace created]\n")
			return
		}

		// Detect changes to show count
		changes, err := ws.DetectChanges()
		if err != nil {
			m.panes[m.focusedPane].AppendOutput(fmt.Sprintf("\n[⚠ Error detecting changes: %v]\n", err))
		} else {
			m.panes[m.focusedPane].AppendOutput(fmt.Sprintf("\n[✓ Workspace ready with %d changed files]\n", len(changes)))
		}

		m.panes[m.focusedPane].AppendOutput("\n[Use :diff to review changes]\n")

	case "devdiff", "dev":
		// Aliases for startdev - just redirect to the same workflow
		m.panes[m.focusedPane].AppendOutput("\n[Tip: Use :startdev instead - :dev and :devdiff are deprecated]\n")
		// Manually invoke startdev logic by recursing with the right command
		m.handleCommand(":startdev")

	default:
		m.panes[m.focusedPane].AppendOutput(fmt.Sprintf("\n[Unknown command: %s. Use :help for available commands]\n", commandName))
	}
}

// renderHelpOverlay creates the help overlay view
func (m *Model) renderHelpOverlay(base string) string {
	// Create title bar with HyperMux branding (matching status bar)
	// First apply the background to the full width
	titleBarBg := lipgloss.NewStyle().
		Background(styles.ColorStatusBar).
		Width(m.width - 8).
		Height(1)

	// Build the styled text
	hypermuxText := lipgloss.NewStyle().
		Bold(true).
		Foreground(styles.ColorAccent).
		Background(styles.ColorStatusBar).
		Render("HyperMux")

	helpText := lipgloss.NewStyle().
		Foreground(styles.ColorFocused).
		Background(styles.ColorStatusBar).
		Render(" - Help")

	// Combine and render with background
	titleContent := " " + hypermuxText + helpText
	titleBar := titleBarBg.Render(titleContent)

	// Get help content from the help modal
	helpContent := m.helpModal.View()

	// Combine title bar and help content
	fullContent := lipgloss.JoinVertical(lipgloss.Left,
		titleBar,
		"",
		helpContent,
	)

	// Create modal box with application-style border (yellow/command color)
	helpBox := lipgloss.NewStyle().
		Border(lipgloss.RoundedBorder()).
		BorderForeground(styles.ColorCommand).
		Foreground(lipgloss.Color("#f8f8f2")).
		Padding(1, 2).
		Render(fullContent)

	// Manually overlay the help box on dimmed base content
	return m.overlayModalOnBase(base, helpBox)
}

// overlayModalOnBase overlays a modal on top of dimmed base content
func (m *Model) overlayModalOnBase(base, modal string) string {
	// Apply ANSI dim to entire base to make it darker
	dimmedBase := "\x1b[2m" + base + "\x1b[0m"

	// Split into lines
	baseLines := strings.Split(dimmedBase, "\n")
	modalLines := strings.Split(modal, "\n")

	// Ensure we have enough base lines
	for len(baseLines) < m.height {
		baseLines = append(baseLines, "")
	}

	// Calculate modal dimensions
	modalHeight := len(modalLines)
	modalWidth := 0
	for _, line := range modalLines {
		w := lipgloss.Width(line)
		if w > modalWidth {
			modalWidth = w
		}
	}

	// Center the modal
	startRow := (m.height - modalHeight) / 2
	if startRow < 0 {
		startRow = 0
	}

	// Build the result
	result := make([]string, len(baseLines))
	for i := range baseLines {
		if i >= startRow && i < startRow+modalHeight {
			// This row contains modal content
			modalIdx := i - startRow
			if modalIdx < len(modalLines) {
				// Center the modal line horizontally
				modalLine := modalLines[modalIdx]
				lineWidth := lipgloss.Width(modalLine)
				leftPadding := (m.width - lineWidth) / 2
				if leftPadding < 0 {
					leftPadding = 0
				}

				// Overlay modal in center with padding
				if leftPadding == 0 {
					result[i] = modalLine
				} else {
					// Pad with spaces to center
					result[i] = strings.Repeat(" ", leftPadding) + modalLine
				}
			} else {
				result[i] = baseLines[i]
			}
		} else {
			result[i] = baseLines[i]
		}
	}

	return strings.Join(result, "\n")
}

// renderDiffViewerPane renders the diff viewer in place of the agent pane with matching border
func (m *Model) renderDiffViewerPane() string {
	// Calculate pane dimensions to match regular pane sizing
	// Status bar: 1 line, Input: 3 lines, Help: 1 line
	statusBarHeight := 1
	inputHeight := 3
	helpHeight := 1
	availableForPane := m.height - statusBarHeight - inputHeight - helpHeight
	if availableForPane < 10 {
		availableForPane = 10
	}

	paneWidth := m.width - 2
	if paneWidth > 4 {
		paneWidth = m.width - 2
	}

	// Calculate content dimensions inside the pane border
	// PaneFocusedStyle has Border(2) + Padding(0,1) = 2 + 2 = 4 total
	// Plus Width is set to paneWidth - 2, so content area is (paneWidth - 2) - 4 = paneWidth - 6
	contentWidth := paneWidth - 6
	if contentWidth < 0 {
		contentWidth = 0
	}

	// Calculate inner height (subtract borders)
	innerHeight := availableForPane - 2
	if innerHeight < 0 {
		innerHeight = 0
	}

	// Calculate actual content height available for diff viewer
	// Use most of the available height, leaving minimal space for header
	diffViewerHeight := innerHeight - 2
	if diffViewerHeight < 3 {
		diffViewerHeight = 3
	}

	// Update diff viewer size with the actual available content width
	// This is the width INSIDE the outer pane border and padding
	m.diffViewer.SetSize(contentWidth, diffViewerHeight)

	// Use pane-style border with purple color (bright when focused, dim when unfocused)
	var borderColor lipgloss.Color
	if m.focusMode == FocusPane {
		borderColor = styles.ColorDiffViewerFocused // Bright purple when focused
	} else {
		borderColor = styles.ColorDiffViewerUnfocused // Dim purple when unfocused
	}

	borderStyle := styles.PaneFocusedStyle.
		BorderForeground(borderColor)

	// Header with title and agent name on the right
	titleLeft := styles.PaneHeaderStyle.Render("● Diff Viewer")
	
	// Agent name badge on the right side, color-coded
	agentName := m.diffViewer.GetAgentName()
	if agentName == "" {
		agentName = "unknown"
	}
	agentBadgeStyle := lipgloss.NewStyle().
		Foreground(lipgloss.Color("#282A36")). // Dark text
		Background(borderColor).               // Use same color as border for consistency
		Padding(0, 1).                         // Horizontal padding
		Bold(true)
	agentBadge := agentBadgeStyle.Render(agentName)
	
	// Calculate spacing to right-align agent badge
	titleLeftWidth := lipgloss.Width(titleLeft)
	agentBadgeWidth := lipgloss.Width(agentBadge)
	spacingWidth := contentWidth - titleLeftWidth - agentBadgeWidth
	if spacingWidth < 1 {
		spacingWidth = 1
	}
	spacing := strings.Repeat(" ", spacingWidth)
	
	header := titleLeft + spacing + agentBadge

	// Get diff viewer content (this includes the file list and diff panes)
	diffContent := m.diffViewer.View()

	// Build the main content (header + separator + diff viewer)
	mainContent := lipgloss.JoinVertical(lipgloss.Left,
		header,
		strings.Repeat("─", contentWidth),
		diffContent,
	)

	// Render with pane-style border
	return borderStyle.
		Width(paneWidth - 2). // -2 for border characters
		Height(innerHeight).
		Render(mainContent)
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
	paneHeight := m.height - statusBarHeight - inputHeight - helpHeight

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

// setupDevModeWorkspace creates a mock workspace with test files for development
func (m *Model) setupDevModeWorkspace() error {
	logDebug("[DevMode] Setting up mock workspace")

	// Create a temporary empty directory to use as the source
	// This ensures the workspace starts completely empty with no sourceSnapshot
	emptySourceDir, err := os.MkdirTemp("", "hypermux-dev-source-")
	if err != nil {
		return fmt.Errorf("failed to create empty source directory: %w", err)
	}
	logDebug("[DevMode] Created empty source directory: %s", emptySourceDir)

	// Create ephemeral workspace from the empty source directory
	wsConfig := workspace.DefaultConfig()
	ws, err := workspace.NewEphemeralWorkspace(emptySourceDir, "dev-mock", wsConfig)
	if err != nil {
		os.RemoveAll(emptySourceDir) // Clean up on error
		return fmt.Errorf("failed to create dev workspace: %w", err)
	}

	// Store workspace reference
	m.workspaces[m.focusedPane] = ws
	logDebug("[DevMode] Created workspace:")
	logDebug("[DevMode]   Source: %s", ws.SourceDir)
	logDebug("[DevMode]   WorkDir: %s", ws.WorkDir)
	logDebug("[DevMode]   ID: %s", ws.ID)

	// Create some mock files with changes
	mockFiles := map[string]string{
		"CONTRIBUTING.md": `# Contributing to HyperMux

Thank you for your interest in contributing to HyperMux! This document provides guidelines and instructions for contributing.

## Code of Conduct

By participating in this project, you agree to maintain a respectful and collaborative environment.

## Getting Started

### Prerequisites

- Go 1.21 or higher
- At least one AI CLI tool (Claude Code, GitHub Copilot CLI, or OpenAI Codex)
- Git

### Setting Up Your Development Environment

1. Clone the repository
2. Install dependencies: ` + "`go mod download`" + `
3. Build the project: ` + "`go build -o hypermux ./cmd/hypermux`" + `

## Making Changes

1. Create a new branch for your changes
2. Make your modifications
3. Test your changes thoroughly
4. Submit a pull request

## Testing

Run tests with: ` + "`go test ./...`" + `

## Questions?

Feel free to open an issue if you have questions!
`,
		"README.md": `# HyperMux

A terminal multiplexer for AI coding agents.

## Features

- Support for multiple AI agents (Claude Code, GitHub Copilot CLI, OpenAI Codex)
- Ephemeral workspaces for safe experimentation
- Interactive diff viewer for reviewing changes
- Session management

## Installation

` + "```bash" + `
go install github.com/jonn/hypermux/cmd/hypermux@latest
` + "```" + `

## Usage

Start HyperMux:

` + "```bash" + `
hypermux
` + "```" + `

### Commands

- ` + "`:start`" + ` - Start the agent
- ` + "`:diff`" + ` - Review changes
- ` + "`:apply`" + ` - Apply all changes
- ` + "`:help`" + ` - Show help

## License

MIT
`,
	}

	// Write mock files to workspace
	for filename, content := range mockFiles {
		filePath := filepath.Join(ws.WorkDir, filename)
		if err := os.WriteFile(filePath, []byte(content), 0644); err != nil {
			return fmt.Errorf("failed to write mock file %s: %w", filename, err)
		}
		logDebug("[DevMode] Created mock file: %s", filePath)

		// Verify file was created
		if _, err := os.Stat(filePath); err != nil {
			logDebug("[DevMode] WARNING: File not found after creation: %s", filePath)
		} else {
			logDebug("[DevMode] Verified file exists: %s", filePath)
		}
	}

	logDebug("[DevMode] All mock files created successfully")

	// List workspace directory contents
	entries, err := os.ReadDir(ws.WorkDir)
	if err == nil {
		logDebug("[DevMode] Workspace directory contents:")
		for _, entry := range entries {
			logDebug("[DevMode]   - %s (dir=%v)", entry.Name(), entry.IsDir())
		}
	}

	// Update workspace stats (this is just for display, doesn't affect diff detection)
	m.panes[m.focusedPane].SetWorkspaceStats(&messages.WorkspaceStats{
		FilesModified: 0,
		FilesAdded:    2, // We're adding 2 files
		FilesDeleted:  0,
		LinesAdded:    100,
		LinesRemoved:  0,
	}, ws.ID)

	logDebug("[DevMode] Mock workspace setup complete")
	return nil
}

