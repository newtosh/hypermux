# HyperMux Known Issues & Troubleshooting

## Issue #1: Cursor appears in agent pane with soft returns

**Symptoms:**
- When typing, cursor appears in the agent pane instead of the prompt bar
- Multiple blank lines (soft returns) appear in the agent pane
- Enter key doesn't submit prompts

**Cause:**
- Focus has switched from the prompt bar to the agent pane
- This happens when you press `Tab` or click in the agent pane

**Solution:**
- Press `Esc` to return focus to the prompt bar
- The help text at the bottom shows which mode you're in:
  - `?: help | Tab: focus pane ...` = Focus is on prompt (correct)
  - `Tab/Esc: input | ↑↓: scroll ...` = Focus is on pane (press Esc to fix)

## Issue #2: Copilot CLI "Execution failed: fetch failed"

**Symptoms:**
- Copilot starts successfully and shows login status
- When you try to use Copilot, it shows "✗ Execution failed: fetch failed"
- Copilot works fine outside of HyperMux in a regular terminal

**Root Cause (CONFIRMED):**
The ephemeral workspace directory must be added to Copilot's trusted folders before it can execute commands. Each time HyperMux starts, it creates a new random workspace path like:
```
/tmp/hypermux-GitHub Copilot CLI-1765991787786391451-539807855
```

Since the path is randomly generated each session, you must manually trust the folder every time you start HyperMux.

**Current Workaround:**
When you see "Execution failed: fetch failed", Copilot will prompt to add the folder to trusted folders. Accept this prompt, and Copilot will work for that session. You'll need to do this each time HyperMux starts.

**Planned Enhancement:**
Implement persistent/deterministic workspace paths (see Future Enhancements section below) so workspaces only need to be trusted once.

**Troubleshooting Steps:**

1. **Check if Copilot works outside HyperMux:**
   ```bash
   # Test in a regular terminal
   copilot
   # Try a simple command
   > Explain what this project does
   ```

2. **Check network/proxy settings:**
   ```bash
   # Check if proxy env vars are set
   env | grep -i proxy
   env | grep -i http
   ```

3. **Try adding the workspace to trusted folders:**
   - The error might be related to the ephemeral workspace path
   - Copilot automatically adds trusted folders, but the temp path might not persist

4. **Check Copilot logs for details:**
   ```bash
   # View the most recent log file
   ls -lt ~/.copilot/logs/ | head -5
   tail -50 ~/.copilot/logs/session-<most-recent>.log
   ```

5. **Try a different TERM value:**
   - Current setting: `TERM=xterm-256color`
   - Some CLIs work better with specific TERM values
   - To test, edit `internal/agent/agent.go` line 608-614 and try `TERM=xterm` or `TERM=screen`

**Potential Fixes:**

### Option A: Pass through more environment variables
Edit `internal/agent/agent.go` around line 602-616 to preserve more env vars:
```go
env := enhancePathForNode()
// Preserve HTTP/proxy environment variables
for _, envVar := range []string{"HTTP_PROXY", "HTTPS_PROXY", "NO_PROXY", "http_proxy", "https_proxy", "no_proxy"} {
    if val := os.Getenv(envVar); val != "" {
        env = append(env, fmt.Sprintf("%s=%s", envVar, val))
    }
}
```

### Option B: Use the user's working directory instead of ephemeral workspace
- The ephemeral workspace might not have the same network access
- Try using `:start` from your actual project directory instead

### Option C: Check GitHub Copilot authentication
```bash
# Re-authenticate if needed
copilot auth logout
copilot auth login

# Verify authentication
copilot config get github-token
```

## Issue #3: Status Bar Width (FIXED in v0.2.0)

**Fixed**: Status bar now correctly matches pane widths by accounting for padding.

## Issue #4: Working Directory Not Showing (FIXED in v0.2.0)

**Fixed**: Status bar now shows `Session: hmx-001 • ~/path/to/directory`

## General Tips

1. **Focus Management:**
   - `Tab` = Switch from prompt to pane
   - `Esc` = Switch from pane to prompt
   - `Ctrl+B` then key = Chord mode for advanced controls

2. **Debugging:**
   - Run with `DEBUG=1 ./hypermux` to enable debug logging
   - Check `hypermux-debug.log` for detailed logs
   - Check `~/.copilot/logs/` for Copilot-specific errors

3. **Agent Issues:**
   - If an agent stops responding, try `:restart`
   - If an agent fails to start, check it works outside HyperMux first
   - Use `:help` to see available commands

## Future Enhancements

### Persistent Workspace Paths

**Problem:**
Currently, ephemeral workspaces use random paths that must be trusted by Copilot each session. This creates friction in the user experience.

**Proposed Solution:**
Use deterministic workspace paths based on a hash of the project directory:

```
~/.hypermux/workspaces/<project-hash>-<agent-name>/
```

**Design Considerations:**

1. **Hash Generation:**
   - Use SHA256 hash of absolute project path
   - Example: `/Users/john/projects/my-app` → `a1b2c3d4...` → `~/.hypermux/workspaces/a1b2c3d4-claude-code/`
   - Truncate hash to 8-12 characters for readability

2. **Workspace Lifecycle:**
   - **On Start**: Create workspace if doesn't exist, or reuse existing
   - **On Session**: Copy files from project → workspace (same as current behavior)
   - **On Exit**: Keep workspace directory for next session
   - **Cleanup**: Add `:cleanup` command to remove old workspaces

3. **Benefits:**
   - Only need to trust workspace path once per project
   - Faster startup (no need to recreate workspace structure)
   - Better debugging (can inspect workspace between sessions)
   - Predictable paths for tooling integration

4. **Maintains Current Behavior:**
   - Files still copied to isolated workspace (safety)
   - Diff review/approve workflow unchanged
   - Original project files never modified until approved
   - Each agent still gets its own workspace

5. **Example Workflow:**
   ```bash
   # First time
   cd ~/projects/my-app
   hypermux
   # Copilot prompts to trust ~/.hypermux/workspaces/a1b2c3d4-copilot/
   # User approves once

   # Subsequent sessions
   cd ~/projects/my-app
   hypermux
   # No trust prompt - already trusted!
   # Workspace reused, files synced
   ```

6. **Migration Path:**
   - Add `workspace_mode` config option: "ephemeral" (current) or "persistent" (new)
   - Default to "ephemeral" for backward compatibility
   - Users opt-in to "persistent" mode

**Implementation Tasks:**
- [ ] Add config option for workspace mode
- [ ] Implement deterministic path generation
- [ ] Update workspace creation to check for existing workspace
- [ ] Add workspace cleanup command
- [ ] Update documentation
- [ ] Add tests for path collision scenarios

## Reporting Issues

When reporting issues, please include:
1. HyperMux version (shown in status bar)
2. Output of `DEBUG=1 ./hypermux` when the issue occurs
3. Screenshot if UI-related
4. Steps to reproduce
5. Your OS and terminal emulator

Submit issues at: https://github.com/jon-xo/hypermux/issues
