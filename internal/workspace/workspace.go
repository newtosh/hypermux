package workspace

import (
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"io"
	"log"
	"os"
	"path/filepath"
	"sync"
	"time"
)

// debugMode enables debug logging
var debugMode = os.Getenv("DEBUG") != ""

func logDebug(format string, args ...interface{}) {
	if debugMode {
		log.Printf("[Workspace] "+format, args...)
	}
}

// generateWorkspaceHash creates a deterministic hash for a source directory
// This allows workspaces to be persistent and reused across sessions
func generateWorkspaceHash(sourceDir string) (string, error) {
	absPath, err := filepath.Abs(sourceDir)
	if err != nil {
		return "", fmt.Errorf("failed to get absolute path: %w", err)
	}

	hash := sha256.Sum256([]byte(absPath))
	// Use first 8 bytes as hex (16 characters) for readability
	return hex.EncodeToString(hash[:8]), nil
}

// getPersistentWorkspaceDir returns the base directory for persistent workspaces
func getPersistentWorkspaceDir() (string, error) {
	homeDir, err := os.UserHomeDir()
	if err != nil {
		return "", fmt.Errorf("failed to get home directory: %w", err)
	}
	return filepath.Join(homeDir, ".hypermux", "workspaces"), nil
}

// FileState tracks the state of a file for change detection
type FileState struct {
	RelPath     string    // Relative path from workspace root
	ModTime     time.Time // Last modification time
	Size        int64     // File size in bytes
	Hash        string    // SHA256 hash of content (computed on demand)
	IsDir       bool      // Whether this is a directory
	SourceMTime time.Time // Original source file mtime (for source change detection)
}

// FileChange represents a detected change in the workspace
type FileChange struct {
	RelPath    string
	ChangeType ChangeType
	OldState   *FileState // nil for new files
	NewState   *FileState // nil for deleted files
}

// ChangeType indicates the type of file change
type ChangeType int

const (
	ChangeAdded ChangeType = iota
	ChangeModified
	ChangeDeleted
)

func (c ChangeType) String() string {
	switch c {
	case ChangeAdded:
		return "added"
	case ChangeModified:
		return "modified"
	case ChangeDeleted:
		return "deleted"
	default:
		return "unknown"
	}
}

// Config holds workspace configuration
type Config struct {
	PollInterval time.Duration // How often to poll for changes (default 500ms)
	CreateBackup bool          // Create .bak files before applying changes
}

// DefaultConfig returns the default workspace configuration
func DefaultConfig() Config {
	return Config{
		PollInterval: 500 * time.Millisecond,
		CreateBackup: true,
	}
}

// EphemeralWorkspace manages an isolated temporary directory for an agent
type EphemeralWorkspace struct {
	ID             string                // Unique workspace identifier
	SourceDir      string                // Original source directory
	WorkDir        string                // Temporary workspace directory
	AgentName      string                // Name of the agent using this workspace
	Config         Config                // Workspace configuration
	ignore         *IgnorePatterns       // Ignore patterns
	fileStates     map[string]*FileState // Current file states (relPath -> state)
	mu             sync.RWMutex          // Protects fileStates
	created        time.Time             // When workspace was created
	sourceSnapshot map[string]*FileState // Snapshot of source files at creation time

	// Sync-related fields
	syncInProgress bool            // Prevents watcher false positives during sync
	conflictFiles  map[string]bool // relPath -> true for conflicting files
	lastSyncTime   time.Time       // When workspace was last synced
	syncMu         sync.RWMutex    // Protects sync state
}

