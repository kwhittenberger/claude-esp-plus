package tui

import (
	"fmt"
	"strings"

	"github.com/charmbracelet/bubbles/viewport"
	"github.com/kwhittenberger/claude-esp-plus/internal/parser"
)

const (
	// MaxStreamItems is the maximum number of items to keep in the stream
	MaxStreamItems = 1000
	// MaxLinesPerItem is the maximum lines to display per stream item
	MaxLinesPerItem = 50
)

// StreamFilter determines which items a StreamView accepts
type StreamFilter func(parser.StreamItem) bool

// NarrativeFilter accepts only text items (Claude's explanations/summaries)
func NarrativeFilter(item parser.StreamItem) bool {
	return item.Type == parser.TypeText
}

// ActivityFilter accepts thinking, tool_input, and tool_output items
func ActivityFilter(item parser.StreamItem) bool {
	return item.Type != parser.TypeText
}

// AllFilter accepts all items (used in single-pane mode)
func AllFilter(_ parser.StreamItem) bool {
	return true
}

// StreamView displays the stacked stream of items
type StreamView struct {
	viewport    viewport.Model
	items       []parser.StreamItem
	seenToolIDs map[string]bool // dedupe tool input/output by ToolID
	width       int
	height      int
	autoScroll  bool
	maxLines    int // max lines per item
	filterFn    StreamFilter

	// Type-level toggles (only apply in activity/all modes)
	showThinking   bool
	showToolInput  bool
	showToolOutput bool
	showText       bool

	// Session/Agent filter (from tree)
	enabledFilters []EnabledFilter

	// Search state
	searchMode    bool
	searchQuery   string
	searchMatches []int // indices into filtered items that match
	searchCursor  int   // which match is currently focused

	// Bookmark state
	bookmarks map[int]bool // indices into items that are bookmarked

	// Glamour rendering (for narrative pane)
	useGlamour bool
	glamourFn  func(string, int) string // optional markdown renderer

	// Dirty flag for deferred rendering
	dirty bool

	// Incremental rendering cache
	renderedContent strings.Builder // accumulated rendered output
	renderedCount   int             // how many items have been rendered into the cache
	needsFullRebuild bool          // forces full re-render (on filter change, search, etc.)
}

// NewStreamView creates a new stream view with a filter function
func NewStreamView(filter StreamFilter) *StreamView {
	vp := viewport.New(80, 20)
	return &StreamView{
		viewport:       vp,
		items:          make([]parser.StreamItem, 0),
		seenToolIDs:    make(map[string]bool),
		autoScroll:     true,
		maxLines:       MaxLinesPerItem,
		filterFn:       filter,
		showThinking:   true,
		showToolInput:  true,
		showToolOutput: true,
		showText:       true,
		enabledFilters: []EnabledFilter{},
		bookmarks:      make(map[int]bool),
	}
}

// SetGlamourRenderer sets an optional markdown rendering function
func (s *StreamView) SetGlamourRenderer(fn func(string, int) string) {
	s.glamourFn = fn
	s.useGlamour = fn != nil
	s.needsFullRebuild = true
	s.updateContent()
}

// SetSize updates dimensions
func (s *StreamView) SetSize(width, height int) {
	if s.width != width {
		s.needsFullRebuild = true // width change means re-wrap
	}
	s.width = width
	s.height = height
	s.viewport.Width = width - 2 // account for border
	s.viewport.Height = height - 2
	s.updateContent()
}

// AddItem adds a new item to the stream. Does NOT re-render immediately;
// call FlushIfDirty() on the next tick to batch-render.
func (s *StreamView) AddItem(item parser.StreamItem) {
	// Only accept items that pass the stream-level filter
	if s.filterFn != nil && !s.filterFn(item) {
		return
	}

	// Deduplicate tool input/output by ToolID
	if item.ToolID != "" {
		if s.seenToolIDs[item.ToolID] {
			return // Skip duplicate
		}
		s.seenToolIDs[item.ToolID] = true
	}

	s.items = append(s.items, item)
	// Keep last MaxStreamItems items to prevent memory issues
	if len(s.items) > MaxStreamItems {
		s.items = s.items[len(s.items)-MaxStreamItems:]
	}
	s.dirty = true
}

