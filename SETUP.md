# Development Setup Guide

This guide helps you set up a complete development environment for hypermux.

## Quick Setup

```bash
# 1. Clone and build
git clone https://github.com/jonn/hypermux.git
cd hypermux
make build

# 2. Run
./hypermux
```

That's it! For automated commit checks, see [The Pre-commit Hook](#the-pre-commit-hook) below.

## Enhanced Setup (Recommended)

For the full development experience with linting and pre-commit checks:

### 1. Install Go Tools

```bash
# goimports - for import organization
go install golang.org/x/tools/cmd/goimports@latest

# golangci-lint - comprehensive linting
# macOS/Linux:
curl -sSfL https://raw.githubusercontent.com/golangci/golangci-lint/master/install.sh | sh -s -- -b $(go env GOPATH)/bin

# Or using brew (macOS):
brew install golangci-lint

# Or using your package manager:
# Ubuntu/Debian: sudo apt install golangci-lint
# Arch: sudo pacman -S golangci-lint
```

### 2. Install Pre-commit (recommended)

```bash
# Using pip
pip install pre-commit

# Or using brew (macOS)
brew install pre-commit

# Install git hook (once per clone)
make pre-commit-install
# or: pre-commit install

# Run manually on all files
make pre-commit
```

Pre-commit runs **fast** checks only (fmt, lint, unit tests). Integration/browser tests stay in CI — see [docs/testing.md](docs/testing.md).

### 3. Verify Setup

```bash
# Test all development commands
make help        # Show available commands
make fmt         # Format code
make lint        # Run linters (requires golangci-lint)
make test        # Run tests
make check       # Run all checks
```

## Development Workflow

### Daily Development

```bash
# 1. Create feature branch
git checkout -b feature/my-feature

# 2. Make changes and test
make dev         # Run with debug logging

# 3. Run quality checks
make check       # Format, lint, and test

# 4. Commit (pre-commit hook runs automatically)
git add .
git commit -m "feat: add new feature"

# 5. Push
git push origin feature/my-feature
```

### The Pre-commit Hook

After `make pre-commit-install`, `.git/hooks/pre-commit` runs before each commit:

1. **Formatting** — `gofmt` (auto-fix)
2. **Imports** — `goimports` (auto-fix)
3. **Unit tests** — `go test ./...` (no integration tag)
4. **Linting** — `golangci-lint`
5. **File hygiene** — trailing whitespace, EOF, YAML, merge conflicts, private keys
6. **Markdown** — `markdownlint` on user-facing docs (excludes `WORKLOG.md`, `.claude/`)

Integration and browser tests are **not** in pre-commit — they run in GitHub Actions (see [docs/testing.md](docs/testing.md)).

If any check fails, the commit is aborted with helpful error messages.

### Manual Quality Checks

You can run checks manually without committing:

```bash
make fmt         # Just formatting
make lint        # Just linting
make test        # Just tests
make check       # Everything
```

### Bypassing Hooks (Not Recommended)

If you need to commit without running checks (e.g., work in progress):

```bash
git commit --no-verify -m "WIP: work in progress"
```

## IDE Integration

### VS Code

Install these extensions for the best experience:

1. **Go** (golang.go) - Official Go extension
2. **golangci-lint** - Inline linting
3. **Error Lens** - Inline error display

Add to `.vscode/settings.json`:

```json
{
  "go.formatTool": "goimports",
  "go.lintTool": "golangci-lint",
  "go.lintOnSave": "workspace",
  "editor.formatOnSave": true,
  "[go]": {
    "editor.codeActionsOnSave": {
      "source.organizeImports": true
    }
  }
}
```

### GoLand / IntelliJ IDEA

1. Enable **gofmt** in Preferences → Go → Imports
2. Enable **golangci-lint** in Preferences → Tools → Go Linter
3. Enable **Format on Save**

### Vim/Neovim

Use vim-go or nvim-lspconfig with gopls:

```vim
" vim-go
let g:go_fmt_command = "goimports"
let g:go_metalinter_command = "golangci-lint"
let g:go_metalinter_enabled = ['all']

" Auto-format on save
autocmd BufWritePre *.go :GoFmt
```

## Troubleshooting

### GitHub Copilot CLI: TypeError: fetch failed on macOS

If you see "TypeError: fetch failed" or "Execution failed: fetch failed" when using GitHub Copilot with ephemeral workspaces:

**Cause**: Copilot's MCP (Model Context Protocol) server configuration may reference absolute paths or file:// URLs that don't exist in the temporary workspace directory.

**Workarounds**:

1. **Use relative paths in MCP configuration**: Ensure your `~/.config/github-copilot/config.json` MCP server paths use relative paths or environment variables
2. **Disable problematic MCP servers**: Temporarily remove MCP server configurations that reference project-specific paths
3. **Use Claude or Codex agents**: These agents may handle ephemeral workspaces differently

**Example**: If your MCP config references `/specific/project/path`, change it to use `$PWD` or relative paths:

```json
{
  "mcpServers": {
    "my-server": {
      "command": "node",
      "args": ["./mcp-server.js"]  // Relative path instead of absolute
    }
  }
}
```

### macOS iTerm2: Command+Left/Right Not Working

iTerm2 by default uses Cmd+Left/Right for tab navigation. To use these shortcuts with hypermux:

1. Open iTerm2 → Preferences → Keys
2. Find the shortcuts for "Previous Tab" and "Next Tab"
3. Either:
   - **Option A**: Change iTerm2 shortcuts to use Cmd+Shift+Left/Right instead
   - **Option B**: Use the nav mode feature: Press `Cmd+B, n` to enter nav mode, then use `h` and `l` to switch panes

Alternatively, use `Ctrl+Left/Right` which works without configuration changes.

### "golangci-lint not found"

Install following the instructions above, then verify:

```bash
which golangci-lint
golangci-lint --version
```

### "goimports not found"

```bash
go install golang.org/x/tools/cmd/goimports@latest
# Make sure $(go env GOPATH)/bin is in your PATH
```

### Pre-commit Hook Not Running

```bash
# Make sure it's executable
chmod +x .git/hooks/pre-commit

# Test manually
./.git/hooks/pre-commit
```

### Linting Takes Too Long

Adjust timeout in `.golangci.yml`:

```yaml
run:
  timeout: 3m  # Reduce from 5m
```

Or skip linting temporarily:

```bash
git commit --no-verify
```

## Additional Resources

- [golangci-lint documentation](https://golangci-lint.run/)
- [Effective Go](https://golang.org/doc/effective_go)
- [Go Code Review Comments](https://github.com/golang/go/wiki/CodeReviewComments)
- [Pre-commit framework](https://pre-commit.com/)

## Getting Help

- Open an issue for bugs or questions
- See [CONTRIBUTING.md](CONTRIBUTING.md) for detailed architecture docs
- Check `make help` for available commands