// NewEphemeralWorkspace creates a new ephemeral workspace
func NewEphemeralWorkspace(sourceDir, agentName string, config Config) (*EphemeralWorkspace, error) {
	// Generate unique ID
	id := fmt.Sprintf("%s-%d", agentName, time.Now().UnixNano())

	// Create temp directory
	workDir, err := os.MkdirTemp("", fmt.Sprintf("hypermux-%s-", id))
	if err != nil {
		return nil, fmt.Errorf("failed to create temp directory: %w", err)
	}

	logDebug("Created workspace %s at %s", id, workDir)

	// Load ignore patterns from source directory
	ignore := NewIgnorePatterns()
	if err := ignore.LoadFromDir(sourceDir); err != nil {
		os.RemoveAll(workDir)
		return nil, fmt.Errorf("failed to load ignore patterns: %w", err)
	}

	logDebug("Loaded %d ignore patterns", ignore.PatternCount())

	ws := &EphemeralWorkspace{
		ID:             id,
		SourceDir:      sourceDir,
		WorkDir:        workDir,
		AgentName:      agentName,
		Config:         config,
		ignore:         ignore,
		fileStates:     make(map[string]*FileState),
		created:        time.Now(),
		sourceSnapshot: make(map[string]*FileState),
		conflictFiles:  make(map[string]bool),
	}

	// Copy source files to workspace
	if err := ws.copySourceToWorkspace(); err != nil {
		os.RemoveAll(workDir)
		return nil, fmt.Errorf("failed to copy source files: %w", err)
	}

	// Take snapshot of initial state
	if err := ws.refreshFileStates(); err != nil {
		os.RemoveAll(workDir)
		return nil, fmt.Errorf("failed to snapshot file states: %w", err)
	}

	logDebug("Workspace %s initialized with %d files", id, len(ws.fileStates))

	return ws, nil
}

// NewPersistentWorkspace creates or reuses a persistent workspace
// The workspace path is deterministic based on the source directory hash
func NewPersistentWorkspace(sourceDir, agentName string, config Config) (*EphemeralWorkspace, error) {
	// Generate deterministic hash
	projectHash, err := generateWorkspaceHash(sourceDir)
	if err != nil {
		return nil, fmt.Errorf("failed to generate workspace hash: %w", err)
	}

	// Generate workspace ID and path
	id := fmt.Sprintf("%s-%s", projectHash, agentName)
	baseDir, err := getPersistentWorkspaceDir()
	if err != nil {
		return nil, err
	}
	workDir := filepath.Join(baseDir, id)

	logDebug("Checking for existing workspace at %s", workDir)

	// Check if workspace already exists
	if _, err := os.Stat(workDir); err == nil {
		logDebug("Found existing workspace %s, reusing", id)
		return loadExistingWorkspace(workDir, sourceDir, agentName, id, config)
	} else if !os.IsNotExist(err) {
		return nil, fmt.Errorf("failed to check workspace existence: %w", err)
	}

	// Create new workspace
	logDebug("Creating new persistent workspace %s", id)

	// Create workspace directory
	if err := os.MkdirAll(workDir, 0755); err != nil {
		return nil, fmt.Errorf("failed to create workspace directory: %w", err)
	}

	// Load ignore patterns from source directory
	ignore := NewIgnorePatterns()
	if err := ignore.LoadFromDir(sourceDir); err != nil {
		os.RemoveAll(workDir)
		return nil, fmt.Errorf("failed to load ignore patterns: %w", err)
	}

	logDebug("Loaded %d ignore patterns", ignore.PatternCount())

	ws := &EphemeralWorkspace{
		ID:             id,
		SourceDir:      sourceDir,
		WorkDir:        workDir,
		AgentName:      agentName,
		Config:         config,
		ignore:         ignore,
		fileStates:     make(map[string]*FileState),
		created:        time.Now(),
		sourceSnapshot: make(map[string]*FileState),
		conflictFiles:  make(map[string]bool),
	}

	// Copy source files to workspace
	if err := ws.copySourceToWorkspace(); err != nil {
		os.RemoveAll(workDir)
		return nil, fmt.Errorf("failed to copy source files: %w", err)
	}

	// Take snapshot of initial state
	if err := ws.refreshFileStates(); err != nil {
		os.RemoveAll(workDir)
		return nil, fmt.Errorf("failed to snapshot file states: %w", err)
	}

	logDebug("Persistent workspace %s initialized with %d files", id, len(ws.fileStates))

	return ws, nil
}

