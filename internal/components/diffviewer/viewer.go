package diffviewer

import (
	"fmt"
	"strings"

	"github.com/charmbracelet/bubbles/viewport"
	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"
	"github.com/jonn/hypermux/internal/workspace"
)

// FileAction represents the action to take on a file
type FileAction int

const (
	ActionPending FileAction = iota
	ActionApply
	ActionDrop
	ActionApplied
	ActionDropped
)

func (a FileAction) String() string {
	switch a {
	case ActionPending:
		return "pending"
	case ActionApply:
		return "apply"
	case ActionDrop:
		return "drop"
	case ActionApplied:
		return "applied"
	case ActionDropped:
		return "dropped"
	default:
		return "unknown"
	}
}

// FileEntry represents a file in the diff viewer
type FileEntry struct {
	RelPath     string
	Diff        *workspace.DiffResult
	Action      FileAction
	Selected    bool
	HasConflict bool // Source changed since workspace creation
}

// DiffViewerFocus tracks which pane is focused within the diff viewer
type DiffViewerFocus int

const (
	FocusFileList DiffViewerFocus = iota
	FocusCodeView
)

// Model represents the diff viewer component
type Model struct {
	files          []FileEntry
	selectedIndex  int
	scrollOffset   int // Track scroll position for file list
	viewport       viewport.Model
	width          int
	height         int
	active         bool
	workspaceID    string
	agentName      string          // Name of the agent that generated the diff
	pendingActions []PendingAction // Actions to be executed by parent
	focusedPane    DiffViewerFocus // Track which pane is focused (file list or code view)

	// Styles
	selectedStyle   lipgloss.Style
	unselectedStyle lipgloss.Style
	addedStyle      lipgloss.Style
	removedStyle    lipgloss.Style
	contextStyle    lipgloss.Style
	headerStyle     lipgloss.Style
	actionStyle     lipgloss.Style
}

// PendingAction represents an action to be performed
type PendingAction struct {
	Type    FileAction
	RelPath string
}

// New creates a new diff viewer
func New() Model {
	vp := viewport.New(80, 20)

	return Model{
		files:         make([]FileEntry, 0),
		selectedIndex: 0,
		viewport:      vp,
		focusedPane:   FocusFileList, // Start with file list focused

		selectedStyle: lipgloss.NewStyle().
			Background(lipgloss.Color("#44475A")).
			Foreground(lipgloss.Color("#F8F8F2")).
			Bold(true),

		unselectedStyle: lipgloss.NewStyle().
			Foreground(lipgloss.Color("#6272A4")),

		addedStyle: lipgloss.NewStyle().
			Foreground(lipgloss.Color("#50FA7B")),

		removedStyle: lipgloss.NewStyle().
			Foreground(lipgloss.Color("#FF5555")),

		contextStyle: lipgloss.NewStyle().
			Foreground(lipgloss.Color("#6272A4")),

		headerStyle: lipgloss.NewStyle().
			Foreground(lipgloss.Color("#8BE9FD")).
			Bold(true),

		actionStyle: lipgloss.NewStyle().
			Foreground(lipgloss.Color("#FFB86C")).
			Bold(true),
	}
}

// SetDiffs sets the diff results to display
func (m *Model) SetDiffs(diffs []*workspace.DiffResult) {
	m.files = make([]FileEntry, len(diffs))
	m.scrollOffset = 0
	m.selectedIndex = 0

	for i, diff := range diffs {
		m.files[i] = FileEntry{
			RelPath:  diff.RelPath,
			Diff:     diff,
			Action:   ActionPending,
			Selected: false, // We track selection via selectedIndex now
		}
	}

	if len(m.files) > 0 {
		m.updateViewport()
	}
}

// SetActive sets whether the diff viewer is active
func (m *Model) SetActive(active bool) {
	m.active = active
	if active {
		m.updateViewport()
	}
}

// SetAgentName sets the name of the agent that generated the diff
func (m *Model) SetAgentName(name string) {
	m.agentName = name
}

// GetAgentName returns the name of the agent that generated the diff
func (m Model) GetAgentName() string {
	return m.agentName
}

