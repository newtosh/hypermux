# HyperMux

A terminal multiplexer for agentic CLI tools. Run multiple AI coding assistants simultaneously, compare their responses, and manage isolated workspaces.

![Go](https://img.shields.io/badge/Go-1.21+-00ADD8?style=flat&logo=go)
![License](https://img.shields.io/badge/License-MIT-green.svg)
![Platform](https://img.shields.io/badge/Platform-Linux%20%7C%20macOS%20%7C%20WSL2-lightgrey)

## Overview

As agentic CLI solutions become more viable, HyperMux applies terminal multiplexer design principles to effectively leverage multiple AI coding assistants simultaneously. Send a single prompt to multiple CLIs, compare responses with visual status indicators, and merge changes back to your codebase.

## Features

### Currently Implemented ✅

- **Multi-Agent Support** - Run Claude Code, GitHub Copilot CLI, or OpenAI Codex
- **Visual Status Indicators** - Color-coded pane borders showing agent status
- **PTY-Based Process Management** - Full terminal emulation for AI agents
- **Virtual Terminal Emulation** - Accurate rendering of TUI applications
- **Command Mode** - Vim-like `:` commands for agent control
- **Input History** - Separate history for prompts and commands with persistence
- **Agent Switching** - Switch between agents on-the-fly (`:agent claude|copilot|codex`)
- **Configurable Defaults** - Set preferred agent with `:default <agent>`
- **Debug Logging** - Comprehensive logging for troubleshooting (`DEBUG=1`)

### Planned Features 🚧

- **Prompt Broadcasting** - Send prompts to multiple CLIs simultaneously
- **Ephemeral Workspaces** - Isolated temp directories for each agent
- **Diff & Merge** - Compare agent outputs and selectively apply changes
- **Multi-Pane Layout** - Split views with tmux-like window management
- **Session Management** - Save and resume sessions
- **Configuration File** - YAML-based user configuration
- **Theme Customization** - Custom color schemes
- **Context Usage Tracking** - Monitor token usage and performance

## Installation

### Prerequisites

At least one of the following AI CLI tools must be installed:

- **Claude Code**: `npm install -g @anthropic-ai/claude-code`
- **GitHub Copilot CLI**: `npm install -g @github/copilot-cli`
- **OpenAI Codex**: `npm install -g @openai/codex`

### Build from Source

```bash
# Clone the repository
git clone https://github.com/yourusername/hypermux.git
cd hypermux

# Build
go build -o hypermux ./cmd/hypermux

# Install to PATH (optional)
go install ./cmd/hypermux
```

## Usage

### Quick Start

```bash
# Start HyperMux (auto-detects available agents)
./hypermux

# Start with debug logging
DEBUG=1 ./hypermux
```

### Keyboard Shortcuts

| Key | Action |
|-----|--------|
| `Enter` | Submit prompt to agent |
| `Tab` | Switch focus between input and pane |
| `Esc` | Return focus to input / Exit command mode |
| `↑/↓` | Navigate history (input) or scroll (pane) |
| `:` | Enter command mode |
| `?` | Toggle help overlay |
| `Ctrl+C` | Interrupt agent (pane) / Quit (input, 2x) |
| `Ctrl+L` | Clear pane output |

### Command Mode

Press `:` to enter command mode (like Vim):

| Command | Description |
|---------|-------------|
| `:start` | Start the selected agent |
| `:stop` | Stop the agent |
| `:restart` | Restart the agent |
| `:agent <name>` | Switch agent (`claude`, `copilot`, `codex`) |
| `:default <name>` | Set default agent for next session |
| `:help` | Show command help |

### Agent Aliases

When switching agents, you can use these aliases:

- **Claude Code**: `claude`, `claude-code`, `cc`
- **GitHub Copilot**: `copilot`, `github-copilot`, `ghcs`, `gh`
- **OpenAI Codex**: `codex`, `openai-codex`, `oai`

## Configuration

HyperMux stores configuration in `~/.hypermux_config`:

```json
{
  "defaultAgent": "claude"
}
```

Command history is stored in `~/.hypermux_history`.

## Architecture

```
hypermux/
├── cmd/hypermux/          # Application entry point
│   └── main.go
├── internal/
│   ├── agent/             # Agent implementations
│   │   ├── agent.go       # Claude, Copilot, Codex agents
│   │   └── mock.go        # Mock agent for testing
│   ├── app/               # Root application model
│   │   └── model.go       # Bubble Tea Model/Update/View
│   ├── components/        # UI components
│   │   ├── input/         # Text input with history
│   │   ├── pane/          # Agent output pane
│   │   └── statusbar/     # Status bar
│   ├── messages/          # Custom message types
│   └── styles/            # Lipgloss themes
└── pkg/
    ├── ansi/              # ANSI sequence handling
    └── vterm/             # Virtual terminal emulator
```

### Tech Stack

- **[Go](https://go.dev/)** - Systems programming language
- **[Bubble Tea](https://github.com/charmbracelet/bubbletea)** - TUI framework (Elm Architecture)
- **[Lipgloss](https://github.com/charmbracelet/lipgloss)** - Styling and layout
- **[Bubbles](https://github.com/charmbracelet/bubbles)** - TUI components
- **[creack/pty](https://github.com/creack/pty)** - PTY management

## Development

### Running Tests

```bash
go test ./...
```

### Debug Mode

```bash
# Enable debug logging
DEBUG=1 ./hypermux

# Logs are written to:
# - hypermux-debug.log (general app logs)
# - hypermux-agent-debug.log (agent PTY logs)
```

### Test Mode

```bash
# Run with mock agent (no real CLI required)
# Set testMode = true in main.go
```

## Roadmap

### Phase 1: Basic TUI ✅
- [x] Single agent support (Claude Code)
- [x] PTY-based process management
- [x] Virtual terminal emulation
- [x] Basic input/output handling
- [x] Status indicators

### Phase 2: Multi-Agent Support ✅
- [x] GitHub Copilot CLI integration
- [x] OpenAI Codex integration
- [x] Agent switching
- [x] Configurable defaults

### Phase 3: Multi-Pane Layout (Planned)
- [ ] Horizontal/vertical splits
- [ ] Pane focus navigation (Ctrl+H/J/K/L)
- [ ] Prompt broadcasting
- [ ] Per-pane status indicators

### Phase 4: Ephemeral Workspaces (Planned)
- [ ] Isolated temp directories
- [ ] File change tracking
- [ ] Diff computation
- [ ] Merge strategies

### Phase 5: Configuration & Polish (Planned)
- [ ] YAML configuration file
- [ ] Theme customization
- [ ] Session save/resume
- [ ] Cross-platform releases

## Contributing

Contributions are welcome! Please feel free to submit issues and pull requests.

## License

MIT License - see [LICENSE](LICENSE) for details.

## Acknowledgments

- [Charm](https://charm.sh/) for the excellent TUI libraries
- [Anthropic](https://anthropic.com/) for Claude Code
- [GitHub](https://github.com/) for Copilot CLI
- [OpenAI](https://openai.com/) for Codex CLI
