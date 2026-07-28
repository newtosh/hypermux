# hypermux Alpha — Verification Guide

> **Status:** Early alpha (public-ready pending maintainer sign-off)
> **Last audited:** 2026-07-17
> **Remote:** `newtosh/hypermux`

This document is the honest acceptance checklist for public early-alpha. Run it on a clean Linux clone with a Nerd Font terminal.

---

## Current State (2026-07-17 audit)

### Build & CI

| Check | Status | Notes |
|-------|--------|-------|
| `make build` | ✅ Pass | Produces `./hypermux` ELF binary |
| `go test ./...` | ✅ Pass | No `*_test.go` yet — vacuous pass |
| `make lint` | ✅ Pass | Alpha-pragmatic `.golangci.yml` (dupl/gocyclo/gosec disabled) |
| `make check` | ✅ Pass | fmt + lint + test |
| `goimports` | ⚠️ Optional | Makefile skips gracefully if not installed |

### Public-repo files

| File | Status |
|------|--------|
| `LICENSE` | ✅ MIT |
| `SECURITY.md` | ✅ Present |
| `CODE_OF_CONDUCT.md` | ✅ Present |
| `ALPHA.md` | ✅ This file |
| `FONTS.md` | ✅ Present |

### Module / URL consistency

| Location | Path |
|----------|------|
| `go.mod` module | `github.com/jonn/hypermux` |
| Git remote | `git@github.com:newtosh/hypermux.git` |
| README clone | `github.com/newtosh/hypermux` |

**Module path still `jonn/hypermux`** — align to `newtosh/hypermux` only with maintainer approval before `go install @latest`.

### Agents on audit machine

| Agent | Installed | Version |
|-------|-----------|---------|
| Claude Code | ✅ | 2.1.x |
| GitHub Copilot CLI | ✅ | 1.0.x |
| Cursor Agent CLI | ✅ | on PATH |
| OpenAI Codex | ❌ | Not on PATH |

### Tuile verification (dev harness)

Automated smoke via sibling repo [Tuile](../tuile) (dev-only, not a user dependency).

| Flow | Status | Notes |
|------|--------|-------|
| F1 Launch | ✅ | hypermux TUI loads, borders render, no I/O errors |
| F2 Dual-agent + trust | ✅ | `:start claude copilot`, `:trust`, both panes active |
| F3 Global prompt | ⚠️ | Prompt reaches linked panes; agent response depends on CLI/quota |
| F4 Diff | ⚠️ | `:diff` opens viewer when workspace has changes |
| F5 Browser parity | ✅ | `TestHypermuxBrowserMatchesPlainScreen`, `TestHypermuxDualAgentTrustAndBorders` |

**Tuile setup (once per session):**

```bash
cd ../tuile && make build
./bin/tuile serve --force   # 127.0.0.1:7710

export BOOT=$(grep -oP 'bootstrap_secret = "\K[^"]+' tuile.toml)
export BASE=http://127.0.0.1:7710
export HM=$(pwd)            # hypermux repo root (after cd back)
export PROJ=$(mktemp -d)
```

**Bootstrap session:**

```bash
CREATE=$(curl -s -X POST "$BASE/v1/sessions" \
  -H "Authorization: Bearer $BOOT" -H "Content-Type: application/json" \
  -d "{\"workspace\":\"$HM\"}")
export SID=$(echo "$CREATE" | jq -r .session_id)
export TOK=$(echo "$CREATE" | jq -r .token)

curl -s -X POST "$BASE/v1/sessions/$SID/input" \
  -H "Authorization: Bearer $TOK" -H "Content-Type: application/json" \
  -d "{\"input\":\"./hypermux -d $PROJ\\n\"}" >/dev/null
```

**Input rules:**

- Wait for `Ask anything` on screen before sending commands
- Split command mode: `:` → `start claude copilot` → `\n` (separate POSTs, ~300ms gap)
- Trust: `:` → `trust` → `\n`
- Agent mode: `:` → `tab` → `\n` (focused pane), or `tab all` / `tab 0` for specific panes
- Use `POST /wait` not blind sleep: `{"contains":"…","timeout_ms":…,"tail":36,"format":"plain"}`
- Screen reads: `GET /screen?format=plain&tail=36`
- Cleanup: `POST /v1/sessions/prune {"except":[]}` with bootstrap auth

### Agent observability (use today — no new infra)

