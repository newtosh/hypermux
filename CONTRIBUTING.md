# Contributing to HyperMux

Thank you for your interest in contributing to HyperMux! This document provides guidelines and instructions for contributing.

## Code of Conduct

By participating in this project, you agree to maintain a respectful and collaborative environment.

## Getting Started

### Prerequisites

- Go 1.21 or higher
- A [Nerd Font](https://www.nerdfonts.com/) patched font installed and configured in your terminal (see [FONTS.md](FONTS.md))
- At least one AI CLI tool (Claude Code, GitHub Copilot CLI, or OpenAI Codex)
- Git
- (Optional) golangci-lint for linting: https://golangci-lint.run/usage/install/
- (Optional) goimports for import formatting: `go install golang.org/x/tools/cmd/goimports@latest`
- (Optional) pre-commit for automated checks: `pip install pre-commit`

### Setting Up Your Development Environment

1. Clone the repository
```bash
git clone https://github.com/jonn/hypermux.git
cd hypermux
```

2. Install dependencies
```bash
go mod download
```

3. Build the project
```bash
make build
# or: go build -o hypermux ./cmd/hypermux
```

4. (Optional) Set up pre-commit hooks
```bash
# Using pre-commit framework (recommended)
pip install pre-commit
pre-commit install

# Or use the basic git hook (already in place)
# The hook at .git/hooks/pre-commit runs automatically
```

## Project Architecture

HyperMux follows a clean architecture with separation of concerns:

### Directory Structure

```
hypermux/
├── cmd/hypermux/          # Application entry point
│   └── main.go           # Main function, initialization
├── internal/             # Private application code
│   ├── app/              # Core application logic
│   │   └── model.go      # Bubbletea Model (main state machine)
│   ├── agent/            # Agent implementations
│   │   ├── agent.go      # Agent interface, ClaudeAgent, CopilotAgent, CodexAgent
│   │   └── mock.go       # MockAgent for testing
│   ├── components/       # UI components
│   │   ├── diffviewer/   # Diff viewer with syntax highlighting
│   │   ├── help/         # Help overlay component
│   │   ├── input/        # Command input & prompt input
│   │   ├── pane/         # Agent pane rendering
│   │   └── statusbar/    # Status bar component
│   ├── messages/         # Bubbletea message types
│   │   └── messages.go   # Custom messages for async events
│   ├── styles/           # UI theming
│   │   └── theme.go      # Color palette and lipgloss styles
│   └── workspace/        # Workspace management
│       ├── workspace.go  # EphemeralWorkspace implementation
│       ├── watcher.go    # File system watcher
│       ├── diff.go       # Diff computation
│       ├── ignore.go     # .gitignore/.hxignore parsing
│       ├── sync.go       # Multi-agent sync manager
│       └── conflict.go   # Conflict detection
├── pkg/                  # Public/reusable packages
│   ├── ansi/            # ANSI escape sequence handling
│   │   └── strip.go     # Strip ANSI codes from strings
│   └── vterm/           # Virtual terminal emulator
│       └── emulator.go  # VT100/VT220 emulation
└── go.mod               # Go module definition
```

### Key Components

#### 1. Application Model (`internal/app/model.go`)
- Implements Bubbletea's `tea.Model` interface
- Central state machine managing all UI components
- Handles multi-pane layout, focus management, command routing
- Coordinates agents, workspaces, and watchers

#### 2. Agent System (`internal/agent/`)
- **Interface**: `Agent` defines Start(), Stop(), SendInput(), SendRawInput(), Resize()
- **Implementations**: ClaudeAgent, CopilotAgent, CodexAgent, MockAgent
- Each agent manages:
  - PTY (pseudo-terminal) for interactive CLI
  - Virtual terminal emulator for ANSI rendering
  - Async output streaming via Bubbletea messages

#### 3. Workspace System (`internal/workspace/`)
- **EphemeralWorkspace**: Temporary git-tracked workspace per agent
- **Watcher**: Polls file changes every 500ms, sends notifications
- **DiffComputer**: Computes git diffs for the diff viewer
- **SyncManager**: Coordinates multi-agent workspace synchronization
- **ConflictDetector**: Detects uncommitted changes before sync

#### 4. UI Components (`internal/components/`)
- **Pane**: Renders agent output, handles scrolling, displays workspace stats
- **Input**: Dual-mode (prompt/command) input with history
- **DiffViewer**: Syntax-highlighted diff viewer with apply/drop actions
- **StatusBar**: Shows session info, agent count, help shortcuts
- **Help**: Overlay showing command list and keybindings

#### 5. Message System (`internal/messages/`)
Async communication via Bubbletea messages:
- `AgentOutputMsg`: Streamed output from agent
- `AgentStatusChangedMsg`: Idle, Processing, WaitingInput, Completed, Error
- `WorkspaceFileChangedMsg`: File modified, added, or deleted
- `WorkspaceSyncRequestMsg`/`CompletedMsg`/`ConflictMsg`: Multi-agent sync

### Data Flow

1. **User Input** → Input component → Model.Update()
2. **Command Processing** → handleCommandInput() → Agent/Workspace operations
3. **Agent Output** → PTY → VTerm emulator → AgentOutputMsg → Pane
4. **File Changes** → Watcher → WorkspaceFileChangedMsg → Pane stats update
5. **Window Resize** → tea.WindowSizeMsg → resizeAllAgents() → PTY resize

### Multi-Pane Architecture

- Start with 2 empty panes by default
- `:start` command fills empty panes first, then creates new ones
- Each pane has independent:
  - Agent instance
  - EphemeralWorkspace
  - File watcher
  - PTY with dynamic dimensions
- Focus management: Ctrl+Left/Right to switch panes, Tab to switch prompt/pane
- Color coding:
  - Orange (linked to global prompt)
  - Blue (focused pane)
  - Yellow (scroll mode active)
  - Grey (inactive)
- Scroll mode: Ctrl+B,S to navigate output history with vim keys (g/G/j/k)

## Making Changes

### Development Workflow

1. Create a new branch for your changes
```bash
git checkout -b feature/my-feature
```

2. Make your modifications following the architecture

3. Format and lint your code
```bash
make fmt      # Format code
make lint     # Run linters
make test     # Run tests
# or run all: make check
```

4. Test your changes thoroughly
```bash
make run      # Build and run
make dev      # Run with DEBUG=1 for logging
```

5. Commit your changes (pre-commit hook runs automatically)
```bash
git add .
git commit -m "Description of changes"
```

6. Push and submit a pull request
```bash
git push origin feature/my-feature
```

## Code Quality Standards

### Formatting
- Use `gofmt` for code formatting (enforced by pre-commit)
- Use `goimports` for import organization
- Follow standard Go naming conventions

### Linting
We use `golangci-lint` with the following enabled linters:
- `errcheck` - Check for unchecked errors
- `gosimple` - Simplification suggestions
- `govet` - Static analysis
- `staticcheck` - Advanced checks
- `gosec` - Security issues
- `gocritic` - Opinionated checks
- `gocyclo` - Complexity analysis (max 15)
- And more (see `.golangci.yml`)

### Testing
- Write tests for new features
- Maintain or improve test coverage
- Run `go test ./...` before committing
- Use `MockAgent` for testing agent interactions

### Commit Messages
Follow conventional commit format:
- `feat:` New feature
- `fix:` Bug fix
- `docs:` Documentation changes
- `refactor:` Code refactoring
- `test:` Adding tests
- `chore:` Maintenance tasks

Example:
```
feat: add multi-agent workspace synchronization

- Implement WorkspaceSyncManager for cross-workspace sync
- Add ConflictDetector to prevent sync with uncommitted changes
- Add :sync command with flexible target selection
```

## Common Development Tasks

### Adding a New Agent

1. Implement the `Agent` interface in `internal/agent/agent.go`
2. Add detection logic in `DetectAgents()`
3. Add to `AgentType` enum in `internal/app/model.go`
4. Update command parsing in `:start` and `:agent` commands
5. Add to help text

### Adding a New Command

1. Add to `handleCommandInput()` in `internal/app/model.go`
2. Parse command arguments
3. Implement command logic
4. Add to help text in `:help` command
5. Update CONTRIBUTING.md if complex

### Adding a UI Component

1. Create package in `internal/components/`
2. Implement Bubbletea lifecycle: `Init()`, `Update()`, `View()`
3. Integrate into `Model.Update()` and `Model.View()`
4. Add message types in `internal/messages/` if needed
5. Use styles from `internal/styles/theme.go`

## Testing

### Running Tests
```bash
make test              # Run all tests
go test ./...          # Same, but direct
go test -v ./...       # Verbose output
go test -race ./...    # With race detector
```

### Writing Tests
- Place tests in `*_test.go` files
- Use table-driven tests for multiple cases
- Mock external dependencies (file system, PTY, etc.)
- Test both success and error paths

## Debugging

### Enable Debug Logging
```bash
DEBUG=1 ./hypermux
# or: make dev
```

Debug logs go to:
- `hypermux-debug.log` - Main application
- `hypermux-agent-debug.log` - Agent operations

### Common Issues

**Agents not starting:**
- Check if CLI is installed: `which claude` / `which copilot`
- Enable debug logging to see PTY errors

**File changes not detected:**
- Check polling interval (500ms)
- Verify workspace directory is writable
- Check `.hxignore` patterns

**UI rendering issues:**
- Terminal must support 256 colors
- Check terminal size: minimum 80x24
- Try resizing terminal to trigger redraw

## Questions?

Feel free to open an issue if you have questions!

## Additional Resources

- [Bubbletea Documentation](https://github.com/charmbracelet/bubbletea)
- [Lipgloss Styling](https://github.com/charmbracelet/lipgloss)
- [Go Code Review Comments](https://github.com/golang/go/wiki/CodeReviewComments)
- [Effective Go](https://golang.org/doc/effective_go)
