package tui

import (
	"strings"

	"github.com/charmbracelet/glamour"
)

// NewGlamourRenderer creates a markdown rendering function using charmbracelet/glamour.
// It returns a function that takes markdown content and a width, and returns rendered output.
func NewGlamourRenderer() func(string, int) string {
	return func(content string, width int) string {
		if width < 20 {
			width = 20
		}

		r, err := glamour.NewTermRenderer(
			glamour.WithAutoStyle(),
			glamour.WithWordWrap(width),
		)
		if err != nil {
			return content // fallback to raw content
		}

		rendered, err := r.Render(content)
		if err != nil {
			return content // fallback to raw content
		}

		// Trim trailing whitespace that glamour adds
		return strings.TrimRight(rendered, "\n ")
	}
}