For testing changes with an agent (Cursor, Claude, etc.), **Tuile is the live signal bus**. Optional `DEBUG=1` log files are for post-mortem only.

#### Signal layers

| Layer | When to use | How |
|-------|-------------|-----|
| **Tuile screen** | Primary — what the human sees | `GET /screen?format=plain&tail=36` |
| **Tuile wait** | Block until a marker appears | `POST /wait` with `contains` |
| **Tuile state** | Dims + cursor + tail in one JSON call | `GET /state?format=compact&tail=20` |
| **Tuile stream** | Raw PTY chunks (advanced) | `GET /stream` (SSE: `version`, `output` events) |
| **DEBUG logs** | Why something failed internally | `DEBUG=1` → files below |

#### Screen markers (grep the plain tail)

| Marker | Meaning |
|--------|---------|
| `Ask anything` | TUI ready; safe to send `:` commands |
| `hypermux v` | App booted |
| `Agents: 2/2` | Both panes have running agents |
| `trust` / `Trust this folder` | Trust dialog visible — run `:trust` |
| `input/output error` | PTY I/O failure (regression) |
| `Error (` | Agent in error state |
| `│` `╭` `╮` `╰` `╯` | Pane borders intact (dual-agent layout) |

#### Helper aliases (after bootstrap exports above)

```bash
# Read current tail (primary agent signal)
tuile-screen() {
  curl -s "$BASE/v1/sessions/$SID/screen?format=plain&tail=36" \
    -H "Authorization: Bearer $TOK"
}

# Block until marker (prefer over sleep)
tuile-wait() {
  local marker="$1" timeout_ms="${2:-60000}"
  curl -s -X POST "$BASE/v1/sessions/$SID/wait" \
    -H "Authorization: Bearer $TOK" -H "Content-Type: application/json" \
    -d "{\"contains\":\"$marker\",\"timeout_ms\":$timeout_ms,\"tail\":40,\"format\":\"compact\"}"
}

# Send PTY input (one keystroke/string per call)
tuile-input() {
  local input="$1"
  curl -s -X POST "$BASE/v1/sessions/$SID/input" \
    -H "Authorization: Bearer $TOK" -H "Content-Type: application/json" \
    -d "$(jq -n --arg i "$input" '{input:$i}')"
}

# Compact state: version, cols, rows, tail text
tuile-state() {
  curl -s "$BASE/v1/sessions/$SID/state?format=compact&tail=20" \
    -H "Authorization: Bearer $TOK"
}
```

**Spawn with debug logs** (logs land in `$HM` because session workspace is the repo):

```bash
tuile-input "DEBUG=1 ./hypermux -d $PROJ\n"
tuile-wait "Ask anything" 30000
# In another shell:
tail -f "$HM/hypermux-agent-debug.log"   # app + agent + workspace logDebug
tail -f "$HM/hypermux-debug.log"       # Bubble Tea framework log
```

#### Recommended agent test loop

1. Start Tuile: `cd ../tuile && make build && ./bin/tuile serve --force`
2. Bootstrap session (exports `BOOT`, `BASE`, `SID`, `TOK`, `HM`, `PROJ`)
3. `tuile-input` spawn → `tuile-wait "Ask anything"`
4. Split command mode: `:` → `start claude copilot` → `\n` (~300ms between posts)
5. `tuile-wait "Agents: 2/2"` → `tuile-wait "trust"` → `:` → `trust` → `\n`
6. `tuile-screen` — assert no `input/output error`, no lingering `trust`
7. Exercise change under test (`:tab`, prompt broadcast, `:diff`, etc.)
8. After each action: `tuile-screen` or `tuile-wait "<expected marker>"`

#### Regression gate (F5)

```bash
go test -tags=integration ./test/integration/... -count=1 -v
```

#### DEBUG log categories (`hypermux-agent-debug.log`)

| Prefix | What it tells you |
|--------|-------------------|
| `[Update]` | Keys, pane focus, `:command` routing, link toggle |
| `[SendInput]` / `[readOutput]` | PTY writes and screen refresh |
| `[Agent] Detected ready state` | AgentReadyMsg fired |
| `[trustAllAgents]` / `[tabAgentAt]` | Trust/tab side effects |
| `[HyperMux]` | Config, workspace, agent startup |

#### Env vars that affect behavior under test

