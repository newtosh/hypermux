package workspace

import "log"

// ConflictDetector detects conflicts between workspace changes and incoming source changes
type ConflictDetector struct {
	workspace *EphemeralWorkspace
}

// ConflictInfo contains information about a detected conflict
type ConflictInfo struct {
	RelPath string
	Reason  string
}

// NewConflictDetector creates a new conflict detector for a workspace
func NewConflictDetector(workspace *EphemeralWorkspace) *ConflictDetector {
	return &ConflictDetector{
		workspace: workspace,
	}
}

// CheckConflicts checks if incoming source changes conflict with uncommitted workspace changes
// Returns a list of conflicting files
func (cd *ConflictDetector) CheckConflicts(changedSourceFiles []string) []ConflictInfo {
	conflicts := []ConflictInfo{}

	for _, relPath := range changedSourceFiles {
		if cd.hasWorkspaceChanges(relPath) {
			conflicts = append(conflicts, ConflictInfo{
				RelPath: relPath,
				Reason:  "Uncommitted changes in workspace",
			})
			logDebug("Conflict detected: %s has uncommitted changes", relPath)
		}
	}

	return conflicts
}

// hasWorkspaceChanges checks if a file has uncommitted changes in the workspace
func (cd *ConflictDetector) hasWorkspaceChanges(relPath string) bool {
	cd.workspace.mu.RLock()
	defer cd.workspace.mu.RUnlock()

	// Get current workspace file state
	workspaceState, workspaceExists := cd.workspace.fileStates[relPath]

	// Get source snapshot state
	sourceState, sourceExists := cd.workspace.sourceSnapshot[relPath]

	// File exists in workspace but not in source snapshot (new file)
	if workspaceExists && !sourceExists {
		logDebug("File %s is new in workspace", relPath)
		return true
	}

	// File deleted in workspace (exists in snapshot but not in workspace)
	if !workspaceExists && sourceExists {
		logDebug("File %s was deleted in workspace", relPath)
		return true
	}

	// Both exist - check if modified
	if workspaceExists && sourceExists {
		// Compare modification times and sizes
		if workspaceState.ModTime != sourceState.ModTime || workspaceState.Size != sourceState.Size {
			logDebug("File %s was modified in workspace", relPath)
			return true
		}
	}

	// No changes detected
	return false
}

// GetWorkspaceChanges returns a list of all files with uncommitted changes
func (cd *ConflictDetector) GetWorkspaceChanges() []string {
	cd.workspace.mu.RLock()
	defer cd.workspace.mu.RUnlock()

	changes := []string{}

	// Check for new or modified files
	for relPath, workspaceState := range cd.workspace.fileStates {
		sourceState, exists := cd.workspace.sourceSnapshot[relPath]

		if !exists {
			// New file
			changes = append(changes, relPath)
		} else if workspaceState.ModTime != sourceState.ModTime || workspaceState.Size != sourceState.Size {
			// Modified file
			changes = append(changes, relPath)
		}
	}

	// Check for deleted files
	for relPath := range cd.workspace.sourceSnapshot {
		if _, exists := cd.workspace.fileStates[relPath]; !exists {
			changes = append(changes, relPath)
		}
	}

	if len(changes) > 0 {
		log.Printf("Workspace %s has %d uncommitted changes", cd.workspace.ID, len(changes))
	}

	return changes
}
