---
title: OpenCode learnings and hypermux rebrand - Plan
date: 2026-07-18
type: feature
artifact_contract: ce-unified-plan/v1
artifact_readiness: implementation-ready
product_contract_source: ce-brainstorm
execution: code
---

# OpenCode learnings and hypermux rebrand - Plan

## Goal Capsule

**Objective:** Ship a phased alpha improvement pass that (1) standardizes user-facing branding to lowercase `hypermux`, and (2) applies mux-relevant OpenCode-inspired UX patterns for orchestration, trust, discoverability, and pane attention — without integrating OpenCode as a pane agent.

**Product authority:** hypermux remains a terminal multiplexer over external agent CLIs. OpenCode is reference architecture only.

**Stability floor:** Recent Cursor/trust fixes (R10) are prerequisite; do not regress them.

**Execution profile:** Phased PRs — U1+U2 first (rebrand ship), then UX units U3–U7 as separate PRs in dependency order. Each unit should land with `make build` and `make check` green; integration tests run per Verification Contract.

**Stop conditions:** Do not add OpenCode runtime, session persistence, env var renames, or module path changes (R20–R22).

**Tail ownership:** `ce-work` executes units in dependency order; progress tracked via git, not in this file.

---

## Product Contract

**Product Contract preservation:** unchanged — requirements R1–R22 and product Key Decisions KTD1–KTD4 preserved. Planning resolves OQ1–OQ3 in Planning Contract KTD6–KTD8.

### Summary

hypermux orchestrates heterogeneous agent CLIs in linked split panes with ephemeral workspaces and a global prompt bar. OpenCode is a first-party single-agent product with durable sessions, granular permissions, and a polished TUI. This plan captures mux-relevant learnings from OpenCode and a lowercase `hypermux` rebrand spec for UI and user-facing docs, without pursuing single-agent feature parity.

### Problem Frame

Early-alpha hypermux works for dual-agent happy paths (Tuile-verified trust, borders, broadcast) but still struggles with nested TUI reliability (Cursor scrollback, composer input, prompt delivery) and inconsistent branding (`HyperMux`, `HYPERMUX`, and `hypermux` coexist). OpenCode invests heavily in permission UX, discoverability, session recovery, and honest scope documentation — areas where hypermux can borrow patterns without becoming an agent runtime.

### Requirements

**Research and strategy**

- R1. All OpenCode learnings must be classified as **mux-relevant** (orchestration, trust, broadcast, pane UX, testing) vs **agent-internal** (LSP, plugins, provider routing, session compaction) before implementation.
- R2. Learnings marked agent-internal are documented for awareness only and excluded from alpha implementation unless they unblock mux behavior.
- R3. The plan preserves alpha scope discipline: no session persistence, no pane destroy, no embedded OpenCode runtime, no desktop/IDE surfaces.

**Rebrand (UI + user-facing docs)**

- R4. All in-app user-visible product strings use **`hypermux`** (lowercase), not `HyperMux` or `HYPERMUX`.
- R5. Rebrand touchpoints include at minimum: status bar title, welcome screen, help modal title, pane workspace footer label, and integration test screen markers that assert branding.
- R6. Binary name (`./hypermux`), session ID prefix (`hmx-`), and debug log prefixes may remain unchanged in this effort.
- R7. Environment variables (`HYPERMUX_*`, `HYPERMUX_TEST`) remain unchanged in this effort to avoid breaking alpha workflows and CI.
- R8. User-facing docs (`README.md`, `ALPHA.md`, `CONTRIBUTING.md`, `docs/testing.md`, `SETUP.md` where product name appears) adopt lowercase `hypermux` in prose titles and descriptions.
- R9. Legal and formal names (`LICENSE`, `SECURITY.md`, `CODE_OF_CONDUCT.md`) may keep historical casing if required; add a one-line note in CONTRIBUTING that the product name is `hypermux`.

