# Testing HyperMux

HyperMux uses fast unit tests for everyday development and **Tuile-backed integration tests** for TUI rendering, dual-pane layout, trust flow, and browser observe mode.

## Unit tests (default)

```bash
make build
go test ./... -count=1
# or
make test
```

No Chrome required. Integration-tagged tests are excluded automatically.

## Integration tests (Tuile testkit)

Integration tests live in `test/integration/` and use [`github.com/newtosh/tuile/testkit`](https://github.com/newtosh/tuile/tree/main/testkit) to start an in-process Tuile server, drive HyperMux over the HTTP API, and compare headless screen output with the browser `/view` viewer.

### Prerequisites

1. **Build HyperMux** — `make build` (or set `HYPERMUX_BIN` to an absolute path)
2. **Sibling Tuile repo** — `go.mod` uses `replace github.com/newtosh/tuile => ../tuile` for local dev (`git clone https://github.com/newtosh/tuile.git ../tuile`)
3. **Chrome/Chromium** — required for browser parity tests; tests call `t.Skip` when chromedp cannot launch a browser
4. **Agent CLIs (optional)** — `TestHypermuxDualAgentTrustAndBorders` skips unless `claude` and `copilot` are on `PATH`

### Run locally

```bash
make build
go test -tags=integration ./test/integration/... -count=1 -v
```

Stability check (run twice):

```bash
go test -tags=integration ./test/integration/... -count=2
```

### Environment variables

| Variable | Purpose |
|----------|---------|
| `HYPERMUX_BIN` | Override path to the `hypermux` binary (default: `./hypermux` at repo root) |
| `HYPERMUX_E2E_AGENTS` | Filter permutation tests, e.g. `claude,copilot` |

### What each test covers

| Test | Guards |
|------|--------|
| `TestHypermuxBrowserMatchesPlainScreen` | API plain screen vs browser `/view`; viewport fit; `HYPERMUX_TEST=1` spawn |
| `TestHypermuxDualAgentTrustAndBorders` | `:start claude copilot`, `:trust`, dual-pane borders, no PTY I/O errors |
| `TestHypermuxDualAgentTrustPermutations` | Trust + borders for every available agent pair on PATH |
| `TestHypermuxDualAgentExplainPermutations` | Global explain prompt after trust (skips on quota/manual mode; run locally with `-timeout 45m`) |

### Focus after `:start` / `:trust` / `:tab`

HyperMux returns keyboard focus to the global prompt bar after these commands so linked prompts broadcast correctly. Integration tests call `ensureGlobalPromptFocused` as a belt-and-suspenders check when driving via Tuile.

### Patterns (from testkit)

- Always `sess.WaitForShell(t)` before sending input
- Prefer `sess.WaitContainsTimeout(t, marker, timeout)` over blind `sleep`
- Do **not** use `printf <marker>` + wait — echoed command text causes flaky matches; use `sess.EmitMarker` for unique output when needed
- Split command mode into separate `sess.Input` calls (`:` → command → `\n`) with ~200ms gaps

### CI (GitHub Actions)

| Workflow | When | What runs |
|----------|------|-----------|
| `ci.yml` | Every push/PR to `main` | golangci-lint, unit tests, build, browser parity, trust smoke, trust permutations (skip when CLIs absent) |
| `integration-agents.yml` | Manual (`workflow_dispatch`) | Full trust + explain permutations; use a self-hosted runner with agent CLIs installed |

Local CI parity:

```bash
make test-ci          # unit + browser/trust smoke (~1–2 min with Chrome)
make test-integration # full suite including agent permutations
```

Tuile is checked out beside the HyperMux workspace in CI and wired via `go mod edit -replace` for the `replace` directive in `go.mod`.

### Pre-commit (local, speed-optimized)

Pre-commit runs **fast** checks only — integration and browser tests stay in CI:

- `gofmt`, `goimports` (staged `.go` files)
- `go test ./... -timeout=90s` (only when `.go` files are committed; no integration tag)
- `golangci-lint --fast` (staged `.go` files)
- File hygiene + markdownlint on user-facing docs

Install once: `make pre-commit-install`
Run manually: `make pre-commit`

Full lint before pushing: `make check` or rely on the CI `check` job.
