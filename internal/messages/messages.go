package messages

import "time"

// AgentStatus represents the current state of an agent
type AgentStatus int

const (
	StatusIdle AgentStatus = iota
	StatusProcessing
	StatusWaitingInput
	StatusCompleted
	StatusError
)

func (s AgentStatus) String() string {
	switch s {
	case StatusIdle:
		return "Idle"
	case StatusProcessing:
		return "Running"
	case StatusWaitingInput:
		return "Waiting"
	case StatusCompleted:
		return "Completed"
	case StatusError:
		return "Error"
	default:
		return "Unknown"
	}
}

// Agent lifecycle messages
type AgentStartedMsg struct {
	AgentName string
}

type AgentReadyMsg struct {
	AgentName string
}

type AgentOutputMsg struct {
	AgentName string
	Output    string
}

// AgentScreenRefreshMsg replaces the entire pane content (for TUI apps)
type AgentScreenRefreshMsg struct {
	AgentName string
	Content   string
}

type AgentFinishedMsg struct {
	AgentName string
	ExitCode  int
	Duration  time.Duration
}

type AgentErrorMsg struct {
	AgentName string
	Error     error
}

type AgentStatusChangedMsg struct {
	AgentName string
	Status    AgentStatus
}

// User input messages
type PromptSubmitMsg struct {
	Prompt string
}

type CommandMsg struct {
	Command string
}

// UI messages
type FocusPaneMsg struct {
	PaneIndex int
}

// QuitTimeoutMsg is sent when quit confirmation times out
type QuitTimeoutMsg struct{}
