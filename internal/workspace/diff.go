package workspace

import (
	"bufio"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"
)

// DiffResult contains the result of diffing a single file
type DiffResult struct {
	RelPath      string
	ChangeType   ChangeType
	LinesAdded   int
	LinesRemoved int
	Hunks        []DiffHunk
	SourcePath   string // Path to original file
	WorkPath     string // Path to modified file
}

// DiffHunk represents a section of changes in a diff
type DiffHunk struct {
	OldStart int      // Starting line in original file
	OldLines int      // Number of lines in original
	NewStart int      // Starting line in new file
	NewLines int      // Number of lines in new
	Lines    []DiffLine
}

// DiffLine represents a single line in a diff
type DiffLine struct {
	Type    DiffLineType
	Content string
}

// DiffLineType indicates whether a line is context, added, or removed
type DiffLineType int

const (
	DiffLineContext DiffLineType = iota
	DiffLineAdded
	DiffLineRemoved
)

// ApplyResult contains the result of applying a change
type ApplyResult struct {
	RelPath        string
	Success        bool
	Error          error
	BackupPath     string // Path to .bak file if backup was created
	SourceModified bool   // True if source was modified since workspace creation
}

// DiffComputer computes diffs between source and workspace files
type DiffComputer struct {
	workspace *EphemeralWorkspace
}

// NewDiffComputer creates a new diff computer
func NewDiffComputer(ws *EphemeralWorkspace) *DiffComputer {
	return &DiffComputer{
		workspace: ws,
	}
}

// ComputeFileDiff computes the diff for a single file
func (dc *DiffComputer) ComputeFileDiff(relPath string) (*DiffResult, error) {
	sourcePath := filepath.Join(dc.workspace.SourceDir, relPath)
	workPath := filepath.Join(dc.workspace.WorkDir, relPath)

	result := &DiffResult{
		RelPath:    relPath,
		SourcePath: sourcePath,
		WorkPath:   workPath,
	}

	sourceExists := fileExists(sourcePath)
	workExists := fileExists(workPath)

	if !sourceExists && workExists {
		// New file
		result.ChangeType = ChangeAdded
		lines, err := countFileLines(workPath)
		if err != nil {
			return nil, err
		}
		result.LinesAdded = lines

		// Create hunk showing all lines as added
		content, err := readFileLines(workPath)
		if err != nil {
			return nil, err
		}
		hunk := DiffHunk{
			OldStart: 0,
			OldLines: 0,
			NewStart: 1,
			NewLines: len(content),
		}
		for _, line := range content {
			hunk.Lines = append(hunk.Lines, DiffLine{
				Type:    DiffLineAdded,
				Content: line,
			})
		}
		result.Hunks = []DiffHunk{hunk}

	} else if sourceExists && !workExists {
		// Deleted file
		result.ChangeType = ChangeDeleted
		lines, err := countFileLines(sourcePath)
		if err != nil {
			return nil, err
		}
		result.LinesRemoved = lines

		// Create hunk showing all lines as removed
		content, err := readFileLines(sourcePath)
		if err != nil {
			return nil, err
		}
		hunk := DiffHunk{
			OldStart: 1,
			OldLines: len(content),
			NewStart: 0,
			NewLines: 0,
		}
		for _, line := range content {
			hunk.Lines = append(hunk.Lines, DiffLine{
				Type:    DiffLineRemoved,
				Content: line,
			})
		}
		result.Hunks = []DiffHunk{hunk}

	} else if sourceExists && workExists {
		// Modified file - compute line-by-line diff
		result.ChangeType = ChangeModified
		hunks, added, removed, err := dc.computeLineDiff(sourcePath, workPath)
		if err != nil {
			return nil, err
		}
		result.Hunks = hunks
		result.LinesAdded = added
		result.LinesRemoved = removed
	}

	return result, nil
}

