package tui

import (
	"strings"
	"testing"
	"time"

	"github.com/kwhittenberger/claude-esp-plus/internal/parser"
)

func newTestItem(typ parser.StreamItemType, sessionID, agentID, content string) parser.StreamItem {
	return parser.StreamItem{
		Type:      typ,
		SessionID: sessionID,
		AgentID:   agentID,
		AgentName: "Main",
		Content:   content,
		Timestamp: time.Now(),
	}
}

func TestStreamView_AddItem(t *testing.T) {
	s := NewStreamView(AllFilter)
	s.SetSize(80, 24)

	// Enable a filter so items are visible
	s.SetEnabledFilters([]EnabledFilter{{SessionID: "sess1", AgentID: ""}})

	item := newTestItem(parser.TypeThinking, "sess1", "", "test thinking")
	s.AddItem(item)

	if len(s.items) != 1 {
		t.Errorf("expected 1 item, got %d", len(s.items))
	}
	if s.items[0].Content != "test thinking" {
		t.Errorf("content = %q, want %q", s.items[0].Content, "test thinking")
	}
}

func TestStreamView_Deduplication(t *testing.T) {
	s := NewStreamView(AllFilter)
	s.SetSize(80, 24)

	item1 := parser.StreamItem{
		Type:      parser.TypeToolInput,
		SessionID: "sess1",
		ToolID:    "toolu_123",
		Content:   "first",
		Timestamp: time.Now(),
	}
	item2 := parser.StreamItem{
		Type:      parser.TypeToolOutput,
		SessionID: "sess1",
		ToolID:    "toolu_123",
		Content:   "second",
		Timestamp: time.Now(),
	}

	s.AddItem(item1)
	s.AddItem(item2) // same ToolID, should be skipped

	if len(s.items) != 1 {
		t.Errorf("expected 1 item (duplicate skipped), got %d", len(s.items))
	}
}

func TestStreamView_DedupAllowsDifferentToolIDs(t *testing.T) {
	s := NewStreamView(AllFilter)
	s.SetSize(80, 24)

	s.AddItem(parser.StreamItem{Type: parser.TypeToolInput, ToolID: "toolu_1", Content: "a", Timestamp: time.Now()})
	s.AddItem(parser.StreamItem{Type: parser.TypeToolOutput, ToolID: "toolu_2", Content: "b", Timestamp: time.Now()})

	if len(s.items) != 2 {
		t.Errorf("expected 2 items (different ToolIDs), got %d", len(s.items))
	}
}

func TestStreamView_EmptyToolIDNotDeduped(t *testing.T) {
	s := NewStreamView(AllFilter)
	s.SetSize(80, 24)

	s.AddItem(parser.StreamItem{Type: parser.TypeThinking, Content: "a", Timestamp: time.Now()})
	s.AddItem(parser.StreamItem{Type: parser.TypeThinking, Content: "b", Timestamp: time.Now()})

	if len(s.items) != 2 {
		t.Errorf("expected 2 items (empty ToolID not deduped), got %d", len(s.items))
	}
}

func TestStreamView_MaxItems(t *testing.T) {
	s := NewStreamView(AllFilter)
	s.SetSize(80, 24)

	for i := 0; i < MaxStreamItems+50; i++ {
		s.AddItem(parser.StreamItem{
			Type:      parser.TypeThinking,
			Content:   "item",
			Timestamp: time.Now(),
		})
	}

	if len(s.items) != MaxStreamItems {
		t.Errorf("expected %d items (capped), got %d", MaxStreamItems, len(s.items))
	}
}

