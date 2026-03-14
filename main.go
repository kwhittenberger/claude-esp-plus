// Claude-esp-plus is a fork of claude-esp that adds dual-stream layout,
// search, markdown rendering, and bookmarks to Claude Code's hidden output viewer.
//
// Usage:
//
//	claude-esp-plus              # Watch all active sessions (split layout)
//	claude-esp-plus -n           # Skip history, live only
//	claude-esp-plus -s <ID>      # Watch a specific session
//	claude-esp-plus -a           # List active sessions
//	claude-esp-plus -l           # List recent sessions
//	claude-esp-plus --layout single  # Use single-stream mode
//
// See https://github.com/kwhittenberger/claude-esp-plus for full documentation.
package main

import (
	"flag"
	"fmt"
	"os"
	"time"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/kwhittenberger/claude-esp-plus/internal/tui"
	"github.com/kwhittenberger/claude-esp-plus/internal/watcher"
)

var (
	version = "0.4.0"
)

func main() {
	// Flags
	sessionID := flag.String("s", "", "Watch a specific session by ID")
	listSessions := flag.Bool("l", false, "List recent sessions")
	listActive := flag.Bool("a", false, "List active sessions (modified in last 5 min)")
	skipHistory := flag.Bool("n", false, "Start from newest (skip history, live only)")
	pollMs := flag.Int("p", 500, "Poll interval in milliseconds (min 100)")
	layout := flag.String("layout", "split", "Layout mode: split (narrative+activity) or single")
	glamour := flag.Bool("glamour", true, "Enable markdown rendering in narrative pane")
	showVersion := flag.Bool("v", false, "Show version")
	showHelp := flag.Bool("h", false, "Show help")

	flag.Parse()

	if *showHelp {
		printHelp()
		return
	}

	if *showVersion {
		fmt.Printf("claude-esp-plus v%s\n", version)
		return
	}

	if *listActive {
		sessions, err := watcher.ListActiveSessions(5 * time.Minute)
		if err != nil {
			fmt.Fprintf(os.Stderr, "Error: %v\n", err)
			os.Exit(1)
		}
		if len(sessions) == 0 {
			fmt.Println("No active sessions (none modified in last 5 minutes)")
			return
		}
		fmt.Println("Active sessions:")
		for _, s := range sessions {
			status := "  "
			if s.IsActive {
				status = "● "
			}
			fmt.Printf("  %s%s  %s\n", status, s.ID[:min(12, len(s.ID))], truncatePath(s.ProjectPath, 40))
		}
		return
	}

	if *listSessions {
		sessions, err := watcher.ListSessions(10)
		if err != nil {
			fmt.Fprintf(os.Stderr, "Error: %v\n", err)
			os.Exit(1)
		}
		fmt.Println("Recent sessions:")
		for _, s := range sessions {
			status := "  "
			if s.IsActive {
				status = "● "
			}
			fmt.Printf("  %s%s  %s  %s\n", status, s.Modified.Format("15:04:05"), s.ID[:min(12, len(s.ID))], truncatePath(s.ProjectPath, 30))
		}
		return
	}

	// Validate poll interval
	pollInterval := time.Duration(*pollMs) * time.Millisecond
	if pollInterval < 100*time.Millisecond {
		pollInterval = 100 * time.Millisecond
	}

	// Run TUI
	model := tui.NewModel(*sessionID, *skipHistory, pollInterval)

	// Apply layout
	switch *layout {
	case "single":
		model.SetLayout(tui.LayoutSingle)
	default:
		model.SetLayout(tui.LayoutSplit)
	}

	// Apply glamour setting
	model.SetGlamour(*glamour)

	p := tea.NewProgram(model, tea.WithAltScreen())

	if _, err := p.Run(); err != nil {
		fmt.Fprintf(os.Stderr, "Error: %v\n", err)
		os.Exit(1)
	}
}

func truncatePath(s string, max int) string {
	if len(s) <= max {
		return s
	}
	if max <= 3 {
		return s[:max]
	}
	return "..." + s[len(s)-max+3:]
}

func printHelp() {
	fmt.Printf(`claude-esp-plus v%s

Stream Claude Code's hidden output (thinking, tool calls, subagents)
to a separate terminal with dual-stream narrative + activity layout.

Fork of claude-esp with enhanced readability features.

USAGE:
    claude-esp-plus [OPTIONS]

OPTIONS:
    -s <ID>         Watch a specific session by ID
    -l              List recent sessions
    -a              List active sessions (modified in last 5 min)
    -n              Start from newest (skip history, live only)
    -p <ms>         Poll interval in ms, fallback mode only (default 500, min 100)
    --layout <mode> Layout: split (default) or single
    --glamour       Enable markdown rendering (default: true)
    -v              Show version
    -h              Show this help

KEYBINDINGS:
    t           Toggle thinking visibility
    i           Toggle tool input visibility
    o           Toggle tool output visibility
    a           Toggle auto-scroll
    h           Hide/show tree pane
    A           Toggle auto-discovery of new sessions
    x/d         Remove selected session (in tree)
    tab         Cycle focus: tree → narrative → activity
    1/2/3       Direct-jump to pane
    j/k         Navigate (tree) or scroll (stream)
    space       Toggle agent visibility (in tree)
    g/G         Go to top/bottom of stream
    f           Toggle fullscreen on focused pane
    =/−         Adjust narrative/activity split ratio
    /           Search within focused pane
    n/N         Next/previous search match (ctrl+n/ctrl+p in search mode)
    m           Bookmark current item
    '           Jump to bookmarks
    q           Quit

LAYOUT:
    Split mode (default) shows two stream panes:
      Narrative (top): Claude's text explanations and summaries
      Activity (bottom): Thinking, tool calls, and tool output

    Single mode shows all content in one stream (like original claude-esp).

USAGE:
    # In one terminal, run Claude Code as normal
    claude

    # In another terminal, run the watcher
    claude-esp-plus
`, version)
}