| Var | Effect |
|-----|--------|
| `DEBUG=1` | Verbose log files (see above) |
| `HYPERMUX_AUTO_TRUST=0` | Disable ephemeral auto-trust |
| `HYPERMUX_TEST=1` | Tuile F5 spawn only; not for real agent flows |
| `DEV_MODE=1` | Enables `:startdev` / `:devdiff` |

---

## Prerequisites

1. **Linux** (primary dev target)
2. **Go 1.26+**
3. **Nerd Font** terminal — see [FONTS.md](FONTS.md)
4. At least one supported agent on PATH (`claude`, `copilot`, `cursor-agent`/`agent`, or `codex`)
5. Agent authenticated (Copilot logged in, Claude configured)

---

## Happy Path

Exact steps a stranger should reproduce after clone.

### 1. Clone and build

```bash
git clone https://github.com/newtosh/hypermux.git
cd hypermux
go mod download
make build
```

Expected: `./hypermux` binary exists, no build errors.

### 2. Launch

```bash
./hypermux
# or with debug logging:
make dev   # DEBUG=1 ./hypermux
```

Expected: TUI loads with one empty pane, status bar, prompt input at bottom.

### 3. Open two panes with agents

In command mode (`:`):

```
:start copilot claude
```

Expected: Both panes show agent PTY output. Trust dialogs may appear.

### 4. Accept trust (if prompted)

```
:trust
```

Expected: Enter sent to each agent PTY; trust menus clear.

### 5. Link panes and send a global prompt

1. Ensure panes are **linked** (orange border) — default when prompt input focused
2. Type: `List files in this directory`
3. Press **Enter**

Expected: Prompt sent to all linked panes.

### 6. Complete a trivial agent task

```
Create a file called ALPHA-TEST.md with the text "hello alpha"
```

Expected: Agent creates file in ephemeral workspace; footer stats update.

### 7. Review changes with `:diff`

```
:diff
```

Expected: Diff viewer in agent pane area; `j`/`k` navigate; `a` apply, `d` drop; `q` close.

### 8. Help

Press `?` or type `:help`.

---

## Alpha scope (what works / claimed)

| Feature | Alpha status |
|---------|--------------|
| Multi-pane horizontal layout | ✅ |
| `:start` multi-agent | ✅ |
| `:trust` | ✅ |
| `:tab` | ✅ — cycles agent mode (manual/auto/plan) via PTY Tab |
| Claude / Copilot / Codex / Cursor agents | ✅ Code present; needs CLI on PATH |
| Ephemeral workspaces | ✅ |
| Global prompt → linked panes | ✅ |
| Pane linking, maximize, scroll mode | ✅ |
| Diff viewer (`:diff`) | ✅ |
| `:help` modal | ✅ |
| Session persistence | ❌ |
| Pane close/destroy | ❌ `:stop` only |
| `go install @latest` | ❌ Module path not published |

### Dev-only (not required for alpha)

Hidden unless `DEV_MODE=1`: `:startdev`, `:devdiff`, `:dev`

---

## Known limitations

1. **No unit tests yet** — `go test` passes vacuously
2. **Module path mismatch** — `jonn` vs `newtosh` in go.mod
3. **Agent quotas/auth** — F3/F4 depend on live agent CLI state
4. **Pane destroy** — `:stop` stops agent but pane slot remains
5. **macOS** — untested (Linux primary)
6. **Lint** — strict linters disabled for alpha; re-enable post-alpha

---

## Architecture quick reference

| Concern | Primary files |
|---------|---------------|
| Pane lifecycle | `internal/app/model.go`, `internal/components/pane/pane.go` |
| Agent PTY + readiness | `internal/agent/agent.go`, `pkg/vterm/emulator.go` |
| Global prompt routing | `internal/app/model.go` (`PromptSubmitMsg`, `manualLinkState`) |
| Diff viewer | `internal/components/diffviewer/viewer.go`, `internal/workspace/diff.go` |
| Help | `internal/components/help/help.go` |

---

## Sign-off checklist

Before flipping repo to public:

- [x] `make build` green
- [x] `make check` green (alpha-pragmatic lint config documented above)
- [x] Tuile F1 + F2 green on audit machine
- [x] Tuile F3 + F4 smoke attempted (agent-dependent)
- [x] Tuile F5 browser integration test
- [x] LICENSE + SECURITY + CODE_OF_CONDUCT committed
- [x] README matches alpha truth
- [x] No secrets or personal paths in tracked files
- [ ] Maintainer happy-path on clean clone
- [ ] Module/install URLs agreed (`go.mod` → `newtosh` if desired)