// loadExistingWorkspace loads and reuses an existing workspace
func loadExistingWorkspace(workDir, sourceDir, agentName, id string, config Config) (*EphemeralWorkspace, error) {
	logDebug("Loading existing workspace from %s", workDir)

	// Load ignore patterns from source directory
	ignore := NewIgnorePatterns()
	if err := ignore.LoadFromDir(sourceDir); err != nil {
		return nil, fmt.Errorf("failed to load ignore patterns: %w", err)
	}

	ws := &EphemeralWorkspace{
		ID:             id,
		SourceDir:      sourceDir,
		WorkDir:        workDir,
		AgentName:      agentName,
		Config:         config,
		ignore:         ignore,
		fileStates:     make(map[string]*FileState),
		created:        time.Now(), // Use current time as "loaded" time
		sourceSnapshot: make(map[string]*FileState),
		conflictFiles:  make(map[string]bool),
	}

	// Refresh file states to load current workspace state
	if err := ws.refreshFileStates(); err != nil {
		return nil, fmt.Errorf("failed to load workspace state: %w", err)
	}

	logDebug("Loaded existing workspace %s with %d files", id, len(ws.fileStates))

	return ws, nil
}

// copySourceToWorkspace recursively copies files from source to workspace
func (ws *EphemeralWorkspace) copySourceToWorkspace() error {
	return filepath.Walk(ws.SourceDir, func(path string, info os.FileInfo, err error) error {
		if err != nil {
			return err
		}

		// Get relative path
		relPath, err := filepath.Rel(ws.SourceDir, path)
		if err != nil {
			return err
		}

		// Skip root
		if relPath == "." {
			return nil
		}

		// Check if should be ignored
		if ws.ignore.ShouldIgnore(relPath, info.IsDir()) {
			if info.IsDir() {
				logDebug("Skipping ignored directory: %s", relPath)
				return filepath.SkipDir
			}
			logDebug("Skipping ignored file: %s", relPath)
			return nil
		}

		destPath := filepath.Join(ws.WorkDir, relPath)

		if info.IsDir() {
			// Create directory
			if err := os.MkdirAll(destPath, info.Mode()); err != nil {
				return fmt.Errorf("failed to create directory %s: %w", relPath, err)
			}
		} else {
			// Copy file
			if err := copyFile(path, destPath, info.Mode()); err != nil {
				return fmt.Errorf("failed to copy file %s: %w", relPath, err)
			}

			// Store source file state for later comparison
			ws.sourceSnapshot[relPath] = &FileState{
				RelPath:     relPath,
				ModTime:     info.ModTime(),
				Size:        info.Size(),
				SourceMTime: info.ModTime(),
			}
		}

		return nil
	})
}

// copyFile copies a single file
func copyFile(src, dst string, mode os.FileMode) error {
	// Ensure parent directory exists
	if err := os.MkdirAll(filepath.Dir(dst), 0755); err != nil {
		return err
	}

	srcFile, err := os.Open(src)
	if err != nil {
		return err
	}
	defer srcFile.Close()

	dstFile, err := os.OpenFile(dst, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, mode)
	if err != nil {
		return err
	}
	defer dstFile.Close()

	_, err = io.Copy(dstFile, srcFile)
	return err
}

