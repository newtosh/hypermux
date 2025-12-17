package main

import (
	"fmt"
	"os"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/jonn/hypermux/internal/app"
)

func main() {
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
	model := app.New(testMode)

	// Create program with options
	p := tea.NewProgram(
		&model,                    // Pass pointer to model
		tea.WithAltScreen(),       // Use alternate screen buffer
		tea.WithMouseCellMotion(), // Enable mouse support
	)

	// Set program reference for agent communication
	model.SetProgram(p)

	// Run the program
	if _, err := p.Run(); err != nil {
		fmt.Fprintf(os.Stderr, "Error running HyperMux: %v\n", err)
		os.Exit(1)
	}
}
