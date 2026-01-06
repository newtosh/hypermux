# Persistent Workspaces Design

## Problem Statement

Currently, HyperMux creates ephemeral workspaces with random paths like:
```
/tmp/hypermux-GitHub Copilot CLI-1765991787786391451-539807855/
```

This causes two major issues:
1. **Agent Trust Friction**: Tools like GitHub Copilot must trust the workspace folder before executing. Since the path changes each session, users must re-trust every time.
2. **Lost Context**: Workspace is destroyed on exit, losing any intermediate state that could be useful for debugging.

## Proposed Solution

Implement **deterministic workspace paths** based on project directory hash:

```
~/.hypermux/workspaces/<project-hash>-<agent-name>/
```

### Example:
- Project: `/Users/john/projects/rovo-mcp-auth-handler`
- Hash: `7a3f9e2d` (SHA256 truncated to 8 chars)
- Claude workspace: `~/.hypermux/workspaces/7a3f9e2d-claude-code/`
- Copilot workspace: `~/.hypermux/workspaces/7a3f9e2d-copilot/`

## Design Details

### 1. Hash Generation

```go
func generateWorkspaceHash(sourceDir string) string {
    absPath, _ := filepath.Abs(sourceDir)
    hash := sha256.Sum256([]byte(absPath))
    // Use first 8 bytes as hex (16 characters)
    return fmt.Sprintf("%x", hash[:8])
}
```

**Properties:**
- Deterministic: Same project always gets same hash
- Collision-resistant: SHA256 makes collisions unlikely
- Readable: 16 hex chars is recognizable but not too long

### 2. Workspace Creation Logic

```go
func NewPersistentWorkspace(sourceDir, agentName string, config Config) (*EphemeralWorkspace, error) {
    // Generate deterministic path
    projectHash := generateWorkspaceHash(sourceDir)
    id := fmt.Sprintf("%s-%s", projectHash, agentName)

    // Use ~/.hypermux/workspaces/ instead of temp dir
    homeDir, _ := os.UserHomeDir()
    baseDir := filepath.Join(homeDir, ".hypermux", "workspaces")
    workDir := filepath.Join(baseDir, id)

    // Check if workspace already exists
    if _, err := os.Stat(workDir); err == nil {
        logDebug("Reusing existing workspace: %s", workDir)
        // Load existing workspace
        return loadExistingWorkspace(workDir, sourceDir, agentName, config)
    }

    // Create new workspace
    if err := os.MkdirAll(workDir, 0755); err != nil {
        return nil, fmt.Errorf("failed to create workspace: %w", err)
    }

    // ... rest of initialization (same as ephemeral)
}
```

### 3. Workspace Lifecycle

```
┌─────────────┐
│   Start     │
│  :start     │
└──────┬──────┘
       │
       ├─ Workspace exists? ──Yes──> Load existing + sync changes
       │
       └─ No ──> Create new + copy files
              │
              └──> Both paths converge
                   │
                   ├──> Track file changes
                   ├──> Review diffs
                   ├──> Approve/reject
                   └──> Continue session
                        │
                        └──> On exit: Keep workspace
                             │
                             └──> Next session: Reuse!
```

### 4. File Sync Strategy

**On Workspace Load (Reusing Existing):**
1. Compare source files with workspace snapshot
2. If source changed since last session:
   - Show diff of source changes
   - Ask user to accept/reject
   - If rejected, keep old workspace version
3. Sync accepted changes to workspace

**During Session:**
- Same as current behavior
- Track changes in workspace
- Show diffs for review
- Apply approved changes to source

### 5. Configuration

Add to `~/.hypermux/config.json`:

```json
{
  "workspace_mode": "persistent",  // or "ephemeral"
  "workspace_base_dir": "~/.hypermux/workspaces",
  "workspace_cleanup_days": 30  // Remove unused workspaces after N days
}
```

**Default**: `ephemeral` for backward compatibility

### 6. Cleanup Command

Add `:cleanup` command:

```
:cleanup              # List old workspaces
:cleanup 7d           # Remove workspaces unused for 7 days
:cleanup all          # Remove all workspaces (with confirmation)
:cleanup <hash>       # Remove specific workspace
```

## Implementation Plan

### Phase 1: Core Infrastructure
- [ ] Add config schema for workspace mode
- [ ] Implement hash generation function
- [ ] Create `NewPersistentWorkspace()` function
- [ ] Add workspace existence check and loading
- [ ] Update `NewEphemeralWorkspace()` to support both modes

### Phase 2: Source Sync on Load
- [ ] Implement source change detection (compare with snapshot)
- [ ] Add UI for source sync diff review
- [ ] Handle user accept/reject of source changes
- [ ] Update workspace snapshot after sync

### Phase 3: Cleanup & Management
- [ ] Add `:cleanup` command
- [ ] Implement workspace age tracking (last access time)
- [ ] Add automatic cleanup on startup (configurable)
- [ ] Display workspace info in `:workspace` command

### Phase 4: Testing & Migration
- [ ] Add unit tests for hash generation
- [ ] Test workspace reuse across sessions
- [ ] Test migration from ephemeral to persistent
- [ ] Add integration tests for sync scenarios
- [ ] Update documentation

## Benefits

### User Experience
✅ Trust workspace once per project
✅ Faster startup (reuse existing structure)
✅ Better debugging (inspect workspace between sessions)
✅ Predictable paths for tooling

### Maintains Safety
✅ Files still isolated in workspace
✅ Diff review/approve workflow unchanged
✅ Source files never modified without approval
✅ Each agent has separate workspace

## Edge Cases

### 1. Hash Collision
**Probability**: ~1 in 2^64 for 8-byte hash
**Mitigation**: If collision detected, append counter: `7a3f9e2d-1`, `7a3f9e2d-2`

### 2. Workspace Corruption
**Scenario**: User manually edits workspace
**Solution**: Add `:reset` command to delete and recreate workspace

### 3. Source Directory Moved
**Scenario**: Project moves from `/old/path` to `/new/path`
**Result**: New hash, new workspace created
**Mitigation**: Document this behavior, add `:workspace migrate` command

### 4. Multiple HyperMux Sessions
**Scenario**: User runs HyperMux twice on same project
**Mitigation**: Lock file in workspace directory, show error if locked

### 5. Disk Space
**Scenario**: Workspaces accumulate over time
**Mitigation**: Cleanup command + auto-cleanup old workspaces

## Backward Compatibility

- Default to `ephemeral` mode (current behavior)
- No breaking changes to existing functionality
- Users opt-in to `persistent` mode via config
- Clear migration guide in documentation

## Future Enhancements

1. **Workspace Templates**: Pre-configure workspaces for common project types
2. **Shared Workspaces**: Multiple agents share one workspace (advanced mode)
3. **Cloud Sync**: Sync workspaces across machines (via Git or rsync)
4. **Workspace Profiles**: Different workspace configs per project

## Open Questions

1. Should we support workspace-specific ignore patterns?
2. How to handle very large projects (>10GB)?
3. Should workspace cleanup be automatic or manual only?
4. Should we show workspace size in UI?

## References

- Current implementation: `internal/workspace/workspace.go`
- Agent integration: `internal/app/model.go` (lines 1616-1630)
- Trust folders config: GitHub Copilot stores in `~/.copilot/config.json`