// GetPendingActions returns actions that need to be executed
func (m *Model) GetPendingActions() []PendingAction {
	return m.pendingActions
}

// ClearPendingActions clears the pending actions queue
func (m *Model) ClearPendingActions() {
	m.pendingActions = nil
}

// SetSize updates the viewer dimensions
func (m *Model) SetSize(width, height int) {
	m.width = width
	m.height = height

	// Match View() calculations exactly
	// Account for help footer (1 line) when calculating pane heights
	helpFooterLines := 1
	availableHeight := height - helpFooterLines
	if availableHeight < 5 {
		availableHeight = 5
	}

	// Inner height = availableHeight - 2 (border)
	innerHeight := availableHeight - 2
	if innerHeight < 1 {
		innerHeight = 1
	}

	// File list takes fixed width
	fileListWidth := 34

	// Diff pane gets remaining width - match View() calculation
	diffPaneWidth := width - fileListWidth - 1
	if diffPaneWidth < 20 {
		diffPaneWidth = 20
	}

	// Viewport width: diffPaneWidth - 2 (border) - 3 (left padding) - 1 (right padding) = 6
	viewportWidth := diffPaneWidth - 6
	if viewportWidth < 10 {
		viewportWidth = 10
	}

	// Viewport height equals innerHeight (no vertical padding now)
	viewportHeight := innerHeight
	if viewportHeight < 3 {
		viewportHeight = 3
	}

	m.viewport.Width = viewportWidth
	m.viewport.Height = viewportHeight
}

// Activate shows the diff viewer
func (m *Model) Activate() {
	m.active = true
	m.updateViewport()
}

// Deactivate hides the diff viewer
func (m *Model) Deactivate() {
	m.active = false
}

// IsActive returns whether the viewer is active
func (m Model) IsActive() bool {
	return m.active
}

// Update handles messages
func (m Model) Update(msg tea.Msg) (Model, tea.Cmd) {
	if !m.active {
		return m, nil
	}

	switch msg := msg.(type) {
	case tea.KeyMsg:
		switch msg.String() {
		case "q":
			// Close the diff viewer
			m.active = false
			return m, nil

		case "l", "right":
			// Switch focus to code view (right pane)
			m.focusedPane = FocusCodeView
			return m, nil

		case "h", "left":
			// Switch focus to file list (left pane)
			m.focusedPane = FocusFileList
			return m, nil

		case "j", "down":
			if m.focusedPane == FocusFileList {
				// Navigate file list
				if m.selectedIndex < len(m.files)-1 {
					m.selectedIndex++
					m.ensureSelectedVisible()
					m.updateViewport()
				}
			} else {
				// Scroll code viewport down
				m.viewport.LineDown(1)
			}
			return m, nil

		case "k", "up":
			if m.focusedPane == FocusFileList {
				// Navigate file list
				if m.selectedIndex > 0 {
					m.selectedIndex--
					m.ensureSelectedVisible()
					m.updateViewport()
				}
			} else {
				// Scroll code viewport up
				m.viewport.LineUp(1)
			}
			return m, nil

		case "n":
			// Next file with changes
			for i := m.selectedIndex + 1; i < len(m.files); i++ {
				if m.files[i].Action == ActionPending {
					m.selectedIndex = i
					m.updateViewport()
					break
				}
			}
			return m, nil

		case "p":
			// Previous file with changes
			for i := m.selectedIndex - 1; i >= 0; i-- {
				if m.files[i].Action == ActionPending {
					m.selectedIndex = i
					m.updateViewport()
					break
				}
			}
			return m, nil

		case "a":
			// Apply current file
			if m.selectedIndex < len(m.files) {
				m.files[m.selectedIndex].Action = ActionApply
				m.pendingActions = append(m.pendingActions, PendingAction{
					Type:    ActionApply,
					RelPath: m.files[m.selectedIndex].RelPath,
				})
			}
			return m, nil

		case "d":
			// Drop current file
			if m.selectedIndex < len(m.files) {
				m.files[m.selectedIndex].Action = ActionDrop
				m.pendingActions = append(m.pendingActions, PendingAction{
					Type:    ActionDrop,
					RelPath: m.files[m.selectedIndex].RelPath,
				})
			}
			return m, nil

		case "A":
			// Apply all pending
			for i := range m.files {
				if m.files[i].Action == ActionPending {
					m.files[i].Action = ActionApply
					m.pendingActions = append(m.pendingActions, PendingAction{
						Type:    ActionApply,
						RelPath: m.files[i].RelPath,
					})
				}
			}
			return m, nil

		case "D":
			// Drop all pending
			for i := range m.files {
				if m.files[i].Action == ActionPending {
					m.files[i].Action = ActionDrop
					m.pendingActions = append(m.pendingActions, PendingAction{
						Type:    ActionDrop,
						RelPath: m.files[i].RelPath,
					})
				}
			}
			return m, nil

		case "ctrl+d", "pgdown":
			m.viewport.HalfViewDown()
			return m, nil

		case "ctrl+u", "pgup":
			m.viewport.HalfViewUp()
			return m, nil

		case "g", "home":
			m.viewport.GotoTop()
			return m, nil

		case "G", "end":
			m.viewport.GotoBottom()
			return m, nil
		}

		// Pass other keys to viewport for scrolling
		var cmd tea.Cmd
		m.viewport, cmd = m.viewport.Update(msg)
		return m, cmd
	}

	return m, nil
}