**Stability baseline (prerequisite, not new scope)**

- R10. Recent agent-pane fixes (durable ephemeral trust, Cursor PTY replay scrollback, composer line-clear before broadcast, focus-in before Cursor input) are treated as the stability floor before layering OpenCode-inspired UX.

**OpenCode-inspired usability (prioritized backlog)**

- R11. **Orchestration UX:** Global prompt broadcast must wait for per-pane readiness where agents block on busy states; linked-pane state must be visually obvious (orange border + link icon — already present; extend with clearer unlink/maximize behavior in help).
- R12. **Trust and permissions metaphor:** Document in help that hypermux is not a sandbox; trust and `:trust` are UX aids for external CLI dialogs. Explore session-scoped "always trust ephemeral" affordance beyond `HYPERMUX_AUTO_TRUST=0` (inspired by OpenCode once/always/reject).
- R13. **Mode visibility:** Surface agent mode hints in pane chrome or status when detectable (e.g. after `:tab`), analogous to OpenCode's build/plan indicator.
- R14. **Discoverability:** Improve command discovery — fuzzy or categorized `:help` / command list; document chord prefix (`Ctrl+B`) and link toggle (`l`) in onboarding copy.
- R15. **Attention when background panes change:** Notify or badge when a non-focused linked pane errors, finishes, or needs trust while the user is in the global prompt (inspired by OpenCode `attention` block).
- R16. **Config layering:** Document precedence for hypermux config (global `~/.hypermux_config`, project dir, env overrides) mirroring OpenCode's predictable override model; split display prefs from workspace flags if needed.
- R17. **Workspace undo path:** Before destructive apply or after broadcast prompts, consider snapshot/diff rollback story for ephemeral workspaces (inspired by OpenCode `/undo` — mux-native via `:drop` / workspace snapshot, not git session undo).
- R18. **Onboarding:** Welcome screen and `ALPHA.md` happy path should mirror OpenCode's honesty: what works, what does not, one clear first-run sequence (`:start` → `:trust` → prompt).
- R19. **Testing:** Expand Tuile integration coverage for dual-agent broadcast concatenation regressions and rebrand string assertions; keep package-local integration tag discipline (`-tags=integration`).

**Explicit non-goals for this plan**

- R20. Adding `opencode` as a `:start` agent.
- R21. Headless OpenAPI server, plugins, LSP integration, or provider `/connect` flows.
- R22. Full rename of `HYPERMUX_*` env vars or Go module path (`github.com/jonn/hypermux`).

### Key Decisions

- KTD1. **Reference-only OpenCode relationship** over integrating OpenCode as a pane agent — hypermux's value is multi-agent orchestration, not replacing external CLIs.
- KTD2. **UI + docs rebrand to `hypermux`** over full product rename (env vars, module path, binary) in this phase.
- KTD3. **Balanced research priority** across agent reliability, orchestration, onboarding, and testing — not a single-track OpenCode mimic.
- KTD4. **Mux-native pattern adoption** over chasing OpenCode feature parity (sessions, permissions engine, desktop app).
- KTD5. **Requirements-only artifact now** — superseded by this implementation plan.

### Scope Boundaries

**In scope**

- Rebrand in TUI components, listed docs, and integration test markers.
- OpenCode-inspired UX backlog R11–R19 as phased implementation units.
- Documentation for config precedence and workspace rollback (R16, R17).

**Out of scope**

- OpenCode runtime integration, session persistence, pane destroy, `go install @latest`, macOS verification.
- OpenCode-internal features: MCP, LSP tools, plugin hooks, server mode, desktop app, share URLs, `/init` AGENTS.md generation (unless later adapted as ephemeral workspace seeding).

### Success Criteria

