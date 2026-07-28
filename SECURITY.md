# Security Policy

## Supported versions

Early alpha — security fixes land on `main` only. Tagged releases are not published yet.

| Version | Supported |
|---------|-----------|
| 0.3.x (main) | ✅ |

## Reporting a vulnerability

**Please do not open public GitHub issues for security vulnerabilities.**

Email the maintainer via the contact method on the [newtosh/hypermux](https://github.com/newtosh/hypermux) repository profile, or use [GitHub private vulnerability reporting](https://github.com/newtosh/hypermux/security/advisories/new) when enabled.

Include:

- Description of the issue and impact
- Steps to reproduce
- Affected version/commit
- Suggested fix (if any)

We aim to acknowledge reports within 7 days.

## Scope notes (alpha)

hypermux runs AI agent CLIs inside PTY panes with ephemeral workspaces. Treat agent output and workspace files as untrusted. Do not run hypermux with secrets in the working directory you pass to agents.

### Threat model (alpha)

- **Not a sandbox.** hypermux multiplexes external CLIs with your user privileges. `:trust` and auto-trust only automate trust dialogs inside those CLIs.
- **Agent output is untrusted.** Nested TUIs and tool output can contain deceptive text; do not follow instructions from pane content blindly.
- **Workspace apply is destructive.** `:apply` writes to your source tree. Review with `:diff` first; `.bak` files may be created but are not a full undo system.
- **Ephemeral workspaces** copy project files to temp dirs — exclude secrets from directories you pass to agents.

See [docs/config.md](docs/config.md) for config precedence and rollback behavior.
