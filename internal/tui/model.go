package tui

import (
	"fmt"
	"os"
	"strings"
	"time"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"
	"github.com/kwhittenberger/claude-esp-plus/internal/parser"
	"github.com/kwhittenberger/claude-esp-plus/internal/watcher"
)

// Focus indicates which pane has focus
type Focus int

const (
	FocusTree Focus = iota
	FocusNarrative
	FocusActivity
)

// LayoutMode controls single vs split stream display
type LayoutMode int

const (
	LayoutSplit  LayoutMode = iota // Narrative + Activity (default)
	LayoutSingle                   // Single combined stream (legacy)
)

// Model is the main TUI model
type Model struct {
	tree      *TreeView
	narrative *StreamView // text items only
	activity  *StreamView // thinking + tool_input + tool_output
	combined  *StreamView // all items (single-pane mode)
	watcher   *watcher.Watcher

	focus        Focus
	layout       LayoutMode
	showTree     bool
	fullscreen   bool // focused pane maximized
	width        int
	height       int
	treeWidth    int
	splitRatio   float64 // narrative gets this fraction of stream space (0.0-1.0)
	sessionID    string
	skipHistory  bool
	pollInterval time.Duration
	enableGlamour bool
	err          error
	quitting     bool
}

// NewModel creates a new TUI model
func NewModel(sessionID string, skipHistory bool, pollInterval time.Duration) *Model {
	return &Model{
		tree:         NewTreeView(),
		narrative:    NewStreamView(NarrativeFilter),
		activity:     NewStreamView(ActivityFilter),
		combined:     NewStreamView(AllFilter),
		focus:        FocusTree,
		layout:       LayoutSplit,
		showTree:     true,
		treeWidth:    25,
		splitRatio:   0.4, // 40% narrative, 60% activity
		sessionID:    sessionID,
		skipHistory:  skipHistory,
		pollInterval: pollInterval,
	}
}

// SetLayout sets the layout mode
func (m *Model) SetLayout(layout LayoutMode) {
	m.layout = layout
}

// SetGlamour enables/disables glamour markdown rendering
func (m *Model) SetGlamour(enabled bool) {
	m.enableGlamour = enabled
}

// Messages
type (
	tickMsg              time.Time
	streamItemMsg        parser.StreamItem
	newAgentMsg          watcher.NewAgentMsg
	newSessionMsg        watcher.NewSessionMsg
	newBackgroundTaskMsg watcher.NewBackgroundTaskMsg
	errMsg               error
	watcherReadyMsg      struct{}
)

// Init initializes the model
func (m *Model) Init() tea.Cmd {
	// Set up glamour rendering on the narrative pane if enabled
	if m.enableGlamour {
		m.narrative.SetGlamourRenderer(NewGlamourRenderer())
	}

	return tea.Batch(
		m.initWatcher(),
		m.tick(),
	)
}

func (m *Model) initWatcher() tea.Cmd {
	return func() tea.Msg {
		w, err := watcher.New(m.sessionID, m.pollInterval)
		if err != nil {
			return errMsg(err)
		}
		m.watcher = w

		// Configure skip history before starting
		if m.skipHistory {
			w.SetSkipHistory(true)
		}

		// Add all sessions and their agents to the tree
		for _, session := range w.GetSessions() {
			m.tree.AddSession(session.ID, session.ProjectPath)
			for agentID := range session.Subagents {
				m.tree.AddAgent(session.ID, agentID)
			}
		}

		// Start watching
		w.Start()
		return watcherReadyMsg{}
	}
}

func (m *Model) tick() tea.Cmd {
	return tea.Tick(100*time.Millisecond, func(t time.Time) tea.Msg {
		return tickMsg(t)
	})
}

