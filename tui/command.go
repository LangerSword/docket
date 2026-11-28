package main

import (
	"fmt"
	"strconv"
	"strings"
	"time"

	tea "github.com/charmbracelet/bubbletea"
)

func (m *Model) focusCommand() {
	m.command.Focus()
}

func (m *Model) blurCommand() {
	m.command.Blur()
}

func (m Model) commandHint() string {
	if m.screen == screenDecision {
		return "case 17 · check · audit · ship · help"
	}
	return "demo · open local · new · help"
}

func (m Model) executeCommand() (tea.Model, tea.Cmd) {
	input := strings.TrimSpace(m.command.Value())
	m.command.SetValue("")
	m.command.Focus()
	m.err = ""
	if input == "" {
		if m.screen == screenHome {
			return m.openHomeSelection()
		}
		if !m.live {
			return m.openDemoCheck()
		}
		return m.startCheck()
	}
	parts := strings.Fields(input)
	verb := strings.ToLower(parts[0])
	arg := ""
	if len(parts) > 1 {
		arg = strings.ToLower(strings.Join(parts[1:], " "))
	}

	switch verb {
	case "help", "?":
		m.helpReturn = m.screen
		m.screen = screenHelp
		m.blurCommand()
		return m, nil
	case "quit", "exit":
		return m, tea.Quit
	case "demo":
		for i, entry := range m.homeEntries() {
			if entry.Kind == homeDemo {
				m.homeIndex = i
				return m.openHomeSelection()
			}
		}
	case "new", "connect":
		for i, entry := range m.homeEntries() {
			if entry.Kind == homeNew {
				m.homeIndex = i
				return m.openHomeSelection()
			}
		}
	case "open":
		if arg == "" {
			return m.openPicker("profiles")
		}
		for i, entry := range m.homeEntries() {
			if strings.EqualFold(entry.Name, arg) {
				m.homeIndex = i
				return m.openHomeSelection()
			}
		}
		m.err = "No profile named " + arg + "."
	case "check", "run":
		if m.live && m.target.Base != "" {
			return m.startCheck()
		}
		return m.openDemoCheck()
	case "case", "select":
		if arg == "" {
			return m.openPicker("cases")
		}
		id, err := strconv.Atoi(arg)
		if err != nil {
			m.err = "Case needs a numeric experiment id."
			return m, nil
		}
		cases := m.visibleCases()
		for i := range cases {
			if cases[i].ID == id {
				m.index = i
				m.screen = screenDecision
				m.status = fmt.Sprintf("Case %d selected.", id)
				return m, nil
			}
		}
		m.err = fmt.Sprintf("No case %d in this docket.", id)
	case "next":
		if len(m.visibleCases()) > 0 {
			m.index = (m.index + 1) % len(m.visibleCases())
		}
	case "prev", "previous":
		if len(m.visibleCases()) > 0 {
			m.index = (m.index - 1 + len(m.visibleCases())) % len(m.visibleCases())
		}
	case "audit":
		switch arg {
		case "on", "open", "show":
			m.auditOpen = true
		case "off", "close", "hide":
			m.auditOpen = false
		default:
			m.auditOpen = !m.auditOpen
		}
		if m.auditOpen {
			m.status = "Audit expanded."
		} else {
			m.status = "Audit folded."
		}
	case "theme":
		return m.commandTheme(arg)
	case "ship":
		return m.startShip()
	case "verify":
		return m.startVerify()
	case "write", "download":
		return m.writeRecord()
	case "back", "home":
		m.screen = screenHome
		m.focusCommand()
		m.status = "Release room."
	case "profiles":
		return m.openPicker("profiles")
	case "commands":
		return m.openPicker("commands")
	case "search", "filter":
		m.filter = arg
		m.index = 0
		if m.screen == screenHome && len(m.docket.Cases) > 0 {
			m.screen = screenDecision
			m.focusCommand()
		}
		if arg == "" {
			m.status = "Case filter cleared."
		} else {
			m.status = fmt.Sprintf("%d cases match %q.", len(m.visibleCases()), arg)
		}
	case "clear":
		m.command.SetValue("")
	case "status":
		m.status = fmt.Sprintf("%s · %s · %d cases · %s", m.docket.Release, strings.ToUpper(m.docket.State), len(m.visibleCases()), m.theme)
	default:
		m.err = "Unknown command. Type help to see the list."
	}
	if m.screen == screenHome || m.screen == screenDecision {
		m.command.Focus()
	}
	return m, nil
}

func (m Model) openDemoCheck() (tea.Model, tea.Cmd) {
	m.busy = true
	m.err = ""
	m.status = "Opening the recorded docket..."
	return m, tea.Batch(m.spinner.Tick, tea.Tick(420*time.Millisecond, func(time.Time) tea.Msg {
		return demoDoneMsg{}
	}))
}

func (m Model) commandTheme(arg string) (tea.Model, tea.Cmd) {
	if arg == "" {
		arg = nextTheme(m.theme)
	}
	theme := themeAt(arg)
	if theme.Name != arg && arg != "ink" {
		m.err = "Themes: " + strings.Join(themeNames(), ", ")
		return m, nil
	}
	m.theme = theme.Name
	applyTheme(m.theme)
	m.config.Theme = m.theme
	_ = saveUserConfig(m.config)
	m.status = "Theme: " + m.theme
	return m, nil
}

func (m Model) visibleCases() []Case {
	if strings.TrimSpace(m.filter) == "" {
		return m.docket.Cases
	}
	needle := strings.ToLower(strings.TrimSpace(m.filter))
	out := make([]Case, 0)
	for _, c := range m.docket.Cases {
		haystack := strings.ToLower(fmt.Sprintf("%d %s %s", c.ID, c.Label, c.State))
		if strings.Contains(haystack, needle) {
			out = append(out, c)
		}
	}
	return out
}

func (m Model) currentCase() (*Case, []Case) {
	cases := m.visibleCases()
	if len(cases) == 0 {
		return nil, cases
	}
	if m.index < 0 {
		m.index = 0
	}
	if m.index >= len(cases) {
		m.index = len(cases) - 1
	}
	return &cases[m.index], cases
}
