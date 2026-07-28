# hypermux configuration

hypermux reads settings from a small set of layers. Higher layers override lower ones where noted.

## Precedence (highest first)

| Layer | Location | What it controls |
|-------|----------|------------------|
| Environment | `HYPERMUX_AUTO_TRUST`, `HYPERMUX_TEST`, `DEBUG`, `DEV_MODE` | Auto-trust override, test spawn, debug logging, dev-only commands |
| Global config file | `~/.hypermux_config` (JSON) | Default agent, sync mode, workspace mode, auto-trust default |
| CLI flags | `-d` / `-dir` | Project directory passed to agents |
| Built-in defaults | code | Auto-trust on, default agent detection |

`HYPERMUX_AUTO_TRUST=0` disables ephemeral auto-trust even when `:trust` enabled session always-trust.

## Global config file (`~/.hypermux_config`)

Example:

```json
{
  "defaultAgent": "claude",
  "autoTrustEphemeral": true,
  "syncMode": "off",
  "syncNotify": false,
  "workspaceMode": "ephemeral"
}
```

| Field | Purpose |
|-------|---------|
| `defaultAgent` | Agent started by bare `:start` (`claude`, `copilot`, `codex`, `cursor`) |
| `autoTrustEphemeral` | Pre-grant trust for ephemeral workspaces before PTY starts |
| `syncMode` | Cross-workspace sync behavior |
| `syncNotify` | Notify when synced files change |
| `workspaceMode` | Workspace strategy (`ephemeral` in alpha) |

Prompt history is stored separately in `~/.hypermux_history`.

Persistent workspace data (when used) lives under `~/.hypermux/workspaces/`.

## Workspace rollback

Ephemeral workspaces are isolated copies of your project:

- `:drop` — discard all pending changes in the ephemeral workspace
- `:apply` — apply changes to the source tree; may create `.bak` files beside modified originals
- `:diff` — review before apply or drop

There is no git-backed session undo. Use `:drop` or restore from `.bak` after apply.

## Related docs

- [ALPHA.md](../ALPHA.md) — verification happy path
- [docs/testing.md](testing.md) — unit vs integration tests
- [SETUP.md](../SETUP.md) — dev environment setup