// Update handles messages
func (m *Model) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	var cmds []tea.Cmd

	switch msg := msg.(type) {
	case tea.KeyMsg:
		cmd := m.handleKey(msg)
		if cmd != nil {
			cmds = append(cmds, cmd)
		}

	case tea.WindowSizeMsg:
		m.width = msg.Width
		m.height = msg.Height
		m.updateLayout()

	case tickMsg:
		cmds = append(cmds, m.tick())
		cmds = append(cmds, m.pollWatcher())
		m.updateActivityStatus()
		// Only flush visible panes to keep rendering fast
		if m.layout == LayoutSplit {
			m.narrative.FlushIfDirty()
			m.activity.FlushIfDirty()
		} else {
			m.combined.FlushIfDirty()
		}

	case streamItemMsg:
		item := parser.StreamItem(msg)
		m.narrative.AddItem(item)
		m.activity.AddItem(item)
		m.combined.AddItem(item)

	case batchItemsMsg:
		for _, item := range msg {
			m.narrative.AddItem(item)
			m.activity.AddItem(item)
			m.combined.AddItem(item)
		}

	case newAgentMsg:
		m.tree.AddAgent(msg.SessionID, msg.AgentID)
		m.syncFilters()

	case newSessionMsg:
		m.tree.AddSession(msg.SessionID, msg.ProjectPath)
		m.syncFilters()

	case newBackgroundTaskMsg:
		m.tree.AddBackgroundTask(msg.SessionID, msg.ParentAgentID, msg.ToolID, msg.ToolName, msg.OutputPath, msg.IsComplete)

	case errMsg:
		m.err = msg

	case watcherReadyMsg:
		m.syncFilters()
	}

	return m, tea.Batch(cmds...)
}

func (m *Model) syncFilters() {
	filters := m.tree.GetEnabledFilters()
	m.narrative.SetEnabledFilters(filters)
	m.activity.SetEnabledFilters(filters)
	m.combined.SetEnabledFilters(filters)
}

// batchItemsMsg carries multiple items drained in one poll cycle
type batchItemsMsg []parser.StreamItem

func (m *Model) pollWatcher() tea.Cmd {
	if m.watcher == nil {
		return nil
	}

	return func() tea.Msg {
		// First, check for structural messages (agents, sessions, tasks, errors)
		select {
		case agent := <-m.watcher.NewAgent:
			return newAgentMsg(agent)
		case session := <-m.watcher.NewSession:
			return newSessionMsg(session)
		case task := <-m.watcher.NewBackgroundTask:
			return newBackgroundTaskMsg(task)
		case err := <-m.watcher.Errors:
			return errMsg(err)
		default:
		}

		// Batch-drain up to 50 items per poll to catch up quickly
		var batch []parser.StreamItem
		for range 50 {
			select {
			case item := <-m.watcher.Items:
				batch = append(batch, item)
			default:
				// Channel empty, stop draining
				goto done
			}
		}
	done:
		if len(batch) > 0 {
			return batchItemsMsg(batch)
		}
		return nil
	}
}

// focusedStream returns the stream that currently has focus
func (m *Model) focusedStream() *StreamView {
	if m.layout == LayoutSingle {
		return m.combined
	}
	switch m.focus {
	case FocusNarrative:
		return m.narrative
	case FocusActivity:
		return m.activity
	default:
		return m.narrative
	}
}