func TestStreamView_TypeFiltering(t *testing.T) {
	s := NewStreamView(AllFilter)
	s.SetSize(80, 24)
	s.SetEnabledFilters([]EnabledFilter{{SessionID: "s1", AgentID: ""}})

	s.AddItem(newTestItem(parser.TypeThinking, "s1", "", "thinking"))
	s.AddItem(newTestItem(parser.TypeToolInput, "s1", "", "input"))
	s.AddItem(newTestItem(parser.TypeToolOutput, "s1", "", "output"))
	s.FlushIfDirty()

	// All enabled by default
	view := s.View()
	if !strings.Contains(view, "thinking") {
		t.Error("thinking should be visible by default")
	}

	// Toggle thinking off
	s.ToggleThinking()
	view = s.View()
	if strings.Contains(view, "thinking") {
		t.Error("thinking should be hidden after toggle")
	}

	// Toggle back on
	s.ToggleThinking()
	if !s.IsThinkingEnabled() {
		t.Error("thinking should be re-enabled")
	}
}

func TestStreamView_SessionFiltering(t *testing.T) {
	s := NewStreamView(AllFilter)
	s.SetSize(80, 24)

	s.AddItem(newTestItem(parser.TypeThinking, "sess1", "", "from session 1"))
	s.AddItem(newTestItem(parser.TypeThinking, "sess2", "", "from session 2"))

	// Only enable sess1
	s.SetEnabledFilters([]EnabledFilter{{SessionID: "sess1", AgentID: ""}})
	s.FlushIfDirty()
	view := s.View()

	if !strings.Contains(view, "from session 1") {
		t.Error("session 1 content should be visible")
	}
	if strings.Contains(view, "from session 2") {
		t.Error("session 2 content should be hidden")
	}
}

func TestStreamView_AutoScroll(t *testing.T) {
	s := NewStreamView(AllFilter)
	s.SetSize(80, 24)

	if !s.IsAutoScrollEnabled() {
		t.Error("auto-scroll should be enabled by default")
	}

	s.ToggleAutoScroll()
	if s.IsAutoScrollEnabled() {
		t.Error("auto-scroll should be disabled after toggle")
	}

	s.ToggleAutoScroll()
	if !s.IsAutoScrollEnabled() {
		t.Error("auto-scroll should be re-enabled after second toggle")
	}
}

func TestStreamView_ScrollUpDisablesAutoScroll(t *testing.T) {
	s := NewStreamView(AllFilter)
	s.SetSize(80, 24)

	s.ScrollUp(1)
	if s.IsAutoScrollEnabled() {
		t.Error("scrolling up should disable auto-scroll")
	}
}

func TestTruncateContent(t *testing.T) {
	s := NewStreamView(AllFilter)

	// Build content with more than MaxLinesPerItem lines
	var lines []string
	for i := 0; i < 100; i++ {
		lines = append(lines, "line")
	}
	content := strings.Join(lines, "\n")

	result := s.truncateContent(content, 200)
	resultLines := strings.Split(result, "\n")

	// Should have maxLines + 1 (truncation message)
	if len(resultLines) != MaxLinesPerItem+1 {
		t.Errorf("expected %d lines, got %d", MaxLinesPerItem+1, len(resultLines))
	}
	if !strings.Contains(resultLines[MaxLinesPerItem], "more lines") {
		t.Errorf("last line should indicate truncation, got %q", resultLines[MaxLinesPerItem])
	}
}

func TestStreamView_ToggleStates(t *testing.T) {
	s := NewStreamView(AllFilter)

	if !s.IsToolInputEnabled() {
		t.Error("tool input should be enabled by default")
	}
	s.ToggleToolInput()
	if s.IsToolInputEnabled() {
		t.Error("tool input should be disabled after toggle")
	}

	if !s.IsToolOutputEnabled() {
		t.Error("tool output should be enabled by default")
	}
	s.ToggleToolOutput()
	if s.IsToolOutputEnabled() {
		t.Error("tool output should be disabled after toggle")
	}
}

// --- New tests for filter routing ---

