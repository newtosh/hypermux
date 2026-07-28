package main

import (
	"flag"
	"fmt"
	"os"
	"path/filepath"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/newtosh/hypermux/internal/app"
)

func main() {
	// Parse CLI flags
	var projectDir string
	flag.StringVar(&projectDir, "dir", "", "Project directory to use (defaults to current directory)")
	flag.StringVar(&projectDir, "d", "", "Project directory to use (shorthand)")
	flag.Parse()

	// Resolve project directory
	if projectDir == "" {
		// Check for positional argument
		if flag.NArg() > 0 {
			projectDir = flag.Arg(0)
		}
	}

	// Convert to absolute path if provided
	if projectDir != "" {
		absPath, err := filepath.Abs(projectDir)
		if err != nil {
			fmt.Fprintf(os.Stderr, "Error resolving project directory: %v\n", err)
			os.Exit(1)
		}
		// Verify directory exists
		if info, err := os.Stat(absPath); err != nil || !info.IsDir() {
			fmt.Fprintf(os.Stderr, "Error: %s is not a valid directory\n", projectDir)
			os.Exit(1)
		}
		projectDir = absPath
	}

	// Enable debug logging if DEBUG env var is set
	if os.Getenv("DEBUG") != "" {
		f, err := tea.LogToFile("hypermux-debug.log", "debug")
		if err != nil {
			fmt.Fprintf(os.Stderr, "Error setting up logging: %v\n", err)
			os.Exit(1)
		}
		defer f.Close()
	}

	// Check for test mode
	testMode := os.Getenv("HYPERMUX_TEST") != ""

	// Create application model (pointer so we can set program later)
	model := app.New(testMode, projectDir)

	// Create program with options
	p := tea.NewProgram(
		&model,                   // Pass pointer to model
		tea.WithAltScreen(),      // Use alternate screen buffer
		tea.WithMouseAllMotion(), // Mouse wheel + cell motion for pane scrollback
	)

	// Set program reference for agent communication
	model.SetProgram(p)

	// Run the program
	if _, err := p.Run(); err != nil {
		fmt.Fprintf(os.Stderr, "Error running HyperMux: %v\n", err)
		os.Exit(1)
	}
}
