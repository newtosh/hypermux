package agent

import (
	"bytes"
	"fmt"
	"io"
	"log"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"time"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/creack/pty"
	"github.com/jonn/hypermux/internal/messages"
	"github.com/jonn/hypermux/pkg/vterm"
)

// enhancePathForNode adds nvm and common node installation paths to PATH
// This helps find npm-installed CLIs like codex, copilot, etc.
func enhancePathForNode() []string {
	env := os.Environ()
	pathVar := os.Getenv("PATH")

	// Collect additional paths to check
	additionalPaths := []string{}

	// Check for nvm installation
	if nvmDir := os.Getenv("NVM_DIR"); nvmDir != "" {
		// Add current nvm node version bin directory
		if currentNodePath := os.Getenv("NVM_BIN"); currentNodePath != "" {
			additionalPaths = append(additionalPaths, currentNodePath)
		}
		// Also try to find the default/current symlink
		defaultBin := filepath.Join(nvmDir, "versions", "node", "default", "bin")
		if _, err := os.Stat(defaultBin); err == nil {
			additionalPaths = append(additionalPaths, defaultBin)
		}
	} else {
		// Fallback: check common nvm location
		homeDir, err := os.UserHomeDir()
		if err == nil {
			nvmDefaultBin := filepath.Join(homeDir, ".nvm", "versions", "node", "default", "bin")
			if _, err := os.Stat(nvmDefaultBin); err == nil {
				additionalPaths = append(additionalPaths, nvmDefaultBin)
			}
		}
	}

	// Check for system-wide node installation
	commonPaths := []string{
		"/usr/local/bin",
		"/opt/homebrew/bin", // macOS Apple Silicon
		"/usr/bin",
	}
	for _, p := range commonPaths {
		if _, err := os.Stat(p); err == nil {
			additionalPaths = append(additionalPaths, p)
		}
	}

	// Prepend additional paths to PATH
	if len(additionalPaths) > 0 {
		newPath := strings.Join(additionalPaths, string(os.PathListSeparator)) + string(os.PathListSeparator) + pathVar
		// Update environment with new PATH
		for i, e := range env {
			if strings.HasPrefix(e, "PATH=") {
				env[i] = "PATH=" + newPath
				return env
			}
		}
		// PATH not found, append it
		env = append(env, "PATH="+newPath)
	}

	return env
}

// debug flag set by environment variable
var debugMode bool
var debugFile *os.File

func init() {
	debugMode = os.Getenv("DEBUG") != ""
	if debugMode {
		var err error
		debugFile, err = os.OpenFile("hypermux-agent-debug.log", os.O_CREATE|os.O_WRONLY|os.O_APPEND, 0644)
		if err != nil {
			fmt.Fprintf(os.Stderr, "Failed to open debug log: %v\n", err)
			debugMode = false
			return
		}
		log.SetOutput(debugFile)
		log.SetFlags(log.Ldate | log.Ltime | log.Lmicroseconds | log.Lshortfile)
	}
}

func logDebug(format string, args ...interface{}) {
	if debugMode {
		log.Printf(format, args...)
	}
}

// Agent interface defines what an agent can do
type Agent interface {
	Name() string
	Detect() (bool, error)
	Start(workDir string, program *tea.Program, cols, rows int) error
	SendInput(input string) error
	SendRawInput(input []byte) error // For sending raw bytes (like Ctrl+C)
	Resize(cols, rows int) error     // Resize the PTY
	Stop() error
}

// ClaudeAgent manages a Claude Code CLI instance
type ClaudeAgent struct {
	name           string
	cmd            *exec.Cmd
	pty            *os.File
	workDir        string
	program        *tea.Program
	running        bool
	vterm          *vterm.Emulator // Virtual terminal emulator
	lastContent    string          // Last screen content sent (for change detection)
	lastUpdateTime time.Time       // Last time we sent an update (for throttling)
	outputBuffer   string          // Cumulative output for readiness detection
	readinessSent  bool            // Track if we've sent readiness signal
}

// NewClaudeAgent creates a new Claude agent
func NewClaudeAgent() *ClaudeAgent {
	return &ClaudeAgent{
		name: "Claude Code",
	}
}

// Name returns the agent name
func (a *ClaudeAgent) Name() string {
	return a.name
}

// Detect checks if Claude Code is installed
func (a *ClaudeAgent) Detect() (bool, error) {
	_, err := exec.LookPath("claude")
	if err != nil {
		return false, nil
	}
	return true, nil
}

