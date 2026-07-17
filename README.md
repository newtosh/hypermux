# HyperMux

A terminal multiplexer for AI coding agents.

## Requirements

**Font:** HyperMux requires a [Nerd Font](https://www.nerdfonts.com/) patched font with ligature support for proper UI rendering.

Recommended fonts:
- [JetBrains Mono Nerd Font](https://www.nerdfonts.com/font-downloads)
- [Fira Code Nerd Font](https://www.nerdfonts.com/font-downloads)
- [Cascadia Code Nerd Font](https://www.nerdfonts.com/font-downloads)

See [FONTS.md](FONTS.md) for detailed installation instructions and troubleshooting.

## Features

- **Multi-Pane Interface** - Work with multiple AI agents simultaneously
- **AI Agent Support** - Claude Code, GitHub Copilot CLI, OpenAI Codex, Cursor Agent CLI
- **Ephemeral Workspaces** - Isolated temp directories for safe experimentation
- **Interactive Diff Viewer** - Review and selectively apply/drop changes
- **Scroll Mode** - Navigate agent output history with vim-style keys
- **Pane Linking** - Control which panes receive global prompts
- **Maximize Mode** - Focus on a single pane with background context
- **Session Management** - Track multiple agent sessions
- **Nerd Font Icons** - Visual status indicators and UI elements

## Installation

```bash
go install github.com/jonn/hypermux/cmd/hypermux@latest
```

## Usage

Start HyperMux in the current directory:

```bash
hypermux
```

Start HyperMux in a specific project directory:

```bash
# Using flag
hypermux -d /path/to/project
hypermux --dir /path/to/project

# Using positional argument
hypermux /path/to/project
```

### Commands

- `:start` - Start the agent
- `:diff` - Review changes
- `:apply` - Apply all changes
- `:help` - Show help

## Development

### Quick Start

```bash
# Clone the repository
git clone https://github.com/jonn/hypermux.git
cd hypermux

# Install dependencies
go mod download

# Build
make build

# Run with debug logging
make dev
```

### Development Commands

```bash
make help        # Show all available commands
make build       # Build the binary
make test        # Run tests
make lint        # Run linters
make fmt         # Format code
make check       # Run fmt, lint, and test
make pre-commit  # Run all pre-commit checks
make clean       # Remove build artifacts
```

### Code Quality

HyperMux uses automated code quality tools:

- **golangci-lint** - Comprehensive linting (20+ linters)
- **gofmt/goimports** - Code formatting and import organization
- **go vet** - Static analysis
- **pre-commit hooks** - Automated checks before commit

Install pre-commit hooks:

```bash
# Option 1: Using pre-commit framework (recommended)
pip install pre-commit
pre-commit install

# Option 2: Basic git hook (already in place)
# The .git/hooks/pre-commit file runs automatically
```

### Architecture

See [CONTRIBUTING.md](CONTRIBUTING.md) for detailed architecture documentation.

**Key directories:**
- `cmd/hypermux/` - Entry point
- `internal/app/` - Core application model
- `internal/agent/` - Agent implementations
- `internal/components/` - UI components
- `internal/workspace/` - Workspace management
- `pkg/` - Reusable packages

## Contributing

We welcome contributions! Please see [CONTRIBUTING.md](CONTRIBUTING.md) for:
- Development setup
- Architecture overview
- Code quality standards
- How to add features
- Testing guidelines

## License

MIT