- SC1. A reader can distinguish hypermux from OpenCode in one paragraph (mux vs agent) and see a prioritized list of adoptable patterns with mux-relevance tags.
- SC2. Rebrand acceptance: no user-visible `HyperMux` or `HYPERMUX` in TUI or listed docs after implementation; tests updated accordingly.
- SC3. `ALPHA.md` happy path remains accurate; new UX claims are test-backed via Tuile where feasible.
- SC4. `/ce-plan` can enrich this file without inventing product behavior — requirements and KTDs are stable.

### OpenCode learnings catalog (for planning)

| ID | Learning (from OpenCode) | Mux relevance | Suggested hypermux expression |
|----|--------------------------|---------------|------------------------------|
| L1 | Honest alpha README scope tables | High | Already in `README.md` / `ALPHA.md` — keep updated |
| L2 | Tab mode with visible indicator | High | Pane/status mode hint after `:tab` |
| L3 | Leader-key chord namespace (`ctrl+x`) | Medium | Document `Ctrl+B` chords; reduce conflicts |
| L4 | Permission once / always / reject | High | Extend ephemeral trust UX beyond env flag |
| L5 | `attention` on background events | High | Badge/notify on inactive pane error/trust |
| L6 | Slash command + palette discoverability | Medium | Richer `:help` / command search |
| L7 | Git-backed `/undo` | Medium | Workspace snapshot + `:drop` story |
| L8 | Layered config precedence | Medium | Document `~/.hypermux_config` + project + env |
| L9 | Separate TUI config file | Low | Optional `tui.yaml` for theme/keybinds |
| L10 | Theme + `COLORTERM` guidance | Low | Extend `FONTS.md` / theme docs |
| L11 | Durable session events for testing | Medium | Tuile SSE/stream assertions |
| L12 | Package-local test discipline | High | `make check` vs `test-integration` docs |
| L13 | Terminal restore on interrupt | High | PTY/vterm cleanup on quit/Ctrl+C |
| L14 | Explicit SECURITY.md threat model | High | Clarify mux is not sandbox |
| L15 | Project `AGENTS.md` context | Low | Seed ephemeral workspace README/conventions |

### Outstanding Questions

Resolved at planning time — see Planning Contract KTD6–KTD8. Deferred implementation unknowns remain in Open Questions under Planning Contract.

### Grounding references

- hypermux extraction: `/tmp/compound-engineering/ce-brainstorm/hypermux-grounding/grounding.md`
- OpenCode extraction: `/tmp/compound-engineering/ce-brainstorm/opencode-research/grounding.md`

---

## Planning Contract

### Assumptions

- Agent CLIs (`claude`, `cursor-agent`, `copilot`, `codex`) remain external; hypermux does not embed agent logic beyond PTY bridging.
- Tuile testkit remains available via `go.mod` replace to sibling `../tuile` for integration tests.
- Rebrand PR lands before UX PRs to avoid string churn conflicts.

### Key Technical Decisions

- KTD6. **Phased PR delivery** — rebrand + test markers (U1, U2) ship first; UX backlog (U3–U7) follows in separate PRs. Chosen over one mega-PR to keep review and rollback granular.
- KTD7. **Version display `hypermux v{version}`** everywhere user-visible (status bar, welcome screens, help title). Chosen over bare `hypermux` for boot confirmation parity with current status bar behavior.
- KTD8. **Maximize keeps auto-unlink** — when a pane is maximized, background panes unlink from broadcast; document in help rather than changing default. Resolves OQ1.
- KTD9. **Reference-only OpenCode** (session-settled: user-approved — chosen over pane agent integration: hypermux value is multi-agent orchestration, not replacing external CLIs). Instantiates product KTD1.
- KTD10. **UI + docs rebrand only** (session-settled: user-approved — chosen over full env/module rename: avoids breaking alpha CI and contributor workflows). Instantiates product KTD2.
- KTD11. **Proactive prompt queue at model layer** — extend `pendingPrompts` in `internal/app/model.go` to queue on agent-busy before send, not only on `SendInput` error. Chosen over per-agent-only blocking (Cursor already blocks internally) for consistent dual-agent broadcast.
- KTD12. **Session-scoped trust preference** — add in-session "always trust ephemeral" toggle surfaced in help/status, persisting for the hypermux session only (not new global config file). Chosen over full once/always/reject dialog that writes external CLI state.
- KTD13. **Pane chrome for attention** — use existing pane border/title area for error/trust-needed badges on non-focused linked panes; avoid modal interrupts. Inspired by OpenCode L5.
- KTD14. **Mode hints are best-effort** — parse agent screen text per agent implementation; degrade to no hint when unknown. Chosen over unified mode API across heterogeneous CLIs.
- KTD15. **R16 is docs-only** — document actual `~/.hypermux_config` precedence; do not add project-level config file in this pass.
- KTD16. **R17 is docs + existing commands** — document `:drop`, `.bak` from apply, and ephemeral snapshot behavior; no new `:undo` command unless implementation reveals a small wrapper is trivial.