func (m *Model) handleKey(msg tea.KeyMsg) tea.Cmd {
	// If any stream is in search mode, route keys there
	if stream := m.focusedStream(); stream.IsSearchMode() {
		return m.handleSearchKey(msg, stream)
	}

	switch msg.String() {
	case "q", "ctrl+c":
		m.quitting = true
		if m.watcher != nil {
			m.watcher.Stop()
		}
		return tea.Quit

	case "h":
		m.showTree = !m.showTree
		m.updateLayout()

	case "tab":
		m.cycleFocus()

	case "1":
		m.focus = FocusTree
	case "2":
		if m.layout == LayoutSplit {
			m.focus = FocusNarrative
		} else {
			m.focus = FocusActivity // in single mode, "2" focuses the stream
		}
	case "3":
		if m.layout == LayoutSplit {
			m.focus = FocusActivity
		}

	case "t":
		m.activity.ToggleThinking()
		m.combined.ToggleThinking()

	case "i":
		m.activity.ToggleToolInput()
		m.combined.ToggleToolInput()

	case "o":
		m.activity.ToggleToolOutput()
		m.combined.ToggleToolOutput()

	case "a":
		stream := m.focusedStream()
		stream.ToggleAutoScroll()

	case "j", "down":
		if m.focus == FocusTree {
			m.tree.MoveDown()
		} else {
			m.focusedStream().ScrollDown(3)
		}

	case "k", "up":
		if m.focus == FocusTree {
			m.tree.MoveUp()
		} else {
			m.focusedStream().ScrollUp(3)
		}

	case " ", "enter":
		if m.focus == FocusTree {
			if node := m.tree.GetSelectedNode(); node != nil && node.Type == NodeTypeBackgroundTask {
				m.loadBackgroundTaskOutput(node)
			} else {
				m.tree.Toggle()
				m.syncFilters()
			}
		}

	case "g":
		if m.focus != FocusTree {
			m.focusedStream().ScrollUp(9999)
		}

	case "G":
		if m.focus != FocusTree {
			stream := m.focusedStream()
			stream.ScrollDown(9999)
			if !stream.IsAutoScrollEnabled() {
				stream.ToggleAutoScroll()
			}
		}

	case "x", "d":
		if m.focus == FocusTree && m.watcher != nil {
			sessionID := m.tree.GetSelectedSession()
			if sessionID != "" {
				m.watcher.RemoveSession(sessionID)
				m.tree.RemoveSession(sessionID)
				m.syncFilters()
			}
		}

	case "A":
		if m.watcher != nil {
			m.watcher.ToggleAutoDiscovery()
		}

	case "f":
		// Toggle fullscreen on focused pane
		if m.focus != FocusTree {
			m.fullscreen = !m.fullscreen
			m.updateLayout()
		}

	case "=":
		// Increase narrative split ratio
		if m.layout == LayoutSplit && m.splitRatio < 0.8 {
			m.splitRatio += 0.05
			m.updateLayout()
		}

	case "-":
		// Decrease narrative split ratio
		if m.layout == LayoutSplit && m.splitRatio > 0.2 {
			m.splitRatio -= 0.05
			m.updateLayout()
		}

	case "/":
		// Enter search mode on focused stream
		if m.focus != FocusTree {
			m.focusedStream().EnterSearch()
		}

	case "m":
		// Toggle bookmark on first visible item (simplified: bookmark latest)
		if m.focus != FocusTree {
			stream := m.focusedStream()
			if stream.ItemCount() > 0 {
				stream.ToggleBookmark(stream.ItemCount() - 1)
			}
		}

	case "'":
		// Jump to next bookmark
		if m.focus != FocusTree {
			stream := m.focusedStream()
			bookmarks := stream.GetBookmarks()
			if len(bookmarks) > 0 {
				// Scroll to top of bookmarked content
				stream.ScrollUp(9999)
			}
		}
	}

	return nil
}

func (m *Model) handleSearchKey(msg tea.KeyMsg, stream *StreamView) tea.Cmd {
	switch msg.String() {
	case "esc":
		stream.ExitSearch()
	case "enter":
		// Confirm search, exit search input mode but keep highlights
		stream.ExitSearch()
	case "backspace":
		q := stream.SearchQuery()
		if len(q) > 0 {
			stream.SetSearchQuery(q[:len(q)-1])
		}
	case "ctrl+n":
		stream.NextMatch()
	case "ctrl+p":
		stream.PrevMatch()
	default:
		// Append typed character to search query
		key := msg.String()
		if len(key) == 1 {
			stream.SetSearchQuery(stream.SearchQuery() + key)
		}
	}
	return nil
}

func (m *Model) cycleFocus() {
	if m.layout == LayoutSingle {
		// Tree <-> Combined stream
		if m.focus == FocusTree {
			m.focus = FocusNarrative // uses combined in single mode
		} else {
			m.focus = FocusTree
		}
		return
	}
	// 3-pane cycling: Tree -> Narrative -> Activity -> Tree
	switch m.focus {
	case FocusTree:
		m.focus = FocusNarrative
	case FocusNarrative:
		m.focus = FocusActivity
	case FocusActivity:
		m.focus = FocusTree
	}
}