// FlushIfDirty re-renders viewport content if items have been added since last flush.
func (s *StreamView) FlushIfDirty() {
	if s.dirty {
		s.dirty = false
		s.updateContent()
	}
}

// SetEnabledFilters updates which session/agent combos are visible
func (s *StreamView) SetEnabledFilters(filters []EnabledFilter) {
	s.enabledFilters = filters
	s.needsFullRebuild = true
	s.updateContent()
}

// ToggleThinking toggles thinking visibility
func (s *StreamView) ToggleThinking() {
	s.showThinking = !s.showThinking
	s.needsFullRebuild = true
	s.updateContent()
}

// ToggleToolInput toggles tool input visibility
func (s *StreamView) ToggleToolInput() {
	s.showToolInput = !s.showToolInput
	s.needsFullRebuild = true
	s.updateContent()
}

// ToggleToolOutput toggles tool output visibility
func (s *StreamView) ToggleToolOutput() {
	s.showToolOutput = !s.showToolOutput
	s.needsFullRebuild = true
	s.updateContent()
}

// ToggleAutoScroll toggles auto-scroll
func (s *StreamView) ToggleAutoScroll() {
	s.autoScroll = !s.autoScroll
}

// ScrollUp scrolls the viewport up
func (s *StreamView) ScrollUp(lines int) {
	s.autoScroll = false
	s.viewport.ScrollUp(lines)
}

// ScrollDown scrolls the viewport down
func (s *StreamView) ScrollDown(lines int) {
	s.viewport.ScrollDown(lines)
}

// IsThinkingEnabled returns thinking filter state
func (s *StreamView) IsThinkingEnabled() bool {
	return s.showThinking
}

// IsToolInputEnabled returns tool input filter state
func (s *StreamView) IsToolInputEnabled() bool {
	return s.showToolInput
}

// IsToolOutputEnabled returns tool output filter state
func (s *StreamView) IsToolOutputEnabled() bool {
	return s.showToolOutput
}

// IsAutoScrollEnabled returns auto-scroll state
func (s *StreamView) IsAutoScrollEnabled() bool {
	return s.autoScroll
}

// --- Search ---

// EnterSearch activates search mode
func (s *StreamView) EnterSearch() {
	s.searchMode = true
	s.searchQuery = ""
	s.searchMatches = nil
	s.searchCursor = 0
}

// ExitSearch deactivates search mode
func (s *StreamView) ExitSearch() {
	s.searchMode = false
	s.searchQuery = ""
	s.searchMatches = nil
	s.searchCursor = 0
	s.needsFullRebuild = true
	s.updateContent()
}

// IsSearchMode returns whether search is active
func (s *StreamView) IsSearchMode() bool {
	return s.searchMode
}

// SearchQuery returns the current search query
func (s *StreamView) SearchQuery() string {
	return s.searchQuery
}

// SetSearchQuery updates the search string and recomputes matches
func (s *StreamView) SetSearchQuery(q string) {
	s.searchQuery = q
	s.recomputeSearchMatches()
	s.needsFullRebuild = true
	s.updateContent()
}

// SearchMatchCount returns the number of matches
func (s *StreamView) SearchMatchCount() int {
	return len(s.searchMatches)
}

// SearchCursorPos returns the current match index (0-based)
func (s *StreamView) SearchCursorPos() int {
	return s.searchCursor
}

// NextMatch jumps to the next search match
func (s *StreamView) NextMatch() {
	if len(s.searchMatches) == 0 {
		return
	}
	s.searchCursor = (s.searchCursor + 1) % len(s.searchMatches)
	s.needsFullRebuild = true
	s.updateContent()
}