### Sequencing

```
U1 (rebrand) → U2 (tests) → U3 (onboarding) → U4 (trust UX) → U5 (orchestration) → U6 (pane signals) → U7 (config docs)
```

U2 can start in parallel with U1 tail (integration marker updates) but must merge after U1 strings land.

### High-Level Technical Design

**Rebrand surface map**

```mermaid
flowchart LR
  subgraph tui [TUI user-visible]
    SB[statusbar.go]
    PN[pane.go welcome + footer]
    HP[help.go modal]
    MD[model.go welcome + help overlay + :help text]
  end
  subgraph verify [Verification]
    IT[integration tests]
    DOC[user-facing docs]
  end
  U1[U1 Rebrand] --> SB & PN & HP & MD
  U1 --> DOC
  U2[U2 Tests] --> IT
```

**Broadcast readiness flow (U5)**

```mermaid
sequenceDiagram
  participant User
  participant Model as model.go
  participant Agent as agent.Agent

  User->>Model: PromptSubmitMsg
  Model->>Agent: IsReady / busy check
  alt agent busy
    Model->>Model: pendingPrompts[pane]=prompt
    Agent-->>Model: AgentReadyMsg
    Model->>Agent: SendInput(prompt)
  else agent ready
    Model->>Agent: SendInput(prompt)
  end
```

**Attention state (U6)**

| Pane state | Focused | Linked | Signal |
|------------|---------|--------|--------|
| Running | yes | yes | normal border |
| Trust needed | no | yes | badge on pane title |
| Error | no | yes | error badge + status bar hint |
| Finished | no | yes | subtle completion marker |

---

## Scope Boundaries

### Deferred for later

- OpenCode L9 separate `tui.yaml` theme file.
- OpenCode L11 Tuile SSE/stream event assertions (beyond screen markers).
- OpenCode L15 ephemeral workspace AGENTS.md seeding.
- L13 terminal restore audit (verify existing cleanup; fix only if regression found).
- Project-level config file (beyond R16 docs).

### Deferred to Follow-Up Work

- `go install @latest` distribution story.
- macOS verification pass.
- CI wiring for `TestHypermuxDualAgentBroadcastPrompts` if flaky on GitHub runners (keep local `make test-integration` until stable).

### Outside this product's identity

- Running OpenCode inside a pane.
- hypermux as agent runtime with provider routing, plugins, or LSP.

---

## Implementation Units

### U1. Rebrand user-visible strings

**Goal:** Replace all user-visible `HyperMux` / `HYPERMUX` with `hypermux v{version}` or `hypermux` per context (KTD7).

**Requirements:** R4, R5, R6, R8, R9, SC2

**Dependencies:** none

**Files:**

- `internal/components/statusbar/statusbar.go`
- `internal/components/pane/pane.go`
- `internal/components/help/help.go`
- `internal/app/model.go` (welcome, help overlay, `:help` text)
- `README.md`, `ALPHA.md`, `CONTRIBUTING.md`, `docs/testing.md`, `SETUP.md`