// ensureSelectedVisible adjusts scroll offset to keep selected item visible
func (m *Model) ensureSelectedVisible() {
	// Calculate visible height for file list (matching renderFileList)
	// height - 4 for borders, - 2 for header+separator
	visibleHeight := m.height - 6
	if visibleHeight < 1 {
		visibleHeight = 1
	}

	// If selected is above visible area, scroll up
	if m.selectedIndex < m.scrollOffset {
		m.scrollOffset = m.selectedIndex
	}

	// If selected is below visible area, scroll down
	if m.selectedIndex >= m.scrollOffset+visibleHeight {
		m.scrollOffset = m.selectedIndex - visibleHeight + 1
	}

	// Clamp scroll offset
	if m.scrollOffset < 0 {
		m.scrollOffset = 0
	}

	maxOffset := len(m.files) - visibleHeight
	if maxOffset < 0 {
		maxOffset = 0
	}
	if m.scrollOffset > maxOffset {
		m.scrollOffset = maxOffset
	}
}

// updateViewport updates the viewport content for the selected file
func (m *Model) updateViewport() {
	if m.selectedIndex >= len(m.files) || m.selectedIndex < 0 {
		m.viewport.SetContent("No files to display")
		return
	}

	file := m.files[m.selectedIndex]
	if file.Diff == nil {
		m.viewport.SetContent("No diff available")
		return
	}

	content := m.renderDiff(file.Diff)
	m.viewport.SetContent(content)
	m.viewport.GotoTop()
}