// refreshFileStates updates the file state map from the workspace directory
func (ws *EphemeralWorkspace) refreshFileStates() error {
	ws.mu.Lock()
	defer ws.mu.Unlock()

	newStates := make(map[string]*FileState)

	err := filepath.Walk(ws.WorkDir, func(path string, info os.FileInfo, err error) error {
		if err != nil {
			return err
		}

		relPath, err := filepath.Rel(ws.WorkDir, path)
		if err != nil {
			return err
		}

		if relPath == "." {
			return nil
		}

		// Skip ignored files (shouldn't exist but just in case)
		if ws.ignore.ShouldIgnore(relPath, info.IsDir()) {
			if info.IsDir() {
				return filepath.SkipDir
			}
			return nil
		}

		state := &FileState{
			RelPath: relPath,
			ModTime: info.ModTime(),
			Size:    info.Size(),
			IsDir:   info.IsDir(),
		}

		// Copy source mtime if we have it
		if orig, ok := ws.sourceSnapshot[relPath]; ok {
			state.SourceMTime = orig.SourceMTime
		}

		newStates[relPath] = state
		return nil
	})

	if err != nil {
		return err
	}

	ws.fileStates = newStates
	return nil
}

// DetectChanges compares current workspace state to initial state
func (ws *EphemeralWorkspace) DetectChanges() ([]FileChange, error) {
	ws.mu.Lock()
	defer ws.mu.Unlock()

	var changes []FileChange

	// Scan current workspace state
	currentStates := make(map[string]*FileState)
	err := filepath.Walk(ws.WorkDir, func(path string, info os.FileInfo, err error) error {
		if err != nil {
			// File might have been deleted during walk
			if os.IsNotExist(err) {
				return nil
			}
			return err
		}

		relPath, err := filepath.Rel(ws.WorkDir, path)
		if err != nil {
			return err
		}

		if relPath == "." || info.IsDir() {
			return nil
		}

		if ws.ignore.ShouldIgnore(relPath, false) {
			return nil
		}

		currentStates[relPath] = &FileState{
			RelPath: relPath,
			ModTime: info.ModTime(),
			Size:    info.Size(),
		}
		return nil
	})

	if err != nil {
		return nil, err
	}

	// Compare to source snapshot
	// Check for modified and deleted files
	for relPath, origState := range ws.sourceSnapshot {
		if origState.IsDir {
			continue
		}

		currentState, exists := currentStates[relPath]
		if !exists {
			// File was deleted
			changes = append(changes, FileChange{
				RelPath:    relPath,
				ChangeType: ChangeDeleted,
				OldState:   origState,
				NewState:   nil,
			})
		} else if currentState.ModTime != origState.ModTime || currentState.Size != origState.Size {
			// File was modified
			changes = append(changes, FileChange{
				RelPath:    relPath,
				ChangeType: ChangeModified,
				OldState:   origState,
				NewState:   currentState,
			})
		}
	}

	// Check for new files
	for relPath, currentState := range currentStates {
		if _, exists := ws.sourceSnapshot[relPath]; !exists {
			changes = append(changes, FileChange{
				RelPath:    relPath,
				ChangeType: ChangeAdded,
				OldState:   nil,
				NewState:   currentState,
			})
		}
	}

	return changes, nil
}

// GetWorkDir returns the workspace directory path
func (ws *EphemeralWorkspace) GetWorkDir() string {
	return ws.WorkDir
}

// GetSourceDir returns the source directory path
func (ws *EphemeralWorkspace) GetSourceDir() string {
	return ws.SourceDir
}

// CheckSourceChanged checks if a source file has changed since workspace creation
func (ws *EphemeralWorkspace) CheckSourceChanged(relPath string) (bool, error) {
	origState, exists := ws.sourceSnapshot[relPath]
	if !exists {
		// File didn't exist in source, so it can't have changed
		return false, nil
	}

	sourcePath := filepath.Join(ws.SourceDir, relPath)
	info, err := os.Stat(sourcePath)
	if err != nil {
		if os.IsNotExist(err) {
			// Source file was deleted
			return true, nil
		}
		return false, err
	}

	// Check if mtime or size changed
	if info.ModTime() != origState.SourceMTime || info.Size() != origState.Size {
		return true, nil
	}

	return false, nil
}

