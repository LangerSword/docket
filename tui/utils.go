package main

import (
	"strings"

	"github.com/muesli/reflow/truncate"
)

func fitLine(s string, width int) string {
	if width <= 0 {
		return ""
	}
	if len(strings.TrimSpace(s)) == 0 {
		return ""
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
