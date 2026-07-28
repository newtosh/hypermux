package app

import (
	"encoding/json"
	"fmt"
	"log"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"time"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"
	"github.com/newtosh/hypermux/internal/agent"
	"github.com/newtosh/hypermux/internal/components/diffviewer"
	"github.com/newtosh/hypermux/internal/components/help"
	"github.com/newtosh/hypermux/internal/components/input"
	"github.com/newtosh/hypermux/internal/components/pane"
	"github.com/newtosh/hypermux/internal/components/statusbar"
	"github.com/newtosh/hypermux/internal/messages"
	"github.com/newtosh/hypermux/internal/styles"
	"github.com/newtosh/hypermux/internal/workspace"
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
	DefaultAgent  string `json:"defaultAgent"`  // "claude", "copilot", "codex", or "cursor"
	SyncMode      string `json:"syncMode"`      // "manual" or "automatic" (default: "manual")
	SyncNotify    bool   `json:"syncNotify"`    // Auto-notify agents (default: false for manual, true for auto)
	WorkspaceMode string `json:"workspaceMode"` // "ephemeral" or "persistent" (default: "ephemeral")
	// AutoTrustEphemeral accepts folder-trust prompts in ephemeral workspaces (default: true).
	// Set false or HYPERMUX_AUTO_TRUST=0 to disable.
	AutoTrustEphemeral *bool `json:"autoTrustEphemeral,omitempty"`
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
		return &Config{
			DefaultAgent:  "claude",
			WorkspaceMode: "ephemeral",
		}
	}

	data, err := os.ReadFile(filePath)
	if err != nil {
		// Config doesn't exist, return default
		return &Config{
			DefaultAgent:  "claude",
			WorkspaceMode: "ephemeral",
		}
	}

	var config Config
	err = json.Unmarshal(data, &config)
	if err != nil {
		// Invalid config, return default
		return &Config{
			DefaultAgent:  "claude",
			WorkspaceMode: "ephemeral",
		}
	}

	// Set defaults for fields not specified
	if config.SyncMode == "" {
		config.SyncMode = "manual"
	}
	if config.WorkspaceMode == "" {
		config.WorkspaceMode = "ephemeral"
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

// ViewMode determines the layout mode (normal vs maximized)
type ViewMode int

const (
	ViewNormal ViewMode = iota
	ViewMaximized
)

// AgentType represents the type of AI agent to use
type AgentType int

const (
	AgentTypeClaude AgentType = iota
	AgentTypeCopilot
	AgentTypeCodex
	AgentTypeCursor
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
	syncManager    *workspace.WorkspaceSyncManager // Cross-workspace synchronization
	diffViewer     diffviewer.Model                // Diff viewer component
	showDiffViewer bool                            // Whether diff viewer is visible

	// Help modal
	helpModal help.Model // Tabbed help component

	// State
	workingDir         string
	quitting           bool
	program            *tea.Program
	focusMode          FocusMode
	viewMode           ViewMode     // Current view mode (normal/maximized)
	maximizedPane      int          // Index of maximized pane (-1 if none)
	manualLinkState    map[int]bool // Manual link overrides per pane
	savedLinkStates    map[int]bool // Saved link states during maximize
	chordMode          bool         // Whether waiting for chord key after Ctrl+B
	chordTime          int64        // Timestamp when chord mode started
	scrollMode         bool         // Whether in scroll/navigation mode
	navMode            bool         // Whether in nav mode for pane switching
	showHelp           bool
	pendingPrompts     map[int]string // Per-pane prompts waiting for agent readiness
	sessionAlwaysTrust bool           // Session-scoped always-trust ephemeral (see :trust)
	testMode           bool           // Whether we're in test mode
	devMode            bool           // Whether we're in dev mode (with mock workspace)
	confirmingQuit     bool           // Whether we're waiting for quit confirmation
	quitConfirmTime    int64          // Timestamp when quit confirmation started
	config             *Config        // User configuration
	resizeMu           sync.Mutex
}

// New creates a new application model
func New(testMode bool, projectDir string) Model {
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
	var wd string
	if projectDir != "" {
		// Use provided project directory
		wd = projectDir
		logDebug("[HyperMux] Using project directory: %s", wd)
	} else {
		// Fall back to current working directory
		var err error
		wd, err = os.Getwd()
		if err != nil {
			wd = "."
		}
		logDebug("[HyperMux] Using current directory: %s", wd)
	}

	// Determine which agent to select by default
	var selectedAgent AgentType

	// Check which agents are available
	availableAgents := make(map[AgentType]bool)

	if testMode {
		// Use mock agent in test mode
		logDebug("[HyperMux] Starting in TEST MODE with mock agent")
		availableAgents[AgentTypeClaude] = true
		availableAgents[AgentTypeCopilot] = true
		availableAgents[AgentTypeCodex] = true
		availableAgents[AgentTypeCursor] = true
		selectedAgent = AgentTypeClaude
	} else {
		// Check for available agents
		claudeAgent := agent.NewClaudeAgent()
		copilotAgent := agent.NewCopilotAgent()
		codexAgent := agent.NewCodexAgent()
		cursorAgent := agent.NewCursorAgent()

		claudeAvailable, _ := claudeAgent.Detect()
		copilotAvailable, _ := copilotAgent.Detect()
		codexAvailable, _ := codexAgent.Detect()
		cursorAvailable, _ := cursorAgent.Detect()

		availableAgents[AgentTypeClaude] = claudeAvailable
		availableAgents[AgentTypeCopilot] = copilotAvailable
		availableAgents[AgentTypeCodex] = codexAvailable
		availableAgents[AgentTypeCursor] = cursorAvailable

		// Determine default selected agent from config
		preferredAgent := strings.ToLower(config.DefaultAgent)
		if preferredAgent == "cursor" && cursorAvailable {
			selectedAgent = AgentTypeCursor
			logDebug("[HyperMux] Default agent: Cursor Agent (from config)")
		} else if preferredAgent == "codex" && codexAvailable {
			selectedAgent = AgentTypeCodex
			logDebug("[HyperMux] Default agent: OpenAI Codex (from config)")
		} else if preferredAgent == "copilot" && copilotAvailable {
			selectedAgent = AgentTypeCopilot
			logDebug("[HyperMux] Default agent: GitHub Copilot CLI (from config)")
		} else if preferredAgent == "claude" && claudeAvailable {
			selectedAgent = AgentTypeClaude
			logDebug("[HyperMux] Default agent: Claude Code (from config)")
		} else if claudeAvailable {
			selectedAgent = AgentTypeClaude
			logDebug("[HyperMux] Default agent: Claude Code (fallback)")
		} else if copilotAvailable {
			selectedAgent = AgentTypeCopilot
			logDebug("[HyperMux] Default agent: GitHub Copilot CLI (fallback)")
		} else if cursorAvailable {
			selectedAgent = AgentTypeCursor
			logDebug("[HyperMux] Default agent: Cursor Agent (fallback)")
		} else if codexAvailable {
			selectedAgent = AgentTypeCodex
			logDebug("[HyperMux] Default agent: OpenAI Codex (fallback)")
		} else {
			selectedAgent = AgentTypeClaude
			logDebug("[HyperMux] WARNING: No agents detected")
		}
	}

	// Determine sync mode from config (default to manual if not set)
	syncMode := config.SyncMode
	if syncMode == "" {
		syncMode = "manual"
	}

	// Start with 1 empty pane by default - additional panes created on user request
	emptyPane1 := pane.New("")

	// Initialize status bar with working directory
	sb := statusbar.New()
	sb.SetWorkDir(wd)

	return Model{
		statusBar:       sb,
		input:           input.New(),
		panes:           []pane.Model{emptyPane1}, // 1 empty pane
		agents:          []agent.Agent{nil},       // 1 nil slot
		focusedPane:     0,
		selectedAgent:   selectedAgent,
		availableAgents: availableAgents,
		workspaces:      []*workspace.EphemeralWorkspace{nil}, // 1 nil slot
		watchers:        []*workspace.Watcher{nil},            // 1 nil slot
		syncManager:     workspace.NewWorkspaceSyncManager(nil, syncMode),
		diffViewer:      diffviewer.New(),
		showDiffViewer:  false,
		helpModal:       help.New(),
		workingDir:      wd,
		focusMode:       FocusInput,
		viewMode:        ViewNormal,
		maximizedPane:   -1,
		manualLinkState: make(map[int]bool),
		savedLinkStates: make(map[int]bool),
		pendingPrompts:  make(map[int]string),
		showHelp:        false,
		testMode:        testMode,
		devMode:         devMode,
		config:          config,
	}
}

// SetProgram sets the tea.Program reference (needed for agent communication)
func (m *Model) SetProgram(p *tea.Program) {
	m.program = p
	if m.syncManager != nil {
		m.syncManager.SetProgram(p)
	}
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

		// Notify all running agents of the resize
		// This ensures PTYs are updated with new terminal dimensions
		go m.resizeAllAgents()

	case messages.QuitTimeoutMsg:
		// Quit confirmation timed out
		if m.confirmingQuit {
			logDebug("[Update] Quit confirmation timed out")
			m.confirmingQuit = false
			m.quitConfirmTime = 0
		}
		return m, nil

	case messages.ChordTimeoutMsg:
		// Chord mode timed out
		if m.chordMode {
			logDebug("[Update] Chord mode timed out")
			m.chordMode = false
			m.chordTime = 0
		}
		return m, nil

	case tea.MouseMsg:
		switch msg.Button {
		case tea.MouseButtonWheelUp, tea.MouseButtonWheelDown:
			idx := m.paneIndexAtMouse(msg.X, msg.Y)
			if idx < 0 || idx >= len(m.panes) {
				return m, nil
			}
			if msg.Button == tea.MouseButtonWheelUp {
				m.panes[idx].ScrollUp(3)
			} else {
				m.panes[idx].ScrollDown(3)
			}
			return m, nil
		}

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
			if m.focusMode == FocusPane && m.focusedPane < len(m.agents) && m.agents[m.focusedPane] != nil {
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
					if a != nil {
						a.Stop()
					}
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
				if a != nil {
					a.Stop()
				}
			}
			// Save history before quitting
			if err := m.input.SaveHistory(); err != nil {
				logDebug("[Quit] Error saving history: %v", err)
			}
			return m, tea.Quit

		case "ctrl+b", "cmd+b":
			// Enter chord mode (tmux-style) - support both Ctrl and Cmd for macOS
			m.chordMode = true
			m.chordTime = time.Now().Unix()
			// Start timeout timer (2 seconds)
			return m, tea.Tick(2*time.Second, func(t time.Time) tea.Msg {
				return messages.ChordTimeoutMsg{}
			})

		case "L":
			// Handle Shift+L - toggle link for ALL panes in chord mode
			if m.chordMode {
				m.chordMode = false
				m.chordTime = 0
				// Determine what the new state should be (toggle from first pane's state)
				var targetState bool
				if len(m.panes) > 0 {
					currentState, exists := m.manualLinkState[0]
					if !exists {
						currentState = (m.focusMode == FocusInput)
					}
					targetState = !currentState
				}
				// Apply to all panes
				for i := range m.panes {
					m.manualLinkState[i] = targetState
				}
				logDebug("[Update] Toggled link state for ALL panes: %v", targetState)
				return m, nil
			}
			// Not in chord mode - fall through

		case "S":
			// Handle Shift+S - toggle scroll mode in chord mode
			if m.chordMode {
				m.chordMode = false
				m.chordTime = 0
				// Toggle scroll mode
				m.scrollMode = !m.scrollMode
				if m.scrollMode {
					// Entering scroll mode - switch to pane focus if not already
					if m.focusMode == FocusInput {
						m.focusMode = FocusPane
						m.input.Blur()
						if m.focusedPane < len(m.panes) {
							m.panes[m.focusedPane].Focus()
						}
					}
				}
				logDebug("[Update] Scroll mode: %v", m.scrollMode)
				return m, nil
			}
			// Not in chord mode - fall through

		case "l":
			// In nav mode: 'l' switches to next pane
			if m.navMode && m.focusMode == FocusPane {
				if len(m.panes) > 1 {
					if m.focusedPane < len(m.panes) {
						m.panes[m.focusedPane].Blur()
					}
					m.focusedPane++
					if m.focusedPane >= len(m.panes) {
						m.focusedPane = 0
					}
					if m.focusedPane < len(m.panes) {
						m.panes[m.focusedPane].Focus()
					}
					logDebug("[Update] Nav mode: Switched to pane %d", m.focusedPane)
				}
				return m, nil
			}
			// Handle 'l' key - toggle link for focused pane if in chord mode, otherwise pass through
			if m.chordMode {
				m.chordMode = false
				m.chordTime = 0
				// Toggle manual link state for focused pane
				if m.focusedPane < len(m.panes) {
					// Toggle the manual link state
					currentState, exists := m.manualLinkState[m.focusedPane]
					if !exists {
						// First toggle - default state depends on focus mode
						currentState = (m.focusMode == FocusInput)
					}
					m.manualLinkState[m.focusedPane] = !currentState
					logDebug("[Update] Toggled link state for pane %d: %v", m.focusedPane, !currentState)
				}
				return m, nil
			}
			// Not in chord mode, pass through to agent if pane focused
			if m.focusMode == FocusPane && m.focusedPane < len(m.agents) && m.agents[m.focusedPane] != nil {
				a := m.agents[m.focusedPane]
				a.SendRawInput([]byte("l"))
				return m, nil
			}
			// Not in chord mode and not in pane focus - fall through to let input component handle it

		case "n":
			// Handle 'n' - toggle nav mode in chord mode
			if m.chordMode {
				m.chordMode = false
				m.chordTime = 0
				// Toggle nav mode
				m.navMode = !m.navMode
				if m.navMode {
					// Entering nav mode - switch to pane focus if not already
					if m.focusMode == FocusInput {
						m.focusMode = FocusPane
						m.input.Blur()
						if m.focusedPane < len(m.panes) {
							m.panes[m.focusedPane].Focus()
						}
					}
				}
				logDebug("[Update] Nav mode: %v", m.navMode)
				return m, nil
			}
		// Not in chord mode, pass through

		case "m":
			// Handle 'm' key - maximize if in chord mode, otherwise pass through
			if m.chordMode {
				m.chordMode = false
				m.chordTime = 0
				// Toggle maximize mode for focused pane
				if len(m.panes) <= 1 {
					// Can't maximize with only one pane
					return m, nil
				}

				if m.viewMode == ViewNormal {
					// Enter maximize mode
					m.viewMode = ViewMaximized
					m.maximizedPane = m.focusedPane

					// Exit scroll mode and nav mode when maximizing
					m.scrollMode = false
					m.navMode = false

					// Save current link states and focus mode
					m.savedLinkStates = make(map[int]bool)
					for i := range m.panes {
						// Check manual override first, then default based on mode
						if manualState, exists := m.manualLinkState[i]; exists {
							m.savedLinkStates[i] = manualState
						} else {
							m.savedLinkStates[i] = (m.focusMode == FocusInput)
						}
					}

					// Default behavior: link only the maximized pane, unlink all others
					// This focuses input on the maximized session
					for i := range m.panes {
						if i == m.maximizedPane {
							m.manualLinkState[i] = true
						} else {
							m.manualLinkState[i] = false
						}
					}

					// Switch to input mode to allow prompts to maximized pane
					m.focusMode = FocusInput
					if m.focusedPane < len(m.panes) {
						m.panes[m.focusedPane].Blur()
					}
					cmds = append(cmds, m.input.Focus())

					// Resize all agents to account for new dimensions
					go m.resizeAllAgents()

					// Update status bar to show background agents
					m.updateAgentCount()

					logDebug("[Update] Maximized pane %d", m.maximizedPane)
				} else {
					// Exit maximize mode
					m.viewMode = ViewNormal
					m.maximizedPane = -1

					// Exit scroll mode and nav mode when un-maximizing
					m.scrollMode = false
					m.navMode = false

					// Restore saved link states
					for i, state := range m.savedLinkStates {
						m.manualLinkState[i] = state
					}
					m.savedLinkStates = make(map[int]bool)

					// Resize all agents to account for restored dimensions
					go m.resizeAllAgents()

					// Update status bar
					m.updateAgentCount()

					logDebug("[Update] Restored normal view")
				}
				return m, tea.Batch(cmds...)
			}
			// Not in chord mode, pass through to agent if pane focused
			if m.focusMode == FocusPane && m.focusedPane < len(m.agents) && m.agents[m.focusedPane] != nil {
				a := m.agents[m.focusedPane]
				a.SendRawInput([]byte("m"))
				return m, nil
			}
			// Not in chord mode and not in pane focus - fall through to let input component handle it

		case "shift+tab":
			// Send Tab to focused agent without changing HyperMux focus (cycles manual/auto/plan in agent CLIs)
			if m.focusedPane < len(m.agents) && m.agents[m.focusedPane] != nil {
				logDebug("[Update] Sending Tab to agent (Shift+Tab)")
				_ = m.agents[m.focusedPane].SendRawInput([]byte("\t"))
			}
			return m, nil

		case "tab":
			// When input focused: switch to pane
			// When pane focused: send Tab to agent (mode cycle / autocomplete)
			if m.focusMode == FocusInput {
				m.focusMode = FocusPane
				m.input.Blur()
				if m.focusedPane < len(m.panes) {
					m.panes[m.focusedPane].Focus()
				}
				return m, tea.Batch(cmds...)
			}
			// Pane focused: send Tab to agent
			if m.focusedPane < len(m.agents) && m.agents[m.focusedPane] != nil {
				logDebug("[Update] Sending Tab to agent")
				a := m.agents[m.focusedPane]
				a.SendRawInput([]byte("\t"))
			}
			return m, nil

		case "esc":
			// Exit nav mode if active
			if m.navMode {
				m.navMode = false
				logDebug("[Update] Exited nav mode")
				return m, nil
			}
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
			if m.focusMode == FocusPane && m.focusedPane < len(m.agents) && m.agents[m.focusedPane] != nil {
				logDebug("[Update] Sending Esc to agent (Ctrl+[)")
				a := m.agents[m.focusedPane]
				a.SendRawInput([]byte("\x1b"))
				return m, nil
			}

		case "ctrl+left", "cmd+left":
			// Switch to previous pane - support both Ctrl and Cmd for macOS
			if len(m.panes) > 1 {
				// Blur current pane
				if m.focusedPane < len(m.panes) {
					m.panes[m.focusedPane].Blur()
				}

				// Move to previous pane (wrap around)
				m.focusedPane--
				if m.focusedPane < 0 {
					m.focusedPane = len(m.panes) - 1
				}

				// Focus new pane if in pane mode
				if m.focusMode == FocusPane && m.focusedPane < len(m.panes) {
					m.panes[m.focusedPane].Focus()
				}

				logDebug("[Update] Switched to pane %d", m.focusedPane)
			}
			return m, nil

		case "ctrl+right", "cmd+right":
			// Switch to next pane - support both Ctrl and Cmd for macOS
			if len(m.panes) > 1 {
				// Blur current pane
				if m.focusedPane < len(m.panes) {
					m.panes[m.focusedPane].Blur()
				}

				// Move to next pane (wrap around)
				m.focusedPane++
				if m.focusedPane >= len(m.panes) {
					m.focusedPane = 0
				}

				// Focus new pane if in pane mode
				if m.focusMode == FocusPane && m.focusedPane < len(m.panes) {
					m.panes[m.focusedPane].Focus()
				}

				logDebug("[Update] Switched to pane %d", m.focusedPane)
			}
			return m, nil

		case "up", "down", "left", "right", "k", "j", "h":
			// In nav mode: use h/l for pane switching (handle l specially since it conflicts with chord mode)
			if m.navMode && m.focusMode == FocusPane {
				if msg.String() == "h" || msg.String() == "left" {
					// Switch to previous pane
					if len(m.panes) > 1 {
						if m.focusedPane < len(m.panes) {
							m.panes[m.focusedPane].Blur()
						}
						m.focusedPane--
						if m.focusedPane < 0 {
							m.focusedPane = len(m.panes) - 1
						}
						if m.focusedPane < len(m.panes) {
							m.panes[m.focusedPane].Focus()
						}
						logDebug("[Update] Nav mode: Switched to pane %d", m.focusedPane)
					}
					return m, nil
				} else if msg.String() == "right" {
					// Switch to next pane
					if len(m.panes) > 1 {
						if m.focusedPane < len(m.panes) {
							m.panes[m.focusedPane].Blur()
						}
						m.focusedPane++
						if m.focusedPane >= len(m.panes) {
							m.focusedPane = 0
						}
						if m.focusedPane < len(m.panes) {
							m.panes[m.focusedPane].Focus()
						}
						logDebug("[Update] Nav mode: Switched to pane %d", m.focusedPane)
					}
					return m, nil
				}
			}
			// In scroll mode: always scroll viewport
			if m.scrollMode && m.focusMode == FocusPane && m.focusedPane < len(m.panes) {
				switch msg.String() {
				case "up", "k":
					m.panes[m.focusedPane].ScrollUp(1)
				case "down", "j":
					m.panes[m.focusedPane].ScrollDown(1)
				case "left", "h":
					m.panes[m.focusedPane].ScrollUp(5)
				case "right":
					m.panes[m.focusedPane].ScrollDown(5)
				}
				return m, nil
			}
			// Pane focused: scroll when scrolled up; at bottom pass arrows to agent TUI
			if m.focusMode == FocusPane && m.focusedPane < len(m.panes) {
				atBottom := m.panes[m.focusedPane].ViewportAtBottom()
				if !atBottom {
					switch msg.String() {
					case "up":
						m.panes[m.focusedPane].ScrollUp(1)
						return m, nil
					case "down":
						m.panes[m.focusedPane].ScrollDown(1)
						return m, nil
					case "left":
						m.panes[m.focusedPane].ScrollUp(5)
						return m, nil
					case "right":
						m.panes[m.focusedPane].ScrollDown(5)
						return m, nil
					}
				}
				if m.focusedPane < len(m.agents) && m.agents[m.focusedPane] != nil {
					if msg.String() == "up" || msg.String() == "down" ||
						msg.String() == "left" || msg.String() == "right" {
						a := m.agents[m.focusedPane]
						var escapeSeq []byte
						switch msg.String() {
						case "up":
							escapeSeq = []byte("\x1b[A")
						case "down":
							escapeSeq = []byte("\x1b[B")
						case "right":
							escapeSeq = []byte("\x1b[C")
						case "left":
							escapeSeq = []byte("\x1b[D")
						}
						logDebug("[Update] Sending %s arrow to agent", msg.String())
						a.SendRawInput(escapeSeq)
						return m, nil
					}
				}
			}
			// When input focused: pass to input (for cursor movement)

		case "g":
			// In scroll mode: jump to top (vim-style)
			if m.scrollMode && m.focusMode == FocusPane && m.focusedPane < len(m.panes) {
				m.panes[m.focusedPane].ScrollToTop()
				return m, nil
			}
			// Otherwise pass through to agent
			if m.focusMode == FocusPane && m.focusedPane < len(m.agents) && m.agents[m.focusedPane] != nil {
				m.agents[m.focusedPane].SendRawInput([]byte("g"))
				return m, nil
			}

		case "G":
			// In scroll mode: jump to bottom (vim-style Shift+G)
			if m.scrollMode && m.focusMode == FocusPane && m.focusedPane < len(m.panes) {
				m.panes[m.focusedPane].ScrollToBottom()
				return m, nil
			}
			// Otherwise pass through to agent
			if m.focusMode == FocusPane && m.focusedPane < len(m.agents) && m.agents[m.focusedPane] != nil {
				m.agents[m.focusedPane].SendRawInput([]byte("G"))
				return m, nil
			}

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
			// Handle number keys in chord mode - focus and link specific pane
			if m.chordMode && msg.String() != "0" {
				m.chordMode = false
				m.chordTime = 0
				// Convert key to pane index (1 -> 0, 2 -> 1, etc.)
				paneIndex := int(msg.String()[0] - '1')
				if paneIndex >= 0 && paneIndex < len(m.panes) {
					// Unlink all panes first
					for i := range m.panes {
						m.manualLinkState[i] = false
					}
					// Link only the selected pane
					m.manualLinkState[paneIndex] = true

					// Focus the selected pane
					if m.focusedPane < len(m.panes) {
						m.panes[m.focusedPane].Blur()
					}
					m.focusedPane = paneIndex

					// Switch to pane focus mode and focus the pane
					m.focusMode = FocusPane
					m.input.Blur()
					m.panes[paneIndex].Focus()

					// Exit nav and scroll modes
					m.navMode = false
					m.scrollMode = false

					logDebug("[Update] Chord: Focused and linked pane %d", paneIndex)
				}
				return m, nil
			}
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
			// Update layout since input height may have changed
			m.updateLayout()
			logDebug("[Update] Input updated, cmd: %v", inputCmd != nil)
			cmds = append(cmds, inputCmd)
		} else if m.focusMode == FocusPane {
			// Forward printable keys to the embedded agent TUI (trust prompts, shortcuts)
			if m.focusedPane < len(m.agents) && m.agents[m.focusedPane] != nil {
				if len(msg.Runes) == 1 && msg.Type == tea.KeyRunes {
					r := msg.Runes[0]
					if r >= 32 && r < 127 {
						logDebug("[Update] Sending key %q to agent", string(r))
						_ = m.agents[m.focusedPane].SendRawInput([]byte(string(r)))
						return m, tea.Batch(cmds...)
					}
				}
			}
			// Pass remaining keys to pane (PageUp/PageDown, mouse, etc.)
			if m.focusedPane < len(m.panes) {
				var paneCmd tea.Cmd
				m.panes[m.focusedPane], paneCmd = m.panes[m.focusedPane].Update(msg)
				cmds = append(cmds, paneCmd)
			}
		}
		return m, tea.Batch(cmds...)

	case messages.CommandMsg:
		logDebug("[Update] CommandMsg received: %q", msg.Command)
		m.handleCommand(msg.Command)
		if m.shouldRefocusGlobalPromptAfter(msg.Command) {
			return m, m.focusGlobalPromptInput()
		}
		if m.showDiffViewer {
			m.input.SetMode(input.ModeCommandOnly)
		} else {
			m.input.SetMode(input.ModePrompt)
		}
		return m, nil

	case messages.PromptSubmitMsg:
		logDebug("[Update] PromptSubmitMsg received: %q", msg.Prompt)
		// In global prompt mode (FocusInput), broadcast to linked agents only
		if m.focusMode == FocusInput {
			logDebug("[Update] Broadcasting prompt to linked agents")
			for i, a := range m.agents {
				if a != nil && i < len(m.panes) {
					// Check if this pane is linked (manual override or default)
					var shouldSend bool
					if manualState, exists := m.manualLinkState[i]; exists {
						shouldSend = manualState
					} else {
						// Default: linked in FocusInput mode
						shouldSend = true
					}

					if shouldSend {
						logDebug("[Update] Sending to linked pane %d", i)
						m.sendPromptToPane(i, msg.Prompt)
					} else {
						logDebug("[Update] Skipping unlinked pane %d", i)
					}
				}
			}
		} else {
			// In pane focus mode, send to focused agent only
			if m.focusedPane < len(m.agents) && m.focusedPane < len(m.panes) {
				if m.agents[m.focusedPane] != nil {
					m.sendPromptToPane(m.focusedPane, msg.Prompt)
				} else {
					logDebug("[Update] No agent at focused pane %d", m.focusedPane)
					m.panes[m.focusedPane].AppendOutput("\n[No agent started. Use :start to begin]\n")
				}
			}
		}

	case messages.AgentReadyMsg:
		// Agent is now ready - flush any per-pane pending prompt
		logDebug("[Update] Agent ready message received for %s", msg.AgentName)
		for i, a := range m.agents {
			if a != nil && a.Name() == msg.AgentName {
				m.flushPendingPromptForPane(i)
				break
			}
		}

	case messages.AgentOutputMsg:
		// Find pane for this agent and append output
		for i, a := range m.agents {
			if a != nil && a.Name() == msg.AgentName {
				m.panes[i].AppendOutput(msg.Output)
				break
			}
		}

	case messages.AgentScreenRefreshMsg:
		// Find pane for this agent and replace content (for nested TUIs)
		for i, a := range m.agents {
			if a != nil && a.Name() == msg.AgentName {
				content := msg.Content
				if content == "" {
					if snap, ok := a.(agent.ScreenSnapshotter); ok {
						content = snap.ScreenSnapshot()
					}
				}
				if content != "" {
					scrollback := ""
					if sp, ok := a.(agent.ScrollbackProvider); ok {
						scrollback = sp.ScrollbackText()
					}
					m.panes[i].SetAgentScreenContent(content, scrollback)
				}
				m.syncPaneSignals(i, a)
				m.flushPendingPromptForPane(i)
				break
			}
		}

	case messages.AgentStatusChangedMsg:
		// Update pane status
		for i, a := range m.agents {
			if a != nil && a.Name() == msg.AgentName {
				m.panes[i].SetStatus(msg.Status)
				break
			}
		}
		// Update status bar agent count
		m.updateAgentCount()

	case messages.AgentFinishedMsg:
		// Agent finished
		for i, a := range m.agents {
			if a != nil && a.Name() == msg.AgentName {
				m.panes[i].SetStatus(messages.StatusCompleted)
				if i != m.focusedPane && m.isPaneLinked(i) {
					m.panes[i].SetAttentionBadge("done")
				}
				break
			}
		}
		m.updateAgentCount()
		m.updateAttentionSummary()

	case messages.AgentErrorMsg:
		// Show error in pane
		for i, a := range m.agents {
			if a != nil && a.Name() == msg.AgentName {
				m.panes[i].AppendOutput("\n[Error: " + msg.Error.Error() + "]\n")
				m.panes[i].SetStatus(messages.StatusError)
				if i != m.focusedPane && m.isPaneLinked(i) {
					m.panes[i].SetAttentionBadge("error")
				}
				break
			}
		}
		m.updateAttentionSummary()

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

	case messages.WorkspaceSyncCompletedMsg:
		// Workspace sync completed
		logDebug("[Update] Sync completed for workspace %s: %d files updated, %d conflicts",
			msg.WorkspaceID, len(msg.FilesUpdated), len(msg.ConflictFiles))

		// Find the pane for this workspace and update it
		for i := range m.workspaces {
			if m.workspaces[i] != nil && m.workspaces[i].ID == msg.WorkspaceID {
				if len(msg.FilesUpdated) > 0 {
					m.panes[i].AppendOutput(fmt.Sprintf("\n[Sync: Updated %d files]\n", len(msg.FilesUpdated)))
				}
				if len(msg.ConflictFiles) > 0 {
					m.panes[i].AppendOutput(fmt.Sprintf("\n[Sync: %d conflicts detected]\n", len(msg.ConflictFiles)))
					m.panes[i].AppendOutput("\n[Use :conflicts to view details]\n")
				}
				break
			}
		}

	case messages.WorkspaceConflictMsg:
		// Workspace conflict detected
		logDebug("[Update] Conflicts detected for workspace %s: %d files",
			msg.WorkspaceID, msg.ConflictCount)

		// Update status bar or pane footer to show conflict indicator
		// For now, just log it - UI updates can be added in Phase 2
		for i := range m.workspaces {
			if m.workspaces[i] != nil && m.workspaces[i].ID == msg.WorkspaceID {
				m.panes[i].AppendOutput(fmt.Sprintf("\n[⚠ %d conflicts detected]\n", msg.ConflictCount))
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

	// Panes in middle
	var panesView string
	if m.showDiffViewer {
		panesView = m.renderDiffViewerPane()
	} else if len(m.panes) > 0 {
		panesView = m.renderMultiPaneView()
	} else {
		panesView = m.renderWelcomeScreen()
	}

	rowWidth := lipgloss.Width(panesView)
	if rowWidth < 1 {
		rowWidth = styles.UsableWidth(m.width)
	}
	m.statusBar.SetWidth(rowWidth - 2)
	m.input.SetWidth(rowWidth)
	m.syncInputLinkStates()

	statusBar := m.statusBar.View()
	inputView := m.input.View()

	// Help text with focus indicator (context-dependent)
	var help string
	if m.confirmingQuit {
		help = lipgloss.NewStyle().
			Foreground(lipgloss.Color("#FF5555")).
			Bold(true).
			Render("[!] Press Ctrl+C again to quit, or Esc to cancel (10s timeout)")
	} else if m.chordMode {
		help = lipgloss.NewStyle().
			Foreground(styles.ColorFocusedPrompt).
			Bold(true).
			Render("[Chord] Press: 1-9=focus pane | m=maximize | l=toggle link pane | L=toggle link all | S=scroll mode | n=nav mode")
	} else if m.navMode {
		help = lipgloss.NewStyle().
			Foreground(lipgloss.Color("#4CAF50")).
			Bold(true).
			Render("[Nav] h/l=switch panes | Esc=exit")
	} else if m.scrollMode {
		help = lipgloss.NewStyle().
			Foreground(lipgloss.Color("#FFEB3B")).
			Bold(true).
			Render("g=top | G=bottom | j/k=line | h/l=page | Ctrl+B,S=exit")
	} else if m.focusMode == FocusInput {
		help = styles.HelpStyle.Render("?: help | Shift+Tab: agent mode | Tab: focus pane | Ctrl+B: chord | Ctrl+Left/Right: switch | Ctrl+C: quit")
	} else {
		help = styles.HelpStyle.Render("Tab: agent mode | Esc: input | ↑↓: scrollback | Wheel: scroll | Ctrl+B: chord | Ctrl+Left/Right: switch | Ctrl+C: interrupt")
	}

	// Combine vertically (help is plain text — no chrome band)
	mainView := lipgloss.JoinVertical(lipgloss.Left,
		statusBar,
		panesView,
		inputView,
		help,
	)

	// Add left margin to the entire UI for better spacing
	mainViewWithMargin := lipgloss.NewStyle().
		MarginLeft(styles.LayoutMarginLeft).
		Render(mainView)

	// Overlay help if shown
	if m.showHelp {
		return m.renderHelpOverlay(mainViewWithMargin)
	}

	return mainViewWithMargin
}

// renderMultiPaneView renders all panes side by side in horizontal split
func (m *Model) renderMultiPaneView() string {
	if len(m.panes) == 0 {
		return ""
	}

	// Calculate dimensions for each pane
	// Status bar: 1 line, Input: dynamic (1-10 lines), Help: 1 line
	statusBarHeight := 1
	inputHeight := m.input.Height() // Dynamic height based on content
	helpHeight := 1
	availableHeight := m.height - statusBarHeight - inputHeight - helpHeight
	if availableHeight < 10 {
		availableHeight = 10
	}

	// Calculate width per pane (accounting for left margin already applied)
	totalWidth := styles.UsableWidth(m.width)

	// Determine which panes to render based on view mode
	var panesToRender []int
	var numPanes int
	if m.viewMode == ViewMaximized && m.maximizedPane >= 0 && m.maximizedPane < len(m.panes) {
		// Only render the maximized pane
		panesToRender = []int{m.maximizedPane}
		numPanes = 1
	} else {
		// Render all panes
		panesToRender = make([]int, len(m.panes))
		for i := range m.panes {
			panesToRender[i] = i
		}
		numPanes = len(m.panes)
	}

	paneWidths := paneWidthsForSplit(totalWidth, numPanes)

	// Update pane sizes and render each
	renderedPanes := make([]string, 0, numPanes)
	for j, i := range panesToRender {
		paneWidth := paneWidths[j]
		if paneWidth < 30 {
			paneWidth = 30
		}

		// Set pane index for display
		m.panes[i].SetIndex(i)

		// Set size for this pane
		m.panes[i].SetSize(paneWidth, availableHeight)

		// Build pane info for all panes (for rendering indicators)
		allPanesInfo := make([]pane.PaneInfo, len(m.panes))
		for j := range m.panes {
			var isLinked bool
			if manualState, exists := m.manualLinkState[j]; exists {
				isLinked = manualState
			} else {
				isLinked = (m.focusMode == FocusInput)
			}
			allPanesInfo[j] = pane.PaneInfo{
				Index:  j,
				Active: (j == m.focusedPane),
				Linked: isLinked,
			}
		}
		m.panes[i].SetAllPanesInfo(allPanesInfo)

		// Set background agents if in maximized mode
		if m.viewMode == ViewMaximized && i == m.maximizedPane {
			// Collect names and indices of other agents
			backgroundAgents := make([]string, 0)
			backgroundIndices := make([]int, 0)
			for j := range m.panes {
				if j != i && m.agents[j] != nil {
					backgroundAgents = append(backgroundAgents, m.agents[j].Name())
					backgroundIndices = append(backgroundIndices, j)
				}
			}
			m.panes[i].SetBackgroundAgents(backgroundAgents, backgroundIndices)
		} else {
			m.panes[i].SetBackgroundAgents(nil, nil)
		}

		// Determine link state: check manual override first, then default behavior
		var shouldBeLinked bool
		if manualState, exists := m.manualLinkState[i]; exists {
			// Manual override exists
			shouldBeLinked = manualState
		} else {
			// Default behavior based on focus mode
			shouldBeLinked = (m.focusMode == FocusInput)
		}

		// Set focus and link state
		if m.focusMode == FocusPane && i == m.focusedPane {
			// Active pane: blue border (or yellow if scroll mode)
			m.panes[i].Focus()
			m.panes[i].SetScrollMode(m.scrollMode)
			// In pane mode, unlink unless manually overridden
			if manualState, exists := m.manualLinkState[i]; exists && manualState {
				m.panes[i].Link()
			} else {
				m.panes[i].Unlink()
			}
		} else {
			// Not the active pane
			m.panes[i].Blur()
			m.panes[i].SetScrollMode(false)
			if shouldBeLinked {
				// Linked: orange border
				m.panes[i].Link()
			} else {
				// Unlinked: grey border
				m.panes[i].Unlink()
			}
		}

		// Render the pane; overlap adjacent vertical borders in multi-pane layout
		view := m.panes[i].View()
		if numPanes > 1 && j < len(panesToRender)-1 {
			view = lipgloss.NewStyle().MarginRight(-1).Render(view)
		}
		renderedPanes = append(renderedPanes, view)
	}

	// Equalize heights so side-by-side join stays top-aligned in browser viewers.
	if len(renderedPanes) > 1 {
		maxLines := 0
		for _, view := range renderedPanes {
			if n := strings.Count(view, "\n") + 1; n > maxLines {
				maxLines = n
			}
		}
		for i, view := range renderedPanes {
			if pad := maxLines - (strings.Count(view, "\n") + 1); pad > 0 {
				renderedPanes[i] = view + strings.Repeat("\n", pad)
			}
		}
	}

	// Join panes horizontally
	return lipgloss.JoinHorizontal(lipgloss.Top, renderedPanes...)
}

// renderWelcomeScreen renders a welcome message when no panes exist
func (m *Model) renderWelcomeScreen() string {
	// Calculate dimensions
	statusBarHeight := 1
	inputHeight := m.input.Height() // Dynamic height based on content
	helpHeight := 1
	availableHeight := m.height - statusBarHeight - inputHeight - helpHeight
	if availableHeight < 10 {
		availableHeight = 10
	}

	width := styles.UsableWidth(m.width)

	// Welcome message
	welcomeStyle := lipgloss.NewStyle().
		Foreground(styles.ColorTextDim).
		Align(lipgloss.Center)

	titleStyle := lipgloss.NewStyle().
		Foreground(styles.ColorFocusedPane). // Use blue for title
		Bold(true).
		Align(lipgloss.Center)

	commandStyle := lipgloss.NewStyle().
		Foreground(lipgloss.Color("#50FA7B")).
		Bold(true)

	lines := []string{
		"",
		"",
		titleStyle.Render("hypermux - Multi-Agent Terminal"),
		"",
		welcomeStyle.Render("No agents running"),
		"",
		"",
		welcomeStyle.Render("First run:  :start  →  :trust  →  type a prompt"),
		"",
		welcomeStyle.Render(fmt.Sprintf("type  %s          to start an agent", commandStyle.Render(":start<Enter>"))),
		welcomeStyle.Render(fmt.Sprintf("type  %s   to start specific agent", commandStyle.Render(":start <agent>"))),
		"",
		welcomeStyle.Render(fmt.Sprintf("Available: %s", commandStyle.Render("claude, copilot, codex, cursor"))),
		"",
		"",
		welcomeStyle.Render(fmt.Sprintf("type  %s            for help", commandStyle.Render(":help<Enter>"))),
		welcomeStyle.Render(fmt.Sprintf("chords: %s then %s to link panes", commandStyle.Render("Ctrl+B"), commandStyle.Render("l"))),
		"",
	}

	content := strings.Join(lines, "\n")

	// Center content vertically
	contentLines := strings.Split(content, "\n")
	padding := (availableHeight - len(contentLines)) / 2
	if padding > 0 {
		for i := 0; i < padding; i++ {
			contentLines = append([]string{""}, contentLines...)
		}
	}
	paddedContent := strings.Join(contentLines, "\n")

	// Apply border style (matching pane rendering pattern)
	box := lipgloss.NewStyle().
		Border(lipgloss.RoundedBorder()).
		BorderForeground(styles.ColorTextDim).
		Width(width-2).
		Height(availableHeight-2).
		Padding(0, 1).
		Render(paddedContent)

	return box
}

// outputToCurrentPane safely outputs to the current pane if it exists
func (m *Model) outputToCurrentPane(text string) {
	if m.focusedPane < len(m.panes) {
		m.panes[m.focusedPane].AppendOutput(text)
	}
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
		m.outputToCurrentPane("\n[Unknown command: " + commandName + ". Use :help for available commands]\n")
		m.outputToCurrentPane("\n[Hint: Dev commands require DEV_MODE=1]\n")
		return
	}

	switch commandName {
	case "start", "init", "begin":
		// Start one or more agents with ephemeral workspaces
		// Can specify agent types: :start claude, :start copilot claude, etc.
		if m.program == nil {
			return
		}

		// Determine which agents to start (default to current selected agent if none specified)
		var agentTypesToStart []string
		if len(parts) > 1 {
			// Agent types specified in command
			agentTypesToStart = parts[1:]
		} else {
			// No agents specified, use current selected agent or default
			switch m.selectedAgent {
			case AgentTypeClaude:
				agentTypesToStart = []string{"claude"}
			case AgentTypeCopilot:
				agentTypesToStart = []string{"copilot"}
			case AgentTypeCodex:
				agentTypesToStart = []string{"codex"}
			case AgentTypeCursor:
				agentTypesToStart = []string{"cursor"}
			default:
				// Fallback to first available
				if m.availableAgents[AgentTypeClaude] {
					agentTypesToStart = []string{"claude"}
				} else if m.availableAgents[AgentTypeCopilot] {
					agentTypesToStart = []string{"copilot"}
				} else if m.availableAgents[AgentTypeCursor] {
					agentTypesToStart = []string{"cursor"}
				} else if m.availableAgents[AgentTypeCodex] {
					agentTypesToStart = []string{"codex"}
				} else {
					m.panes[m.focusedPane].AppendOutput("\n[No agents available]\n")
					return
				}
			}
		}

		// Start each agent in sequence, left to right
		startedPaneIndices := make([]int, 0, len(agentTypesToStart))
		for _, agentTypeName := range agentTypesToStart {
			agentTypeName = strings.ToLower(agentTypeName)

			var agentToStart agent.Agent
			var agentName string

			// Create agent based on type
			switch agentTypeName {
			case "claude":
				if m.availableAgents[AgentTypeClaude] {
					agentToStart = agent.NewClaudeAgent()
					agentName = "Claude Code"
				} else {
					m.panes[m.focusedPane].AppendOutput("\n[Claude Code not available, skipping]\n")
					continue
				}
			case "copilot":
				if m.availableAgents[AgentTypeCopilot] {
					agentToStart = agent.NewCopilotAgent()
					agentName = "GitHub Copilot CLI"
				} else {
					m.panes[m.focusedPane].AppendOutput("\n[GitHub Copilot CLI not available, skipping]\n")
					continue
				}
			case "codex":
				if m.availableAgents[AgentTypeCodex] {
					agentToStart = agent.NewCodexAgent()
					agentName = "OpenAI Codex"
				} else {
					m.panes[m.focusedPane].AppendOutput("\n[OpenAI Codex not available, skipping]\n")
					continue
				}
			case "cursor", "cursor-agent", "ca":
				if m.availableAgents[AgentTypeCursor] {
					agentToStart = agent.NewCursorAgent()
					agentName = "Cursor Agent"
				} else {
					m.panes[m.focusedPane].AppendOutput("\n[Cursor Agent not available, skipping]\n")
					continue
				}
			default:
				m.panes[m.focusedPane].AppendOutput(fmt.Sprintf("\n[Unknown agent: %s, skipping]\n", agentTypeName))
				continue
			}

			// Find an empty pane slot first, or create a new one
			var targetPaneIndex int
			foundEmptySlot := false

			for i := range m.agents {
				if m.agents[i] == nil {
					// Found an empty slot
					targetPaneIndex = i
					foundEmptySlot = true
					break
				}
			}

			if !foundEmptySlot {
				// No empty slots, create new pane
				newPane := pane.New(agentName)
				m.agents = append(m.agents, agentToStart)
				m.panes = append(m.panes, newPane)
				m.workspaces = append(m.workspaces, nil)
				m.watchers = append(m.watchers, nil)
				targetPaneIndex = len(m.panes) - 1
			} else {
				// Use the empty slot
				m.agents[targetPaneIndex] = agentToStart
				m.panes[targetPaneIndex] = pane.New(agentName)
			}

			// Create workspace (ephemeral or persistent based on config)
			workspaceType := "ephemeral"
			if m.config.WorkspaceMode == "persistent" {
				workspaceType = "persistent"
			}
			m.panes[targetPaneIndex].AppendOutput(fmt.Sprintf("\n[Creating %s workspace for %s...]\n", workspaceType, agentToStart.Name()))

			wsConfig := workspace.DefaultConfig()
			var ws *workspace.EphemeralWorkspace
			var err error
			if m.config.WorkspaceMode == "persistent" {
				ws, err = workspace.NewPersistentWorkspace(m.workingDir, agentToStart.Name(), wsConfig)
			} else {
				ws, err = workspace.NewEphemeralWorkspace(m.workingDir, agentToStart.Name(), wsConfig)
			}
			if err != nil {
				m.panes[targetPaneIndex].AppendOutput(fmt.Sprintf("\n[Error creating workspace: %v]\n", err))
				continue
			}

			// Store workspace reference
			m.workspaces[targetPaneIndex] = ws
			m.panes[targetPaneIndex].AppendOutput(fmt.Sprintf("\n[Workspace created: %s]\n", ws.WorkDir))

			// Register workspace with sync manager
			if m.syncManager != nil {
				m.syncManager.RegisterWorkspace(ws)
				logDebug("[HyperMux] Registered workspace %s with sync manager", ws.ID)
			}

			// Start file watcher
			watcher := workspace.NewWatcher(ws, m.program)
			m.watchers[targetPaneIndex] = watcher
			watcher.Start()
			m.panes[targetPaneIndex].AppendOutput("\n[File watcher started (500ms polling)]\n")

			// Update pane to show workspace is active
			m.panes[targetPaneIndex].SetWorkspaceStats(&messages.WorkspaceStats{
				FilesModified: 0,
				FilesAdded:    0,
				FilesDeleted:  0,
				LinesAdded:    0,
				LinesRemoved:  0,
			}, ws.ID)

			// Start the agent in the ephemeral workspace
			m.panes[targetPaneIndex].AppendOutput(fmt.Sprintf("\n[Starting %s in workspace...]\n", agentToStart.Name()))

			// Calculate terminal dimensions for this pane
			cols, rows := m.calculatePaneDimensions(targetPaneIndex)

			m.configureEphemeralTrust(agentToStart, m.config.WorkspaceMode != "persistent")

			err = agentToStart.Start(ws.WorkDir, m.program, cols, rows)
			if err != nil {
				m.panes[targetPaneIndex].AppendOutput(fmt.Sprintf("\n[ERROR] Failed to start %s:\n  %v\n", agentToStart.Name(), err))
				m.panes[targetPaneIndex].AppendOutput("\nTroubleshooting:\n")
				switch agentName {
				case "OpenAI Codex":
					m.panes[targetPaneIndex].AppendOutput("  - Ensure 'codex' CLI is installed and in PATH\n")
					m.panes[targetPaneIndex].AppendOutput("  - Run: which codex (should show path)\n")
					m.panes[targetPaneIndex].AppendOutput("  - Install: npm install -g @openai/codex\n")
				case "GitHub Copilot CLI":
					m.panes[targetPaneIndex].AppendOutput("  - Ensure 'copilot' CLI is installed and in PATH\n")
					m.panes[targetPaneIndex].AppendOutput("  - Run: which copilot (should show path)\n")
					m.panes[targetPaneIndex].AppendOutput("  - Install: brew install gh && gh copilot\n")
				case "Claude Code":
					m.panes[targetPaneIndex].AppendOutput("  - Ensure 'claude' CLI is installed and in PATH\n")
					m.panes[targetPaneIndex].AppendOutput("  - Run: which claude (should show path)\n")
					m.panes[targetPaneIndex].AppendOutput("  - Install from: https://claude.ai/download\n")
				case "Cursor Agent":
					m.panes[targetPaneIndex].AppendOutput("  - Ensure 'cursor-agent' or 'agent' CLI is installed and in PATH\n")
					m.panes[targetPaneIndex].AppendOutput("  - Run: which cursor-agent (should show path)\n")
					m.panes[targetPaneIndex].AppendOutput("  - Install from: https://cursor.com/docs/cli\n")
				}
				continue
			}

			logDebug("[HyperMux] Started agent pane %d (%s) with PTY size %dx%d", targetPaneIndex, agentName, cols, rows)
			startedPaneIndices = append(startedPaneIndices, targetPaneIndex)
		}

		// Link all panes started in this batch so universal prompts reach every new agent
		for _, idx := range startedPaneIndices {
			m.manualLinkState[idx] = true
		}

		// Focus the first started agent (left pane) for natural left-to-right interaction
		if len(startedPaneIndices) > 0 {
			m.focusedPane = startedPaneIndices[0]
		}

		// Ensure PTY dimensions match visible pane size (agents started before layout settle)
		if len(startedPaneIndices) > 0 {
			m.updateLayout()
			m.resizeAllAgents()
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
				// Unregister workspace from sync manager
				if m.syncManager != nil {
					m.syncManager.UnregisterWorkspace(m.workspaces[m.focusedPane].ID)
				}
				m.workspaces[m.focusedPane].Cleanup()
				m.workspaces[m.focusedPane] = nil
			}

			a.Stop()
			m.panes[m.focusedPane].AppendOutput(fmt.Sprintf("\n[Restarting %s with fresh workspace...]\n", a.Name()))

			// Create new workspace (ephemeral or persistent based on config)
			wsConfig := workspace.DefaultConfig()
			var ws *workspace.EphemeralWorkspace
			var err error
			if m.config.WorkspaceMode == "persistent" {
				ws, err = workspace.NewPersistentWorkspace(m.workingDir, a.Name(), wsConfig)
			} else {
				ws, err = workspace.NewEphemeralWorkspace(m.workingDir, a.Name(), wsConfig)
			}
			if err != nil {
				m.panes[m.focusedPane].AppendOutput(fmt.Sprintf("\n[Error creating workspace: %v]\n", err))
				return
			}

			m.workspaces[m.focusedPane] = ws

			// Register workspace with sync manager
			if m.syncManager != nil {
				m.syncManager.RegisterWorkspace(ws)
			}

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

			// Calculate terminal dimensions for this pane
			cols, rows := m.calculatePaneDimensions(m.focusedPane)

			m.configureEphemeralTrust(a, m.config.WorkspaceMode != "persistent")

			err = a.Start(ws.WorkDir, m.program, cols, rows)
			if err != nil {
				m.panes[m.focusedPane].AppendOutput(fmt.Sprintf("\n[Error: %v]\n", err))
			}
		}

	case "trust", "accept", "accept-trust":
		m.sessionAlwaysTrust = true
		for i, a := range m.agents {
			if a == nil {
				continue
			}
			ephemeral := i < len(m.workspaces) && m.workspaces[i] != nil
			m.configureEphemeralTrust(a, ephemeral)
		}
		m.trustAllAgents()

	case "tab":
		// Send Tab to agent PTY(s) — cycles manual/auto/plan in Copilot and similar agent TUIs
		if len(parts) > 1 && strings.EqualFold(parts[1], "all") {
			m.tabAllAgents()
		} else if len(parts) > 1 {
			idx, err := strconv.Atoi(parts[1])
			if err != nil || idx < 0 || idx >= len(m.agents) || m.agents[idx] == nil {
				m.outputToCurrentPane(fmt.Sprintf("\n[:tab] invalid pane index %q (use :tab, :tab all, or :tab <0-%d>]\n", parts[1], len(m.agents)-1))
			} else {
				m.tabAgentAt(idx)
			}
		} else {
			m.tabFocusedAgent()
		}

	case "help":
		// Show help for commands
		// Build agent availability info
		claudeStatus := "not installed"
		copilotStatus := "not installed"
		codexStatus := "not installed"
		cursorStatus := "not installed"
		if m.availableAgents[AgentTypeClaude] {
			claudeStatus = "available"
		}
		if m.availableAgents[AgentTypeCopilot] {
			copilotStatus = "available"
		}
		if m.availableAgents[AgentTypeCodex] {
			codexStatus = "available"
		}
		if m.availableAgents[AgentTypeCursor] {
			cursorStatus = "available"
		}

		currentAgent := "Claude Code"
		if m.selectedAgent == AgentTypeCopilot {
			currentAgent = "GitHub Copilot CLI"
		} else if m.selectedAgent == AgentTypeCodex {
			currentAgent = "OpenAI Codex"
		} else if m.selectedAgent == AgentTypeCursor {
			currentAgent = "Cursor Agent"
		}
		if m.testMode {
			currentAgent = "Mock Agent (Test Mode)"
		}

		devModeInfo := ""
		if m.devMode {
			devModeInfo = "\n\nDevelopment Commands:\n  startdev          - Quick start: create mock workspace and open diff viewer\n  devdiff, dev      - Same as startdev (alias)"
		}

		helpText := fmt.Sprintf(`
hypermux Commands (press : to enter command mode):
  start, init       - Start agent in ephemeral workspace
  stop, quit        - Stop agent and cleanup workspace
  restart           - Restart agent with fresh workspace
  agent <name>      - Switch agent (claude, copilot, codex, or cursor)
  default <name>    - Set default agent for next session
  help              - Show this help
  trust             - Accept folder-trust prompts (all panes; also enables session always-trust)
                      Ephemeral workspaces auto-accept trust by default (HYPERMUX_AUTO_TRUST=0 to disable)
                      hypermux is not a sandbox — trust only aids external CLI dialogs
  tab [n|all]       - Send Tab to agent (mode cycle); default=focused pane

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
  cursor            - Cursor Agent CLI (%s)

Current agent: %s
Default agent: %s

Tip: Press : to enter command mode, then type a command and press Enter.
     Press Esc to exit command mode without executing.
`, devModeInfo, claudeStatus, copilotStatus, codexStatus, cursorStatus, currentAgent, m.config.DefaultAgent)
		m.panes[m.focusedPane].AppendOutput(helpText)

	case "agent":
		// Switch agent type
		if len(parts) < 2 {
			m.panes[m.focusedPane].AppendOutput("\n[Usage: agent <claude|copilot|codex|cursor>]\n")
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
		case "cursor", "cursor-agent", "ca":
			if !m.availableAgents[AgentTypeCursor] {
				m.panes[m.focusedPane].AppendOutput("\n[Cursor Agent is not installed. Install cursor-agent from https://cursor.com/docs/cli]\n")
				return
			}
			newAgentType = AgentTypeCursor
			newAgent = agent.NewCursorAgent()
			paneName = "Cursor Agent"
		default:
			m.panes[m.focusedPane].AppendOutput(fmt.Sprintf("\n[Unknown agent: %s. Use 'claude', 'copilot', 'codex', or 'cursor']\n", agentName))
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
			m.panes[m.focusedPane].AppendOutput(fmt.Sprintf("\n[Current default agent: %s]\n[Usage: default <claude|copilot|codex|cursor>]\n", current))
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
		case "cursor", "cursor-agent", "ca":
			m.config.DefaultAgent = "cursor"
			err := saveConfig(m.config)
			if err != nil {
				m.panes[m.focusedPane].AppendOutput(fmt.Sprintf("\n[Error saving config: %v]\n", err))
			} else {
				m.panes[m.focusedPane].AppendOutput("\n[Default agent set to Cursor Agent]\n")
				logDebug("[Config] Default agent set to cursor")
			}
		default:
			m.panes[m.focusedPane].AppendOutput(fmt.Sprintf("\n[Unknown agent: %s. Use 'claude', 'copilot', 'codex', or 'cursor']\n", agentName))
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

	case "sync", "s":
		// Manually sync workspace(s) with source directory changes
		if m.syncManager == nil {
			m.panes[m.focusedPane].AppendOutput("\n[Error: Sync manager not initialized]\n")
			return
		}

		// Get current workspace
		if m.focusedPane >= len(m.workspaces) || m.workspaces[m.focusedPane] == nil {
			m.panes[m.focusedPane].AppendOutput("\n[No active workspace. Use :start to create one]\n")
			return
		}

		currentWs := m.workspaces[m.focusedPane]

		// Determine target workspaces
		var targetIDs []string
		if len(parts) > 1 {
			targetSpec := strings.ToLower(parts[1])
			if targetSpec == "all" {
				// Sync all workspaces
				for _, ws := range m.workspaces {
					if ws != nil && ws.ID != currentWs.ID {
						targetIDs = append(targetIDs, ws.ID)
					}
				}
			} else {
				// Parse comma-separated indices (e.g., "0,2")
				indices := strings.Split(targetSpec, ",")
				for _, idxStr := range indices {
					idx := -1
					fmt.Sscanf(strings.TrimSpace(idxStr), "%d", &idx)
					if idx >= 0 && idx < len(m.workspaces) && m.workspaces[idx] != nil {
						if m.workspaces[idx].ID != currentWs.ID {
							targetIDs = append(targetIDs, m.workspaces[idx].ID)
						}
					}
				}
			}
		} else {
			// No target specified: sync current workspace (useful for pulling source changes)
			targetIDs = []string{currentWs.ID}
		}

		if len(targetIDs) == 0 {
			m.panes[m.focusedPane].AppendOutput("\n[No target workspaces to sync]\n")
			return
		}

		// Get list of recently changed files in source
		// For MVP, we'll sync all files from current workspace that have been applied
		// In future, we can track source directory changes more precisely
		changes := currentWs.GetChangedFiles()
		if len(changes) == 0 {
			m.panes[m.focusedPane].AppendOutput("\n[No changes to sync]\n")
			return
		}

		changedFiles := make([]string, 0, len(changes))
		for _, change := range changes {
			changedFiles = append(changedFiles, change.RelPath)
		}

		m.panes[m.focusedPane].AppendOutput(fmt.Sprintf("\n[Syncing %d files to %d workspace(s)...]\n", len(changedFiles), len(targetIDs)))

		// Perform sync
		err := m.syncManager.SyncWorkspaces(currentWs.ID, changedFiles, targetIDs)
		if err != nil {
			m.panes[m.focusedPane].AppendOutput(fmt.Sprintf("\n[Sync error: %v]\n", err))
		} else {
			m.panes[m.focusedPane].AppendOutput("\n[Sync completed - check target workspaces for conflicts]\n")
		}

	case "conflicts":
		// Show conflict details for current workspace
		if m.focusedPane < len(m.workspaces) && m.workspaces[m.focusedPane] != nil {
			ws := m.workspaces[m.focusedPane]
			conflicts := ws.GetConflicts()
			if len(conflicts) == 0 {
				m.panes[m.focusedPane].AppendOutput("\n[No conflicts in this workspace]\n")
			} else {
				m.panes[m.focusedPane].AppendOutput(fmt.Sprintf("\n[Conflicts (%d files):]\n", len(conflicts)))
				for _, relPath := range conflicts {
					m.panes[m.focusedPane].AppendOutput(fmt.Sprintf("  - %s\n", relPath))
				}
				m.panes[m.focusedPane].AppendOutput("\n[Use :resolve <file> <action> to resolve]\n")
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
		Background(styles.ColorChrome).
		Width(styles.UsableWidth(m.width) - 2).
		Height(1)

	// Build the styled text
	hypermuxText := lipgloss.NewStyle().
		Bold(true).
		Foreground(styles.ColorAccent).
		Background(styles.ColorChrome).
		Render("hypermux")

	helpText := lipgloss.NewStyle().
		Foreground(styles.ColorFocusedPrompt).
		Background(styles.ColorChrome).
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
	// Status bar: 1 line, Input: dynamic (1-10 lines), Help: 1 line
	statusBarHeight := 1
	inputHeight := m.input.Height() // Dynamic height based on content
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
		Width(paneWidth - 2).
		Height(innerHeight).
		Render(mainContent)
}

// updateLayout recalculates component sizes based on window dimensions
func (m *Model) updateLayout() {
	chromeWidth := styles.UsableWidth(m.width)

	statusBarHeight := 1
	inputHeight := m.input.Height()
	helpHeight := 1
	paneHeight := m.height - statusBarHeight - inputHeight - helpHeight
	if paneHeight < 5 {
		paneHeight = 5
	}

	// Align chrome bands: status/help have padding only; prompt has border + padding.
	m.statusBar.SetWidth(chromeWidth - 2)
	m.input.SetWidth(chromeWidth)
	m.syncInputLinkStates()

	paneWidth := chromeWidth
	if paneWidth > 4 {
		paneWidth = chromeWidth - 2
	}

	for i := range m.panes {
		m.panes[i].SetSize(paneWidth, paneHeight)
	}
}

// syncInputLinkStates mirrors pane link state in the prompt bar indicator dots.
func (m *Model) syncInputLinkStates() {
	if len(m.panes) <= 1 {
		m.input.SetLinkStatus(nil)
		return
	}
	states := make([]bool, len(m.panes))
	for i := range m.panes {
		if manual, ok := m.manualLinkState[i]; ok {
			states[i] = manual
		} else {
			states[i] = m.focusMode == FocusInput
		}
	}
	m.input.SetLinkStatus(states)
}

// updateAgentCount updates the status bar with agent counts and pane info
func (m *Model) updateAgentCount() {
	active := 0
	for i := range m.panes {
		if m.panes[i].Status == messages.StatusProcessing {
			active++
		}
	}
	m.statusBar.SetAgentCount(active, len(m.agents))

	// Update pane information for status bar display
	paneNames := make([]string, len(m.panes))
	paneLinked := make([]bool, len(m.panes))
	for i := range m.panes {
		// Get agent name for this pane
		if m.agents[i] != nil {
			paneNames[i] = m.agents[i].Name()
		} else {
			paneNames[i] = "Empty"
		}

		// Determine if pane is linked (check manual override first)
		if manualState, exists := m.manualLinkState[i]; exists {
			paneLinked[i] = manualState
		} else {
			paneLinked[i] = (m.focusMode == FocusInput)
		}
	}

	viewMode := "normal"
	if m.viewMode == ViewMaximized {
		viewMode = "maximized"
	}

	m.statusBar.SetPaneInfo(m.focusedPane, paneNames, paneLinked, viewMode, m.maximizedPane)
	m.updateAttentionSummary()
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
		"CONTRIBUTING.md": `# Contributing to hypermux

Thank you for your interest in contributing to hypermux! This document provides guidelines and instructions for contributing.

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
		"README.md": `# hypermux

A terminal multiplexer for AI coding agents.

## Features

- Support for multiple AI agents (Claude Code, GitHub Copilot CLI, OpenAI Codex)
- Ephemeral workspaces for safe experimentation
- Interactive diff viewer for reviewing changes
- Session management

## Installation

` + "```bash" + `
go install github.com/newtosh/hypermux/cmd/hypermux@latest
` + "```" + `

## Usage

Start hypermux:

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

// paneIndexAtMouse returns the pane index under a terminal mouse coordinate.
func (m *Model) paneIndexAtMouse(x, y int) int {
	if len(m.panes) == 0 {
		return -1
	}

	statusBarHeight := 1
	inputHeight := m.input.Height()
	helpHeight := 1
	paneTop := statusBarHeight
	paneBottom := m.height - inputHeight - helpHeight
	if y < paneTop || y >= paneBottom {
		return -1
	}

	const leftMargin = 1
	adjX := x - leftMargin
	if adjX < 0 {
		return -1
	}

	totalWidth := m.width - leftMargin
	if m.viewMode == ViewMaximized && m.maximizedPane >= 0 && m.maximizedPane < len(m.panes) {
		return m.maximizedPane
	}

	numPanes := len(m.panes)
	if numPanes == 0 {
		return -1
	}

	paneWidth := totalWidth / numPanes
	if paneWidth < 30 {
		paneWidth = 30
	}

	idx := adjX / paneWidth
	if idx >= numPanes {
		idx = numPanes - 1
	}
	return idx
}

// joinedPaneRowWidth returns the outer cell width of a horizontal pane row.
// Each pane lipgloss box is splitWidth+2 (Width(split-2) + border/padding frame).
func (m *Model) joinedPaneRowWidth(numPanes int) int {
	chrome := styles.UsableWidth(m.width)
	if numPanes <= 0 {
		return chrome
	}
	widths := paneWidthsForSplit(chrome, numPanes)
	total := 0
	for _, w := range widths {
		if w < 30 {
			w = 30
		}
		total += w + 2
	}
	return total - (numPanes - 1)
}

// paneWidthsForSplit distributes totalWidth across numPanes as evenly as possible.
func paneWidthsForSplit(totalWidth, numPanes int) []int {
	if numPanes <= 0 {
		return []int{totalWidth}
	}
	base := totalWidth / numPanes
	extra := totalWidth % numPanes
	widths := make([]int, numPanes)
	for i := range widths {
		widths[i] = base
		if i < extra {
			widths[i]++
		}
	}
	return widths
}

// calculatePaneDimensions returns the terminal dimensions (cols, rows) for a specific pane
func (m *Model) calculatePaneDimensions(paneIndex int) (int, int) {
	// Calculate dimensions for each pane based on screen size
	statusBarHeight := 1
	inputHeight := m.input.Height()
	helpHeight := 1
	availableHeight := m.height - statusBarHeight - inputHeight - helpHeight
	if availableHeight < 10 {
		availableHeight = 10
	}

	totalWidth := styles.UsableWidth(m.width)

	// Determine number of visible panes based on view mode
	var numPanes int
	if m.viewMode == ViewMaximized && m.maximizedPane >= 0 {
		// In maximized mode, only one pane is visible at full width
		numPanes = 1
	} else {
		// Normal mode, all panes share the width
		numPanes = len(m.panes)
		if numPanes == 0 {
			numPanes = 1
		}
	}

	paneWidths := paneWidthsForSplit(totalWidth, numPanes)
	paneWidth := paneWidths[0]
	if paneIndex >= 0 && paneIndex < len(paneWidths) {
		paneWidth = paneWidths[paneIndex]
	}

	// Ensure minimum width
	if paneWidth < 30 {
		paneWidth = 30
	}

	// Account for borders/padding (4), pane header+separator (2), workspace footer (2)
	contentWidth := paneWidth - 4
	if contentWidth < 20 {
		contentWidth = 20
	}

	contentHeight := availableHeight - 8
	if contentHeight < 8 {
		contentHeight = 8
	}

	logDebug("[calculatePaneDimensions] Pane %d: %dx%d (cols x rows), total panes: %d, viewMode: %v",
		paneIndex, contentWidth, contentHeight, numPanes, m.viewMode)

	return contentWidth, contentHeight
}

// shouldRefocusGlobalPromptAfter reports whether a command should return keyboard focus
// to the global HyperMux prompt bar (not an agent pane).
func (m *Model) shouldRefocusGlobalPromptAfter(command string) bool {
	if m.showDiffViewer && m.diffViewer.IsActive() {
		return false
	}
	parts := strings.Fields(strings.TrimSpace(command))
	if len(parts) == 0 {
		return false
	}
	switch strings.ToLower(parts[0]) {
	case "start", "init", "begin", "trust", "accept", "accept-trust", "tab":
		return true
	default:
		return false
	}
}

// focusGlobalPromptInput moves focus from agent panes back to the linked global prompt input.
func (m *Model) focusGlobalPromptInput() tea.Cmd {
	m.focusMode = FocusInput
	if m.showDiffViewer {
		m.input.SetMode(input.ModeCommandOnly)
	} else {
		m.input.SetMode(input.ModePrompt)
	}
	m.input.Reset()
	for i := range m.panes {
		m.panes[i].Blur()
	}
	logDebug("[HyperMux] Focus returned to global prompt input")
	return m.input.Focus()
}

// trustAllAgents sends trust-accept input to every running agent PTY, retrying while trust UIs load.
func (m *Model) trustAllAgents() {
	go func() {
		for pass := 0; pass < 3; pass++ {
			if pass > 0 {
				time.Sleep(time.Duration(pass) * 800 * time.Millisecond)
			}
			for i, a := range m.agents {
				if a == nil {
					continue
				}
				if acceptor, ok := a.(agent.TrustPromptAcceptor); ok {
					acceptor.AcceptTrustPrompt()
					continue
				}
				if err := a.SendRawInput([]byte("\r")); err != nil {
					logDebug("[trustAllAgents] pane %d pass %d: %v", i, pass, err)
				}
			}
		}
	}()
}

func (m *Model) autoTrustEphemeralEnabled() bool {
	if v := os.Getenv("HYPERMUX_AUTO_TRUST"); v != "" {
		switch strings.ToLower(strings.TrimSpace(v)) {
		case "0", "false", "no", "off":
			return false
		case "1", "true", "yes", "on":
			return true
		}
	}
	if m.sessionAlwaysTrust {
		return true
	}
	if m.config.AutoTrustEphemeral != nil {
		return *m.config.AutoTrustEphemeral
	}
	return true
}

func (m *Model) isPaneLinked(i int) bool {
	if manualState, exists := m.manualLinkState[i]; exists {
		return manualState
	}
	return m.focusMode == FocusInput
}

func (m *Model) sendPromptToPane(i int, prompt string) {
	if i < 0 || i >= len(m.agents) || m.agents[i] == nil {
		return
	}
	a := m.agents[i]
	screen := agent.LiveScreen(a)
	if agent.BusyForPrompt(screen) {
		m.pendingPrompts[i] = prompt
		logDebug("[Update] Queued prompt for busy pane %d", i)
		return
	}
	err := a.SendInput(prompt)
	if err != nil {
		logDebug("[Update] SendInput to agent %d failed: %v", i, err)
		m.pendingPrompts[i] = prompt
		if i < len(m.panes) {
			m.panes[i].AppendOutput("\n[Agent not running. Use :start to begin]\n")
		}
		return
	}
	delete(m.pendingPrompts, i)
}

func (m *Model) flushPendingPromptForPane(i int) {
	prompt, ok := m.pendingPrompts[i]
	if !ok || prompt == "" || i >= len(m.agents) || m.agents[i] == nil {
		return
	}
	screen := agent.LiveScreen(m.agents[i])
	if agent.BusyForPrompt(screen) {
		return
	}
	delete(m.pendingPrompts, i)
	logDebug("[Update] Flushing pending prompt to pane %d", i)
	if err := m.agents[i].SendInput(prompt); err != nil {
		m.pendingPrompts[i] = prompt
		if i < len(m.panes) {
			m.panes[i].AppendOutput("\n[Error sending prompt: " + err.Error() + "]\n")
		}
	}
}

func (m *Model) syncPaneSignals(i int, a agent.Agent) {
	if i >= len(m.panes) || a == nil {
		return
	}
	screen := agent.LiveScreen(a)
	if hint := agent.ParseModeHint(screen); hint != "" {
		m.panes[i].SetModeHint(hint)
	}
	if i == m.focusedPane {
		return
	}
	if !m.isPaneLinked(i) {
		m.panes[i].SetAttentionBadge("")
		return
	}
	if agent.TrustPromptVisible(screen) {
		m.panes[i].SetAttentionBadge("trust")
		return
	}
	if m.panes[i].Status == messages.StatusError {
		m.panes[i].SetAttentionBadge("error")
	}
}

func (m *Model) updateAttentionSummary() {
	if m.focusMode != FocusInput {
		m.statusBar.SetAttentionNote("")
		return
	}
	for i := range m.panes {
		if i == m.focusedPane || !m.isPaneLinked(i) {
			continue
		}
		if m.panes[i].Status == messages.StatusError {
			m.statusBar.SetAttentionNote("Background pane needs attention")
			return
		}
		if a := m.agents[i]; a != nil && agent.TrustPromptVisible(agent.LiveScreen(a)) {
			m.statusBar.SetAttentionNote("Background pane needs trust")
			return
		}
	}
	m.statusBar.SetAttentionNote("")
}

func (m *Model) configureEphemeralTrust(a agent.Agent, ephemeral bool) {
	configurer, ok := a.(agent.EphemeralTrustConfigurer)
	if !ok {
		return
	}
	configurer.SetAutoTrustEphemeral(ephemeral && m.autoTrustEphemeralEnabled())
}

// tabFocusedAgent sends Tab to the focused pane's agent (mode cycle in Copilot etc.).
func (m *Model) tabFocusedAgent() {
	m.tabAgentAt(m.focusedPane)
}

// tabAllAgents sends Tab to every running agent PTY.
func (m *Model) tabAllAgents() {
	for i, a := range m.agents {
		if a != nil {
			m.tabAgentAt(i)
		}
	}
}

func (m *Model) tabAgentAt(idx int) {
	if idx < 0 || idx >= len(m.agents) || m.agents[idx] == nil {
		return
	}
	if err := m.agents[idx].SendRawInput([]byte("\t")); err != nil {
		logDebug("[tabAgentAt] pane %d: %v", idx, err)
	}
}

// resizeAllAgents notifies all running agents of terminal resize
func (m *Model) resizeAllAgents() {
	m.resizeMu.Lock()
	defer m.resizeMu.Unlock()

	for i, agent := range m.agents {
		if agent != nil {
			cols, rows := m.calculatePaneDimensions(i)
			err := agent.Resize(cols, rows)
			if err != nil {
				logDebug("[resizeAllAgents] Failed to resize agent %d: %v", i, err)
			}
		}
	}
}
