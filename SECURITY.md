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

HyperMux runs AI agent CLIs inside PTY panes with ephemeral workspaces. Treat agent output and workspace files as untrusted. Do not run HyperMux with secrets in the working directory you pass to agents.