func TestNarrativeFilter_OnlyAcceptsText(t *testing.T) {
	s := NewStreamView(NarrativeFilter)
	s.SetSize(80, 24)

	s.AddItem(newTestItem(parser.TypeText, "s1", "", "narrative text"))
	s.AddItem(newTestItem(parser.TypeThinking, "s1", "", "thinking"))
	s.AddItem(newTestItem(parser.TypeToolInput, "s1", "", "tool input"))
	s.AddItem(newTestItem(parser.TypeToolOutput, "s1", "", "tool output"))

	if len(s.items) != 1 {
		t.Errorf("narrative filter should only accept text items, got %d items", len(s.items))
	}
	if s.items[0].Type != parser.TypeText {
		t.Errorf("item type = %q, want %q", s.items[0].Type, parser.TypeText)
	}
}

func TestActivityFilter_RejectsText(t *testing.T) {
	s := NewStreamView(ActivityFilter)
	s.SetSize(80, 24)

	s.AddItem(newTestItem(parser.TypeText, "s1", "", "narrative text"))
	s.AddItem(newTestItem(parser.TypeThinking, "s1", "", "thinking"))
	s.AddItem(newTestItem(parser.TypeToolInput, "s1", "", "tool input"))
	s.AddItem(newTestItem(parser.TypeToolOutput, "s1", "", "tool output"))

	if len(s.items) != 3 {
		t.Errorf("activity filter should accept 3 items, got %d", len(s.items))
	}
	for _, item := range s.items {
		if item.Type == parser.TypeText {
			t.Error("activity filter should not accept text items")
		}
	}
}

func TestAllFilter_AcceptsEverything(t *testing.T) {
	s := NewStreamView(AllFilter)
	s.SetSize(80, 24)

	s.AddItem(newTestItem(parser.TypeText, "s1", "", "text"))
	s.AddItem(newTestItem(parser.TypeThinking, "s1", "", "thinking"))
	s.AddItem(newTestItem(parser.TypeToolInput, "s1", "", "input"))
	s.AddItem(newTestItem(parser.TypeToolOutput, "s1", "", "output"))

	if len(s.items) != 4 {
		t.Errorf("all filter should accept all 4 items, got %d", len(s.items))
	}
}

// --- Search tests ---

func TestStreamView_SearchMode(t *testing.T) {
	s := NewStreamView(AllFilter)

	if s.IsSearchMode() {
		t.Error("search mode should be inactive by default")
	}

	s.EnterSearch()
	if !s.IsSearchMode() {
		t.Error("search mode should be active after EnterSearch")
	}

	s.ExitSearch()
	if s.IsSearchMode() {
		t.Error("search mode should be inactive after ExitSearch")
	}
}

func TestStreamView_SearchMatching(t *testing.T) {
	s := NewStreamView(AllFilter)
	s.SetSize(80, 24)
	s.SetEnabledFilters([]EnabledFilter{{SessionID: "s1", AgentID: ""}})

	s.AddItem(newTestItem(parser.TypeThinking, "s1", "", "hello world"))
	s.AddItem(newTestItem(parser.TypeThinking, "s1", "", "goodbye world"))
	s.AddItem(newTestItem(parser.TypeThinking, "s1", "", "hello again"))

	s.EnterSearch()
	s.SetSearchQuery("hello")

	if s.SearchMatchCount() != 2 {
		t.Errorf("expected 2 matches for 'hello', got %d", s.SearchMatchCount())
	}
}

func TestStreamView_SearchCaseInsensitive(t *testing.T) {
	s := NewStreamView(AllFilter)
	s.SetSize(80, 24)
	s.SetEnabledFilters([]EnabledFilter{{SessionID: "s1", AgentID: ""}})

	s.AddItem(newTestItem(parser.TypeThinking, "s1", "", "Hello World"))

	s.EnterSearch()
	s.SetSearchQuery("hello")

	if s.SearchMatchCount() != 1 {
		t.Errorf("search should be case-insensitive, got %d matches", s.SearchMatchCount())
	}
}