// PrevMatch jumps to the previous search match
func (s *StreamView) PrevMatch() {
	if len(s.searchMatches) == 0 {
		return
	}
	s.searchCursor = (s.searchCursor - 1 + len(s.searchMatches)) % len(s.searchMatches)
	s.needsFullRebuild = true
	s.updateContent()
}

func (s *StreamView) recomputeSearchMatches() {
	s.searchMatches = nil
	s.searchCursor = 0
	if s.searchQuery == "" {
		return
	}
	query := strings.ToLower(s.searchQuery)
	for i, item := range s.items {
		if !s.isItemVisible(item) {
			continue
		}
		if strings.Contains(strings.ToLower(item.Content), query) ||
			strings.Contains(strings.ToLower(item.ToolName), query) ||
			strings.Contains(strings.ToLower(item.AgentName), query) {
			s.searchMatches = append(s.searchMatches, i)
		}
	}
}

// --- Bookmarks ---

// ToggleBookmark toggles a bookmark on the item at the given index
func (s *StreamView) ToggleBookmark(itemIndex int) {
	if itemIndex < 0 || itemIndex >= len(s.items) {
		return
	}
	if s.bookmarks[itemIndex] {
		delete(s.bookmarks, itemIndex)
	} else {
		s.bookmarks[itemIndex] = true
	}
	s.needsFullRebuild = true
	s.updateContent()
}

// GetBookmarks returns sorted list of bookmarked item indices
func (s *StreamView) GetBookmarks() []int {
	var result []int
	for idx := range s.bookmarks {
		result = append(result, idx)
	}
	// Simple insertion sort (bookmarks are typically few)
	for i := 1; i < len(result); i++ {
		for j := i; j > 0 && result[j] < result[j-1]; j-- {
			result[j], result[j-1] = result[j-1], result[j]
		}
	}
	return result
}

// HasBookmarks returns whether any bookmarks exist
func (s *StreamView) HasBookmarks() bool {
	return len(s.bookmarks) > 0
}

// ItemCount returns the number of items in this stream
func (s *StreamView) ItemCount() int {
	return len(s.items)
}

// GetVisibleItemIndex returns the item index for the nth visible item
func (s *StreamView) GetVisibleItemIndex(visibleIdx int) int {
	count := 0
	for i, item := range s.items {
		if s.isItemVisible(item) {
			if count == visibleIdx {
				return i
			}
			count++
		}
	}
	return -1
}

// --- Rendering ---

func (s *StreamView) isItemVisible(item parser.StreamItem) bool {
	// Check session/agent filter
	if !s.isItemEnabled(item) {
		return false
	}

	// Check type-level toggles
	switch item.Type {
	case parser.TypeThinking:
		if !s.showThinking {
			return false
		}
	case parser.TypeToolInput:
		if !s.showToolInput {
			return false
		}
	case parser.TypeToolOutput:
		if !s.showToolOutput {
			return false
		}
	case parser.TypeText:
		if !s.showText {
			return false
		}
	}

	return true
}

func (s *StreamView) updateContent() {
	contentWidth := s.width - 4 // account for borders and padding
	if contentWidth < 1 {
		contentWidth = 1
	}

	searchActive := s.searchMode && s.searchQuery != ""

	// Full rebuild needed when filters, search, or bookmarks change
	if s.needsFullRebuild {
		s.renderedContent.Reset()
		s.renderedCount = 0
		s.needsFullRebuild = false
	}

	// Only render items we haven't rendered yet (incremental)
	for i := s.renderedCount; i < len(s.items); i++ {
		item := s.items[i]
		if !s.isItemVisible(item) {
			continue
		}

		// Bookmark gutter
		if s.bookmarks[i] {
			s.renderedContent.WriteString(bookmarkGutterStyle.Render("▎"))
		}

		rendered := s.renderItem(item, contentWidth)

		// Search highlighting (only during full rebuilds when search is active)
		if searchActive {
			currentMatchIdx := -1
			if len(s.searchMatches) > 0 {
				currentMatchIdx = s.searchMatches[s.searchCursor]
			}
			if i == currentMatchIdx {
				rendered = searchCurrentMatchStyle.Render(rendered)
			} else {
				for _, mi := range s.searchMatches {
					if mi == i {
						rendered = searchMatchStyle.Render(rendered)
						break
					}
				}
			}
		}

		s.renderedContent.WriteString(rendered)
		s.renderedContent.WriteString("\n")
	}
	s.renderedCount = len(s.items)

	s.viewport.SetContent(s.renderedContent.String())
	if s.autoScroll {
		s.viewport.GotoBottom()
	}
}

