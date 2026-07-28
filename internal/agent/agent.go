package agent

import (
	"bytes"
	"errors"
	"fmt"
	"io"
	"log"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync"
	"syscall"
	"time"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/creack/pty"
	"github.com/newtosh/hypermux/internal/messages"
	"github.com/newtosh/hypermux/pkg/vterm"
)

func isTransientPTYErr(err error) bool {
	if err == nil {
		return false
	}
	if errors.Is(err, syscall.EIO) {
		return true
	}
	msg := strings.ToLower(err.Error())
	return strings.Contains(msg, "input/output error")
}

// readPTY reads from a PTY, retrying transient EIO errors that occur during resize.
func readPTY(r io.Reader, buf []byte) (int, error) {
	for attempt := 0; attempt < 8; attempt++ {
		n, err := r.Read(buf)
		if n > 0 {
			return n, nil
		}
		if err == nil {
			return 0, nil
		}
		if err == io.EOF {
			return 0, err
		}
		if isTransientPTYErr(err) {
			time.Sleep(time.Duration(attempt+1) * 20 * time.Millisecond)
			continue
		}
		return 0, err
	}
	return 0, nil
}

func resizePTYWindow(ptyFile *os.File, vt *vterm.Emulator, cols, rows int, curCols, curRows *int, mu *sync.Mutex) error {
	mu.Lock()
	defer mu.Unlock()

	if cols <= 0 {
		cols = 80
	}
	if rows <= 0 {
		rows = 24
	}
	if *curCols == cols && *curRows == rows {
		return nil
	}

	err := pty.Setsize(ptyFile, &pty.Winsize{
		Rows: uint16(rows),
		Cols: uint16(cols),
	})
	if err != nil {
		return fmt.Errorf("failed to resize PTY: %w", err)
	}
	if vt != nil {
		vt.Resize(cols, rows)
	}
	*curCols = cols
	*curRows = rows
	return nil
}

// resolveCursorAgentBinary finds the Cursor Agent CLI on PATH.
// Prefers "cursor-agent" over generic "agent" to avoid false positives.
func resolveCursorAgentBinary() (string, bool) {
	if path, err := exec.LookPath("cursor-agent"); err == nil {
		return path, true
	}

	path, err := exec.LookPath("agent")
	if err != nil {
		return "", false
	}

	if isCursorAgentBinary(path) {
		return path, true
	}

	return "", false
}

