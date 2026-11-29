package main

import (
	"strings"

	"github.com/charmbracelet/lipgloss"
	"github.com/muesli/reflow/truncate"
)

func fitLine(s string, width int) string {
	if width <= 0 {
		return ""
	}
	if len(strings.TrimSpace(s)) == 0 {
		return ""
	}
	// StringWithTail reserves room for the tail before it knows whether it is needed, so a string
	// exactly as wide as its limit would lose its last character. Anything that fits is left alone.
	if lipgloss.Width(s) <= width {
		return s
	}
	return truncate.StringWithTail(s, uint(width), "…")
}

func fitBlock(s string, width, height int) string {
	if height <= 0 {
		return ""
	}
	lines := strings.Split(s, "\n")
	if len(lines) > height {
		lines = lines[:height]
	}
	for i := range lines {
		lines[i] = fitLine(lines[i], width)
	}
	for len(lines) < height {
		lines = append(lines, "")
	}
	return strings.Join(lines, "\n")
}

// headLines returns at most n lines. n may be zero or negative (a terminal shorter than the
// layout's fixed rows), which must give no lines, never a slice-bounds panic.
func headLines(lines []string, n int) []string {
	if n <= 0 {
		return nil
	}
	if len(lines) > n {
		return lines[:n]
	}
	return lines
}

// window picks which of n rows to show when only `rows` fit, keeping `selected` inside it. The
// caller reserves a line for "↑ more" and "↓ more" before deciding `rows`, so the indicators
// never push the selected row out again.
func window(n, selected, rows int) (start, end int) {
	rows = max(1, rows)
	if n <= rows {
		return 0, n
	}
	selected = clamp(selected, 0, n-1)
	start = clamp(selected-rows/2, 0, n-rows)
	return start, start + rows
}

// paintOn re-applies a background and foreground after every reset sequence. lipgloss closes each
// styled span with a reset, and the reset also drops the surrounding panel's background, so
// without this everything after the first styled word is drawn on the terminal's own colour.
func paintOn(s string, bg, fg lipgloss.Color) string {
	const marker = "X"
	prefix, _, _ := strings.Cut(lipgloss.NewStyle().Background(bg).Foreground(fg).Render(marker), marker)
	if prefix == "" { // no colour support: nothing to repaint
		return s
	}
	return strings.ReplaceAll(s, "\x1b[0m", "\x1b[0m"+prefix)
}

// renderPanel draws content on the panel surface. height 0 means as tall as the content.
func renderPanel(width, height int, content string) string {
	style := stylePanel.Width(width)
	if height > 0 {
		style = style.Height(height)
	}
	return style.Render(paintOn(content, colPaper, colInk))
}

// padLines grows lines to exactly n entries with blanks.
func padLines(lines []string, n int) []string {
	for len(lines) < n {
		lines = append(lines, "")
	}
	return lines
}

// clampScreen enforces the one rule a terminal cares about: nothing wider or taller than the
// window. A wider line wraps and tears the layout; extra lines scroll the status rule away.
func clampScreen(out string, width, height int) string {
	lines := strings.Split(out, "\n")
	if len(lines) > height {
		lines = lines[:max(0, height)]
	}
	for i, line := range lines {
		if lipgloss.Width(line) > width {
			lines[i] = truncate.String(line, uint(max(0, width)))
		}
	}
	return strings.Join(lines, "\n")
}

func clamp(v, low, high int) int {
	if v < low {
		return low
	}
	if v > high {
		return high
	}
	return v
}

func first(items []string, n int) []string {
	if len(items) < n {
		return items
	}
	return items[:n]
}

func caseID(c *Case) int {
	if c == nil {
		return 0
	}
	return c.ID
}

func (v *Verdict) reasons() []string {
	if v == nil {
		return nil
	}
	return v.Reasons
}
