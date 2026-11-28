package main

import (
	"fmt"
	"strings"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"
)

type pickerItem struct {
	Label  string
	Detail string
	Action string
	Index  int
}

func (m Model) pickerItems() []pickerItem {
	switch m.pickerKind {
	case "cases":
		items := make([]pickerItem, 0)
		for i, c := range m.visibleCases() {
			items = append(items, pickerItem{
				Label:  fmt.Sprintf("[%d] %s", c.ID, c.Label),
				Detail: fmt.Sprintf("%s  ·  %s  ·  %s", stateLabel(c.State), pct(leadLift(&c)), c.ChecksSummary()),
				Action: "case",
				Index:  i,
			})
		}
		return items
	case "commands":
		commands := []pickerItem{
			{"demo", "open the recorded release", "command", 0},
			{"open", "choose a saved target", "command", 0},
			{"new", "three-step connection", "command", 0},
			{"check", "run the release check", "command", 0},
			{"case", "choose a case", "command", 0},
			{"search", "filter cases", "command", 0},
			{"audit", "expand or fold the checks", "command", 0},
			{"theme", "switch palette", "command", 0},
			{"ship", "ship a cleared release", "command", 0},
			{"verify", "verify the record", "command", 0},
			{"write", "write the record", "command", 0},
			{"back", "return to the release room", "command", 0},
			{"quit", "leave Docket", "command", 0},
		}
		return commands
	default:
		items := []pickerItem{}
		for i, entry := range m.homeEntries() {
			items = append(items, pickerItem{
				Label:  entry.Name,
				Detail: entry.Detail,
				Action: "profile",
				Index:  i,
			})
		}
		return items
	}
}

func (m Model) openPicker(kind string) (tea.Model, tea.Cmd) {
	m.pickerKind = kind
	m.pickerIndex = 0
	m.pickerReturn = m.screen
	m.screen = screenPicker
	m.blurCommand()
	m.err = ""
	return m, nil
}

func (m Model) updatePickerKey(msg tea.KeyMsg, key string) (tea.Model, tea.Cmd) {
	items := m.pickerItems()
	switch key {
	case "esc":
		m.screen = m.pickerReturn
		if m.screen == screenHome || m.screen == screenDecision {
			m.focusCommand()
		}
		return m, nil
	case "up", "k":
		if len(items) > 0 {
			m.pickerIndex = (m.pickerIndex - 1 + len(items)) % len(items)
		}
	case "down", "j", "tab":
		if len(items) > 0 {
			m.pickerIndex = (m.pickerIndex + 1) % len(items)
		}
	case "enter":
		if len(items) == 0 {
			return m, nil
		}
		if m.pickerIndex >= len(items) {
			m.pickerIndex = len(items) - 1
		}
		item := items[m.pickerIndex]
		m.screen = m.pickerReturn
		if item.Action == "profile" {
			m.homeIndex = item.Index
			return m.openHomeSelection()
		}
		if item.Action == "case" {
			m.index = item.Index
			m.screen = screenDecision
			m.focusCommand()
			m.status = item.Label + " selected."
			return m, nil
		}
		m.screen = screenDecision
		m.focusCommand()
		m.command.SetValue(item.Label)
		return m.executeCommand()
	}
	if msg.Type == tea.KeyEnter {
		return m.updatePickerKey(msg, "enter")
	}
	return m, nil
}

func (m Model) pickerView(height int) string {
	items := m.pickerItems()
	title := "PROFILES"
	if m.pickerKind == "cases" {
		title = "CASES"
	} else if m.pickerKind == "commands" {
		title = "COMMANDS"
	}
	width := min(78, max(44, m.width-8))
	listWidth := width - 6
	lines := []string{
		styleAccent.Render(" " + title),
		styleMuted.Render(" choose with ↑ / ↓, enter, esc"),
		"",
	}
	for i, item := range items {
		marker := "  "
		style := stylePale
		if i == m.pickerIndex {
			marker = styleAccent.Render("▸ ")
			style = styleBold
		}
		lines = append(lines, marker+style.Render(fitLine(item.Label, listWidth)))
		if item.Detail != "" {
			lines = append(lines, "  "+styleMuted.Render(fitLine(item.Detail, listWidth)))
		}
	}
	if len(items) == 0 {
		lines = append(lines, styleMuted.Render("  no items"))
	}
	lines = append(lines, "", styleMuted.Render(" enter choose   esc close"))
	panel := stylePanel.Width(max(10, width-4)).Render(strings.Join(lines, "\n"))
	return lipgloss.Place(max(1, m.width-1), height, lipgloss.Center, lipgloss.Top, panel)
}

func leadLift(c *Case) *float64 {
	_, inference, ok := c.leader()
	if !ok {
		return nil
	}
	return inference.Lift
}

func (c *Case) ChecksSummary() string {
	pass := 0
	for _, check := range c.Checks {
		if check.Status == "pass" {
			pass++
		}
	}
	return fmt.Sprintf("%d/%d checks", pass, len(c.Checks))
}