// Start launches the Claude Code CLI
func (a *ClaudeAgent) Start(workDir string, program *tea.Program, cols, rows int) error {
	if a.running {
		return fmt.Errorf("agent already running")
	}

	a.workDir = workDir
	a.program = program

	// Use provided dimensions, with sensible defaults
	if cols <= 0 {
		cols = 80
	}
	if rows <= 0 {
		rows = 24
	}

	// Create virtual terminal emulator with pane dimensions
	// Use larger height to capture scrollback
	if rows < 100 {
		rows = 200 // Preserve scrollback buffer
	}
	a.vterm = vterm.New(cols, rows)

	// Create command
	a.cmd = exec.Command("claude")
	a.cmd.Dir = workDir
	a.cmd.Env = enhancePathForNode()

	// Start with PTY
	ptmx, err := pty.Start(a.cmd)
	if err != nil {
		return fmt.Errorf("failed to start Claude CLI (command: 'claude' in %s): %w", workDir, err)
	}
	a.pty = ptmx

	// Set PTY window size to match VT emulator
	err = pty.Setsize(a.pty, &pty.Winsize{
		Rows: uint16(rows),
		Cols: uint16(cols),
	})
	if err != nil {
		logDebug("[Start] Warning: failed to set PTY size: %v", err)
	}
	logDebug("[Start] Set PTY size to %dx%d (cols x rows)", cols, rows)

	a.running = true
	logDebug("[Start] Agent started successfully")

	// Send started message in goroutine to avoid blocking Update()
	// IMPORTANT: Never call program.Send() synchronously from within Update()
	go func() {
		a.program.Send(messages.AgentStartedMsg{AgentName: a.name})
		a.program.Send(messages.AgentStatusChangedMsg{
			AgentName: a.name,
			Status:    messages.StatusProcessing,
		})
	}()

	// Start reading output in goroutine
	go a.readOutput()

	// Start periodic screen refresh ticker
	go a.periodicRefresh()

	return nil
}

// periodicRefresh periodically sends screen updates to ensure UI stays in sync
func (a *ClaudeAgent) periodicRefresh() {
	ticker := time.NewTicker(200 * time.Millisecond)
	defer ticker.Stop()

	for range ticker.C {
		if !a.running {
			return
		}

		// Get current screen content
		currentContent := a.vterm.GetContent()

		// Only send if content has changed
		if currentContent != a.lastContent {
			// Check throttling
			if time.Since(a.lastUpdateTime) >= 50*time.Millisecond {
				a.lastContent = currentContent
				a.lastUpdateTime = time.Now()

				a.program.Send(messages.AgentScreenRefreshMsg{
					AgentName: a.name,
					Content:   currentContent,
				})
			}
		}
	}
}

// readOutput continuously reads from the PTY and sends output messages
func (a *ClaudeAgent) readOutput() {
	buf := make([]byte, 4096)
	// Throttle updates: minimum 50ms between screen refreshes
	const minUpdateInterval = 50 * time.Millisecond

	for {
		n, err := a.pty.Read(buf)
		if err != nil {
			if err == io.EOF {
				a.running = false
				a.program.Send(messages.AgentFinishedMsg{
					AgentName: a.name,
					ExitCode:  0,
				})
				a.program.Send(messages.AgentStatusChangedMsg{
					AgentName: a.name,
					Status:    messages.StatusCompleted,
				})
				return
			}
			a.program.Send(messages.AgentErrorMsg{
				AgentName: a.name,
				Error:     err,
			})
			return
		}

		if n > 0 {
			// Write raw output to virtual terminal (preserves ANSI sequences)
			rawOutput := buf[:n]

			// Strip cursor visibility sequences to prevent cursor rendering
			// This removes: ESC[?25h (show cursor) and ESC[?25l (hide cursor)
			cleanedOutput := stripCursorSequences(rawOutput)

			err := a.vterm.Write(cleanedOutput)
			if err != nil {
				// Log error but continue
				continue
			}

			// For readiness detection, track cumulative raw output
			cleanForReadiness := stripBasicANSI(string(rawOutput))
			a.outputBuffer += cleanForReadiness

			// Throttle screen updates to reduce flicker from TUI animations
			now := time.Now()
			if now.Sub(a.lastUpdateTime) < minUpdateInterval {
				continue
			}

			// Get current screen content from VT emulator
			currentContent := a.vterm.GetContent()

			// Only send update if content actually changed
			if currentContent != a.lastContent {
				a.lastContent = currentContent
				a.lastUpdateTime = now

				logDebug("[readOutput] Screen refresh (%d chars)", len(currentContent))
				a.program.Send(messages.AgentScreenRefreshMsg{
					AgentName: a.name,
					Content:   currentContent,
				})
			}

			// Check if agent is ready (only once)
			if !a.readinessSent {
				if a.isReady() {
					logDebug("[Agent] Detected ready state, waiting briefly before signaling")
					a.readinessSent = true

					// Wait a moment for Claude Code to fully initialize its input handler
					go func() {
						time.Sleep(500 * time.Millisecond)
						logDebug("[Agent] Sending AgentReadyMsg after delay")
						a.program.Send(messages.AgentReadyMsg{
							AgentName: a.name,
						})
					}()
				}
			}
		}
	}
}

// stripBasicANSI removes basic ANSI sequences for readiness detection
// This is simpler than the full ansi.Clean() and sufficient for our needs
func stripBasicANSI(s string) string {
	// Remove CSI sequences (ESC [ ... letter)
	result := ""
	inEscape := false
	escapeSeq := ""

	for _, r := range s {
		if r == '\x1b' {
			inEscape = true
			escapeSeq = string(r)
			continue
		}

		if inEscape {
			escapeSeq += string(r)
			// Check if we've completed the escape sequence
			if (r >= 'A' && r <= 'Z') || (r >= 'a' && r <= 'z') {
				inEscape = false
				escapeSeq = ""
			}
			continue
		}

		result += string(r)
	}

	return result
}

