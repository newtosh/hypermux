package workspace

import (
	"bufio"
	"os"
	"path/filepath"
	"strings"
)

// IgnorePatterns manages .gitignore and .hypermuxignore patterns
type IgnorePatterns struct {
	patterns []ignorePattern
}

type ignorePattern struct {
	pattern  string
	negation bool // patterns starting with ! are negations
	dirOnly  bool // patterns ending with / match only directories
}

// NewIgnorePatterns creates a new ignore patterns manager
func NewIgnorePatterns() *IgnorePatterns {
	return &IgnorePatterns{
		patterns: make([]ignorePattern, 0),
	}
}

// LoadFromDir loads .gitignore and .hypermuxignore from a directory
func (ip *IgnorePatterns) LoadFromDir(dir string) error {
	// Load .gitignore first
	gitignorePath := filepath.Join(dir, ".gitignore")
	if err := ip.loadFile(gitignorePath); err != nil && !os.IsNotExist(err) {
		return err
	}

	// Load .hypermuxignore (takes precedence for additional patterns)
	hypermuxIgnorePath := filepath.Join(dir, ".hypermuxignore")
	if err := ip.loadFile(hypermuxIgnorePath); err != nil && !os.IsNotExist(err) {
		return err
	}

	// Add default patterns that should always be ignored
	ip.addDefaultPatterns()

	return nil
}

// loadFile loads patterns from a single ignore file
func (ip *IgnorePatterns) loadFile(path string) error {
	file, err := os.Open(path)
	if err != nil {
		return err
	}
	defer file.Close()

	scanner := bufio.NewScanner(file)
	for scanner.Scan() {
		line := scanner.Text()
		ip.addPattern(line)
	}

	return scanner.Err()
}

// addPattern adds a single pattern
func (ip *IgnorePatterns) addPattern(line string) {
	// Trim whitespace
	line = strings.TrimSpace(line)

	// Skip empty lines and comments
	if line == "" || strings.HasPrefix(line, "#") {
		return
	}

	pattern := ignorePattern{
		pattern: line,
	}

	// Check for negation
	if strings.HasPrefix(line, "!") {
		pattern.negation = true
		pattern.pattern = strings.TrimPrefix(line, "!")
	}

	// Check for directory-only pattern
	if strings.HasSuffix(pattern.pattern, "/") {
		pattern.dirOnly = true
		pattern.pattern = strings.TrimSuffix(pattern.pattern, "/")
	}

	ip.patterns = append(ip.patterns, pattern)
}

// addDefaultPatterns adds patterns that should always be ignored
func (ip *IgnorePatterns) addDefaultPatterns() {
	defaults := []string{
		// NOTE: .git is NOT excluded - agents need git history access
		"node_modules",
		"node_modules/",
		"__pycache__",
		"__pycache__/",
		".DS_Store",
		"*.pyc",
		"*.pyo",
		".env",
		".venv",
		"venv/",
		".hypermux_*",
		// Backup files created by hypermux
		"*.bak",
	}

	for _, d := range defaults {
		ip.addPattern(d)
	}
}

// ShouldIgnore checks if a path should be ignored
// relPath should be relative to the root directory
func (ip *IgnorePatterns) ShouldIgnore(relPath string, isDir bool) bool {
	ignored := false

	for _, p := range ip.patterns {
		if p.dirOnly && !isDir {
			continue
		}

		if ip.matchPattern(p.pattern, relPath, isDir) {
			if p.negation {
				ignored = false
			} else {
				ignored = true
			}
		}
	}

	return ignored
}

// matchPattern checks if a pattern matches a path
func (ip *IgnorePatterns) matchPattern(pattern, relPath string, isDir bool) bool {
	// Handle patterns with leading /
	if strings.HasPrefix(pattern, "/") {
		pattern = strings.TrimPrefix(pattern, "/")
		// Must match from root
		matched, _ := filepath.Match(pattern, relPath)
		return matched
	}

	// Get the base name for simple patterns
	baseName := filepath.Base(relPath)

	// If pattern contains /, it should match the full path
	if strings.Contains(pattern, "/") {
		// Try to match against the relative path
		matched, _ := filepath.Match(pattern, relPath)
		if matched {
			return true
		}
		// Also try matching the suffix of the path
		parts := strings.Split(relPath, string(filepath.Separator))
		for i := range parts {
			subPath := filepath.Join(parts[i:]...)
			matched, _ := filepath.Match(pattern, subPath)
			if matched {
				return true
			}
		}
		return false
	}

	// Simple pattern - match against basename
	matched, _ := filepath.Match(pattern, baseName)
	if matched {
		return true
	}

	// Also try matching full path for patterns like "*.log"
	matched, _ = filepath.Match(pattern, relPath)
	return matched
}

// AddPattern adds an additional pattern at runtime
func (ip *IgnorePatterns) AddPattern(pattern string) {
	ip.addPattern(pattern)
}

// PatternCount returns the number of patterns loaded
func (ip *IgnorePatterns) PatternCount() int {
	return len(ip.patterns)
}
