# HyperMux Development Worklog

## 2025-12-19 - Diff Viewer Integration and Dev Mode Enhancement

### Changes Made

#### Diff Viewer Integration
1. **Pane Replacement Architecture**
   - Changed diff viewer from modal overlay to pane replacement
   - Diff viewer now replaces the agent pane instead of overlaying the entire UI
   - Maintains status bar and title bar visibility at all times
   - Users can see application context while reviewing changes

2. **Focus-Aware Purple Borders**
   - Implemented dynamic border colors for diff viewer
   - Bright purple (#BD93F9) when diff viewer is focused
   - Dim purple (#6E5494) when unfocused (input has focus)
   - Clear visual indication of which component is active

3. **Binary File Handling**
   - Fixed unicode rendering issues with binary files
   - Implemented `isBinaryFile()` detection using null bytes and non-printable character analysis
   - Binary files now display "[Binary file]" instead of garbled characters
   - Prevents .git/index and other binary files from corrupting display

4. **Layout and Dimensions**
   - Code viewer height matches file list height exactly
   - Conservative width calculations prevent right border clipping
   - Added left margin to file list for better spacing
   - Proper accounting for headers, separators, and borders

5. **Focus Management**
   - Tab key switches focus between prompt and diff viewer
   - Escape key returns focus to prompt from diff viewer
   - 'q' key closes diff viewer
   - Keyboard navigation fully integrated with focus system

#### Dev Mode Enhancement
1. **DEV_MODE Environment Variable**
   - Added `DEV_MODE=1` environment variable support
   - Dev-only commands completely hidden when dev mode disabled
   - Shows "Unknown command" for dev commands without revealing their existence
   - Provides hint about requiring DEV_MODE=1

2. **:startdev Command**
   - Quick command to set up everything and open diff viewer automatically
   - Creates mock workspace with CONTRIBUTING.md and README.md
   - Auto-detects changes and computes diffs
   - Opens diff viewer ready for interaction
   - Progress indicators show each step (       )

3. **Mock Workspace Creation**
   - Creates ephemeral workspace from empty temp directory
   - Ensures sourceSnapshot is empty for proper change detection
   - Generates realistic mock files with meaningful content
   - Extensive debug logging for troubleshooting
   - Proper cleanup and error handling

4. **Command Isolation**
   - Dev commands (startdev, devdiff, dev) blocked without DEV_MODE=1
   - Early guard in handleCommand() before switch statement
   - Prevents accidental access to dev features in production
   - Clean separation of dev and production code paths

### Technical Details

**Files Modified:**
- `internal/app/model.go` - Diff viewer pane rendering, focus management, dev mode
- `internal/components/diffviewer/viewer.go` - Dimensions, layout, keyboard handling
- `internal/workspace/diff.go` - Binary file detection and filtering
- `internal/styles/theme.go` - Purple border colors for diff viewer

**Key Implementation:**

**Diff Viewer Pane Rendering:**
```go
// Render diff viewer in place of agent pane with matching border
func (m *Model) renderDiffViewerPane() string {
    availableForPane := m.height - 8
    var borderColor lipgloss.Color
    if m.focusMode == FocusPane {
        borderColor = styles.ColorDiffViewerFocused
    } else {
        borderColor = styles.ColorDiffViewerUnfocused
    }
    borderStyle := styles.PaneFocusedStyle.BorderForeground(borderColor)
    // ... render content
}
```

**Binary File Detection:**
```go
func isBinaryFile(path string) bool {
    // Check for null bytes and non-printable characters
    // Returns true if >30% non-printable
}
```

**Dev Mode Command Guard:**
```go
devOnlyCommands := map[string]bool{
    "startdev": true,
    "devdiff":  true,
    "dev":      true,
}
if devOnlyCommands[commandName] && !m.devMode {
    // Block access and show hint
}
```

**Mock Workspace Setup:**
```go
// Create workspace from empty temp directory
emptySourceDir, err := os.MkdirTemp("", "hypermux-dev-source-")
ws, err := workspace.NewEphemeralWorkspace(emptySourceDir, "dev-mock", wsConfig)
// Write mock files, detect changes, compute diffs
```

### Result
Complete diff viewer integration with pane-style architecture, focus-aware purple borders, proper binary file handling, and robust dev mode for rapid development and testing. The diff viewer feels like a natural part of the application with clear visual feedback and seamless keyboard navigation.

## 2025-12-18 - Help Modal UI Refinement

### Commits
- `2422a18` - Refine help modal UI with cleaner backgrounds and full-width headers
- `e9e986d` - Enhance help modal with improved styling and add left UI margin

### Changes Made

#### Help Modal Improvements
1. **Modal Overlay System**
   - Implemented true modal overlay showing dimmed background session content
   - Users can see their application context (panes, borders) while viewing help
   - Uses ANSI dim mode for background content

2. **Visual Consistency**
   - Removed inconsistent dark grey backgrounds from modal content
   - Clean navy blue background throughout
   - Section headers (Focus & Movement, History, etc.) have full-width grey backgrounds
   - Creates clear visual hierarchy and separation

3. **Title Bar**
   - Added "HyperMux - Help" title bar matching status bar style
   - Fixed background rendering to appear behind all text
   - Yellow/gold border (ColorCommand) matching main UI

4. **Tab Styling**
   - Active tab has grey background for clear indication
   - Inactive tabs use brighter foreground color (#8B9DC3) for better contrast
   - Clean separator styling without background overflow

5. **Content Layout**
   - Increased modal width from 70 to 90 characters for better coverage
   - Full-width section headers with grey backgrounds
   - Clean text rendering without unnecessary backgrounds
   - Proper spacing and padding

#### Main UI Improvements
1. **Left Margin**
   - Added 1-character left margin to entire UI
   - Prevents crowding at terminal edge
   - Better breathing room for all components

### Technical Details

**Files Modified:**
- `internal/app/model.go` - Modal overlay system, title bar rendering
- `internal/components/help/help.go` - Tab styling, section headers, content layout

**Key Implementation:**
- Used `lipgloss.Place` for centering modal
- Manual overlay with ANSI dim codes for background visibility
- Width-based styling for consistent full-width headers
- Careful background application order for proper rendering

### Result
Professional, clean help modal with excellent visual hierarchy, consistent styling, and improved usability. The modal feels integrated with the application while clearly showing help content.