// computeLineDiff computes a simple line-based diff using longest common subsequence
func (dc *DiffComputer) computeLineDiff(sourcePath, workPath string) ([]DiffHunk, int, int, error) {
	sourceLines, err := readFileLines(sourcePath)
	if err != nil {
		return nil, 0, 0, err
	}

	workLines, err := readFileLines(workPath)
	if err != nil {
		return nil, 0, 0, err
	}

	// Simple diff algorithm using edit distance approach
	// For MVP, we use a simplified approach that groups consecutive changes
	hunks, added, removed := simpleDiff(sourceLines, workLines)
	return hunks, added, removed, nil
}

// simpleDiff performs a simple line-by-line diff
func simpleDiff(oldLines, newLines []string) ([]DiffHunk, int, int) {
	// Use Myers diff algorithm approximation
	// For simplicity, we'll use a basic LCS-based approach
	
	lcs := longestCommonSubsequence(oldLines, newLines)
	
	var hunks []DiffHunk
	var currentHunk *DiffHunk
	
	oldIdx, newIdx, lcsIdx := 0, 0, 0
	added, removed := 0, 0
	contextLines := 3 // Lines of context around changes
	
	for oldIdx < len(oldLines) || newIdx < len(newLines) {
		// Check if current lines match LCS
		var oldMatch, newMatch bool
		if lcsIdx < len(lcs) {
			if oldIdx < len(oldLines) && oldLines[oldIdx] == lcs[lcsIdx] {
				oldMatch = true
			}
			if newIdx < len(newLines) && newLines[newIdx] == lcs[lcsIdx] {
				newMatch = true
			}
		}
		
		if oldMatch && newMatch {
			// Both match - context line
			if currentHunk != nil {
				currentHunk.Lines = append(currentHunk.Lines, DiffLine{
					Type:    DiffLineContext,
					Content: oldLines[oldIdx],
				})
				currentHunk.OldLines++
				currentHunk.NewLines++
			}
			oldIdx++
			newIdx++
			lcsIdx++
		} else {
			// Start new hunk if needed
			if currentHunk == nil {
				currentHunk = &DiffHunk{
					OldStart: oldIdx + 1,
					NewStart: newIdx + 1,
				}
			}
			
			if !oldMatch && oldIdx < len(oldLines) {
				// Line removed from old
				currentHunk.Lines = append(currentHunk.Lines, DiffLine{
					Type:    DiffLineRemoved,
					Content: oldLines[oldIdx],
				})
				currentHunk.OldLines++
				removed++
				oldIdx++
			} else if !newMatch && newIdx < len(newLines) {
				// Line added in new
				currentHunk.Lines = append(currentHunk.Lines, DiffLine{
					Type:    DiffLineAdded,
					Content: newLines[newIdx],
				})
				currentHunk.NewLines++
				added++
				newIdx++
			}
		}
		
		// Close hunk if we've had enough context after changes
		if currentHunk != nil && oldMatch && newMatch {
			contextCount := 0
			for i := len(currentHunk.Lines) - 1; i >= 0 && currentHunk.Lines[i].Type == DiffLineContext; i-- {
				contextCount++
			}
			if contextCount >= contextLines {
				hunks = append(hunks, *currentHunk)
				currentHunk = nil
			}
		}
	}
	
	// Close final hunk
	if currentHunk != nil {
		hunks = append(hunks, *currentHunk)
	}
	
	return hunks, added, removed
}

// longestCommonSubsequence finds the LCS of two string slices
func longestCommonSubsequence(a, b []string) []string {
	m, n := len(a), len(b)
	
	// Create DP table
	dp := make([][]int, m+1)
	for i := range dp {
		dp[i] = make([]int, n+1)
	}
	
	// Fill DP table
	for i := 1; i <= m; i++ {
		for j := 1; j <= n; j++ {
			if a[i-1] == b[j-1] {
				dp[i][j] = dp[i-1][j-1] + 1
			} else {
				dp[i][j] = max(dp[i-1][j], dp[i][j-1])
			}
		}
	}
	
	// Backtrack to find LCS
	lcs := make([]string, 0, dp[m][n])
	i, j := m, n
	for i > 0 && j > 0 {
		if a[i-1] == b[j-1] {
			lcs = append([]string{a[i-1]}, lcs...)
			i--
			j--
		} else if dp[i-1][j] > dp[i][j-1] {
			i--
		} else {
			j--
		}
	}
	
	return lcs
}