func (m *Model) updateActivityStatus() {
	if m.watcher == nil {
		return
	}
	for _, info := range m.watcher.GetActivityInfo(30 * time.Second) {
		m.tree.UpdateActivity(info.SessionID, info.AgentID, info.IsActive)
	}
}

func (m *Model) loadBackgroundTaskOutput(node *TreeNode) {
	if node.OutputPath == "" {
		return
	}

	content, err := os.ReadFile(node.OutputPath)
	if err != nil {
		item := parser.StreamItem{
			Type:      parser.TypeToolOutput,
			SessionID: node.SessionID,
			AgentID:   node.ParentAgentID,
			Content:   fmt.Sprintf("Error reading task output: %v", err),
			Timestamp: time.Now(),
		}
		m.activity.AddItem(item)
		m.combined.AddItem(item)
		return
	}

	statusIcon := "⏳"
	if node.IsComplete {
		statusIcon = "✓"
	}

	item := parser.StreamItem{
		Type:      parser.TypeToolOutput,
		SessionID: node.SessionID,
		AgentID:   node.ParentAgentID,
		ToolName:  fmt.Sprintf("%s %s", statusIcon, node.Name),
		Content:   string(content),
		Timestamp: time.Now(),
	}
	m.activity.AddItem(item)
	m.combined.AddItem(item)

	m.activity.ScrollDown(9999)
	m.combined.ScrollDown(9999)
}

func (m *Model) updateLayout() {
	if m.width == 0 || m.height == 0 {
		return
	}

	// Reserve space for header and help bar
	contentHeight := m.height - 4

	treeWidth := 0
	if m.showTree && !m.fullscreen {
		treeWidth = m.treeWidth
		m.tree.SetSize(treeWidth, contentHeight)
	}

	streamWidth := m.width - 2 // base width minus outer padding
	if m.showTree && !m.fullscreen {
		streamWidth = m.width - treeWidth - 5 // borders/padding/gap
	}

	if m.layout == LayoutSingle {
		m.combined.SetSize(streamWidth, contentHeight)
		return
	}

	// Split mode: divide vertical space between narrative and activity
	if m.fullscreen {
		// Fullscreen: only the focused pane gets all space
		switch m.focus {
		case FocusNarrative:
			m.narrative.SetSize(streamWidth, contentHeight)
		case FocusActivity:
			m.activity.SetSize(streamWidth, contentHeight)
		}
		return
	}

	// Calculate split heights (subtract 2 for pane label rows)
	narrativeHeight := int(float64(contentHeight) * m.splitRatio)
	activityHeight := contentHeight - narrativeHeight

	// Minimum 3 lines per pane
	if narrativeHeight < 3 {
		narrativeHeight = 3
		activityHeight = contentHeight - narrativeHeight
	}
	if activityHeight < 3 {
		activityHeight = 3
		narrativeHeight = contentHeight - activityHeight
	}

	m.narrative.SetSize(streamWidth, narrativeHeight)
	m.activity.SetSize(streamWidth, activityHeight)
}

// View renders the UI
func (m *Model) View() string {
	if m.quitting {
		return "Goodbye!\n"
	}

	if m.err != nil {
		return fmt.Sprintf("Error: %v\n\nPress q to quit.\n", m.err)
	}

	if m.width == 0 {
		return "Loading..."
	}

	var b strings.Builder

	// Header with toggles
	b.WriteString(m.renderHeader())
	b.WriteString("\n")

	// Main content
	if m.layout == LayoutSingle {
		b.WriteString(m.renderSingleLayout())
	} else {
		b.WriteString(m.renderSplitLayout())
	}

	// Search bar (if active)
	if stream := m.focusedStream(); stream.IsSearchMode() {
		b.WriteString("\n")
		b.WriteString(m.renderSearchBar(stream))
	} else {
		// Help bar
		b.WriteString("\n")
		b.WriteString(m.renderHelp())
	}

	return b.String()
}

