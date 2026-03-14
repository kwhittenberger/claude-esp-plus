package tui

import "github.com/charmbracelet/lipgloss"

var (
	// Colors
	primaryColor   = lipgloss.Color("#7C3AED") // Purple
	secondaryColor = lipgloss.Color("#10B981") // Green
	warningColor   = lipgloss.Color("#F59E0B") // Yellow/Orange
	errorColor     = lipgloss.Color("#EF4444") // Red
	mutedColor     = lipgloss.Color("#6B7280") // Gray
	dimColor       = lipgloss.Color("#374151") // Very dim gray for inactive borders
	bgColor        = lipgloss.Color("#1F2937") // Dark gray
	activeColor    = lipgloss.Color("#A78BFA") // Bright purple for active borders

	// Thinking style - purple
	thinkingIcon  = "🧠"
	thinkingStyle = lipgloss.NewStyle().
			Foreground(primaryColor).
			Bold(true)
	thinkingContentStyle = lipgloss.NewStyle().
				Foreground(lipgloss.Color("#A78BFA"))

	// Tool input style - yellow
	toolInputIcon  = "🔧"
	toolInputStyle = lipgloss.NewStyle().
			Foreground(warningColor).
			Bold(true)
	toolInputContentStyle = lipgloss.NewStyle().
				Foreground(lipgloss.Color("#FCD34D"))

	// Tool output style - green
	toolOutputIcon  = "📤"
	toolOutputStyle = lipgloss.NewStyle().
			Foreground(secondaryColor).
			Bold(true)
	toolOutputContentStyle = lipgloss.NewStyle().
				Foreground(lipgloss.Color("#6EE7B7"))

	// Text style - white
	textIcon  = "💬"
	textStyle = lipgloss.NewStyle().
			Foreground(lipgloss.Color("#F9FAFB"))

	// Agent name styles
	mainAgentStyle = lipgloss.NewStyle().
			Foreground(lipgloss.Color("#60A5FA")).
			Bold(true)
	subAgentStyle = lipgloss.NewStyle().
			Foreground(lipgloss.Color("#F472B6")).
			Bold(true)

	// Tree styles
	treeSelectedStyle = lipgloss.NewStyle().
				Background(lipgloss.Color("#7C3AED")).
				Foreground(lipgloss.Color("#FFFFFF")).
				Bold(true)
	treeNormalStyle = lipgloss.NewStyle().
			Foreground(lipgloss.Color("#D1D5DB"))
	treeCheckedStyle = lipgloss.NewStyle().
				Foreground(secondaryColor)
	treeUncheckedStyle = lipgloss.NewStyle().
				Foreground(mutedColor)

	// Border styles — inactive uses dim borders, active uses bright thick borders
	treeBorderInactive = lipgloss.NewStyle().
				Border(lipgloss.RoundedBorder()).
				BorderForeground(dimColor).
				Padding(0, 1)
	treeBorderActive = lipgloss.NewStyle().
				Border(lipgloss.ThickBorder()).
				BorderForeground(activeColor).
				Padding(0, 1)

	// Keep old names for backward compat in single-layout mode
	treeBorderStyle   = treeBorderInactive
	streamBorderStyle = lipgloss.NewStyle().
				Border(lipgloss.RoundedBorder()).
				BorderForeground(dimColor).
				Padding(0, 1)

	// Narrative pane borders
	narrativeBorderInactive = lipgloss.NewStyle().
				Border(lipgloss.RoundedBorder()).
				BorderForeground(dimColor).
				Padding(0, 1)
	narrativeBorderActive = lipgloss.NewStyle().
				Border(lipgloss.ThickBorder()).
				BorderForeground(activeColor).
				Padding(0, 1)

	// Activity pane borders
	activityBorderInactive = lipgloss.NewStyle().
				Border(lipgloss.RoundedBorder()).
				BorderForeground(dimColor).
				Padding(0, 1)
	activityBorderActive = lipgloss.NewStyle().
				Border(lipgloss.ThickBorder()).
				BorderForeground(activeColor).
				Padding(0, 1)

	// Header/toggle bar
	headerBgColor = lipgloss.Color("#374151")
	headerFgColor = lipgloss.Color("#F9FAFB")

	headerStyle = lipgloss.NewStyle().
			Background(headerBgColor).
			Foreground(headerFgColor).
			Padding(0, 1)

	toggleOnStyle = lipgloss.NewStyle().
			Background(headerBgColor).
			Foreground(secondaryColor).
			Bold(true)
	toggleOffStyle = lipgloss.NewStyle().
			Background(headerBgColor).
			Foreground(mutedColor)
	headerMutedStyle = lipgloss.NewStyle().
				Background(headerBgColor).
				Foreground(mutedColor)

	// Help bar at bottom
	helpStyle = lipgloss.NewStyle().
			Foreground(mutedColor)

	// Focus indicator in help bar
	focusIndicatorStyle = lipgloss.NewStyle().
				Foreground(activeColor).
				Bold(true)

	// Separator
	separatorStyle = lipgloss.NewStyle().
			Foreground(mutedColor)

	// Muted text style (for truncation messages etc)
	mutedStyle = lipgloss.NewStyle().
			Foreground(mutedColor)

	// Pane title styles
	paneTitleActiveStyle = lipgloss.NewStyle().
				Foreground(activeColor).
				Bold(true)
	paneTitleInactiveStyle = lipgloss.NewStyle().
				Foreground(dimColor)

	// Search highlight styles
	searchMatchStyle = lipgloss.NewStyle().
				Background(lipgloss.Color("#374151"))

	searchCurrentMatchStyle = lipgloss.NewStyle().
				Background(lipgloss.Color("#92400E")).
				Foreground(lipgloss.Color("#FEF3C7"))

	// Search input bar style
	searchBarStyle = lipgloss.NewStyle().
			Foreground(warningColor).
			Bold(true)

	// Bookmark gutter marker
	bookmarkGutterStyle = lipgloss.NewStyle().
				Foreground(lipgloss.Color("#F59E0B")).
				Bold(true)

	// Empty pane placeholder
	emptyPaneStyle = lipgloss.NewStyle().
			Foreground(dimColor).
			Italic(true)
)

// Helper to truncate strings
func truncate(s string, max int) string {
	if len(s) <= max {
		return s
	}
	if max <= 3 {
		return s[:max]
	}
	return s[:max-3] + "..."
}
