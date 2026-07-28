# hypermux

A terminal multiplexer for AI coding agents. **Early alpha** — see [ALPHA.md](ALPHA.md) for the supported happy path and known limits.

## Requirements

- **Linux** (primary target; macOS untested)
- **Go 1.26+**
- **[Nerd Font](https://www.nerdfonts.com/)** terminal — see [FONTS.md](FONTS.md)
- At least one agent CLI on `PATH`: `claude`, `copilot`, `cursor-agent`/`agent`, or `codex`

## What works in alpha

- Multi-pane horizontal layout
- `:start` with multiple agents (e.g. `:start copilot claude`)
- `:trust` — accept folder-trust prompts across panes (auto for ephemeral workspaces; `HYPERMUX_AUTO_TRUST=0` to disable)
- `:tab` — send Tab to focused agent (cycles manual/auto/plan in agent CLIs)
- Ephemeral workspaces per agent
- Global prompt → linked panes
- `:diff` interactive diff viewer
- `:help` modal

## Not in alpha

- Session persistence across restarts
- Pane close/destroy (`:stop` stops agent but keeps the pane slot)
- `go install …@latest` (module not published under install path yet)

## Quick start

```bash
git clone https://github.com/newtosh/hypermux.git
cd hypermux
go mod download
make build
./hypermux
```

With a project directory:

```bash
./hypermux -d /path/to/project
```

### Happy path (summary)

1. Launch `./hypermux`
2. Command mode (`:`): `start copilot claude` → Enter
3. If trust dialogs appear: `:trust` → Enter
4. Type a prompt at the bottom (linked panes receive it)
5. After agents change files: `:diff` → review → `q` to close

![hypermux launch screen](docs/images/hypermux-launch.png)

*Launch screen — command mode ready for `:start`.*

![Dual-agent pane with trust cleared and a broadcast prompt](docs/images/hypermux-dual-agent.png)

*Claude Code and GitHub Copilot CLI running side by side after `:trust`, with a broadcast prompt in flight.*

![Diff viewer showing a workspace file change](docs/images/hypermux-diff-viewer.png)

*`:diff` reviewing an agent-made change before it leaves the ephemeral workspace.*

Full steps: [ALPHA.md](ALPHA.md).

### Commands

| Command | Description |
|---------|-------------|
| `:start [agents…]` | Start agent(s) in new pane(s) |
| `:trust` | Send Enter to all agent PTYs (trust prompts) |
| `:tab [n\|all]` | Send Tab to agent (mode cycle: manual/auto/plan) |
| `:diff` | Open diff viewer for workspace changes |
| `:help` | Help modal |

## Development

```bash
make build       # build ./hypermux
make check       # fmt + lint + test
make dev         # DEBUG=1 ./hypermux
```

Integration and browser regression tests (Tuile testkit): [docs/testing.md](docs/testing.md).

Configuration and rollback: [docs/config.md](docs/config.md).

See [CONTRIBUTING.md](CONTRIBUTING.md) for architecture and code quality setup.

Maintainers: verification harness [Tuile](https://github.com/newtosh/tuile) (sibling repo, dev-only) — see ALPHA.md § Tuile verification.

## License

MIT — see [LICENSE](LICENSE).

<!-- verifies branch protection + Copilot auto-review on the public repo -->