func isCursorAgentBinary(path string) bool {
	if strings.Contains(path, "cursor-agent") || strings.Contains(path, "Cursor") {
		return true
	}

	out, err := exec.Command(path, "-v").Output()
	if err != nil {
		return false
	}

	version := strings.TrimSpace(string(out))
	parts := strings.Split(version, ".")
	// Cursor agent prints versions like "2026.07.13-7fe37d2"
	return len(parts) >= 3 && len(parts[0]) == 4
}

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
			localBin := filepath.Join(homeDir, ".local", "bin")
			if _, err := os.Stat(localBin); err == nil {
				additionalPaths = append(additionalPaths, localBin)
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

// ScreenSnapshotter is implemented by agents that render a nested TUI in a pane.
type ScreenSnapshotter interface {
	ScreenSnapshot() string
}

// ScrollbackProvider is implemented by agents that retain cumulative PTY output.
type ScrollbackProvider interface {
	ScrollbackText() string
}

func scrollbackFromOutput(outputBuffer, liveScreen string) string {
	buf := stripBasicANSI(outputBuffer)
	livePlain := stripBasicANSI(liveScreen)
	if livePlain != "" && strings.HasSuffix(buf, livePlain) {
		buf = strings.TrimSuffix(buf, livePlain)
		buf = strings.TrimRight(buf, "\n")
	}
	const maxScrollback = 64 * 1024
	if len(buf) > maxScrollback {
		buf = buf[len(buf)-maxScrollback:]
	}
	return buf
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
	vtermMu        sync.Mutex
	ptyCols        int
	ptyRows        int
	resizeMu       sync.Mutex
	trust          trustEphemeralMixin
}

func (a *ClaudeAgent) prepareWorkspaceTrust(workDir string) error {
	if !a.trust.autoTrustEnabled() {
		return nil
	}
	grant, err := grantClaudeWorkspaceTrust(workDir)
	if err != nil {
		return err
	}
	a.trust.setTrustGrant(grant)
	return nil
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
	a.trust.reset()

	// Use provided dimensions, with sensible defaults
	if cols <= 0 {
		cols = 80
	}
	if rows <= 0 {
		rows = 24
	}

	// Create virtual terminal emulator with exact pane dimensions.
	// Inflating to 200 rows misaligns nested TUIs and breaks universal prompt delivery.
	a.vterm = vterm.New(cols, rows)

	if err := a.prepareWorkspaceTrust(workDir); err != nil {
		logDebug("[Start] Claude workspace trust prep failed: %v", err)
	}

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
	a.ptyCols = cols
	a.ptyRows = rows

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

// screenContent returns the current nested TUI frame for pane rendering.
func (a *ClaudeAgent) screenContent() string {
	a.vtermMu.Lock()
	defer a.vtermMu.Unlock()
	if a.vterm == nil {
		return ""
	}
	return a.vterm.GetDisplayContent()
}

// ScrollbackText returns cumulative session output preceding the live frame.
func (a *ClaudeAgent) ScrollbackText() string {
	return scrollbackFromOutput(a.outputBuffer, a.screenContent())
}

func (a *ClaudeAgent) feedVTerm(chunk []byte) {
	a.vtermMu.Lock()
	defer a.vtermMu.Unlock()
	feedVTermLocked(a.vterm, chunk, nil)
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
		currentContent := a.screenContent()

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
		n, err := readPTY(a.pty, buf)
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
		if n == 0 {
			continue
		}

		rawOutput := buf[:n]
		a.feedVTerm(rawOutput)

		cleanForReadiness := stripBasicANSI(string(rawOutput))
		a.outputBuffer += cleanForReadiness
		a.trust.maybeScheduleAccept(a.pty, func() bool { return a.running }, func() string {
			return a.screenContent()
		})

		now := time.Now()
		if now.Sub(a.lastUpdateTime) < minUpdateInterval {
			continue
		}

		currentContent := a.screenContent()

		if currentContent != a.lastContent {
			a.lastContent = currentContent
			a.lastUpdateTime = now

			logDebug("[readOutput] Screen refresh (%d chars)", len(currentContent))
			a.program.Send(messages.AgentScreenRefreshMsg{
				AgentName: a.name,
				Content:   currentContent,
			})
		}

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

// stripAgentSequences removes sequences that confuse the VT emulator or pane rendering.
func stripAgentSequences(data []byte) []byte {
	data = stripCursorSequences(data)
	data = stripFocusSequences(data)
	return stripOSCSequences(data)
}

// stripOSCSequences removes window-title OSC sequences (e.g. ESC ]0;title BEL).
func stripOSCSequences(data []byte) []byte {
	result := make([]byte, 0, len(data))
	i := 0

	for i < len(data) {
		if i+1 < len(data) && data[i] == '\x1b' && data[i+1] == ']' {
			j := i + 2
			for j < len(data) {
				if data[j] == '\x07' {
					j++
					break
				}
				if data[j] == '\x1b' && j+1 < len(data) && data[j+1] == '\\' {
					j += 2
					break
				}
				j++
			}
			i = j
			continue
		}
		result = append(result, data[i])
		i++
	}

	return result
}

// stripFocusSequences removes focus-reporting and other passthrough sequences.
func stripFocusSequences(data []byte) []byte {
	result := make([]byte, 0, len(data))
	i := 0

	for i < len(data) {
		if i < len(data)-1 && data[i] == '\x1b' {
			// Focus in/out: ESC [ <u or ESC [ >u
			if i+3 < len(data) && data[i+1] == '[' &&
				(data[i+2] == '<' || data[i+2] == '>') && data[i+3] == 'u' {
				i += 4
				continue
			}
			// Clear scrollback: ESC [ 3J
			if i+3 < len(data) && data[i+1] == '[' && data[i+2] == '3' && data[i+3] == 'J' {
				i += 4
				continue
			}
		}
		result = append(result, data[i])
		i++
	}

	return result
}

// shouldClearVTerm reports frame-reset sequences that require wiping ghost cells.
func shouldClearVTerm(chunk []byte) bool {
	return bytes.Contains(chunk, []byte("\x1b[2J")) ||
		bytes.Contains(chunk, []byte("\x1b[?1049h")) ||
		bytes.Contains(chunk, []byte("\x1b[3J"))
}

// trustPromptLineCount detects duplicated trust-menu rows in the vterm grid.
func trustPromptLineCount(em *vterm.Emulator) int {
	count := 0
	for _, line := range em.GetDisplayLines() {
		plain := strings.ToLower(stripBasicANSI(line))
		if strings.Contains(plain, "trust this folder") ||
			strings.Contains(plain, "yes, i trust") {
			count++
		}
	}
	return count
}

// feedVTermLocked applies PTY output with selective full clears on frame resets.
func feedVTermLocked(em *vterm.Emulator, chunk []byte, extraClear func([]byte) bool) {
	if shouldClearVTerm(chunk) || (extraClear != nil && extraClear(chunk)) {
		em.Clear()
	}
	cleaned := stripAgentSequences(chunk)
	_ = em.Write(cleaned)
	// Trust dialogs can scroll without ESC[2J, leaving stale menu rows above.
	if trustPromptLineCount(em) > 1 {
		em.Clear()
		_ = em.Write(cleaned)
	}
}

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

	if !a.running || a.pty == nil {
		logDebug("[SendInput] ERROR: agent not running (running=%v, pty=%v)", a.running, a.pty != nil)
		return fmt.Errorf("agent not running")
	}

	outputBefore := a.screenContent()

	inputBytes := []byte(input)
	logDebug("[SendInput] Writing input: %q (%d bytes)", input, len(inputBytes))

	n, err := a.pty.Write(inputBytes)
	if err != nil {
		logDebug("[SendInput] ERROR writing input to PTY: %v", err)
		return fmt.Errorf("failed to send input: %w", err)
	}
	if n != len(inputBytes) {
		logDebug("[SendInput] WARNING: partial write (wrote %d of %d bytes)", n, len(inputBytes))
	}

	time.Sleep(50 * time.Millisecond)

	logDebug("[SendInput] Sending carriage return (Enter) - byte: 0x0D")
	_, err = a.pty.Write([]byte("\r"))
	if err != nil {
		logDebug("[SendInput] ERROR writing CR to PTY: %v", err)
		return fmt.Errorf("failed to send Enter: %w", err)
	}

	maxRetries := 2
	for retry := 0; retry < maxRetries; retry++ {
		time.Sleep(300 * time.Millisecond)
		outputAfter := a.screenContent()

		if outputAfter != outputBefore && len(outputAfter) >= len(outputBefore) {
			logDebug("[SendInput] Prompt submitted successfully (output changed)")
			return nil
		}

		logDebug("[SendInput] No output change detected, retry %d/%d", retry+1, maxRetries)
		_, err = a.pty.Write([]byte("\r"))
		if err != nil {
			return fmt.Errorf("failed to retry Enter: %w", err)
		}
	}

	logDebug("[SendInput] Successfully sent input + Enter to PTY")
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
	output := a.outputBuffer
	lower := strings.ToLower(output)

	// Trust dialogs show ❯ but are not interactive-ready yet
	if strings.Contains(lower, "trust this folder") ||
		strings.Contains(output, "Quick safety check") ||
		strings.Contains(lower, "yes, i trust this folder") {
		return false
	}

	hasPrompt := strings.Contains(output, ">") || strings.Contains(output, "❯") ||
		(strings.Contains(output, "@") && (strings.Contains(output, ":/") || strings.Contains(output, ":~")))
	hasLogging := strings.Contains(output, "Logging to:")
	hasDebugMode := strings.Contains(output, "Debug mode enabled")
	hasClaude := strings.Contains(output, "Claude") || strings.Contains(output, "claude")

	return hasPrompt || hasLogging || (hasDebugMode && hasClaude)
}

// Stop terminates the agent
func (a *ClaudeAgent) Stop() error {
	if !a.running {
		return nil
	}

	a.running = false

	a.trust.stopTrustGrant()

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
	err := resizePTYWindow(a.pty, a.vterm, cols, rows, &a.ptyCols, &a.ptyRows, &a.resizeMu)
	if err != nil {
		logDebug("[Resize] Failed to resize PTY to %dx%d: %v", cols, rows, err)
		return err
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
	vtermMu        sync.Mutex
	ptyCols        int
	ptyRows        int
	resizeMu       sync.Mutex
	copilotHome    string
	trust          trustEphemeralMixin
}

func (a *CopilotAgent) prepareWorkspaceTrust(workDir string) error {
	if !a.trust.autoTrustEnabled() {
		return nil
	}
	home, grant, err := grantCopilotWorkspaceTrust(workDir)
	if err != nil {
		return err
	}
	a.copilotHome = home
	a.trust.setTrustGrant(grant)
	return nil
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
	a.trust.reset()

	// Use provided dimensions, with sensible defaults
	if cols <= 0 {
		cols = 80
	}
	if rows <= 0 {
		rows = 24
	}

	// Create virtual terminal emulator with exact pane dimensions.
	// Inflating to 200 rows misaligns nested TUIs and breaks universal prompt delivery.
	a.vterm = vterm.New(cols, rows)

	if err := a.prepareWorkspaceTrust(workDir); err != nil {
		logDebug("[CopilotAgent Start] Copilot workspace trust prep failed: %v", err)
	}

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
	if a.copilotHome != "" {
		env = append(env, "COPILOT_HOME="+a.copilotHome)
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
	a.ptyCols = cols
	a.ptyRows = rows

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

// screenContent returns the current nested TUI frame for pane rendering.
func (a *CopilotAgent) screenContent() string {
	a.vtermMu.Lock()
	defer a.vtermMu.Unlock()
	if a.vterm == nil {
		return ""
	}
	return a.vterm.GetDisplayContent()
}

// ScrollbackText returns cumulative session output preceding the live frame.
func (a *CopilotAgent) ScrollbackText() string {
	return scrollbackFromOutput(a.outputBuffer, a.screenContent())
}

func (a *CopilotAgent) feedVTerm(chunk []byte) {
	a.vtermMu.Lock()
	defer a.vtermMu.Unlock()
	feedVTermLocked(a.vterm, chunk, nil)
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
		currentContent := a.screenContent()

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
		n, err := readPTY(a.pty, buf)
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
		if n == 0 {
			continue
		}

		rawOutput := buf[:n]
		a.feedVTerm(rawOutput)

		cleanForReadiness := stripBasicANSI(string(rawOutput))
		a.outputBuffer += cleanForReadiness
		a.trust.maybeScheduleAccept(a.pty, func() bool { return a.running }, func() string {
			return a.screenContent()
		})

		now := time.Now()
		if now.Sub(a.lastUpdateTime) < minUpdateInterval {
			continue
		}

		currentContent := a.screenContent()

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

// SendInput sends input to the agent
func (a *CopilotAgent) SendInput(input string) error {
	logDebug("[CopilotAgent SendInput] Called with input: %q (len=%d)", input, len(input))

	if !a.running || a.pty == nil {
		logDebug("[CopilotAgent SendInput] ERROR: agent not running (running=%v, pty=%v)", a.running, a.pty != nil)
		return fmt.Errorf("agent not running")
	}

	// Capture current output state before sending
	outputBefore := a.screenContent()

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
		outputAfter := a.screenContent()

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
	output := a.outputBuffer
	if TrustPromptVisible(output) {
		return false
	}

	// Look for Copilot CLI ready indicators in cumulative output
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

	a.trust.stopTrustGrant()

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
	err := resizePTYWindow(a.pty, a.vterm, cols, rows, &a.ptyCols, &a.ptyRows, &a.resizeMu)
	if err != nil {
		logDebug("[CopilotAgent Resize] Failed to resize PTY to %dx%d: %v", cols, rows, err)
		return err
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
	vtermMu        sync.Mutex
	ptyCols        int
	ptyRows        int
	resizeMu       sync.Mutex
	trust          trustEphemeralMixin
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
	a.trust.reset()

	// Use provided dimensions, with sensible defaults
	if cols <= 0 {
		cols = 80
	}
	if rows <= 0 {
		rows = 24
	}

	// Create virtual terminal emulator with exact pane dimensions.
	// Inflating to 200 rows misaligns nested TUIs and breaks universal prompt delivery.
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
	a.ptyCols = cols
	a.ptyRows = rows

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

// screenContent returns the current nested TUI frame for pane rendering.
func (a *CodexAgent) screenContent() string {
	a.vtermMu.Lock()
	defer a.vtermMu.Unlock()
	if a.vterm == nil {
		return ""
	}
	return a.vterm.GetDisplayContent()
}

// ScrollbackText returns cumulative session output preceding the live frame.
func (a *CodexAgent) ScrollbackText() string {
	return scrollbackFromOutput(a.outputBuffer, a.screenContent())
}

func (a *CodexAgent) feedVTerm(chunk []byte) {
	a.vtermMu.Lock()
	defer a.vtermMu.Unlock()
	feedVTermLocked(a.vterm, chunk, nil)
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
		currentContent := a.screenContent()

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
		n, err := readPTY(a.pty, buf)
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
		if n == 0 {
			continue
		}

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

		a.feedVTerm(rawOutput)

		cleanForReadiness := stripBasicANSI(string(rawOutput))
		a.outputBuffer += cleanForReadiness
		a.trust.maybeScheduleAccept(a.pty, func() bool { return a.running }, func() string {
			return a.screenContent()
		})

		now := time.Now()
		if now.Sub(a.lastUpdateTime) < minUpdateInterval {
			continue
		}

		currentContent := a.screenContent()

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
	output := a.outputBuffer
	if TrustPromptVisible(output) {
		return false
	}

	// Look for Codex CLI ready indicators in cumulative output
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

	a.trust.stopTrustGrant()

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
	err := resizePTYWindow(a.pty, a.vterm, cols, rows, &a.ptyCols, &a.ptyRows, &a.resizeMu)
	if err != nil {
		logDebug("[CodexAgent Resize] Failed to resize PTY to %dx%d: %v", cols, rows, err)
		return err
	}
	logDebug("[CodexAgent Resize] Successfully resized PTY and VT to %dx%d (cols x rows)", cols, rows)
	return nil
}

// CursorAgent manages a Cursor Agent CLI instance
type CursorAgent struct {
	name            string
	binary          string
	cmd             *exec.Cmd
	pty             *os.File
	workDir         string
	program         *tea.Program
	running         bool
	vterm           *vterm.Emulator
	vtermMu         sync.Mutex
	lastContent     string
	outputBuffer    string
	rawPTY          []byte // cumulative PTY bytes for full vterm replay
	ptyDirty        bool
	readinessSent   bool
	lastPlainScreen string
	ptyCols         int
	ptyRows         int
	resizeMu        sync.Mutex
	trust           trustEphemeralMixin
}

func (a *CursorAgent) prepareWorkspaceTrust(workDir string) error {
	if !a.trust.autoTrustEnabled() {
		return nil
	}
	grant, err := grantCursorWorkspaceTrust(workDir)
	if err != nil {
		return err
	}
	a.trust.setTrustGrant(grant)
	return nil
}

// NewCursorAgent creates a new Cursor Agent CLI agent
func NewCursorAgent() *CursorAgent {
	return &CursorAgent{
		name: "Cursor Agent",
	}
}

// Name returns the agent name
func (a *CursorAgent) Name() string {
	return a.name
}

// Detect checks if Cursor Agent CLI is installed
func (a *CursorAgent) Detect() (bool, error) {
	binary, ok := resolveCursorAgentBinary()
	if !ok {
		return false, nil
	}
	a.binary = binary
	return true, nil
}

// Start launches the Cursor Agent CLI
func (a *CursorAgent) Start(workDir string, program *tea.Program, cols, rows int) error {
	if a.running {
		return fmt.Errorf("agent already running")
	}

	if a.binary == "" {
		binary, ok := resolveCursorAgentBinary()
		if !ok {
			return fmt.Errorf("cursor agent CLI not found on PATH (install cursor-agent or agent)")
		}
		a.binary = binary
	}

	a.workDir = workDir
	a.program = program
	a.trust.reset()
	a.outputBuffer = ""
	a.rawPTY = nil
	a.ptyDirty = false
	a.readinessSent = false
	a.lastPlainScreen = ""

	if cols <= 0 {
		cols = 80
	}
	if rows <= 0 {
		rows = 24
	}
	// Use exact pane dimensions — Cursor Agent is a full-screen TUI that positions
	// relative to terminal height; inflating to 200 rows pushes UI off-screen.
	a.vterm = vterm.New(cols, rows)

	if err := a.prepareWorkspaceTrust(workDir); err != nil {
		logDebug("[CursorAgent Start] Cursor workspace trust prep failed: %v", err)
	}

	a.cmd = exec.Command(a.binary)
	a.cmd.Dir = workDir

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

	ptmx, err := pty.Start(a.cmd)
	if err != nil {
		return fmt.Errorf("failed to start Cursor Agent CLI (command: %q in %s): %w", a.binary, workDir, err)
	}
	a.pty = ptmx

	err = pty.Setsize(a.pty, &pty.Winsize{
		Rows: uint16(rows),
		Cols: uint16(cols),
	})
	if err != nil {
		logDebug("[CursorAgent Start] Warning: failed to set PTY size: %v", err)
	}
	logDebug("[CursorAgent Start] Set PTY size to %dx%d (cols x rows)", cols, rows)
	a.ptyCols = cols
	a.ptyRows = rows

	a.running = true
	logDebug("[CursorAgent Start] Agent started successfully")

	go func() {
		a.program.Send(messages.AgentStartedMsg{AgentName: a.name})
		a.program.Send(messages.AgentStatusChangedMsg{
			AgentName: a.name,
			Status:    messages.StatusProcessing,
		})
	}()

	go a.readOutput()
	go a.refreshLoop()

	return nil
}

func (a *CursorAgent) screenContent() string {
	a.vtermMu.Lock()
	defer a.vtermMu.Unlock()
	a.replayVTermLocked()
	return a.vterm.GetDisplayContent()
}

func (a *CursorAgent) plainScreen() string {
	a.vtermMu.Lock()
	defer a.vtermMu.Unlock()
	a.replayVTermLocked()
	return a.vterm.GetPlainContent()
}

const cursorRawPTYMax = 512 * 1024

// replayVTermLocked rebuilds the nested TUI frame from cumulative PTY output.
// Incremental writes leave ghost cells when cursor-cli redraws with partial overwrites.
func (a *CursorAgent) replayVTermLocked() {
	if !a.ptyDirty || len(a.rawPTY) == 0 {
		return
	}
	a.ptyDirty = false

	a.vterm.Clear()
	cleaned := stripAgentSequences(a.rawPTY)
	_ = a.vterm.Write(cleaned)
	if trustPromptLineCount(a.vterm) > 1 {
		a.vterm.Clear()
		_ = a.vterm.Write(cleaned)
	}
}

func (a *CursorAgent) appendPTYOutput(chunk []byte) {
	a.rawPTY = append(a.rawPTY, chunk...)
	if len(a.rawPTY) > cursorRawPTYMax {
		a.rawPTY = append([]byte(nil), a.rawPTY[len(a.rawPTY)-cursorRawPTYMax/2:]...)
	}
	a.ptyDirty = true
}

// refreshLoop pushes screen updates on a fixed cadence so PTY reads never block
// the bubbletea event loop with a flood of AgentScreenRefreshMsg.
func (a *CursorAgent) refreshLoop() {
	ticker := time.NewTicker(300 * time.Millisecond)
	defer ticker.Stop()

	for range ticker.C {
		if !a.running {
			return
		}

		plainScreen := a.plainScreen()
		if plainScreen == a.lastPlainScreen {
			continue
		}
		a.lastPlainScreen = plainScreen

		currentContent := a.screenContent()
		if currentContent == a.lastContent {
			continue
		}
		a.lastContent = currentContent

		logDebug("[CursorAgent refreshLoop] Screen refresh tick")
		a.program.Send(messages.AgentScreenRefreshMsg{
			AgentName: a.name,
		})
	}
}

// ScreenSnapshot returns the current nested TUI frame for pane rendering.
func (a *CursorAgent) ScreenSnapshot() string {
	return a.screenContent()
}

// ScrollbackText returns cumulative session output preceding the live frame.
// Cursor Agent is a full-screen nested TUI; raw PTY scrollback duplicates
// in-place redraws (e.g. "Thinking N tokens" status). The vterm live frame
// is the sole pane content.
func (a *CursorAgent) ScrollbackText() string {
	return ""
}

func (a *CursorAgent) readOutput() {
	buf := make([]byte, 4096)

	for {
		_ = a.pty.SetReadDeadline(time.Now().Add(250 * time.Millisecond))
		n, err := a.pty.Read(buf)
		_ = a.pty.SetReadDeadline(time.Time{})
		if err != nil {
			if ne, ok := err.(interface{ Timeout() bool }); ok && ne.Timeout() {
				continue
			}
			if isTransientPTYErr(err) {
				continue
			}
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
			rawOutput := buf[:n]

			a.vtermMu.Lock()
			a.appendPTYOutput(rawOutput)
			a.vtermMu.Unlock()

			cleanForReadiness := stripBasicANSI(string(rawOutput))
			a.outputBuffer += cleanForReadiness
			if len(a.outputBuffer) > 128*1024 {
				a.outputBuffer = a.outputBuffer[len(a.outputBuffer)-64*1024:]
			}
			a.trust.maybeScheduleAccept(a.pty, func() bool { return a.running }, func() string {
				return a.screenContent()
			})

			if !a.readinessSent && a.isReady() {
				logDebug("[CursorAgent] Detected ready state, waiting briefly before signaling")
				a.readinessSent = true

				go func() {
					time.Sleep(500 * time.Millisecond)
					logDebug("[CursorAgent] Sending AgentReadyMsg after delay")
					a.program.Send(messages.AgentReadyMsg{
						AgentName: a.name,
					})
				}()
			}
		}
	}
}

func (a *CursorAgent) waitForComposerReady(timeout time.Duration) {
	deadline := time.Now().Add(timeout)
	for time.Now().Before(deadline) {
		plain := strings.ToLower(a.plainScreen())
		if strings.Contains(plain, "workspace trust required") {
			time.Sleep(200 * time.Millisecond)
			continue
		}
		busy := strings.Contains(plain, "thinking") ||
			strings.Contains(plain, "grepping") ||
			strings.Contains(plain, "compacting")
		if !busy && (strings.Contains(plain, "composer") ||
			strings.Contains(plain, "plan, search") ||
			strings.Contains(plain, "run everything")) {
			return
		}
		time.Sleep(200 * time.Millisecond)
	}
}

func (a *CursorAgent) sendComposerFocus() {
	// Nested TUIs may ignore PTY input until the terminal reports focus-in.
	_, _ = a.pty.Write([]byte("\x1b[I"))
}

func (a *CursorAgent) clearComposerInput() {
	a.sendComposerFocus()
	time.Sleep(75 * time.Millisecond)
	// readline-style: beginning of line, then kill to end of line.
	_, _ = a.pty.Write([]byte("\x01\x0b"))
	time.Sleep(50 * time.Millisecond)
}

func (a *CursorAgent) SendInput(input string) error {
	logDebug("[CursorAgent SendInput] Called with input: %q (len=%d)", input, len(input))

	if !a.running || a.pty == nil {
		return fmt.Errorf("agent not running")
	}

	a.waitForComposerReady(45 * time.Second)

	outputBefore := a.screenContent()
	a.clearComposerInput()

	inputBytes := []byte(input)

	n, err := a.pty.Write(inputBytes)
	if err != nil {
		return fmt.Errorf("failed to send input: %w", err)
	}
	if n != len(inputBytes) {
		logDebug("[CursorAgent SendInput] WARNING: partial write (wrote %d of %d bytes)", n, len(inputBytes))
	}

	time.Sleep(50 * time.Millisecond)

	_, err = a.pty.Write([]byte("\r"))
	if err != nil {
		return fmt.Errorf("failed to send Enter: %w", err)
	}

	maxRetries := 2
	for retry := 0; retry < maxRetries; retry++ {
		time.Sleep(300 * time.Millisecond)
		outputAfter := a.screenContent()

		if outputAfter != outputBefore && len(outputAfter) > len(outputBefore) {
			logDebug("[CursorAgent SendInput] Prompt submitted successfully (output changed)")
			return nil
		}

		logDebug("[CursorAgent SendInput] No output change detected, retry %d/%d", retry+1, maxRetries)
		a.clearComposerInput()
		if _, err = a.pty.Write(inputBytes); err != nil {
			return fmt.Errorf("failed to resend input: %w", err)
		}
		time.Sleep(50 * time.Millisecond)
		_, err = a.pty.Write([]byte("\r"))
		if err != nil {
			return fmt.Errorf("failed to retry Enter: %w", err)
		}
	}

	return nil
}

func (a *CursorAgent) SendRawInput(input []byte) error {
	if !a.running || a.pty == nil {
		return fmt.Errorf("agent not running")
	}

	_, err := a.pty.Write(input)
	if err != nil {
		return fmt.Errorf("failed to send raw input: %w", err)
	}

	return nil
}

func (a *CursorAgent) isReady() bool {
	output := a.outputBuffer

	if strings.Contains(output, "Workspace Trust Required") {
		return false
	}
	if strings.Contains(output, "Trust this workspace") && !strings.Contains(output, "Composer") {
		return false
	}

	hasCursor := strings.Contains(output, "Cursor") ||
		strings.Contains(output, "Composer") ||
		strings.Contains(output, "cursor-agent")
	hasPrompt := strings.Contains(output, "Plan, search, build") ||
		strings.Contains(output, "Run Everything") ||
		strings.Contains(output, ">") ||
		strings.Contains(output, "❯")

	return hasCursor && hasPrompt
}

func (a *CursorAgent) Stop() error {
	if !a.running {
		return nil
	}

	a.running = false

	a.trust.stopTrustGrant()

	if a.pty != nil {
		a.pty.Close()
	}

	if a.cmd != nil && a.cmd.Process != nil {
		a.cmd.Process.Kill()
	}

	return nil
}

func (a *CursorAgent) Resize(cols, rows int) error {
	if !a.running || a.pty == nil {
		return fmt.Errorf("agent not running")
	}

	prevCols, prevRows := a.ptyCols, a.ptyRows
	err := resizePTYWindow(a.pty, a.vterm, cols, rows, &a.ptyCols, &a.ptyRows, &a.resizeMu)
	if err != nil {
		return err
	}
	if a.ptyCols != prevCols || a.ptyRows != prevRows {
		a.lastPlainScreen = ""
	}

	logDebug("[CursorAgent Resize] Successfully resized PTY and VT to %dx%d (cols x rows)", cols, rows)
	return nil
}

func (a *ClaudeAgent) SetAutoTrustEphemeral(enabled bool) { a.trust.setAutoTrust(enabled) }
func (a *ClaudeAgent) AcceptTrustPrompt() {
	_ = a.prepareWorkspaceTrust(a.workDir)
	a.trust.forceAccept(a.pty, func() bool { return a.running }, func() string {
		return a.screenContent()
	})
}

func (a *CopilotAgent) SetAutoTrustEphemeral(enabled bool) { a.trust.setAutoTrust(enabled) }
func (a *CopilotAgent) AcceptTrustPrompt() {
	_ = a.prepareWorkspaceTrust(a.workDir)
	a.trust.forceAccept(a.pty, func() bool { return a.running }, func() string {
		return a.screenContent()
	})
}

func (a *CodexAgent) SetAutoTrustEphemeral(enabled bool) { a.trust.setAutoTrust(enabled) }
func (a *CodexAgent) AcceptTrustPrompt() {
	a.trust.forceAccept(a.pty, func() bool { return a.running }, func() string {
		return a.screenContent()
	})
}

func (a *CursorAgent) SetAutoTrustEphemeral(enabled bool) { a.trust.setAutoTrust(enabled) }
func (a *CursorAgent) AcceptTrustPrompt() {
	_ = a.prepareWorkspaceTrust(a.workDir)
	a.trust.forceAccept(a.pty, func() bool { return a.running }, func() string {
		return a.screenContent()
	})
}