// stripCursorSequences removes cursor visibility and positioning sequences
// This prevents the cursor block from being rendered in the agent pane
func stripCursorSequences(data []byte) []byte {
	result := make([]byte, 0, len(data))
	i := 0

	for i < len(data) {
		// Check for ESC sequences
		if i < len(data)-1 && data[i] == '\x1b' {
			// Check for cursor visibility: ESC[?25h (show) or ESC[?25l (hide)
			if i+5 < len(data) &&
				data[i+1] == '[' &&
				data[i+2] == '?' &&
				data[i+3] == '2' &&
				data[i+4] == '5' &&
				(data[i+5] == 'h' || data[i+5] == 'l') {
				// Skip this sequence
				i += 6
				continue
			}

			// Check for cursor style sequences: ESC[<n> q (where n is 0-6)
			if i+3 < len(data) &&
				data[i+1] == '[' &&
				data[i+2] >= '0' && data[i+2] <= '6' &&
				(i+3 >= len(data) || data[i+3] == ' ') {
				if i+4 < len(data) && data[i+4] == 'q' {
					// Skip cursor style sequence
					i += 5
					continue
				}
			}
		}

		// Keep this byte
		result = append(result, data[i])
		i++
	}

	return result
}

// SendInput sends input to the agent
func (a *ClaudeAgent) SendInput(input string) error {
	logDebug("[SendInput] Called with input: %q (len=%d)", input, len(input))

	// DEBUG: Log each byte in the input
	for i := 0; i < len(input); i++ {
		logDebug("[SendInput] Byte %d: 0x%02X (%q)", i, input[i], string(input[i]))
	}

	if !a.running || a.pty == nil {
		logDebug("[SendInput] ERROR: agent not running (running=%v, pty=%v)", a.running, a.pty != nil)
		return fmt.Errorf("agent not running")
	}

	// Send input character by character with small delays to simulate human typing
	// This is necessary because TUI apps like Claude Code use event-driven input
	// and may need time to process each character
	for i, char := range input {
		charBytes := []byte(string(char))
		logDebug("[SendInput] Writing char %d: %q (bytes: %v)", i, string(char), charBytes)
		n, err := a.pty.Write(charBytes)
		if err != nil {
			logDebug("[SendInput] ERROR writing char %d to PTY: %v", i, err)
			return fmt.Errorf("failed to send character %d: %w", i, err)
		}
		// Ensure the character was written
		if n != len(charBytes) {
			logDebug("[SendInput] WARNING: partial write for char %d (wrote %d of %d bytes)", i, n, len(charBytes))
		}
		// Increased delay between characters (10ms = 100 chars/sec)
		// This prevents input truncation when typing quickly
		time.Sleep(10 * time.Millisecond)
	}

	// Longer pause before sending Enter to ensure all chars are processed
	time.Sleep(50 * time.Millisecond)

	// Send carriage return (\r) instead of newline (\n)
	// TUIs typically expect \r for Enter key
	logDebug("[SendInput] Sending carriage return (Enter) - byte: 0x0D")
	_, err := a.pty.Write([]byte("\r"))
	if err != nil {
		logDebug("[SendInput] ERROR writing CR to PTY: %v", err)
		return fmt.Errorf("failed to send Enter: %w", err)
	}

	logDebug("[SendInput] Successfully sent %d characters + Enter to PTY", len(input))
	return nil
}

// SendRawInput sends raw bytes to the agent (for keyboard shortcuts like Ctrl+C)
func (a *ClaudeAgent) SendRawInput(input []byte) error {
	if !a.running || a.pty == nil {
		return fmt.Errorf("agent not running")
	}

	_, err := a.pty.Write(input)
	if err != nil {
		return fmt.Errorf("failed to send raw input: %w", err)
	}

	return nil
}

// isReady checks if the agent is ready based on cumulative output
func (a *ClaudeAgent) isReady() bool {
	// Look for Claude Code ready indicators in cumulative output
	output := a.outputBuffer

	// Check for common ready patterns
	hasDebugMode := strings.Contains(output, "Debug mode enabled")
	hasPrompt := strings.Contains(output, "@") && (strings.Contains(output, ":/") || strings.Contains(output, ":~"))
	hasLogging := strings.Contains(output, "Logging to:")

	// Agent is ready if we see debug mode AND (prompt OR logging complete)
	return hasDebugMode && (hasPrompt || hasLogging)
}

// Stop terminates the agent
func (a *ClaudeAgent) Stop() error {
	if !a.running {
		return nil
	}

	a.running = false

	if a.pty != nil {
		a.pty.Close()
	}

	if a.cmd != nil && a.cmd.Process != nil {
		a.cmd.Process.Kill()
	}

	return nil
}

