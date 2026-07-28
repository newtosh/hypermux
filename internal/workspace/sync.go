package workspace

import (
	"fmt"
	"log"
	"sync"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/newtosh/hypermux/internal/messages"
)

// WorkspaceSyncManager coordinates synchronization across multiple agent workspaces
type WorkspaceSyncManager struct {
	mu         sync.RWMutex
	workspaces map[string]*EphemeralWorkspace // workspaceID -> workspace
	program    *tea.Program
	syncMode   string // "manual" or "automatic"
}

// NewWorkspaceSyncManager creates a new workspace sync manager
func NewWorkspaceSyncManager(program *tea.Program, syncMode string) *WorkspaceSyncManager {
	if syncMode == "" {
		syncMode = "manual" // default to manual mode
	}

	return &WorkspaceSyncManager{
		workspaces: make(map[string]*EphemeralWorkspace),
		program:    program,
		syncMode:   syncMode,
	}
}

// RegisterWorkspace adds a workspace to the sync manager
func (m *WorkspaceSyncManager) RegisterWorkspace(ws *EphemeralWorkspace) {
	m.mu.Lock()
	defer m.mu.Unlock()

	m.workspaces[ws.ID] = ws
	logDebug("Registered workspace: %s (agent: %s)", ws.ID, ws.AgentName)
}

// UnregisterWorkspace removes a workspace from the sync manager
func (m *WorkspaceSyncManager) UnregisterWorkspace(workspaceID string) {
	m.mu.Lock()
	defer m.mu.Unlock()

	delete(m.workspaces, workspaceID)
	logDebug("Unregistered workspace: %s", workspaceID)
}

// GetWorkspace returns a workspace by ID (thread-safe)
func (m *WorkspaceSyncManager) GetWorkspace(workspaceID string) *EphemeralWorkspace {
	m.mu.RLock()
	defer m.mu.RUnlock()

	return m.workspaces[workspaceID]
}

// GetAllWorkspaces returns a slice of all registered workspaces
func (m *WorkspaceSyncManager) GetAllWorkspaces() []*EphemeralWorkspace {
	m.mu.RLock()
	defer m.mu.RUnlock()

	workspaces := make([]*EphemeralWorkspace, 0, len(m.workspaces))
	for _, ws := range m.workspaces {
		workspaces = append(workspaces, ws)
	}

	return workspaces
}

// SetSyncMode updates the synchronization mode
func (m *WorkspaceSyncManager) SetSyncMode(mode string) error {
	if mode != "manual" && mode != "automatic" {
		return fmt.Errorf("invalid sync mode: %s (must be 'manual' or 'automatic')", mode)
	}

	m.mu.Lock()
	defer m.mu.Unlock()

	m.syncMode = mode
	logDebug("Sync mode set to: %s", mode)

	return nil
}

// GetSyncMode returns the current synchronization mode
func (m *WorkspaceSyncManager) GetSyncMode() string {
	m.mu.RLock()
	defer m.mu.RUnlock()

	return m.syncMode
}

// SetProgram updates the program reference for sending messages
func (m *WorkspaceSyncManager) SetProgram(program *tea.Program) {
	m.mu.Lock()
	defer m.mu.Unlock()

	m.program = program
}

// SyncWorkspaces synchronizes changed files from source to target workspaces
// originWorkspaceID: workspace that triggered the change
// changedFiles: relative paths of files changed in source
// targetWorkspaceIDs: workspaces to sync (empty = all except origin)
func (m *WorkspaceSyncManager) SyncWorkspaces(originWorkspaceID string, changedFiles []string, targetWorkspaceIDs []string) error {
	m.mu.RLock()
	defer m.mu.RUnlock()

	if len(changedFiles) == 0 {
		logDebug("No files to sync")
		return nil
	}

	// Determine target workspaces
	var targets []*EphemeralWorkspace

	if len(targetWorkspaceIDs) == 0 {
		// Sync to all workspaces except origin
		for id, ws := range m.workspaces {
			if id != originWorkspaceID {
				targets = append(targets, ws)
			}
		}
	} else {
		// Sync to specific workspaces
		for _, id := range targetWorkspaceIDs {
			if ws, exists := m.workspaces[id]; exists {
				if id != originWorkspaceID {
					targets = append(targets, ws)
				}
			} else {
				log.Printf("Warning: workspace %s not found, skipping", id)
			}
		}
	}

	if len(targets) == 0 {
		logDebug("No target workspaces to sync")
		return nil
	}

	logDebug("Syncing %d files from workspace %s to %d target workspace(s)",
		len(changedFiles), originWorkspaceID, len(targets))

	// Sync each target workspace
	for _, ws := range targets {
		if err := m.syncWorkspace(ws, changedFiles, originWorkspaceID); err != nil {
			log.Printf("Error syncing workspace %s: %v", ws.ID, err)
			// Continue syncing other workspaces even if one fails
		}
	}

	return nil
}

// syncWorkspace synchronizes specific files to a single workspace
func (m *WorkspaceSyncManager) syncWorkspace(ws *EphemeralWorkspace, files []string, originWorkspaceID string) error {
	// Set sync in progress flag to prevent watcher false positives
	ws.SetSyncInProgress(true)
	defer ws.SetSyncInProgress(false)

	logDebug("Syncing workspace %s (agent: %s)", ws.ID, ws.AgentName)

	// Detect conflicts before syncing
	conflictFiles := []string{}
	for _, relPath := range files {
		if ws.hasWorkspaceChanges(relPath) {
			ws.AddConflict(relPath)
			conflictFiles = append(conflictFiles, relPath)
			logDebug("Conflict detected for %s in workspace %s", relPath, ws.ID)
		}
	}

	// Filter out conflicting files
	filesToSync := []string{}
	for _, relPath := range files {
		if !ws.HasConflict(relPath) {
			filesToSync = append(filesToSync, relPath)
		}
	}

	// Sync non-conflicting files
	updatedFiles := []string{}
	if len(filesToSync) > 0 {
		if err := ws.SyncFromSource(filesToSync); err != nil {
			return fmt.Errorf("failed to sync files: %w", err)
		}
		updatedFiles = filesToSync
	}

	// Send sync completed message
	if m.program != nil {
		m.program.Send(messages.WorkspaceSyncCompletedMsg{
			WorkspaceID:   ws.ID,
			FilesUpdated:  updatedFiles,
			ConflictFiles: conflictFiles,
		})

		// Send conflict message if conflicts detected
		if len(conflictFiles) > 0 {
			m.program.Send(messages.WorkspaceConflictMsg{
				WorkspaceID:   ws.ID,
				ConflictCount: len(conflictFiles),
				ConflictFiles: conflictFiles,
			})
		}
	}

	logDebug("Sync completed for workspace %s: %d files updated, %d conflicts",
		ws.ID, len(updatedFiles), len(conflictFiles))

	return nil
}