func TestStreamView_SearchNavigation(t *testing.T) {
	s := NewStreamView(AllFilter)
	s.SetSize(80, 24)
	s.SetEnabledFilters([]EnabledFilter{{SessionID: "s1", AgentID: ""}})

	s.AddItem(newTestItem(parser.TypeThinking, "s1", "", "match one"))
	s.AddItem(newTestItem(parser.TypeThinking, "s1", "", "match two"))
	s.AddItem(newTestItem(parser.TypeThinking, "s1", "", "match three"))

	s.EnterSearch()
	s.SetSearchQuery("match")

	if s.SearchCursorPos() != 0 {
		t.Errorf("initial cursor should be 0, got %d", s.SearchCursorPos())
	}

	s.NextMatch()
	if s.SearchCursorPos() != 1 {
		t.Errorf("after NextMatch, cursor should be 1, got %d", s.SearchCursorPos())
	}

	s.NextMatch()
	s.NextMatch() // wraps around
	if s.SearchCursorPos() != 0 {
		t.Errorf("after wrapping, cursor should be 0, got %d", s.SearchCursorPos())
	}

	s.PrevMatch() // wraps backwards
	if s.SearchCursorPos() != 2 {
		t.Errorf("after PrevMatch wrap, cursor should be 2, got %d", s.SearchCursorPos())
	}
}

func TestStreamView_SearchEmptyQuery(t *testing.T) {
	s := NewStreamView(AllFilter)
	s.SetSize(80, 24)
	s.SetEnabledFilters([]EnabledFilter{{SessionID: "s1", AgentID: ""}})

	s.AddItem(newTestItem(parser.TypeThinking, "s1", "", "test"))

	s.EnterSearch()
	s.SetSearchQuery("")

	if s.SearchMatchCount() != 0 {
		t.Errorf("empty query should produce 0 matches, got %d", s.SearchMatchCount())
	}
}

// --- Bookmark tests ---

func TestStreamView_Bookmarks(t *testing.T) {
	s := NewStreamView(AllFilter)
	s.SetSize(80, 24)

	s.AddItem(newTestItem(parser.TypeThinking, "s1", "", "item 0"))
	s.AddItem(newTestItem(parser.TypeThinking, "s1", "", "item 1"))
	s.AddItem(newTestItem(parser.TypeThinking, "s1", "", "item 2"))

	if s.HasBookmarks() {
		t.Error("should have no bookmarks initially")
	}

	s.ToggleBookmark(1)
	if !s.HasBookmarks() {
		t.Error("should have bookmarks after adding one")
	}

	bookmarks := s.GetBookmarks()
	if len(bookmarks) != 1 || bookmarks[0] != 1 {
		t.Errorf("expected [1], got %v", bookmarks)
	}

	s.ToggleBookmark(0)
	bookmarks = s.GetBookmarks()
	if len(bookmarks) != 2 {
		t.Errorf("expected 2 bookmarks, got %d", len(bookmarks))
	}
	// Should be sorted
	if bookmarks[0] != 0 || bookmarks[1] != 1 {
		t.Errorf("bookmarks should be sorted [0, 1], got %v", bookmarks)
	}

	// Toggle off
	s.ToggleBookmark(1)
	bookmarks = s.GetBookmarks()
	if len(bookmarks) != 1 || bookmarks[0] != 0 {
		t.Errorf("after removing bookmark 1, expected [0], got %v", bookmarks)
	}
}

func TestStreamView_BookmarkOutOfRange(t *testing.T) {
	s := NewStreamView(AllFilter)
	s.SetSize(80, 24)

	s.AddItem(newTestItem(parser.TypeThinking, "s1", "", "only item"))

	// Should not panic on out-of-range
	s.ToggleBookmark(-1)
	s.ToggleBookmark(5)

	if s.HasBookmarks() {
		t.Error("out-of-range bookmarks should not be added")
	}
}

func TestStreamView_ItemCount(t *testing.T) {
	s := NewStreamView(AllFilter)
	s.SetSize(80, 24)

	if s.ItemCount() != 0 {
		t.Errorf("expected 0 items, got %d", s.ItemCount())
	}

	s.AddItem(newTestItem(parser.TypeThinking, "s1", "", "item"))
	if s.ItemCount() != 1 {
		t.Errorf("expected 1 item, got %d", s.ItemCount())
	}
}