// Resize changes the PTY window size dynamically
func (a *ClaudeAgent) Resize(cols, rows int) error {
	if !a.running || a.pty == nil {
		return fmt.Errorf("agent not running")
	}

	// Ensure sensible dimensions
	if cols <= 0 {
		cols = 80
	}
	if rows <= 0 {
		rows = 24
	}

	// Resize the PTY
	err := pty.Setsize(a.pty, &pty.Winsize{
		Rows: uint16(rows),
		Cols: uint16(cols),
	})
	if err != nil {
		logDebug("[Resize] Failed to resize PTY to %dx%d: %v", cols, rows, err)
		return fmt.Errorf("failed to resize PTY: %w", err)
	}

	// Resize the virtual terminal emulator
	if a.vterm != nil {
		a.vterm.Resize(cols, rows)
	}

	logDebug("[Resize] Successfully resized PTY and VT to %dx%d (cols x rows)", cols, rows)
	return nil
}

// CopilotAgent manages a GitHub Copilot CLI instance
type CopilotAgent struct {
	name           string
	cmd            *exec.Cmd
	pty            *os.File
	workDir        string
	program        *tea.Program
	running        bool
	vterm          *vterm.Emulator // Virtual terminal emulator
	lastContent    string          // Last screen content sent (for change detection)
	lastUpdateTime time.Time       // Last time we sent an update (for throttling)
	outputBuffer   string          // Cumulative output for readiness detection
	readinessSent  bool            // Track if we've sent readiness signal
}

// NewCopilotAgent creates a new GitHub Copilot CLI agent
func NewCopilotAgent() *CopilotAgent {
	return &CopilotAgent{
		name: "GitHub Copilot CLI",
	}
}

// Name returns the agent name
func (a *CopilotAgent) Name() string {
	return a.name
}

// Detect checks if GitHub Copilot CLI is installed
func (a *CopilotAgent) Detect() (bool, error) {
	_, err := exec.LookPath("copilot")
	if err != nil {
		return false, nil
	}
	return true, nil
}

// Start launches the GitHub Copilot CLI
func (a *CopilotAgent) Start(workDir string, program *tea.Program, cols, rows int) error {
	if a.running {
		return fmt.Errorf("agent already running")
	}

	a.workDir = workDir
	a.program = program

	// Use provided dimensions, with sensible defaults
	if cols <= 0 {
		cols = 80
	}
	if rows <= 0 {
		rows = 24
	}

	// Create virtual terminal emulator with pane dimensions
	// Use larger height to capture scrollback
	if rows < 100 {
		rows = 200 // Preserve scrollback buffer
	}
	a.vterm = vterm.New(cols, rows)

	// Create command
	a.cmd = exec.Command("copilot")
	a.cmd.Dir = workDir
	// Copilot needs a real TERM value to run in interactive mode
	// Unlike Codex, it checks for interactive terminal, so we use xterm
	env := enhancePathForNode()
	hasTerm := false
	for i, e := range env {
		if strings.HasPrefix(e, "TERM=") {
			env[i] = "TERM=xterm-256color"
			hasTerm = true
			break
		}
	}
	if !hasTerm {
		env = append(env, "TERM=xterm-256color")
	}
	a.cmd.Env = env

	// Start with PTY
	ptmx, err := pty.Start(a.cmd)
	if err != nil {
		return fmt.Errorf("failed to start Copilot CLI (command: 'copilot' in %s): %w", workDir, err)
	}
	a.pty = ptmx

	// Set PTY window size to match VT emulator
	err = pty.Setsize(a.pty, &pty.Winsize{
		Rows: uint16(rows),
		Cols: uint16(cols),
	})
	if err != nil {
		logDebug("[CopilotAgent Start] Warning: failed to set PTY size: %v", err)
	}
	logDebug("[CopilotAgent Start] Set PTY size to %dx%d (cols x rows)", cols, rows)

	a.running = true
	logDebug("[CopilotAgent Start] Agent started successfully")

	// Send started message in goroutine to avoid blocking Update()
	go func() {
		a.program.Send(messages.AgentStartedMsg{AgentName: a.name})
		a.program.Send(messages.AgentStatusChangedMsg{
			AgentName: a.name,
			Status:    messages.StatusProcessing,
		})
	}()

	// Start reading output in goroutine
	go a.readOutput()

	// Start periodic screen refresh ticker
	go a.periodicRefresh()

	return nil
}

// periodicRefresh periodically sends screen updates to ensure UI stays in sync
func (a *CopilotAgent) periodicRefresh() {
	ticker := time.NewTicker(200 * time.Millisecond)
	defer ticker.Stop()

	for range ticker.C {
		if !a.running {
			return
		}

		// Get current screen content
		currentContent := a.vterm.GetContent()

		// Only send if content has changed
		if currentContent != a.lastContent {
			// Check throttling
			if time.Since(a.lastUpdateTime) >= 50*time.Millisecond {
				a.lastContent = currentContent
				a.lastUpdateTime = time.Now()

				a.program.Send(messages.AgentScreenRefreshMsg{
					AgentName: a.name,
					Content:   currentContent,
				})
			}
		}
	}
}