// renderDiff renders a diff result as a styled string
func (m Model) renderDiff(diff *workspace.DiffResult) string {
	var sb strings.Builder

	// Calculate max line width for wrapping
	maxLineWidth := m.viewport.Width - 2 // Leave room for prefix char and small margin
	if maxLineWidth < 15 {
		maxLineWidth = 15
	}

	// Helper to wrap long lines on word boundaries
	wrapLine := func(s string, max int) []string {
		if max <= 0 {
			return []string{s}
		}
		runes := []rune(s)
		if len(runes) <= max {
			return []string{s}
		}
		
		var lines []string
		for len(runes) > 0 {
			if len(runes) <= max {
				lines = append(lines, string(runes))
				break
			}
			
			// Find a good break point (space) within the max width
			breakPoint := max
			for i := max; i > max/2; i-- {
				if runes[i] == ' ' || runes[i] == '\t' {
					breakPoint = i
					break
				}
			}
			
			lines = append(lines, string(runes[:breakPoint]))
			runes = runes[breakPoint:]
			
			// Skip leading space on next line
			for len(runes) > 0 && (runes[0] == ' ' || runes[0] == '\t') {
				runes = runes[1:]
			}
		}
		return lines
	}

	// File header
	sb.WriteString(m.headerStyle.Render(fmt.Sprintf("--- %s ---", diff.RelPath)))
	sb.WriteString("\n")

	// Change type indicator
	changeType := ""
	switch diff.ChangeType {
	case workspace.ChangeAdded:
		changeType = m.addedStyle.Render("[NEW FILE]")
	case workspace.ChangeDeleted:
		changeType = m.removedStyle.Render("[DELETED]")
	case workspace.ChangeModified:
		changeType = m.actionStyle.Render("[MODIFIED]")
	}
	sb.WriteString(changeType)
	sb.WriteString(fmt.Sprintf(" +%d/-%d lines\n\n", diff.LinesAdded, diff.LinesRemoved))

	// Hunks
	for _, hunk := range diff.Hunks {
		// Hunk header
		hunkHeader := fmt.Sprintf("@@ -%d,%d +%d,%d @@",
			hunk.OldStart, hunk.OldLines,
			hunk.NewStart, hunk.NewLines)
		sb.WriteString(m.headerStyle.Render(hunkHeader))
		sb.WriteString("\n")

		// Lines - wrap long lines instead of truncating
		for _, line := range hunk.Lines {
			wrappedLines := wrapLine(line.Content, maxLineWidth-1) // -1 for prefix char
			for i, wrappedContent := range wrappedLines {
				prefix := " "
				if i == 0 {
					// First line gets the diff prefix
					switch line.Type {
					case workspace.DiffLineContext:
						prefix = " "
					case workspace.DiffLineAdded:
						prefix = "+"
					case workspace.DiffLineRemoved:
						prefix = "-"
					}
				} else {
					// Continuation lines get indent
					prefix = " "
				}
				
				var renderedLine string
				switch line.Type {
				case workspace.DiffLineContext:
					renderedLine = m.contextStyle.Render(prefix + wrappedContent)
				case workspace.DiffLineAdded:
					renderedLine = m.addedStyle.Render(prefix + wrappedContent)
				case workspace.DiffLineRemoved:
					renderedLine = m.removedStyle.Render(prefix + wrappedContent)
				}
				sb.WriteString(renderedLine)
				sb.WriteString("\n")
			}
		}
		sb.WriteString("\n")
	}

	return sb.String()
}

// View renders the diff viewer
func (m Model) View() string {
	if !m.active {
		return ""
	}

	// Calculate available space - be very conservative to prevent overflow
	// Account for help footer (1 line) when calculating pane heights
	helpFooterLines := 1
	availableHeight := m.height - helpFooterLines
	if availableHeight < 5 {
		availableHeight = 5
	}

	// Fixed widths - reduce file list by 10% to give more space to code viewer
	fileListWidth := 34 // Was 38, reduced by ~10%
	// Leave space for the file list - use all remaining width (subtract 1 for spacing)
	diffPaneWidth := m.width - fileListWidth - 1
	if diffPaneWidth < 20 {
		diffPaneWidth = 20
	}

	// Calculate the inner height for content (inside border)
	// This matches how agent pane does it: total - 2 for border
	innerHeight := availableHeight - 2
	if innerHeight < 1 {
		innerHeight = 1
	}

	// Render file list with inner height parameter
	fileList := m.renderFileList(fileListWidth, availableHeight, innerHeight)

	// Get viewport content - viewport already sized correctly in SetSize()
	diffContent := m.viewport.View()

	// Determine border color based on focus
	var codeViewBorderColor lipgloss.Color
	if m.focusedPane == FocusCodeView {
		codeViewBorderColor = lipgloss.Color("#BD93F9") // Bright purple when focused
	} else {
		codeViewBorderColor = lipgloss.Color("#6272A4") // Dim when unfocused
	}

	// Apply border with explicit inner dimensions (like agent pane)
	// Width - 2 for border chars, Height is inner content height
	diffPane := lipgloss.NewStyle().
		Width(diffPaneWidth - 2).
		Height(innerHeight).
		Border(lipgloss.RoundedBorder()).
		BorderForeground(codeViewBorderColor).
		Padding(0, 1, 0, 2). // horizontal padding only
		Render(diffContent)

	// Combine file list and diff pane horizontally
	mainContent := lipgloss.JoinHorizontal(lipgloss.Top,
		fileList,
		diffPane,
	)

	// Help footer with scroll indicator and focus hints
	var scrollIndicator string
	if m.viewport.TotalLineCount() > m.viewport.Height {
		scrollPct := int(m.viewport.ScrollPercent() * 100)
		// Style scroll percentage in bright purple to indicate it's dynamic
		scrollIndicatorStyle := lipgloss.NewStyle().Foreground(lipgloss.Color("#BD93F9"))
		scrollIndicator = scrollIndicatorStyle.Render(fmt.Sprintf(" [%d%%]", scrollPct))
	}

	// Update help text based on focused pane
	var helpText string
	if m.focusedPane == FocusFileList {
		helpText = "j/k:files  l:code  a:apply  d:drop  A/D:all  n/p:next/prev  q:close"
	} else {
		helpText = fmt.Sprintf("j/k:scroll%s  h:files  a:apply  d:drop  A/D:all  q:close", scrollIndicator)
	}

	helpStyle := lipgloss.NewStyle().
		Foreground(lipgloss.Color("#A0A0C0"))

	// Calculate total width of main content for centering
	totalWidth := fileListWidth + diffPaneWidth
	help := helpStyle.
		Width(totalWidth).
		Align(lipgloss.Center).
		Render(helpText)

	// Combine all parts
	return lipgloss.JoinVertical(lipgloss.Left,
		mainContent,
		help,
	)
}