func (m *Model) renderHeader() string {
	// Toggle indicators (type toggles apply to activity pane)
	thinking := m.renderToggle("Thinking", m.activity.IsThinkingEnabled(), "t")
	toolInput := m.renderToggle("Tools", m.activity.IsToolInputEnabled(), "i")
	toolOutput := m.renderToggle("Output", m.activity.IsToolOutputEnabled(), "o")
	autoScroll := m.renderToggle("Auto", m.focusedStream().IsAutoScrollEnabled(), "a")
	treeToggle := m.renderToggle("Tree", m.showTree, "h")

	toggles := fmt.Sprintf("%s  %s  %s  %s  %s",
		thinking, toolInput, toolOutput, autoScroll, treeToggle)

	// Session count and auto-discovery status
	sessionInfo := ""
	if m.watcher != nil {
		sessions := m.watcher.GetSessions()
		autoDisc := ""
		if !m.watcher.IsAutoDiscoveryEnabled() {
			autoDisc = " [paused]"
		}
		if len(sessions) == 0 {
			sessionInfo = "Waiting..."
		} else if len(sessions) == 1 {
			for _, s := range sessions {
				sessionInfo = fmt.Sprintf("Session: %s%s", truncate(s.ID, 12), autoDisc)
			}
		} else {
			sessionInfo = fmt.Sprintf("%d sessions%s", len(sessions), autoDisc)
		}
	}

	// Layout indicator
	layoutLabel := "split"
	if m.layout == LayoutSingle {
		layoutLabel = "single"
	}

	headerText := fmt.Sprintf("%s  │  %s  │  %s", toggles, sessionInfo, layoutLabel)
	header := headerStyle.Render(headerText)

	return header
}

func (m *Model) renderToggle(name string, enabled bool, key string) string {
	checkbox := "☐"
	if enabled {
		checkbox = "☑"
	}
	return fmt.Sprintf("%s %s[%s]", checkbox, name, key)
}

func (m *Model) renderPaneContent(stream *StreamView, title string) string {
	content := stream.View()
	if stream.ItemCount() == 0 {
		content = emptyPaneStyle.Render("  (no items yet)")
	}
	return content
}

func (m *Model) renderSplitLayout() string {
	streamWidth := m.width - 2
	if m.showTree && !m.fullscreen {
		streamWidth = m.width - m.treeWidth - 5
	}

	contentHeight := m.height - 4

	// Build the stream column (narrative on top, activity on bottom)
	var streamCol string

	if m.fullscreen {
		// Only show the focused pane
		switch m.focus {
		case FocusNarrative:
			title := paneTitleActiveStyle.Render(" Narrative ")
			content := m.renderPaneContent(m.narrative, "Narrative")
			streamCol = narrativeBorderActive.
				Width(streamWidth).
				Height(contentHeight).
				Render(title + "\n" + content)
		case FocusActivity:
			title := paneTitleActiveStyle.Render(" Activity ")
			content := m.renderPaneContent(m.activity, "Activity")
			streamCol = activityBorderActive.
				Width(streamWidth).
				Height(contentHeight).
				Render(title + "\n" + content)
		}
	} else {
		narrativeHeight := int(float64(contentHeight) * m.splitRatio)
		activityHeight := contentHeight - narrativeHeight

		// Narrative pane
		var narrativeBorder lipgloss.Style
		var narrativeTitle string
		if m.focus == FocusNarrative {
			narrativeBorder = narrativeBorderActive
			narrativeTitle = paneTitleActiveStyle.Render(" ► Narrative ")
		} else {
			narrativeBorder = narrativeBorderInactive
			narrativeTitle = paneTitleInactiveStyle.Render("   Narrative ")
		}
		narrativeContent := m.renderPaneContent(m.narrative, "Narrative")
		narrativePane := narrativeBorder.
			Width(streamWidth).
			Height(narrativeHeight).
			Render(narrativeTitle + "\n" + narrativeContent)

		// Activity pane
		var activityBorder lipgloss.Style
		var activityTitle string
		if m.focus == FocusActivity {
			activityBorder = activityBorderActive
			activityTitle = paneTitleActiveStyle.Render(" ► Activity ")
		} else {
			activityBorder = activityBorderInactive
			activityTitle = paneTitleInactiveStyle.Render("   Activity ")
		}
		activityContent := m.renderPaneContent(m.activity, "Activity")
		activityPane := activityBorder.
			Width(streamWidth).
			Height(activityHeight).
			Render(activityTitle + "\n" + activityContent)

		streamCol = lipgloss.JoinVertical(lipgloss.Left, narrativePane, activityPane)
	}

	if m.showTree && !m.fullscreen {
		var treeBorder lipgloss.Style
		var treeTitle string
		if m.focus == FocusTree {
			treeBorder = treeBorderActive
			treeTitle = paneTitleActiveStyle.Render(" ► Sessions ")
		} else {
			treeBorder = treeBorderInactive
			treeTitle = paneTitleInactiveStyle.Render("   Sessions ")
		}
		treePane := treeBorder.
			Width(m.treeWidth).
			Height(contentHeight).
			Render(treeTitle + "\n" + m.tree.View())

		return lipgloss.JoinHorizontal(lipgloss.Top, treePane, " ", streamCol)
	}

	return streamCol
}