// readOutput continuously reads from the PTY and sends output messages
func (a *CopilotAgent) readOutput() {
	buf := make([]byte, 4096)
	// Throttle updates: minimum 50ms between screen refreshes
	const minUpdateInterval = 50 * time.Millisecond

	for {
		n, err := a.pty.Read(buf)
		if err != nil {
			if err == io.EOF {
				a.running = false
				a.program.Send(messages.AgentFinishedMsg{
					AgentName: a.name,
					ExitCode:  0,
				})
				a.program.Send(messages.AgentStatusChangedMsg{
					AgentName: a.name,
					Status:    messages.StatusCompleted,
				})
				return
			}
			a.program.Send(messages.AgentErrorMsg{
				AgentName: a.name,
				Error:     err,
			})
			return
		}

		if n > 0 {
			// Write raw output to virtual terminal (preserves ANSI sequences)
			rawOutput := buf[:n]

			// Strip cursor visibility sequences to prevent cursor rendering
			// This removes: ESC[?25h (show cursor) and ESC[?25l (hide cursor)
			cleanedOutput := stripCursorSequences(rawOutput)

			err := a.vterm.Write(cleanedOutput)
			if err != nil {
				// Log error but continue
				continue
			}

			// For readiness detection, track cumulative raw output
			cleanForReadiness := stripBasicANSI(string(rawOutput))
			a.outputBuffer += cleanForReadiness

			// Throttle screen updates to reduce flicker from TUI animations
			now := time.Now()
			if now.Sub(a.lastUpdateTime) < minUpdateInterval {
				continue
			}

			// Get current screen content from VT emulator
			currentContent := a.vterm.GetContent()

			// Only send update if content actually changed
			if currentContent != a.lastContent {
				a.lastContent = currentContent
				a.lastUpdateTime = now

				logDebug("[CopilotAgent readOutput] Screen refresh (%d chars)", len(currentContent))
				a.program.Send(messages.AgentScreenRefreshMsg{
					AgentName: a.name,
					Content:   currentContent,
				})
			}

			// Check if agent is ready (only once)
			if !a.readinessSent {
				if a.isReady() {
					logDebug("[CopilotAgent] Detected ready state, waiting briefly before signaling")
					a.readinessSent = true

					// Wait a moment for Copilot CLI to fully initialize its input handler
					go func() {
						time.Sleep(500 * time.Millisecond)
						logDebug("[CopilotAgent] Sending AgentReadyMsg after delay")
						a.program.Send(messages.AgentReadyMsg{
							AgentName: a.name,
						})
					}()
				}
			}
		}
	}
}

// SendInput sends input to the agent
func (a *CopilotAgent) SendInput(input string) error {
	logDebug("[CopilotAgent SendInput] Called with input: %q (len=%d)", input, len(input))

	if !a.running || a.pty == nil {
		logDebug("[CopilotAgent SendInput] ERROR: agent not running (running=%v, pty=%v)", a.running, a.pty != nil)
		return fmt.Errorf("agent not running")
	}

	// Capture current output state before sending
	outputBefore := a.vterm.GetContent()

	// Send the entire input at once followed by CR
	// Character-by-character sending was causing issues with multi-word prompts
	inputBytes := []byte(input)
	logDebug("[CopilotAgent SendInput] Writing input: %q (%d bytes)", input, len(inputBytes))

	n, err := a.pty.Write(inputBytes)
	if err != nil {
		logDebug("[CopilotAgent SendInput] ERROR writing input to PTY: %v", err)
		return fmt.Errorf("failed to send input: %w", err)
	}
	if n != len(inputBytes) {
		logDebug("[CopilotAgent SendInput] WARNING: partial write (wrote %d of %d bytes)", n, len(inputBytes))
	}

	// Brief pause before sending Enter
	time.Sleep(50 * time.Millisecond)

	// Send carriage return (\r) for Enter key
	logDebug("[CopilotAgent SendInput] Sending carriage return (Enter) - byte: 0x0D")
	_, err = a.pty.Write([]byte("\r"))
	if err != nil {
		logDebug("[CopilotAgent SendInput] ERROR writing CR to PTY: %v", err)
		return fmt.Errorf("failed to send Enter: %w", err)
	}

	// Verify the prompt was submitted by checking for output changes
	// If no change detected, retry sending CR
	maxRetries := 2
	for retry := 0; retry < maxRetries; retry++ {
		time.Sleep(300 * time.Millisecond)
		outputAfter := a.vterm.GetContent()

		// Check if output changed significantly (prompt was processed)
		if outputAfter != outputBefore && len(outputAfter) > len(outputBefore) {
			logDebug("[CopilotAgent SendInput] Prompt submitted successfully (output changed)")
			return nil
		}

		// No change detected, retry sending Enter
		logDebug("[CopilotAgent SendInput] No output change detected, retry %d/%d", retry+1, maxRetries)
		_, err = a.pty.Write([]byte("\r"))
		if err != nil {
			logDebug("[CopilotAgent SendInput] ERROR writing retry CR to PTY: %v", err)
			return fmt.Errorf("failed to retry Enter: %w", err)
		}
	}

	logDebug("[CopilotAgent SendInput] Completed after retries")
	return nil
}

// SendRawInput sends raw bytes to the agent (for keyboard shortcuts like Ctrl+C)
func (a *CopilotAgent) SendRawInput(input []byte) error {
	if !a.running || a.pty == nil {
		return fmt.Errorf("agent not running")
	}

	_, err := a.pty.Write(input)
	if err != nil {
		return fmt.Errorf("failed to send raw input: %w", err)
	}

	return nil
}