func (s *StreamView) isItemEnabled(item parser.StreamItem) bool {
	for _, f := range s.enabledFilters {
		if f.SessionID == item.SessionID && f.AgentID == item.AgentID {
			return true
		}
	}
	return false
}

func (s *StreamView) renderItem(item parser.StreamItem, width int) string {
	var b strings.Builder

	// Agent name styling
	agentStyle := mainAgentStyle
	if item.AgentID != "" {
		agentStyle = subAgentStyle
	}
	agentName := agentStyle.Render(item.AgentName)

	// Separator
	sep := separatorStyle.Render(" » ")

	switch item.Type {
	case parser.TypeThinking:
		header := thinkingStyle.Render(thinkingIcon + " Thinking")
		b.WriteString(fmt.Sprintf("%s%s%s\n", agentName, sep, header))
		content := s.truncateContent(item.Content, width)
		b.WriteString(thinkingContentStyle.Render(content))

	case parser.TypeToolInput:
		toolName := toolInputStyle.Render(toolInputIcon + " " + item.ToolName)
		b.WriteString(fmt.Sprintf("%s%s%s\n", agentName, sep, toolName))
		content := s.truncateContent(item.Content, width)
		b.WriteString(toolInputContentStyle.Render(content))

	case parser.TypeToolOutput:
		header := toolOutputStyle.Render(toolOutputIcon + " Output")
		b.WriteString(fmt.Sprintf("%s%s%s\n", agentName, sep, header))
		content := s.truncateContent(item.Content, width)
		b.WriteString(toolOutputContentStyle.Render(content))

	case parser.TypeText:
		header := textStyle.Render(textIcon + " Response")
		b.WriteString(fmt.Sprintf("%s%s%s\n", agentName, sep, header))
		content := item.Content
		// Use glamour rendering if available
		if s.useGlamour && s.glamourFn != nil {
			content = s.glamourFn(content, width)
		} else {
			content = s.truncateContent(content, width)
		}
		b.WriteString(content)
	}

	// Add separator line
	sepWidth := min(width, 60)
	if sepWidth < 1 {
		sepWidth = 1
	}
	b.WriteString("\n" + separatorStyle.Render(strings.Repeat("─", sepWidth)))

	return b.String()
}

func (s *StreamView) truncateContent(content string, width int) string {
	lines := strings.Split(content, "\n")

	// Truncate number of lines
	if len(lines) > s.maxLines {
		remaining := len(lines) - s.maxLines
		lines = lines[:s.maxLines]
		lines = append(lines, mutedStyle.Render(fmt.Sprintf("... (%d more lines)", remaining)))
	}

	// Word wrap each line
	var wrapped []string
	for _, line := range lines {
		if len(line) > width && width > 0 {
			// Simple word wrap
			for len(line) > width {
				wrapped = append(wrapped, line[:width])
				line = line[width:]
			}
			if len(line) > 0 {
				wrapped = append(wrapped, line)
			}
		} else {
			wrapped = append(wrapped, line)
		}
	}

	return strings.Join(wrapped, "\n")
}

// View renders the stream
func (s *StreamView) View() string {
	return s.viewport.View()
}