**Approach:** Use `hypermux v{version}` in status bar and pane welcome headers; use `hypermux` in help section titles and footer labels where version is redundant. Leave `[HyperMux]` debug logs and `HYPERMUX_*` env references unchanged (R6, R7). Add CONTRIBUTING product-name note (R9).

**Patterns to follow:** Existing lipgloss title styles in statusbar and pane welcome blocks.

**Test scenarios:**

- Happy path: status bar renders `hypermux v` + version string.
- Happy path: pane welcome and help modal titles contain lowercase `hypermux` only.
- Edge case: grep of user-visible TUI strings finds no `HyperMux` or `HYPERMUX` outside debug comments.

**Verification:** Manual boot shows consistent branding; doc titles updated.

---

### U2. Rebrand test assertions and stability gate

**Goal:** Update integration tests and add a lightweight rebrand guard so SC2 cannot regress silently.

**Requirements:** R5, R19, SC2, SC3

**Dependencies:** U1

**Files:**

- `test/integration/hypermux_browser_test.go`
- `ALPHA.md` (screen marker table)
- Optional: `internal/app/rebrand_test.go` or extend `statusbar` test file for version string helper

**Approach:** Replace `HyperMux` / `HYPERMUX` markers in browser test with `hypermux v` pattern. Update ALPHA.md Tuile signal table. Consider a unit test that asserts status bar format string uses lowercase product name.

**Execution note:** Run `make test-integration-fast` after marker updates; full broadcast test remains optional local gate.

**Test scenarios:**

- Covers F1 / boot marker: `TestHypermuxBrowserMatchesPlainScreen` waits for `hypermux v` not legacy casings.
- Integration: existing trust+borders tests still pass with new markers.
- Happy path: ALPHA.md marker table matches integration expectations.

**Verification:** `make test-integration-fast` green; no legacy casing in test assertions.

---

### U3. Onboarding and discoverability

**Goal:** Welcome screens and help copy teach the alpha happy path and chord namespace (R14, R18, L3, L6).

**Requirements:** R14, R18, SC3

**Dependencies:** U1

**Files:**

- `internal/app/model.go` (no-agents welcome, bottom hints)
- `internal/components/pane/pane.go` (idle pane welcome)
- `internal/components/help/help.go` (chord + command tabs)
- `README.md`, `ALPHA.md`

**Approach:** Add three-step first-run line (`:start` → `:trust` → type prompt). Document `Ctrl+B` chord prefix and `l` link toggle on welcome and in help Navigation/Chord tabs. Align `:help` inline text with `?` modal content to reduce drift — either cross-reference or share string constants for command list headings.

**Patterns to follow:** Existing help tab structure in `help.go`; honest scope tables in `README.md`.

**Test scenarios:**

- Happy path: Tuile F1 `WaitContains` finds onboarding sequence text on boot.
- Happy path: help modal contains chord prefix and link toggle documentation.
- Edge case: `:help` and `?` modal list the same core commands (no contradictory descriptions).

**Verification:** ALPHA.md happy path unchanged structurally; F1 integration test updated for new welcome copy.

---

### U4. Trust and security UX

**Goal:** Clarify mux-is-not-sandbox metaphor and add session-scoped always-trust affordance (R12, L4, L14).

**Requirements:** R12, SC3

**Dependencies:** U1, U3

**Files:**

- `internal/components/help/help.go`
- `internal/app/model.go` (`:help` text, optional session trust flag)
- `SECURITY.md`
- `internal/agent/trust.go` (wire session override if needed)

**Approach:** Expand help Trust section: hypermux orchestrates external CLIs; `:trust` and auto-trust are conveniences, not sandbox guarantees. Extend SECURITY.md with threat model paragraph (agents run with user privileges in PTY). Add session-level `alwaysTrustEphemeral` toggled via help copy or `:trust` success path — overrides per-start behavior without writing new global config keys.