// isReady checks if the agent is ready based on cumulative output
func (a *CopilotAgent) isReady() bool {
	// Look for Copilot CLI ready indicators in cumulative output
	output := a.outputBuffer

	// Check for common ready patterns in Copilot CLI
	// Copilot CLI typically shows a prompt or welcome message when ready
	hasWelcome := strings.Contains(output, "Copilot") || strings.Contains(output, "copilot")
	hasPrompt := strings.Contains(output, ">") || strings.Contains(output, "❯")
	hasLogin := strings.Contains(output, "/login") || strings.Contains(output, "logged in")

	// Agent is ready if we see copilot reference AND a prompt indicator
	return hasWelcome && (hasPrompt || hasLogin)
}

// Stop terminates the agent
func (a *CopilotAgent) Stop() error {
	if !a.running {
		return nil
	}

	a.running = false

	if a.pty != nil {
		a.pty.Close()
	}

	if a.cmd != nil && a.cmd.Process != nil {
		a.cmd.Process.Kill()
	}

	return nil
}

// Resize changes the PTY window size dynamically
func (a *CopilotAgent) Resize(cols, rows int) error {
	if !a.running || a.pty == nil {
		return fmt.Errorf("agent not running")
	}

	// Ensure sensible dimensions
	if cols <= 0 {
		cols = 80
	}
	if rows <= 0 {
		rows = 24
	}

	// Resize the PTY
	err := pty.Setsize(a.pty, &pty.Winsize{
		Rows: uint16(rows),
		Cols: uint16(cols),
	})
	if err != nil {
		logDebug("[CopilotAgent Resize] Failed to resize PTY to %dx%d: %v", cols, rows, err)
		return fmt.Errorf("failed to resize PTY: %w", err)
	}

	// Resize the virtual terminal emulator
	if a.vterm != nil {
		a.vterm.Resize(cols, rows)
	}

	logDebug("[CopilotAgent Resize] Successfully resized PTY and VT to %dx%d (cols x rows)", cols, rows)
	return nil
}

// CodexAgent manages an OpenAI Codex CLI instance
type CodexAgent struct {
	name           string
	cmd            *exec.Cmd
	pty            *os.File
	workDir        string
	program        *tea.Program
	running        bool
	vterm          *vterm.Emulator // Virtual terminal emulator
	lastContent    string          // Last screen content sent (for change detection)
	lastUpdateTime time.Time       // Last time we sent an update (for throttling)
	outputBuffer   string          // Cumulative output for readiness detection
	readinessSent  bool            // Track if we've sent readiness signal
}

// NewCodexAgent creates a new OpenAI Codex CLI agent
func NewCodexAgent() *CodexAgent {
	return &CodexAgent{
		name: "OpenAI Codex",
	}
}

// Name returns the agent name
func (a *CodexAgent) Name() string {
	return a.name
}

// Detect checks if OpenAI Codex CLI is installed
func (a *CodexAgent) Detect() (bool, error) {
	_, err := exec.LookPath("codex")
	if err != nil {
		return false, nil
	}
	return true, nil
}

// Start launches the OpenAI Codex CLI
func (a *CodexAgent) Start(workDir string, program *tea.Program, cols, rows int) error {
	if a.running {
		return fmt.Errorf("agent already running")
	}

	a.workDir = workDir
	a.program = program

	// Use provided dimensions, with sensible defaults
	if cols <= 0 {
		cols = 80
	}
	if rows <= 0 {
		rows = 24
	}

	// Create virtual terminal emulator with pane dimensions
	// Use larger height to capture scrollback
	if rows < 100 {
		rows = 200 // Preserve scrollback buffer
	}
	a.vterm = vterm.New(cols, rows)

	// Create command
	a.cmd = exec.Command("codex")
	a.cmd.Dir = workDir
	env := enhancePathForNode()
	// Set TERM=dumb to avoid terminal cursor position errors
	hasTerm := false
	for i, e := range env {
		if strings.HasPrefix(e, "TERM=") {
			env[i] = "TERM=dumb"
			hasTerm = true
			break
		}
	}
	if !hasTerm {
		env = append(env, "TERM=dumb")
	}
	a.cmd.Env = env

	// Start with PTY
	ptmx, err := pty.Start(a.cmd)
	if err != nil {
		return fmt.Errorf("failed to start Codex CLI (command: 'codex' in %s): %w", workDir, err)
	}
	a.pty = ptmx

	// Set PTY window size to match VT emulator
	err = pty.Setsize(a.pty, &pty.Winsize{
		Rows: uint16(rows),
		Cols: uint16(cols),
	})
	if err != nil {
		logDebug("[CodexAgent Start] Warning: failed to set PTY size: %v", err)
	}
	logDebug("[CodexAgent Start] Set PTY size to %dx%d (cols x rows)", cols, rows)

	a.running = true
	logDebug("[CodexAgent Start] Agent started successfully")

	// Send started message in goroutine to avoid blocking Update()
	go func() {
		a.program.Send(messages.AgentStartedMsg{AgentName: a.name})
		a.program.Send(messages.AgentStatusChangedMsg{
			AgentName: a.name,
			Status:    messages.StatusProcessing,
		})
	}()

	// Start reading output in goroutine
	go a.readOutput()

	// Start periodic screen refresh ticker
	go a.periodicRefresh()

	return nil
}