// renderFileList renders the file list sidebar
func (m Model) renderFileList(width, height int, innerHeight int) string {
	var lines []string

	// Calculate content width inside borders: width - 2 (border) - 3 (left padding) - 1 (right padding)
	contentWidth := width - 6
	if contentWidth < 10 {
		contentWidth = 10
	}

	// Header
	headerStyle := lipgloss.NewStyle().
		Foreground(lipgloss.Color("#8BE9FD")).
		Bold(true)

	pendingCount := 0
	for _, f := range m.files {
		if f.Action == ActionPending {
			pendingCount++
		}
	}

	lines = append(lines, headerStyle.Render(fmt.Sprintf("Files: %d (%d pending)", len(m.files), pendingCount)))
	lines = append(lines, strings.Repeat("─", contentWidth))

	// Calculate visible height for file entries
	// innerHeight is the content area; subtract 2 for header+separator
	visibleHeight := innerHeight - 2
	if visibleHeight < 1 {
		visibleHeight = 1
	}

	// Ensure scroll offset is valid
	if m.scrollOffset < 0 {
		m.scrollOffset = 0
	}

	maxScroll := len(m.files) - visibleHeight
	if maxScroll < 0 {
		maxScroll = 0
	}
	if m.scrollOffset > maxScroll {
		m.scrollOffset = maxScroll
	}

	// Render visible files
	endIdx := m.scrollOffset + visibleHeight
	if endIdx > len(m.files) {
		endIdx = len(m.files)
	}

	for i := m.scrollOffset; i < endIdx; i++ {
		isSelected := i == m.selectedIndex
		line := m.renderFileEntry(m.files[i], isSelected, contentWidth)
		lines = append(lines, line)
	}

	// Pad remaining space to fill innerHeight
	for len(lines) < innerHeight {
		lines = append(lines, strings.Repeat(" ", contentWidth))
	}

	// Join content
	content := strings.Join(lines, "\n")

	// Determine border color based on focus
	var fileListBorderColor lipgloss.Color
	if m.focusedPane == FocusFileList {
		fileListBorderColor = lipgloss.Color("#BD93F9") // Bright purple when focused
	} else {
		fileListBorderColor = lipgloss.Color("#6272A4") // Dim when unfocused
	}

	// Apply border with explicit inner dimensions (like agent pane)
	return lipgloss.NewStyle().
		Width(width - 2).
		Height(innerHeight).
		Border(lipgloss.RoundedBorder()).
		BorderForeground(fileListBorderColor).
		Padding(0, 1, 0, 2). // horizontal padding only
		Render(content)
}