// ComputeFileHash computes SHA256 hash of a file
func ComputeFileHash(path string) (string, error) {
	f, err := os.Open(path)
	if err != nil {
		return "", err
	}
	defer f.Close()

	h := sha256.New()
	if _, err := io.Copy(h, f); err != nil {
		return "", err
	}

	return fmt.Sprintf("%x", h.Sum(nil)), nil
}

// Cleanup removes the workspace directory
func (ws *EphemeralWorkspace) Cleanup() error {
	logDebug("Cleaning up workspace %s", ws.ID)
	return os.RemoveAll(ws.WorkDir)
}

// Duration returns how long the workspace has been active
func (ws *EphemeralWorkspace) Duration() time.Duration {
	return time.Since(ws.created)
}

// FileCount returns the number of tracked files
func (ws *EphemeralWorkspace) FileCount() int {
	ws.mu.RLock()
	defer ws.mu.RUnlock()
	return len(ws.fileStates)
}

// Refresh re-copies source files to workspace (destructive - loses changes)
func (ws *EphemeralWorkspace) Refresh() error {
	logDebug("Refreshing workspace %s from source", ws.ID)

	// Clear workspace
	entries, err := os.ReadDir(ws.WorkDir)
	if err != nil {
		return err
	}

	for _, entry := range entries {
		if err := os.RemoveAll(filepath.Join(ws.WorkDir, entry.Name())); err != nil {
			return err
		}
	}

	// Clear state
	ws.mu.Lock()
	ws.fileStates = make(map[string]*FileState)
	ws.sourceSnapshot = make(map[string]*FileState)
	ws.mu.Unlock()

	// Reload ignore patterns (in case they changed)
	ws.ignore = NewIgnorePatterns()
	if err := ws.ignore.LoadFromDir(ws.SourceDir); err != nil {
		return err
	}

	// Re-copy files
	if err := ws.copySourceToWorkspace(); err != nil {
		return err
	}

	// Re-snapshot
	return ws.refreshFileStates()
}

// HasChanges returns true if there are any pending changes in the workspace
func (ws *EphemeralWorkspace) HasChanges() bool {
	changes, err := ws.DetectChanges()
	if err != nil {
		return false
	}
	return len(changes) > 0
}

// GetChangedFiles returns the list of changed files in the workspace
func (ws *EphemeralWorkspace) GetChangedFiles() []FileChange {
	changes, err := ws.DetectChanges()
	if err != nil {
		logDebug("Error detecting changes: %v", err)
		return nil
	}
	return changes
}

// Sync-related methods

// SetSyncInProgress sets the sync in progress flag
func (ws *EphemeralWorkspace) SetSyncInProgress(inProgress bool) {
	ws.syncMu.Lock()
	defer ws.syncMu.Unlock()
	ws.syncInProgress = inProgress
}

// IsSyncInProgress returns whether a sync is currently in progress
func (ws *EphemeralWorkspace) IsSyncInProgress() bool {
	ws.syncMu.RLock()
	defer ws.syncMu.RUnlock()
	return ws.syncInProgress
}

// AddConflict adds a file to the conflicts list
func (ws *EphemeralWorkspace) AddConflict(relPath string) {
	ws.syncMu.Lock()
	defer ws.syncMu.Unlock()
	ws.conflictFiles[relPath] = true
	logDebug("Added conflict: %s", relPath)
}

// RemoveConflict removes a file from the conflicts list
func (ws *EphemeralWorkspace) RemoveConflict(relPath string) {
	ws.syncMu.Lock()
	defer ws.syncMu.Unlock()
	delete(ws.conflictFiles, relPath)
	logDebug("Removed conflict: %s", relPath)
}

// HasConflict returns whether a file has a conflict
func (ws *EphemeralWorkspace) HasConflict(relPath string) bool {
	ws.syncMu.RLock()
	defer ws.syncMu.RUnlock()
	return ws.conflictFiles[relPath]
}