// periodicRefresh periodically sends screen updates to ensure UI stays in sync
func (a *CodexAgent) periodicRefresh() {
	ticker := time.NewTicker(200 * time.Millisecond)
	defer ticker.Stop()

	for range ticker.C {
		if !a.running {
			return
		}

		// Get current screen content
		currentContent := a.vterm.GetContent()

		// Only send if content has changed
		if currentContent != a.lastContent {
			// Check throttling
			if time.Since(a.lastUpdateTime) >= 50*time.Millisecond {
				a.lastContent = currentContent
				a.lastUpdateTime = time.Now()

				a.program.Send(messages.AgentScreenRefreshMsg{
					AgentName: a.name,
					Content:   currentContent,
				})
			}
		}
	}
}

// readOutput continuously reads from the PTY and sends output messages
func (a *CodexAgent) readOutput() {
	buf := make([]byte, 4096)
	// Throttle updates: minimum 50ms between screen refreshes
	const minUpdateInterval = 50 * time.Millisecond

	for {
		n, err := a.pty.Read(buf)
		if err != nil {
			if err == io.EOF {
				a.running = false

				// Try to get actual exit code from process
				exitCode := 0
				if a.cmd.ProcessState != nil {
					exitCode = a.cmd.ProcessState.ExitCode()
					logDebug("[CodexAgent] Process exited with code: %d", exitCode)
				}

				// Get final output from buffer
				finalOutput := a.vterm.GetContent()
				logDebug("[CodexAgent] Final output (%d chars): %s", len(finalOutput), finalOutput)

				if exitCode != 0 {
					// Include the actual error output in the error message
					errorMsg := fmt.Sprintf("process exited with code %d", exitCode)
					if finalOutput != "" {
						// Get last 500 chars of output to show relevant error context
						maxLen := 500
						if len(finalOutput) > maxLen {
							errorMsg = fmt.Sprintf("%s\n\nLast output:\n%s", errorMsg, finalOutput[len(finalOutput)-maxLen:])
						} else {
							errorMsg = fmt.Sprintf("%s\n\nOutput:\n%s", errorMsg, finalOutput)
						}
					}
					a.program.Send(messages.AgentErrorMsg{
						AgentName: a.name,
						Error:     fmt.Errorf("%s", errorMsg),
					})
					// Don't send completed status when there's an error
					// AgentErrorMsg already sets StatusError
				} else {
					// Only send completed status on successful exit
					a.program.Send(messages.AgentStatusChangedMsg{
						AgentName: a.name,
						Status:    messages.StatusCompleted,
					})
				}

				a.program.Send(messages.AgentFinishedMsg{
					AgentName: a.name,
					ExitCode:  exitCode,
				})
				return
			}
			logDebug("[CodexAgent] Read error: %v", err)
			a.program.Send(messages.AgentErrorMsg{
				AgentName: a.name,
				Error:     err,
			})
			return
		}

		if n > 0 {
			// Write raw output to virtual terminal (preserves ANSI sequences)
			rawOutput := buf[:n]

			// Log raw output for debugging
			logLen := n
			if logLen > 200 {
				logLen = 200
			}
			logDebug("[CodexAgent] Raw output (%d bytes): %q", n, string(rawOutput[:logLen]))

			// Check for cursor position query and respond
			// When codex sends ESC[6n to query cursor position, respond with ESC[1;1R (row 1, col 1)
			if bytes.Contains(rawOutput, []byte("\x1b[6n")) {
				logDebug("[CodexAgent] Detected cursor position query, sending response")
				// Respond with cursor at row 1, column 1
				_, err := a.pty.Write([]byte("\x1b[1;1R"))
				if err != nil {
					logDebug("[CodexAgent] Error writing cursor position response: %v", err)
				}
			}

			// Strip cursor visibility sequences to prevent cursor rendering
			// This removes: ESC[?25h (show cursor) and ESC[?25l (hide cursor)
			cleanedOutput := stripCursorSequences(rawOutput)

			err := a.vterm.Write(cleanedOutput)
			if err != nil {
				// Log error but continue
				continue
			}

			// For readiness detection, track cumulative raw output
			cleanForReadiness := stripBasicANSI(string(rawOutput))
			a.outputBuffer += cleanForReadiness

			// Throttle screen updates to reduce flicker from TUI animations
			now := time.Now()
			if now.Sub(a.lastUpdateTime) < minUpdateInterval {
				continue
			}

			// Get current screen content from VT emulator
			currentContent := a.vterm.GetContent()

			// Only send update if content actually changed
			if currentContent != a.lastContent {
				a.lastContent = currentContent
				a.lastUpdateTime = now

				logDebug("[CodexAgent readOutput] Screen refresh (%d chars)", len(currentContent))
				a.program.Send(messages.AgentScreenRefreshMsg{
					AgentName: a.name,
					Content:   currentContent,
				})
			}

			// Check if agent is ready (only once)
			if !a.readinessSent {
				if a.isReady() {
					logDebug("[CodexAgent] Detected ready state, waiting briefly before signaling")
					a.readinessSent = true

					// Wait a moment for Codex CLI to fully initialize its input handler
					go func() {
						time.Sleep(500 * time.Millisecond)
						logDebug("[CodexAgent] Sending AgentReadyMsg after delay")
						a.program.Send(messages.AgentReadyMsg{
							AgentName: a.name,
						})
					}()
				}
			}
		}
	}
}