// renderFileEntry renders a single file entry in the list
func (m Model) renderFileEntry(file FileEntry, selected bool, maxWidth int) string {
	// Action indicator
	var actionIcon string
	switch file.Action {
	case ActionPending:
		actionIcon = "○"
	case ActionApply, ActionApplied:
		actionIcon = "✓"
	case ActionDrop, ActionDropped:
		actionIcon = "✗"
	}

	// Change type indicator
	var changeIcon string
	if file.Diff != nil {
		switch file.Diff.ChangeType {
		case workspace.ChangeAdded:
			changeIcon = "+"
		case workspace.ChangeDeleted:
			changeIcon = "-"
		case workspace.ChangeModified:
			changeIcon = "~"
		}
	}

	// Truncate filename if needed
	name := file.RelPath
	maxNameLen := maxWidth - 6 // Account for icons and spaces
	if maxNameLen < 3 {
		maxNameLen = 3
	}
	if len(name) > maxNameLen {
		name = "..." + name[len(name)-maxNameLen+3:]
	}

	// Build line content
	content := fmt.Sprintf("%s %s %s", actionIcon, changeIcon, name)

	// Pad to full width
	if len(content) < maxWidth {
		content = content + strings.Repeat(" ", maxWidth-len(content))
	}

	// Apply styling based on selection and action
	if selected {
		return m.selectedStyle.Width(maxWidth).Render(content)
	}

	// Color based on action/change type
	switch file.Action {
	case ActionApply, ActionApplied:
		return m.addedStyle.Width(maxWidth).Render(content)
	case ActionDrop, ActionDropped:
		return m.removedStyle.Width(maxWidth).Render(content)
	default:
		return m.unselectedStyle.Width(maxWidth).Render(content)
	}
}

// Command generators

func (m Model) applyFile(index int) tea.Cmd {
	if index >= len(m.files) {
		return nil
	}
	file := m.files[index]
	return func() tea.Msg {
		return ApplyFileMsg{
			WorkspaceID: m.workspaceID,
			RelPath:     file.RelPath,
		}
	}
}

func (m Model) dropFile(index int) tea.Cmd {
	if index >= len(m.files) {
		return nil
	}
	file := m.files[index]
	return func() tea.Msg {
		return DropFileMsg{
			WorkspaceID: m.workspaceID,
			RelPath:     file.RelPath,
		}
	}
}

func (m Model) applyAll() tea.Cmd {
	return func() tea.Msg {
		return ApplyAllMsg{
			WorkspaceID: m.workspaceID,
		}
	}
}

func (m Model) dropAll() tea.Cmd {
	return func() tea.Msg {
		return DropAllMsg{
			WorkspaceID: m.workspaceID,
		}
	}
}

// MarkApplied marks a file as applied
func (m *Model) MarkApplied(relPath string) {
	for i := range m.files {
		if m.files[i].RelPath == relPath {
			m.files[i].Action = ActionApplied
			break
		}
	}
}

// MarkDropped marks a file as dropped
func (m *Model) MarkDropped(relPath string) {
	for i := range m.files {
		if m.files[i].RelPath == relPath {
			m.files[i].Action = ActionDropped
			break
		}
	}
}

// GetPendingCount returns the number of pending files
func (m Model) GetPendingCount() int {
	count := 0
	for _, file := range m.files {
		if file.Action == ActionPending {
			count++
		}
	}
	return count
}

// Messages

// ApplyFileMsg requests applying a single file
type ApplyFileMsg struct {
	WorkspaceID string
	RelPath     string
}

// DropFileMsg requests dropping a single file
type DropFileMsg struct {
	WorkspaceID string
	RelPath     string
}

// ApplyAllMsg requests applying all pending files
type ApplyAllMsg struct {
	WorkspaceID string
}

// DropAllMsg requests dropping all pending files
type DropAllMsg struct {
	WorkspaceID string
}

// FileAppliedMsg is sent when a file has been applied
type FileAppliedMsg struct {
	WorkspaceID    string
	RelPath        string
	Success        bool
	Error          error
	BackupPath     string
	SourceModified bool
}

// FileDroppedMsg is sent when a file has been dropped
type FileDroppedMsg struct {
	WorkspaceID string
	RelPath     string
	Success     bool
	Error       error
}
