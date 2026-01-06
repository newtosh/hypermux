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

// ChordTimeoutMsg is sent when chord mode times out
type ChordTimeoutMsg struct{}

// Workspace messages

// WorkspaceCreatedMsg is sent when an ephemeral workspace is created
type WorkspaceCreatedMsg struct {
	WorkspaceID string
	AgentName   string
	SourceDir   string
	WorkDir     string
}

// WorkspaceStats contains statistics about workspace file changes
type WorkspaceStats struct {
	FilesModified int
	FilesAdded    int
	FilesDeleted  int
	LinesAdded    int
	LinesRemoved  int
}

// Total returns the total number of changed files
func (s WorkspaceStats) Total() int {
	return s.FilesModified + s.FilesAdded + s.FilesDeleted
}

// HasChanges returns true if there are any changes
func (s WorkspaceStats) HasChanges() bool {
	return s.Total() > 0
}

// WorkspaceFileChangedMsg is sent when file changes are detected in a workspace
type WorkspaceFileChangedMsg struct {
	WorkspaceID string
	AgentName   string
	Stats       WorkspaceStats
}

// WorkspaceDiffRequestMsg requests computation of diffs for a workspace
type WorkspaceDiffRequestMsg struct {
	WorkspaceID string
}

// WorkspaceApplyRequestMsg requests applying a specific change
type WorkspaceApplyRequestMsg struct {
	WorkspaceID string
	RelPath     string // Empty means apply all
}

// WorkspaceDropRequestMsg requests dropping a specific change
type WorkspaceDropRequestMsg struct {
	WorkspaceID string
	RelPath     string // Empty means drop all
}

// WorkspaceRefreshRequestMsg requests refreshing a workspace from source
type WorkspaceRefreshRequestMsg struct {
	WorkspaceID string
}

// WorkspaceCleanupMsg is sent when a workspace is cleaned up
type WorkspaceCleanupMsg struct {
	WorkspaceID string
}

// CloseDiffViewerMsg is sent when the diff viewer should be closed
type CloseDiffViewerMsg struct{}

// OpenDiffViewerMsg is sent when the diff viewer should be opened
type OpenDiffViewerMsg struct {
	WorkspaceID string
}

// WorkspaceSyncRequestMsg requests sync for specific workspace(s)
type WorkspaceSyncRequestMsg struct {
	OriginWorkspaceID  string   // Which workspace triggered the change
	TargetWorkspaceIDs []string // Which workspaces to sync (empty = all except origin)
	ChangedFiles       []string // Files changed in source
}

// WorkspaceSyncCompletedMsg is sent after sync completes
type WorkspaceSyncCompletedMsg struct {
	WorkspaceID   string
	FilesUpdated  []string
	ConflictFiles []string // Files blocked due to conflicts
}

// WorkspaceConflictMsg updates UI about conflicts
type WorkspaceConflictMsg struct {
	WorkspaceID   string
	ConflictCount int
	ConflictFiles []string
}