// SendInput sends input to the agent
func (a *CodexAgent) SendInput(input string) error {
	logDebug("[CodexAgent SendInput] Called with input: %q (len=%d)", input, len(input))

	// DEBUG: Log each byte in the input
	for i := 0; i < len(input); i++ {
		logDebug("[CodexAgent SendInput] Byte %d: 0x%02X (%q)", i, input[i], string(input[i]))
	}

	if !a.running || a.pty == nil {
		logDebug("[CodexAgent SendInput] ERROR: agent not running (running=%v, pty=%v)", a.running, a.pty != nil)
		return fmt.Errorf("agent not running")
	}

	// Send input character by character with small delays to simulate human typing
	// This is necessary because TUI apps use event-driven input
	for i, char := range input {
		charBytes := []byte(string(char))
		logDebug("[CodexAgent SendInput] Writing char %d: %q (bytes: %v)", i, string(char), charBytes)
		n, err := a.pty.Write(charBytes)
		if err != nil {
			logDebug("[CodexAgent SendInput] ERROR writing char %d to PTY: %v", i, err)
			return fmt.Errorf("failed to send character %d: %w", i, err)
		}
		if n != len(charBytes) {
			logDebug("[CodexAgent SendInput] WARNING: partial write for char %d (wrote %d of %d bytes)", i, n, len(charBytes))
		}
		// Small delay between characters (10ms = 100 chars/sec)
		time.Sleep(10 * time.Millisecond)
	}

	// Longer pause before sending Enter to ensure all chars are processed
	time.Sleep(50 * time.Millisecond)

	// Send carriage return (\r) instead of newline (\n)
	logDebug("[CodexAgent SendInput] Sending carriage return (Enter) - byte: 0x0D")
	_, err := a.pty.Write([]byte("\r"))
	if err != nil {
		logDebug("[CodexAgent SendInput] ERROR writing CR to PTY: %v", err)
		return fmt.Errorf("failed to send Enter: %w", err)
	}

	logDebug("[CodexAgent SendInput] Successfully sent %d characters + Enter to PTY", len(input))
	return nil
}

// SendRawInput sends raw bytes to the agent (for keyboard shortcuts like Ctrl+C)
func (a *CodexAgent) SendRawInput(input []byte) error {
	if !a.running || a.pty == nil {
		return fmt.Errorf("agent not running")
	}

	_, err := a.pty.Write(input)
	if err != nil {
		return fmt.Errorf("failed to send raw input: %w", err)
	}

	return nil
}

// isReady checks if the agent is ready based on cumulative output
func (a *CodexAgent) isReady() bool {
	// Look for Codex CLI ready indicators in cumulative output
	output := a.outputBuffer

	// Check for common ready patterns in Codex CLI
	// Codex CLI shows prompts and welcome messages when ready
	hasCodex := strings.Contains(output, "Codex") || strings.Contains(output, "codex")
	hasPrompt := strings.Contains(output, ">") || strings.Contains(output, "❯") || strings.Contains(output, "?")
	hasWelcome := strings.Contains(output, "Welcome") || strings.Contains(output, "ready")

	// Agent is ready if we see codex reference AND a prompt indicator
	return hasCodex && (hasPrompt || hasWelcome)
}

// Stop terminates the agent
func (a *CodexAgent) Stop() error {
	if !a.running {
		return nil
	}

	a.running = false

	if a.pty != nil {
		a.pty.Close()
	}

	if a.cmd != nil && a.cmd.Process != nil {
		a.cmd.Process.Kill()
	}

	return nil
}

// Resize changes the PTY window size dynamically
func (a *CodexAgent) Resize(cols, rows int) error {
	if !a.running || a.pty == nil {
		return fmt.Errorf("agent not running")
	}

	// Ensure sensible dimensions
	if cols <= 0 {
		cols = 80
	}
	if rows <= 0 {
		rows = 24
	}

	// Resize the PTY
	err := pty.Setsize(a.pty, &pty.Winsize{
		Rows: uint16(rows),
		Cols: uint16(cols),
	})
	if err != nil {
		logDebug("[CodexAgent Resize] Failed to resize PTY to %dx%d: %v", cols, rows, err)
		return fmt.Errorf("failed to resize PTY: %w", err)
	}

	// Resize the virtual terminal emulator
	if a.vterm != nil {
		a.vterm.Resize(cols, rows)
	}

	logDebug("[CodexAgent Resize] Successfully resized PTY and VT to %dx%d (cols x rows)", cols, rows)
	return nil
}