// GetConflicts returns the list of conflicting files
func (ws *EphemeralWorkspace) GetConflicts() []string {
	ws.syncMu.RLock()
	defer ws.syncMu.RUnlock()

	conflicts := make([]string, 0, len(ws.conflictFiles))
	for relPath := range ws.conflictFiles {
		conflicts = append(conflicts, relPath)
	}
	return conflicts
}

// GetConflictCount returns the number of conflicting files
func (ws *EphemeralWorkspace) GetConflictCount() int {
	ws.syncMu.RLock()
	defer ws.syncMu.RUnlock()
	return len(ws.conflictFiles)
}

// hasWorkspaceChanges checks if a file has uncommitted changes (used internally by sync manager)
func (ws *EphemeralWorkspace) hasWorkspaceChanges(relPath string) bool {
	ws.mu.RLock()
	defer ws.mu.RUnlock()

	// Get current workspace file state
	workspaceState, workspaceExists := ws.fileStates[relPath]

	// Get source snapshot state
	sourceState, sourceExists := ws.sourceSnapshot[relPath]

	// File exists in workspace but not in source snapshot (new file)
	if workspaceExists && !sourceExists {
		return true
	}

	// File deleted in workspace (exists in snapshot but not in workspace)
	if !workspaceExists && sourceExists {
		return true
	}

	// Both exist - check if modified
	if workspaceExists && sourceExists {
		// Compare modification times and sizes
		if workspaceState.ModTime != sourceState.ModTime || workspaceState.Size != sourceState.Size {
			return true
		}
	}

	// No changes detected
	return false
}

// SyncFromSource synchronizes specific files from source directory to workspace
func (ws *EphemeralWorkspace) SyncFromSource(files []string) error {
	logDebug("Syncing %d files from source to workspace %s", len(files), ws.ID)

	for _, relPath := range files {
		sourcePath := filepath.Join(ws.SourceDir, relPath)
		workPath := filepath.Join(ws.WorkDir, relPath)

		// Check if source file exists
		sourceInfo, err := os.Stat(sourcePath)
		if err != nil {
			if os.IsNotExist(err) {
				// Source file was deleted, remove from workspace
				if err := os.Remove(workPath); err != nil && !os.IsNotExist(err) {
					logDebug("Error removing %s: %v", relPath, err)
					return fmt.Errorf("failed to remove %s: %w", relPath, err)
				}
				logDebug("Removed deleted file: %s", relPath)
			} else {
				return fmt.Errorf("failed to stat source file %s: %w", relPath, err)
			}
		} else {
			// Copy source file to workspace
			// Ensure parent directory exists
			workDir := filepath.Dir(workPath)
			if err := os.MkdirAll(workDir, 0755); err != nil {
				return fmt.Errorf("failed to create directory %s: %w", workDir, err)
			}

			// Copy file (atomic operation: write to temp, then rename)
			tempPath := workPath + ".tmp"
			if err := copyFile(sourcePath, tempPath, sourceInfo.Mode()); err != nil {
				return fmt.Errorf("failed to copy %s: %w", relPath, err)
			}

			if err := os.Rename(tempPath, workPath); err != nil {
				os.Remove(tempPath) // Clean up temp file
				return fmt.Errorf("failed to rename %s: %w", relPath, err)
			}

			logDebug("Synced file: %s", relPath)
		}

		// Update source snapshot for this file
		ws.mu.Lock()
		if sourceInfo != nil {
			ws.sourceSnapshot[relPath] = &FileState{
				RelPath:     relPath,
				ModTime:     sourceInfo.ModTime(),
				Size:        sourceInfo.Size(),
				IsDir:       sourceInfo.IsDir(),
				SourceMTime: sourceInfo.ModTime(),
			}
		} else {
			// File was deleted, remove from snapshot
			delete(ws.sourceSnapshot, relPath)
		}
		ws.mu.Unlock()
	}

	// Update last sync time
	ws.syncMu.Lock()
	ws.lastSyncTime = time.Now()
	ws.syncMu.Unlock()

	logDebug("Sync completed for workspace %s", ws.ID)
	return nil
}
