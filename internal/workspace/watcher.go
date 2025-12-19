package workspace

import (
	"strings"
	"sync"
	"time"

	tea "github.com/charmbracelet/bubbletea"
)

// WatcherStats contains statistics about file changes
type WatcherStats struct {
	FilesModified int
	FilesAdded    int
	FilesDeleted  int
	LinesAdded    int
	LinesRemoved  int
}

// Total returns the total number of changed files
func (s WatcherStats) Total() int {
	return s.FilesModified + s.FilesAdded + s.FilesDeleted
}

// HasChanges returns true if there are any changes
func (s WatcherStats) HasChanges() bool {
	return s.Total() > 0
}

// Watcher polls an ephemeral workspace for file changes
type Watcher struct {
	workspace    *EphemeralWorkspace
	program      *tea.Program
	interval     time.Duration
	stopCh       chan struct{}
	running      bool
	mu           sync.Mutex
	lastStats    WatcherStats
	lastChanges  []FileChange
	diffComputer *DiffComputer
}

// NewWatcher creates a new file watcher for a workspace
func NewWatcher(ws *EphemeralWorkspace, program *tea.Program) *Watcher {
	return &Watcher{
		workspace:    ws,
		program:      program,
		interval:     ws.Config.PollInterval,
		stopCh:       make(chan struct{}),
		diffComputer: NewDiffComputer(ws),
	}
}

// Start begins polling for file changes
func (w *Watcher) Start() {
	w.mu.Lock()
	if w.running {
		w.mu.Unlock()
		return
	}
	w.running = true
	w.mu.Unlock()

	logDebug("Starting file watcher with %v interval", w.interval)

	go w.pollLoop()
}

// Stop stops the watcher
func (w *Watcher) Stop() {
	w.mu.Lock()
	if !w.running {
		w.mu.Unlock()
		return
	}
	w.running = false
	w.mu.Unlock()

	close(w.stopCh)
	logDebug("Stopped file watcher")
}

// pollLoop is the main polling loop
func (w *Watcher) pollLoop() {
	ticker := time.NewTicker(w.interval)
	defer ticker.Stop()

	for {
		select {
		case <-w.stopCh:
			return
		case <-ticker.C:
			w.checkForChanges()
		}
	}
}

// checkForChanges detects changes and sends messages
func (w *Watcher) checkForChanges() {
	changes, err := w.workspace.DetectChanges()
	if err != nil {
		logDebug("Error detecting changes: %v", err)
		return
	}

	// Compute stats, filtering out files with no actual changes
	stats := WatcherStats{}
	actualChanges := make([]FileChange, 0, len(changes))

	for _, change := range changes {
		// Skip .git directory changes - these are side effects of git operations
		// and should not be tracked as user changes
		if isGitFile(change.RelPath) {
			continue
		}

		switch change.ChangeType {
		case ChangeAdded:
			stats.FilesAdded++
			actualChanges = append(actualChanges, change)
		case ChangeDeleted:
			stats.FilesDeleted++
			actualChanges = append(actualChanges, change)
			// For deleted files, count all lines as removed
			srcPath := w.workspace.SourceDir + "/" + change.RelPath
			lines, _ := countFileLines(srcPath)
			stats.LinesRemoved += lines
		case ChangeModified:
			// For modified files, compute diff to check for actual changes
			diffResult, err := w.diffComputer.ComputeFileDiff(change.RelPath)
			if err == nil && (diffResult.LinesAdded > 0 || diffResult.LinesRemoved > 0) {
				stats.FilesModified++
				stats.LinesAdded += diffResult.LinesAdded
				stats.LinesRemoved += diffResult.LinesRemoved
				actualChanges = append(actualChanges, change)
			}
			// Skip files with no actual line changes
		}
	}

	// Check if stats changed
	w.mu.Lock()
	changed := stats != w.lastStats
	w.lastStats = stats
	w.lastChanges = actualChanges // Use filtered changes
	w.mu.Unlock()

	// Send message if changes detected
	if changed && w.program != nil {
		w.program.Send(FileChangedMsg{
			WorkspaceID: w.workspace.ID,
			Stats:       stats,
			Changes:     actualChanges, // Use filtered changes
		})
	}
}

// GetStats returns the current watcher statistics
func (w *Watcher) GetStats() WatcherStats {
	w.mu.Lock()
	defer w.mu.Unlock()
	return w.lastStats
}

// GetChanges returns the current list of changes
func (w *Watcher) GetChanges() []FileChange {
	w.mu.Lock()
	defer w.mu.Unlock()
	
	// Return a copy to avoid race conditions
	result := make([]FileChange, len(w.lastChanges))
	copy(result, w.lastChanges)
	return result
}

// ForceCheck immediately checks for changes without waiting for the next poll
func (w *Watcher) ForceCheck() {
	go w.checkForChanges()
}

// SetInterval changes the polling interval
func (w *Watcher) SetInterval(interval time.Duration) {
	w.mu.Lock()
	w.interval = interval
	w.mu.Unlock()
	
	// Restart if running to apply new interval
	if w.running {
		w.Stop()
		w.stopCh = make(chan struct{})
		w.Start()
	}
}

// isGitFile checks if a file path is within the .git directory
func isGitFile(relPath string) bool {
	// Check if path starts with .git/ or is exactly .git
	return relPath == ".git" || strings.HasPrefix(relPath, ".git/") || strings.HasPrefix(relPath, ".git\\")
}

// countFileLines counts the number of lines in a file
func countFileLines(path string) (int, error) {
	content, err := readFileContent(path)
	if err != nil {
		return 0, err
	}
	
	lines := 1
	for _, b := range content {
		if b == '\n' {
			lines++
		}
	}
	return lines, nil
}

// FileChangedMsg is sent when file changes are detected
type FileChangedMsg struct {
	WorkspaceID string
	Stats       WatcherStats
	Changes     []FileChange
}
