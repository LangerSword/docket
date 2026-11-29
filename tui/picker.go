package main

import (
	"fmt"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"
)

// swatchColumn is where colour swatches start, counted from the end of the marker.
const swatchColumn = 26

type pickerItem struct {
	Label  string
	Detail string
	Action string
	Index  int
	Swatch string // colour preview shown beside the label
	Value  string // what Action applies, when it is not the index
}

func cmdItem(label, detail string) pickerItem {
	return pickerItem{Label: label, Detail: detail, Action: "command"}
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
	case "themes":
		items := make([]pickerItem, 0)
		for _, theme := range allThemes() {
			t := guarded(theme)
			swatch := lipgloss.NewStyle().Foreground(t.Accent).Render("██") +
				lipgloss.NewStyle().Foreground(t.Green).Render("██") +
				lipgloss.NewStyle().Foreground(t.Red).Render("██") +
				lipgloss.NewStyle().Foreground(t.RedLt).Render("██") +
				lipgloss.NewStyle().Foreground(t.Muted).Render("██")
			detail := theme.Origin
			if theme.Desc != "" {
				detail += " · " + sanitize(theme.Desc, 60)
			}
			label := theme.Name
			if theme.Name == m.theme {
				label += "  (current)"
			}
			items = append(items, pickerItem{Label: label, Detail: detail, Swatch: swatch, Action: "theme", Value: theme.Name})
		}
		return items
	case "commands":
		commands := []pickerItem{
			cmdItem("demo", "open the recorded release"),
			cmdItem("open", "choose a saved target"),
			cmdItem("new", "three-step connection"),
			cmdItem("check", "run the release check"),
			cmdItem("case", "choose a case"),
			cmdItem("search", "filter cases"),
			cmdItem("audit", "expand or fold the checks"),
			cmdItem("theme", "switch palette"),
			cmdItem("themes", "choose a palette from a list"),
			cmdItem("ledger", "signed records, shared with the CLI and desktop"),
			cmdItem("import", "add records from a file"),
			cmdItem("ship", "ship a cleared release"),
			cmdItem("verify", "verify the record"),
			cmdItem("write", "write the record"),
			cmdItem("back", "return to the release room"),
			cmdItem("quit", "leave Docket"),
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
	if kind == "themes" {
		for i, item := range m.pickerItems() {
			if item.Value == m.theme {
				m.pickerIndex = i
			}
		}
	}
	m.pickerReturn = m.screen
	m.screen = screenPicker
	m.blurCommand()
	m.err = ""
	return m, nil
}

func (m Model) updatePickerKey(msg tea.KeyMsg, key string) (tea.Model, tea.Cmd) {
	items := m.pickerItems()
	switch key {
	case "esc", "q":
		if m.pickerKind == "themes" {
			applyTheme(m.theme) // abandon the preview
		}
		m.screen = m.pickerReturn
		return m, nil
	case "up", "k":
		if len(items) > 0 {
			m.pickerIndex = (m.pickerIndex - 1 + len(items)) % len(items)
			m.previewTheme()
		}
	case "down", "j", "tab":
		if len(items) > 0 {
			m.pickerIndex = (m.pickerIndex + 1) % len(items)
			m.previewTheme()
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
		if item.Action == "theme" {
			return m.commandTheme(item.Value)
		}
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
		// Run the command from the screen the picker was opened on, not always the decision view.
		if !m.roomScreen() {
			m.screen = screenDecision
		}
		m.focusCommand()
		m.command.SetValue(item.Label)
		return m.executeCommand()
	}
	if msg.Type == tea.KeyEnter {
		return m.updatePickerKey(msg, "enter")
	}
	return m, nil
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
