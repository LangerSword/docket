package main

import (
	"fmt"
	"strings"
	"testing"

	"github.com/charmbracelet/lipgloss"
)

// layoutCase puts the model on one screen and names what a person must still be able to read
// there. Fitting the window is not enough: a panel that is cut off fits perfectly.
type layoutCase struct {
	name  string
	setup func(m Model) Model
	show  func(m Model) []string
}

func manyProfiles(n int) []Profile {
	out := make([]Profile, 0, n)
	for i := 0; i < n; i++ {
		out = append(out, Profile{Name: fmt.Sprintf("profile-%02d", i), API: "http://127.0.0.1:8765", Base: "http://localhost:8000", Environment: "env", Config: "c.toml"})
	}
	return out
}

func manyEntries(n int) []LedgerEntry {
	out := make([]LedgerEntry, 0, n)
	for i := 0; i < n; i++ {
		e, _ := entryFromRaw(rec(fmt.Sprintf("release-%02d", i)))
		out = append(out, e)
	}
	return out
}

func layoutCases() []layoutCase {
	return []layoutCase{
		{"home", func(m Model) Model { m.screen = screenHome; return m }, func(m Model) []string { return []string{"docket"} }},
		{"decision", func(m Model) Model { m.screen = screenDecision; return m }, func(m Model) []string { return []string{"CHECKOUT"} }},
		{"audit", func(m Model) Model { m.screen = screenDecision; m.auditOpen = true; return m }, func(m Model) []string { return []string{"CHECKOUT"} }},
		{"connect", func(m Model) Model { m.screen = screenConnect; m.form[0].Focus(); return m }, func(m Model) []string { return []string{"Docket API"} }},
		{"confirm", func(m Model) Model { m.screen = screenConfirm; m.shipInput.Focus(); return m }, func(m Model) []string { return []string{"SHIP"} }},
		{"help", func(m Model) Model { m.screen = screenHelp; return m }, func(m Model) []string { return []string{"COMMANDS"} }},
		{"profiles", func(m Model) Model { m.screen = screenPicker; m.pickerKind = "profiles"; return m }, func(m Model) []string { return []string{"PROFILES"} }},
		{"cases", func(m Model) Model { m.screen = screenPicker; m.pickerKind = "cases"; return m }, func(m Model) []string { return []string{"CASES"} }},
		{"commands", func(m Model) Model { m.screen = screenPicker; m.pickerKind = "commands"; return m }, func(m Model) []string { return []string{"COMMANDS"} }},
		{"themes", func(m Model) Model { m.screen = screenPicker; m.pickerKind = "themes"; return m }, func(m Model) []string { return []string{"THEMES"} }},
		{"ledger-empty", func(m Model) Model { m.screen = screenLedger; return m }, func(m Model) []string { return []string{"RECORDS", "empty"} }},
		{"ledger", func(m Model) Model {
			m.screen = screenLedger
			m.ledger = manyEntries(3)
			return m
		}, func(m Model) []string { return []string{"RECORDS", "release-00"} }},
		// Long lists: the selected row must stay on screen however far down it is.
		{"profiles-many", func(m Model) Model {
			m.config.Profiles = manyProfiles(40)
			m.screen = screenPicker
			m.pickerKind = "profiles"
			m.pickerIndex = 30
			return m
		}, func(m Model) []string { return []string{"profile-29"} }},
		{"themes-selected", func(m Model) Model {
			m.screen = screenPicker
			m.pickerKind = "themes"
			m.pickerIndex = len(allThemes()) - 1
			return m
		}, func(m Model) []string { return []string{allThemes()[len(allThemes())-1].Name} }},
		{"ledger-many", func(m Model) Model {
			m.screen = screenLedger
			m.ledger = manyEntries(60)
			m.ledgerIndex = 45
			return m
		}, func(m Model) []string { return []string{"release-45"} }},
		{"home-many", func(m Model) Model {
			m.config.Profiles = manyProfiles(40)
			m.homeIndex = 30
			m.screen = screenHome
			return m
		}, func(m Model) []string { return []string{"docket"} }},
	}
}

var layoutSizes = [][2]int{
	{200, 60}, {160, 50}, {150, 40}, {132, 43}, {120, 36}, {100, 30}, {90, 28},
	{80, 24}, {72, 22}, {60, 20}, {50, 16}, {44, 14}, {40, 14},
}

// A terminal draws what it is given. A line wider than the window wraps and tears the layout, and
// output taller than the window scrolls the status rule off the top. compose() is measured, not
// View(): View clamps, which would hide the very overflow this test exists to find.
func TestEveryScreenFitsEveryTerminalSize(t *testing.T) {
	var failures []string
	for _, themeName := range []string{"hermes", "paper", "omh", "pixel", "omh-mono"} {
		for _, c := range layoutCases() {
			for _, size := range layoutSizes {
				m := demoModel(t)
				applyTheme(themeName) // after the model: NewModel re-applies the saved theme
				m.theme = themeName
				m.width, m.height = size[0], size[1]
				m = c.setup(m)
				lines := strings.Split(m.compose(), "\n")
				if len(lines) > size[1] {
					failures = append(failures, fmt.Sprintf("%s/%s %dx%d: %d lines, terminal has %d", themeName, c.name, size[0], size[1], len(lines), size[1]))
				}
				for i, line := range lines {
					if w := lipgloss.Width(line); w > size[0] {
						failures = append(failures, fmt.Sprintf("%s/%s %dx%d: line %d is %d wide", themeName, c.name, size[0], size[1], i+1, w))
						break
					}
				}
			}
		}
	}
	applyTheme("hermes")
	report(t, failures)
}

func TestEveryScreenKeepsItsEssentialContentVisible(t *testing.T) {
	var failures []string
	applyTheme("hermes")
	for _, c := range layoutCases() {
		for _, size := range layoutSizes {
			m := demoModel(t)
			m.width, m.height = size[0], size[1]
			m = c.setup(m)
			out := plain(m.View())
			for _, want := range c.show(m) {
				if !strings.Contains(strings.ToLower(out), strings.ToLower(want)) {
					failures = append(failures, fmt.Sprintf("%s %dx%d: %q is not visible", c.name, size[0], size[1], want))
				}
			}
		}
	}
	report(t, failures)
}

func TestBelowTheMinimumTheAppSaysSoAndNothingBreaks(t *testing.T) {
	for _, size := range [][2]int{{39, 30}, {120, 13}, {30, 10}, {20, 5}, {1, 1}, {10, 3}} {
		m := demoModel(t)
		m.width, m.height = size[0], size[1]
		out := m.View()
		lines := strings.Split(out, "\n")
		if len(lines) > size[1] {
			t.Errorf("%dx%d: %d lines", size[0], size[1], len(lines))
		}
		for _, line := range lines {
			if lipgloss.Width(line) > size[0] {
				t.Errorf("%dx%d: a line is %d wide", size[0], size[1], lipgloss.Width(line))
			}
		}
	}
	m := demoModel(t)
	m.width, m.height = 39, 30
	if !strings.Contains(plain(m.View()), "needs") {
		t.Fatal("the too-small card should say what size is needed")
	}
}

func report(t *testing.T, failures []string) {
	t.Helper()
	if len(failures) == 0 {
		return
	}
	shown := failures
	if len(shown) > 40 {
		shown = shown[:40]
	}
	t.Fatalf("%d violations (first %d):\n%s", len(failures), len(shown), strings.Join(shown, "\n"))
}