// ApplyChange applies a change from workspace to source directory
func (dc *DiffComputer) ApplyChange(relPath string) (*ApplyResult, error) {
	result := &ApplyResult{
		RelPath: relPath,
	}

	sourcePath := filepath.Join(dc.workspace.SourceDir, relPath)
	workPath := filepath.Join(dc.workspace.WorkDir, relPath)

	// Check if source has changed since workspace creation
	changed, err := dc.workspace.CheckSourceChanged(relPath)
	if err != nil {
		result.Error = fmt.Errorf("failed to check source: %w", err)
		return result, result.Error
	}
	result.SourceModified = changed

	// If source changed, we should warn the user
	if changed {
		logDebug("Warning: source file %s has been modified since workspace creation", relPath)
	}

	workExists := fileExists(workPath)
	sourceExists := fileExists(sourcePath)

	if !workExists {
		// File was deleted in workspace - delete from source
		if sourceExists {
			// Create backup if configured
			if dc.workspace.Config.CreateBackup {
				backupPath := sourcePath + ".bak"
				if err := copyFile(sourcePath, backupPath, 0644); err != nil {
					result.Error = fmt.Errorf("failed to create backup: %w", err)
					return result, result.Error
				}
				result.BackupPath = backupPath
				logDebug("Created backup: %s", backupPath)
			}

			if err := os.Remove(sourcePath); err != nil {
				result.Error = fmt.Errorf("failed to delete source: %w", err)
				return result, result.Error
			}
		}
	} else {
		// File exists in workspace - copy to source
		// Create backup if source exists and backup is configured
		if sourceExists && dc.workspace.Config.CreateBackup {
			backupPath := sourcePath + ".bak"
			if err := copyFile(sourcePath, backupPath, 0644); err != nil {
				result.Error = fmt.Errorf("failed to create backup: %w", err)
				return result, result.Error
			}
			result.BackupPath = backupPath
			logDebug("Created backup: %s", backupPath)
		}

		// Ensure parent directory exists
		if err := os.MkdirAll(filepath.Dir(sourcePath), 0755); err != nil {
			result.Error = fmt.Errorf("failed to create directory: %w", err)
			return result, result.Error
		}

		// Copy file
		info, err := os.Stat(workPath)
		if err != nil {
			result.Error = fmt.Errorf("failed to stat workspace file: %w", err)
			return result, result.Error
		}

		if err := copyFile(workPath, sourcePath, info.Mode()); err != nil {
			result.Error = fmt.Errorf("failed to copy file: %w", err)
			return result, result.Error
		}
	}

	// Update source snapshot to reflect the applied change
	if workExists {
		info, _ := os.Stat(sourcePath)
		dc.workspace.sourceSnapshot[relPath] = &FileState{
			RelPath:     relPath,
			ModTime:     info.ModTime(),
			Size:        info.Size(),
			SourceMTime: info.ModTime(),
		}
	} else {
		delete(dc.workspace.sourceSnapshot, relPath)
	}

	result.Success = true
	logDebug("Applied change: %s", relPath)
	return result, nil
}

// DropChange discards a change in the workspace (reverts to source)
func (dc *DiffComputer) DropChange(relPath string) error {
	sourcePath := filepath.Join(dc.workspace.SourceDir, relPath)
	workPath := filepath.Join(dc.workspace.WorkDir, relPath)

	sourceExists := fileExists(sourcePath)

	if sourceExists {
		// Copy source back to workspace
		info, err := os.Stat(sourcePath)
		if err != nil {
			return fmt.Errorf("failed to stat source: %w", err)
		}
		if err := copyFile(sourcePath, workPath, info.Mode()); err != nil {
			return fmt.Errorf("failed to copy source to workspace: %w", err)
		}
	} else {
		// Source doesn't exist - remove from workspace
		if err := os.Remove(workPath); err != nil && !os.IsNotExist(err) {
			return fmt.Errorf("failed to remove workspace file: %w", err)
		}
	}

	logDebug("Dropped change: %s", relPath)
	return nil
}

