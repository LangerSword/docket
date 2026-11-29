package main

import (
	"strings"
	"testing"

	"github.com/charmbracelet/lipgloss"
)

// truncate.StringWithTail reserves room for the tail up front, so a string exactly as wide as its
// limit lost its last character to a "…" even though it fitted. Anything that fits is left alone.
func TestFitLineLeavesAStringThatFitsExactlyUntouched(t *testing.T) {
	for _, s := range []string{"abcdef", strings.Repeat("x", 40), "日本語です", "plain text here"} {
		w := lipgloss.Width(s)
		if got := fitLine(s, w); got != s {
			t.Errorf("fitLine(%q, %d) = %q, but it already fits", s, w, got)
		}
		if got := fitLine(s, w+10); got != s {
			t.Errorf("fitLine(%q, %d) changed a string with room to spare: %q", s, w+10, got)
		}
	}
	styled := styleBold.Render("hermes") + styleMuted.Render("  theme")
	if got := fitLine(styled, lipgloss.Width(styled)); got != styled {
		t.Errorf("a styled string that fits was changed: %q -> %q", styled, got)
	}
}

func TestFitLineTruncatesWithATailAndNeverExceedsTheLimit(t *testing.T) {
	for _, s := range []string{strings.Repeat("a", 50), "日本語日本語日本語日本語", styleAccent.Render(strings.Repeat("b", 60))} {
		for _, width := range []int{1, 2, 5, 10, 20} {
			got := fitLine(s, width)
			if w := lipgloss.Width(got); w > width {
				t.Errorf("fitLine(%q, %d) is %d wide", plain(s), width, w)
			}
			if width >= 3 && !strings.HasSuffix(plain(got), "…") {
				t.Errorf("a truncated line should end in an ellipsis: %q", plain(got))
			}
		}
	}
	if fitLine("anything", 0) != "" || fitLine("anything", -3) != "" {
		t.Fatal("no room means no text")
	}
}

func TestTheHeaderShowsTheWholeThemeName(t *testing.T) {
	for _, name := range []string{"hermes", "omh-crimson", "paper"} {
		m := demoModel(t)
		t.Cleanup(func() { applyTheme("hermes") })
		m.theme = name
		applyTheme(name)
		m.screen = screenDecision
		for _, width := range []int{80, 100, 120} {
			m.width, m.height = width, 30
			first := plain(strings.Split(m.headerView(), "\n")[0])
			if !strings.Contains(first, name) || strings.Contains(first, name+"…") {
				t.Errorf("width %d: the header cut the theme name %q: %q", width, name, first)
			}
		}
	}
}