**Patterns to follow:** `AutoTrustEphemeral` in `model.go` config; `trust_launch.go` CLI pre-grant pattern.

**Test scenarios:**

- Happy path: help screen contains not-a-sandbox disclaimer.
- Happy path: with session always-trust enabled, second agent start skips PTY trust injection when grant prepared.
- Edge case: `HYPERMUX_AUTO_TRUST=0` still wins over session toggle (env precedence).

**Verification:** `go test ./internal/agent/... -run Trust` green; manual F2 trust flow still passes.

---

### U5. Orchestration readiness for broadcast

**Goal:** Queue global prompts when linked agents are busy; document maximize unlink behavior (R11, KTD8, KTD11).

**Requirements:** R11, SC3

**Dependencies:** U3 (help copy for maximize)

**Files:**

- `internal/app/model.go` (`PromptSubmitMsg`, `pendingPrompts`, `AgentReadyMsg`)
- `internal/agent/agent.go` (add `IsBusy()` or expose readiness consistently)
- `internal/components/help/help.go`
- `test/integration/dual_agent_broadcast_test.go`

**Approach:** Before `SendInput` on broadcast, check agent busy state (not ready / trust dialog / agent-specific busy strings). If busy, store in `pendingPrompts` and flush on `AgentReadyMsg` (extend existing map usage beyond error-only path). Document maximize auto-unlink in help Chord tab (KTD8).

**Execution note:** Add characterization test for pending queue behavior before changing broadcast path.

**Test scenarios:**

- Happy path: prompt sent while Cursor thinking queues and delivers after ready.
- Covers dual broadcast: `TestHypermuxDualAgentBroadcastPrompts` — both panes reflect prompts without concatenation.
- Edge case: trust dialog visible — prompt queues, not dropped.
- Error path: `SendInput` failure still retains existing retry/queue behavior.

**Verification:** Unit test for queue flush; local integration broadcast test when `claude`+`cursor` on PATH.

---

### U6. Pane attention and mode hints

**Goal:** Surface background-pane attention and best-effort mode hints (R13, R15, L2, L5).

**Requirements:** R13, R15

**Dependencies:** U5

**Files:**

- `internal/components/pane/pane.go`
- `internal/components/statusbar/statusbar.go`
- `internal/app/model.go` (`AgentErrorMsg`, `AgentFinishedMsg`, trust visibility)
- `internal/agent/agent.go` (optional mode string parser per agent)
- `test/integration/harness.go` (assertion helpers)

**Approach:** Add pane title suffixes or badge chars for `needs trust`, `error`, `done` when pane is linked but not focused. Optionally show last-detected mode hint in status bar when `:tab` cycling is used. Hook trust detection via `agent.TrustPromptVisible` on live screen content.

**Patterns to follow:** Existing link icon and border color logic in `pane.go`; maximize background list.

**Test scenarios:**

- Happy path: non-focused linked pane showing trust prompt gets visible badge in Tuile screen output.
- Happy path: agent error on background pane sets badge without stealing focus.
- Edge case: focused pane does not show attention badge (normal chrome only).
- Mode hint: after `:tab`, status or pane shows detectable mode when agent screen contains known strings (skip assertion when agent unavailable).

**Verification:** New integration test or harness helper; manual dual-pane smoke.

---

### U7. Config and workspace documentation

**Goal:** Document config precedence and workspace rollback path (R16, R17, L7, L8).

**Requirements:** R16, R17, R18

**Dependencies:** U3

**Files:**

- `docs/config.md` (new) or `SETUP.md` section
- `README.md` (link to config doc)
- `ALPHA.md` (rollback note in happy path)
- `docs/testing.md` (clarify check vs integration targets per L12)