// ComputeAllDiffs computes diffs for all changed files
func (dc *DiffComputer) ComputeAllDiffs() ([]*DiffResult, error) {
	changes, err := dc.workspace.DetectChanges()
	if err != nil {
		return nil, err
	}

	var results []*DiffResult
	for _, change := range changes {
		result, err := dc.ComputeFileDiff(change.RelPath)
		if err != nil {
			logDebug("Error computing diff for %s: %v", change.RelPath, err)
			continue
		}
		// Skip files with no actual line changes (touched but not modified)
		if result.LinesAdded == 0 && result.LinesRemoved == 0 && result.ChangeType == ChangeModified {
			logDebug("Skipping %s: no actual line changes", change.RelPath)
			continue
		}
		results = append(results, result)
	}

	return results, nil
}

// FormatUnifiedDiff formats a diff result as a unified diff string
func FormatUnifiedDiff(diff *DiffResult) string {
	var sb strings.Builder

	// Header
	sb.WriteString(fmt.Sprintf("--- a/%s\n", diff.RelPath))
	sb.WriteString(fmt.Sprintf("+++ b/%s\n", diff.RelPath))

	for _, hunk := range diff.Hunks {
		// Hunk header
		sb.WriteString(fmt.Sprintf("@@ -%d,%d +%d,%d @@\n",
			hunk.OldStart, hunk.OldLines,
			hunk.NewStart, hunk.NewLines))

		for _, line := range hunk.Lines {
			switch line.Type {
			case DiffLineContext:
				sb.WriteString(" " + line.Content + "\n")
			case DiffLineAdded:
				sb.WriteString("+" + line.Content + "\n")
			case DiffLineRemoved:
				sb.WriteString("-" + line.Content + "\n")
			}
		}
	}

	return sb.String()
}

// Helper functions

func fileExists(path string) bool {
	_, err := os.Stat(path)
	return err == nil
}

func readFileContent(path string) ([]byte, error) {
	return os.ReadFile(path)
}

// isBinaryFile checks if a file appears to be binary by reading the first 512 bytes
func isBinaryFile(path string) bool {
	file, err := os.Open(path)
	if err != nil {
		return false
	}
	defer file.Close()

	// Read first 512 bytes (or less if file is smaller)
	buf := make([]byte, 512)
	n, err := file.Read(buf)
	if err != nil && n == 0 {
		return false
	}
	buf = buf[:n]

	// Check for null bytes (strong indicator of binary)
	for _, b := range buf {
		if b == 0 {
			return true
		}
	}

	// Check for high percentage of non-printable characters
	nonPrintable := 0
	for _, b := range buf {
		// Count non-printable characters (excluding common whitespace)
		if b < 32 && b != '\t' && b != '\n' && b != '\r' {
			nonPrintable++
		} else if b > 126 && b < 160 {
			nonPrintable++
		}
	}

	// If more than 30% non-printable, consider it binary
	return float64(nonPrintable)/float64(len(buf)) > 0.3
}

func readFileLines(path string) ([]string, error) {
	// Check if file is binary first
	if isBinaryFile(path) {
		return []string{"[Binary file]"}, nil
	}

	file, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer file.Close()

	var lines []string
	scanner := bufio.NewScanner(file)
	for scanner.Scan() {
		lines = append(lines, scanner.Text())
	}

	return lines, scanner.Err()
}

// max returns the larger of two integers
func max(a, b int) int {
	if a > b {
		return a
	}
	return b
}

// DiffReadyMsg is sent when diffs have been computed
type DiffReadyMsg struct {
	WorkspaceID string
	Diffs       []*DiffResult
	Timestamp   time.Time
}

// ChangeAppliedMsg is sent when a change has been applied
type ChangeAppliedMsg struct {
	WorkspaceID string
	RelPath     string
	Result      *ApplyResult
}

// ChangeDroppedMsg is sent when a change has been dropped
type ChangeDroppedMsg struct {
	WorkspaceID string
	RelPath     string
	Success     bool
	Error       error
}
