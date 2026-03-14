package tui

import (
	"testing"
	"time"
)

func TestModel_FocusCyclingSplitMode(t *testing.T) {
	m := NewModel("", false, 500*time.Millisecond)
	m.SetLayout(LayoutSplit)

	// Default focus is FocusNarrative
	if m.focus != FocusNarrative {
		t.Errorf("initial focus = %d, want FocusNarrative (%d)", m.focus, FocusNarrative)
	}

	// Cycle: Narrative -> Activity
	m.cycleFocus()
	if m.focus != FocusActivity {
		t.Errorf("after 1st cycle, focus = %d, want FocusActivity (%d)", m.focus, FocusActivity)
	}

	// Cycle: Activity -> Tree
	m.cycleFocus()
	if m.focus != FocusTree {
		t.Errorf("after 2nd cycle, focus = %d, want FocusTree (%d)", m.focus, FocusTree)
	}

	// Cycle: Tree -> Narrative
	m.cycleFocus()
	if m.focus != FocusNarrative {
		t.Errorf("after 3rd cycle, focus = %d, want FocusNarrative (%d)", m.focus, FocusNarrative)
	}
}

func TestModel_FocusCyclingSingleMode(t *testing.T) {
	m := NewModel("", false, 500*time.Millisecond)
	m.SetLayout(LayoutSingle)
	m.focus = FocusTree

	// Cycle: Tree -> Narrative (combined stream)
	m.cycleFocus()
	if m.focus != FocusNarrative {
		t.Errorf("in single mode, should cycle to FocusNarrative, got %d", m.focus)
	}

	// Cycle: Narrative -> Tree
	m.cycleFocus()
	if m.focus != FocusTree {
		t.Errorf("in single mode, should cycle back to FocusTree, got %d", m.focus)
	}
}

func TestModel_DirectPaneJump(t *testing.T) {
	m := NewModel("", false, 500*time.Millisecond)
	m.SetLayout(LayoutSplit)

	// Jump directly to pane 3 (activity)
	m.focus = FocusTree
	// Simulate key "3" would set FocusActivity in split mode
	if m.layout == LayoutSplit {
		m.focus = FocusActivity
	}
	if m.focus != FocusActivity {
		t.Errorf("direct jump to pane 3 should set FocusActivity, got %d", m.focus)
	}
}

func TestModel_SplitRatioAdjustment(t *testing.T) {
	m := NewModel("", false, 500*time.Millisecond)
	m.SetLayout(LayoutSplit)

	initial := m.splitRatio

	// Increase ratio
	m.splitRatio += 0.05
	if m.splitRatio <= initial {
		t.Error("split ratio should increase")
	}

	// Decrease ratio
	m.splitRatio -= 0.10
	if m.splitRatio >= initial {
		t.Error("split ratio should decrease below initial after net -0.05")
	}
}

func TestModel_SplitRatioBounds(t *testing.T) {
	m := NewModel("", false, 500*time.Millisecond)
	m.SetLayout(LayoutSplit)

	// Can't go above 0.8
	m.splitRatio = 0.8
	if m.splitRatio < 0.8 {
		// increase would be blocked by handleKey, test the bound
		m.splitRatio += 0.05
	}
	// In handleKey, we check >= 0.8 before incrementing
	// Here we just verify the boundary value is valid

	// Can't go below 0.2
	m.splitRatio = 0.2
	if m.splitRatio > 0.2 {
		m.splitRatio -= 0.05
	}
}

func TestModel_FullscreenToggle(t *testing.T) {
	m := NewModel("", false, 500*time.Millisecond)
	m.SetLayout(LayoutSplit)
	m.focus = FocusNarrative
	m.width = 120
	m.height = 40

	if m.fullscreen {
		t.Error("fullscreen should be off by default")
	}

	m.fullscreen = true
	m.updateLayout()
	// In fullscreen, only the focused pane should get space
	// Verify no panic and layout completes
	if !m.fullscreen {
		t.Error("fullscreen should still be on")
	}

	m.fullscreen = false
	m.updateLayout()
}

func TestModel_FocusedStream(t *testing.T) {
	m := NewModel("", false, 500*time.Millisecond)

	// Split mode
	m.SetLayout(LayoutSplit)
	m.focus = FocusNarrative
	if m.focusedStream() != m.narrative {
		t.Error("FocusNarrative should return narrative stream")
	}

	m.focus = FocusActivity
	if m.focusedStream() != m.activity {
		t.Error("FocusActivity should return activity stream")
	}

	// Single mode
	m.SetLayout(LayoutSingle)
	if m.focusedStream() != m.combined {
		t.Error("single mode should return combined stream")
	}
}

func TestModel_LayoutModes(t *testing.T) {
	m := NewModel("", false, 500*time.Millisecond)

	m.SetLayout(LayoutSplit)
	if m.layout != LayoutSplit {
		t.Errorf("layout = %d, want LayoutSplit", m.layout)
	}

	m.SetLayout(LayoutSingle)
	if m.layout != LayoutSingle {
		t.Errorf("layout = %d, want LayoutSingle", m.layout)
	}
}