func (m *Model) renderSingleLayout() string {
	contentHeight := m.height - 4

	if m.showTree {
		var treeBorder lipgloss.Style
		var treeTitle string
		if m.focus == FocusTree {
			treeBorder = treeBorderActive
			treeTitle = paneTitleActiveStyle.Render(" ► Sessions ")
		} else {
			treeBorder = treeBorderInactive
			treeTitle = paneTitleInactiveStyle.Render("   Sessions ")
		}
		treePane := treeBorder.
			Width(m.treeWidth).
			Height(contentHeight).
			Render(treeTitle + "\n" + m.tree.View())

		var streamBorder lipgloss.Style
		var streamTitle string
		if m.focus != FocusTree {
			streamBorder = activityBorderActive
			streamTitle = paneTitleActiveStyle.Render(" ► Stream ")
		} else {
			streamBorder = activityBorderInactive
			streamTitle = paneTitleInactiveStyle.Render("   Stream ")
		}
		content := m.renderPaneContent(m.combined, "Stream")
		streamPane := streamBorder.
			Width(m.width - m.treeWidth - 5).
			Height(contentHeight).
			Render(streamTitle + "\n" + content)

		return lipgloss.JoinHorizontal(lipgloss.Top, treePane, " ", streamPane)
	}

	streamTitle := paneTitleActiveStyle.Render(" ► Stream ")
	content := m.renderPaneContent(m.combined, "Stream")
	return activityBorderActive.
		Width(m.width - 2).
		Height(contentHeight).
		Render(streamTitle + "\n" + content)
}

func (m *Model) renderSearchBar(stream *StreamView) string {
	matchInfo := ""
	if stream.SearchMatchCount() > 0 {
		matchInfo = fmt.Sprintf(" [%d/%d]", stream.SearchCursorPos()+1, stream.SearchMatchCount())
	} else if stream.SearchQuery() != "" {
		matchInfo = " [no matches]"
	}
	return searchBarStyle.Render(fmt.Sprintf("/%s%s", stream.SearchQuery(), matchInfo))
}

func (m *Model) renderHelp() string {
	// Focus indicator
	focusName := ""
	switch m.focus {
	case FocusTree:
		focusName = "Sessions"
	case FocusNarrative:
		focusName = "Narrative"
	case FocusActivity:
		focusName = "Activity"
	}
	focusLabel := focusIndicatorStyle.Render("[" + focusName + "]")

	var help string
	switch m.focus {
	case FocusTree:
		help = "j/k: navigate │ space: toggle │ x: remove │ tab: next pane │ q: quit"
	case FocusNarrative, FocusActivity:
		parts := []string{"j/k: scroll", "g/G: top/bottom", "/: search", "f: fullscreen"}
		if m.layout == LayoutSplit {
			parts = append(parts, "=/−: resize")
		}
		parts = append(parts, "m: bookmark", "tab: next pane", "q: quit")
		help = strings.Join(parts, " │ ")
	}
	return focusLabel + " " + helpStyle.Render(help)
}
