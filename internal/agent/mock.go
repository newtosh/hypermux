package agent

import (
	"fmt"
	"time"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/newtosh/hypermux/internal/messages"
)

// MockAgent simulates an agent for testing without launching real processes
type MockAgent struct {
	name    string
	program *tea.Program
	running bool
}

// NewMockAgent creates a new mock agent
func NewMockAgent() *MockAgent {
	return &MockAgent{
		name: "Mock Agent",
	}
}

// Name returns the agent name
func (a *MockAgent) Name() string {
	return a.name
}

// Detect always returns true for mock agent
func (a *MockAgent) Detect() (bool, error) {
	return true, nil
}

// Start simulates starting the agent
func (a *MockAgent) Start(workDir string, program *tea.Program, cols, rows int) error {
	if a.running {
		return fmt.Errorf("agent already running")
	}

	a.program = program
	a.running = true

	// Send all messages in a goroutine to avoid blocking Update()
	// IMPORTANT: Never call program.Send() synchronously from within Update()
	go func() {
		// Send started message
		a.program.Send(messages.AgentStartedMsg{AgentName: a.name})
		a.program.Send(messages.AgentStatusChangedMsg{
			AgentName: a.name,
			Status:    messages.StatusProcessing,
		})

		// Simulate some startup output
		a.program.Send(messages.AgentOutputMsg{
			AgentName: a.name,
			Output:    fmt.Sprintf("\n[Mock Agent Started - Test Mode]\n[Working directory: %s]\n[Terminal size: %dx%d (cols x rows)]\n\n", workDir, cols, rows),
		})

		// After a moment, send ready message
		time.Sleep(500 * time.Millisecond)
		a.program.Send(messages.AgentOutputMsg{
			AgentName: a.name,
			Output:    "Ready for input.\n\n",
		})
		a.program.Send(messages.AgentStatusChangedMsg{
			AgentName: a.name,
			Status:    messages.StatusWaitingInput,
		})
	}()

	return nil
}

// SendInput simulates processing a prompt
func (a *MockAgent) SendInput(input string) error {
	if !a.running || a.program == nil {
		return fmt.Errorf("agent not running")
	}

	// Send all messages in goroutine to avoid blocking Update()
	go func() {
		// Echo the input
		a.program.Send(messages.AgentOutputMsg{
			AgentName: a.name,
			Output:    fmt.Sprintf("> %s\n\n", input),
		})

		// Set to processing
		a.program.Send(messages.AgentStatusChangedMsg{
			AgentName: a.name,
			Status:    messages.StatusProcessing,
		})

		// Simulate processing and response
		time.Sleep(1 * time.Second)

		// Send mock response
		a.program.Send(messages.AgentOutputMsg{
			AgentName: a.name,
			Output:    fmt.Sprintf("Mock response to: \"%s\"\n\nThis is a simulated agent response. In test mode, no real agent is running.\nYou can test the UI behavior without launching Claude Code.\n\n", input),
		})

		// Set to waiting for next input
		time.Sleep(200 * time.Millisecond)
		a.program.Send(messages.AgentStatusChangedMsg{
			AgentName: a.name,
			Status:    messages.StatusWaitingInput,
		})
	}()

	return nil
}

// SendRawInput handles raw input (like Ctrl+C) for mock agent
func (a *MockAgent) SendRawInput(input []byte) error {
	if !a.running || a.program == nil {
		return fmt.Errorf("agent not running")
	}

	// For mock agent, simulate Ctrl+C behavior
	if len(input) == 1 && input[0] == 3 { // Ctrl+C is byte 3
		go func() {
			a.program.Send(messages.AgentOutputMsg{
				AgentName: a.name,
				Output:    "\n^C\n[Interrupted]\n\n",
			})
			a.program.Send(messages.AgentStatusChangedMsg{
				AgentName: a.name,
				Status:    messages.StatusWaitingInput,
			})
		}()
	}

	return nil
}

// Stop terminates the mock agent
func (a *MockAgent) Stop() error {
	if !a.running {
		return nil
	}

	a.running = false

	if a.program != nil {
		a.program.Send(messages.AgentFinishedMsg{
			AgentName: a.name,
			ExitCode:  0,
		})
	}

	return nil
}

// Resize simulates resizing the terminal
func (a *MockAgent) Resize(cols, rows int) error {
	if !a.running {
		return fmt.Errorf("agent not running")
	}
	// Mock agent doesn't need to do anything for resize
	// In a real implementation this would notify the PTY
	return nil
}

func (a *MockAgent) SetAutoTrustEphemeral(bool) {}
func (a *MockAgent) AcceptTrustPrompt()         {}