**Approach:** Document load order: `~/.hypermux_config` JSON fields, `HYPERMUX_AUTO_TRUST` env override, `-d` project dir, dev flags. Document workspace `.bak` files on apply and `:drop` for ephemeral discard. No new config loader code (KTD15, KTD16).

**Test expectation:** none — documentation-only unit; verify via doc review and link integrity.

**Verification:** Reader can answer "which config wins?" and "how do I undo apply?" from docs alone.

---

## Verification Contract

### Per-PR gates (all units)

```text
make build
make check
```

### After U1 + U2 (rebrand ship)

```text
make test-integration-fast
```

Assert no user-visible `HyperMux` or `HYPERMUX` in:

- `internal/components/`
- `internal/app/model.go` user-facing strings (exclude debug logs)
- Listed docs from R8

### After U5 + U6 (orchestration / attention)

```text
go test ./internal/agent/... -count=1 -run 'Trust|Cursor' -timeout=90s
go test -tags=integration ./test/integration/... -run 'Broadcast|Trust' -count=1 -timeout=15m
```

Skip integration subsets when required agent CLIs absent (existing harness behavior).

### Alpha sign-off (full plan)

Re-run ALPHA.md Tier 1 flows: F1, F2, F5. Manual TUI smoke for linked prompts and diff viewer per workspace rules.

### CI parity

`.github/workflows/ci.yml` `TestHypermuxBrowser|TrustAndBorders` must stay green after U2.

---

## Definition of Done

**Global**

- All units U1–U7 merged per sequencing (may be multiple PRs).
- Product Contract requirements R4–R19 addressed or explicitly deferred in Scope Boundaries.
- No user-visible `HyperMux`/`HYPERMUX` in TUI or R8 docs (SC2).
- `make build && make check` green on clean Linux clone.
- `make test-integration-fast` green after U2.
- ALPHA.md and README reflect honest alpha scope (SC1, SC3).
- No secrets or personal paths in commits.

**Per unit**

| Unit | Done when |
|------|-----------|
| U1 | TUI + docs show lowercase `hypermux` branding per KTD7 |
| U2 | Integration markers and ALPHA table updated; fast integration green |
| U3 | Welcome + help teach happy path and chords; F1 test updated |
| U4 | Help + SECURITY not-a-sandbox; session trust toggle tested |
| U5 | Busy-aware broadcast queue; maximize documented; broadcast test passes locally |
| U6 | Background attention badges visible in integration or manual smoke |
| U7 | Config + rollback docs published and linked from README |

---

## System-Wide Impact

- **End users:** Visible branding change only in U1; UX improvements are incremental.
- **Contributors:** Must use `hypermux` in new user-facing strings; env vars unchanged.
- **CI:** Integration marker strings change in U2; no workflow env renames.

---

## Risks and Dependencies

| Risk | Mitigation |
|------|------------|
| Rebrand/test marker drift breaks CI | Land U1 and U2 in same PR or back-to-back |
| Agent-specific mode strings (U6) | Best-effort hints; no hard test on quota-blocked agents |
| Broadcast test flakiness | Prefer `WaitContainsTimeout`; defer CI wiring |
| `pendingPrompts` behavior change (U5) | Characterization test before refactor |
| Two help surfaces drift | U3 consolidates or cross-links `:help` and `?` modal |

**Dependencies:** Tuile sibling checkout for integration tests; agent CLIs on PATH for full E2E.

---

## Sources and Research

- Origin brainstorm: this file (requirements-only pass, 2026-07-18).
- Codebase patterns: `internal/app/model.go` broadcast and `pendingPrompts`; `internal/agent/trust.go`; Cursor replay in `internal/agent/agent.go`.
- Verification conventions: `ALPHA.md`, `docs/testing.md`, `Makefile` targets.
- OpenCode learnings catalog (product contract table) — reference only per KTD9.
- Institutional notes: `WORKLOG.md` (pane/help UX history); no `docs/solutions/` entries in repo.
