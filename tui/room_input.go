package main

// Input for the workspace. Keys and the mouse do everything; typing is optional. ":" opens a
// command palette for people who prefer it, "/" filters experiments as you type, and a click on
// anything drawn runs the same action its key would.

import (
	"strconv"
	"strings"

	tea "github.com/charmbracelet/bubbletea"
)

func (m Model) openPalette(mode, value string) (tea.Model, tea.Cmd) {
	m.palette = true
	m.paletteMode = mode
	m.command.SetValue(value)
	m.command.CursorEnd()
	m.command.Focus()
	m.err = ""
	return m, nil
}

func (m *Model) closePalette() {
	m.palette = false
	m.command.SetValue("")
	m.command.Blur()
}

// moveSelection moves whichever list is in front: experiments, audit checks, records or
// connections. It stops at the ends instead of wrapping, so the ends mean something.
func (m Model) moveSelection(delta int) Model {
	switch m.screen {
	case screenDecision:
		cases := m.visibleCases()
		if m.pane == 1 {
			if n := len(auditRows(cases)); n > 0 {
				m.checkIndex = clamp(m.checkIndex+delta, 0, n-1)
			}
			return m
		}
		if n := len(cases); n > 0 {
			next := clamp(m.index+delta, 0, n-1)
			if next != m.index {
				m.checkIndex, m.scroll = 0, 0
			}
			m.index = next
		}
	case screenLedger:
		if n := len(m.ledger); n > 0 {
			m.ledgerIndex = clamp(m.ledgerIndex+delta, 0, n-1)
		}
	case screenHome:
		if n := len(m.homeEntries()); n > 0 {
			m.homeIndex = clamp(m.homeIndex+delta, 0, n-1)
		}
	}
	return m
}

func (m Model) selectEdge(last bool) Model {
	if last {
		return m.moveSelection(1 << 20)
	}
	return m.moveSelection(-(1 << 20))
}

func (m Model) homeIndexOf(kind homeKind) int {
	for i, entry := range m.homeEntries() {
		if entry.Kind == kind {
			return i
		}
	}
	return 0
}

func (m Model) switchTab(tab int) (tea.Model, tea.Cmd) {
	if m.screen == screenPicker && m.pickerKind == "themes" {
		applyTheme(m.theme) // leaving the picker abandons the preview
	}
	m.scroll, m.status, m.err = 0, "", ""
	switch ((tab % 3) + 3) % 3 {
	case 0:
		m.screen = screenDecision
	case 1:
		return m.openLedger()
	default:
		m.screen = screenHome
	}
	return m, nil
}

// roomKey is the keyboard of the three workspace tabs.
func (m Model) roomKey(key string) (tea.Model, tea.Cmd) {
	switch key {
	case "1", "2", "3":
		n, _ := strconv.Atoi(key)
		return m.switchTab(n - 1)
	case "]":
		return m.switchTab(m.tabIndex() + 1)
	case "[":
		return m.switchTab(m.tabIndex() - 1)
	case "tab", "shift+tab":
		if m.screen == screenDecision {
			m.pane = 1 - m.pane
		}
	case "left", "h":
		if m.screen == screenDecision {
			m.pane = 0
		}
	case "right", "l":
		if m.screen == screenDecision {
			m.pane = 1
		}
	case "up", "k":
		return m.moveSelection(-1), nil
	case "down", "j":
		return m.moveSelection(1), nil
	case "home", "g":
		return m.selectEdge(false), nil
	case "end", "G":
		return m.selectEdge(true), nil
	case "enter":
		switch m.screen {
		case screenHome:
			return m.openHomeSelection()
		case screenLedger:
			return m.verifyLedgerArg("")
		default:
			m.pane = 1 - m.pane // from the experiments into their audit, and back
		}
	case "c":
		if m.live && m.target.Base != "" {
			return m.startCheck()
		}
		return m.openDemoCheck()
	case "s":
		return m.startShip()
	case "v":
		return m.startVerify()
	case "V":
		if m.screen == screenLedger {
			return m.verifyLedgerArg("all")
		}
		m.status = "V verifies every record in the ledger; open it with 2."
	case "w":
		return m.writeRecord()
	case "i":
		return m.openPalette(":", "import ")
	case "t":
		return m.cycleTheme()
	case "T":
		return m.openPicker("themes")
	case "/":
		return m.openPalette("/", m.filter)
	case ":":
		return m.openPalette(":", "")
	case "?":
		m.helpReturn = m.screen
		m.screen = screenHelp
		m.scroll = 0
	case "n":
		m.homeIndex = m.homeIndexOf(homeNew)
		return m.openHomeSelection()
	case "o":
		return m.openPicker("profiles")
	case "d":
		m.homeIndex = m.homeIndexOf(homeDemo)
		return m.openHomeSelection()
	case "q":
		if m.shipping {
			m.status = "A ship is in flight and cannot be cancelled. Wait for the result."
			return m, nil
		}
		return m, tea.Quit
	case "esc":
		switch {
		case strings.TrimSpace(m.filter) != "":
			m.filter, m.index = "", 0
			m.status = "Filter cleared."
		case m.screen != screenDecision:
			return m.switchTab(0)
		}
	}
	return m, nil
}

func (m Model) updateRoomKey(msg tea.KeyMsg, key string) (tea.Model, tea.Cmd) {
	switch key {
	case "pgup", "ctrl+u":
		m.scroll = m.pageScroll(-1)
		return m, nil
	case "pgdown", "ctrl+d":
		m.scroll = m.pageScroll(1)
		return m, nil
	}
	return m.roomKey(key)
}

// updatePaletteKey drives the optional prompt: ":" runs a command, "/" filters as you type.
func (m Model) updatePaletteKey(msg tea.KeyMsg, key string) (tea.Model, tea.Cmd) {
	m.command.Focus()
	switch key {
	case "pgup", "ctrl+u":
		m.scroll = m.pageScroll(-1)
		return m, nil
	case "pgdown", "ctrl+d":
		m.scroll = m.pageScroll(1)
		return m, nil
	case "esc":
		if m.paletteMode == "/" {
			m.filter, m.index = "", 0
		}
		m.closePalette()
		return m, nil
	}
	if msg.Type == tea.KeyEnter || key == "enter" || key == "ctrl+m" || key == "ctrl+j" {
		value := strings.TrimSpace(m.command.Value())
		if m.paletteMode == "/" {
			m.filter, m.index = value, 0
			m.closePalette()
			if value == "" {
				m.status = "Filter cleared."
			} else {
				m.status = strings.TrimSpace(strings.Join([]string{strconv.Itoa(len(m.visibleCases())), "experiments match", strconv.Quote(value)}, " "))
			}
			return m, nil
		}
		if value == "" {
			m.closePalette()
			return m, nil
		}
		next, cmd := m.executeCommand()
		nm := next.(Model)
		nm.closePalette()
		return nm, cmd
	}
	var cmd tea.Cmd
	m.command, cmd = m.command.Update(msg)
	if m.paletteMode == "/" {
		m.filter, m.index = m.command.Value(), 0
	}
	return m, cmd
}

func (m Model) previewTheme() {
	if m.pickerKind != "themes" {
		return
	}
	items := m.pickerItems()
	if len(items) == 0 {
		return
	}
	applyTheme(items[clamp(m.pickerIndex, 0, len(items)-1)].Value)
}

func (m Model) updateMouse(msg tea.MouseMsg) (tea.Model, tea.Cmd) {
	m.hoverX, m.hoverY = msg.X, msg.Y
	if msg.Action == tea.MouseActionMotion {
		return m, nil
	}
	if msg.Button == tea.MouseButtonWheelUp || msg.Button == tea.MouseButtonWheelDown {
		delta := 1
		if msg.Button == tea.MouseButtonWheelUp {
			delta = -1
		}
		if m.composerScreen() {
			return m, nil
		}
		switch m.screen {
		case screenPicker:
			if n := len(m.pickerItems()); n > 0 {
				m.pickerIndex = clamp(m.pickerIndex+delta, 0, n-1)
				m.previewTheme()
			}
		case screenHelp:
			m.scroll = m.lineScroll(delta * 3)
		default:
			if !m.roomScreen() {
				return m, nil
			}
			if r, ok := m.hits.at(msg.X, msg.Y); ok {
				switch r.act {
				case "scroll":
					m.scroll = m.lineScroll(delta * 2)
					return m, nil
				case "case":
					m.pane = 0
				case "check":
					m.pane = 1
				}
			}
			return m.moveSelection(delta), nil
		}
		return m, nil
	}
	if msg.Action != tea.MouseActionPress || msg.Button != tea.MouseButtonLeft {
		return m, nil
	}
	r, ok := m.hits.at(msg.X, msg.Y)
	if !ok {
		return m, nil
	}
	if m.palette {
		if m.paletteMode == "/" && strings.TrimSpace(m.command.Value()) == "" {
			m.filter = ""
		}
		m.closePalette()
	}
	switch {
	case r.act == "tab":
		return m.switchTab(r.arg)
	case r.act == "theme":
		return m.cycleTheme()
	case strings.HasPrefix(r.act, "key:"):
		return m.updateKey(keyMsgFor(strings.TrimPrefix(r.act, "key:")))
	case r.act == "case":
		if m.screen == screenDecision {
			m.pane = 0
			if m.index != r.arg {
				m.checkIndex, m.scroll = 0, 0
			}
			m.index = r.arg
		}
	case r.act == "hist":
		next, _ := m.openLedger()
		nm := next.(Model)
		if n := len(nm.ledger); n > 0 {
			nm.ledgerIndex = clamp(r.arg, 0, n-1)
		}
		return nm, nil
	case r.act == "pane":
		if m.screen == screenDecision {
			m.pane = r.arg
		}
	case r.act == "check":
		m.pane, m.checkIndex = 1, r.arg
	case r.act == "ledger":
		m.ledgerIndex = r.arg
	case r.act == "home":
		if m.homeIndex == r.arg {
			return m.openHomeSelection()
		}
		m.homeIndex = r.arg
	case r.act == "pick":
		if m.pickerIndex == r.arg {
			return m.updatePickerKey(tea.KeyMsg{Type: tea.KeyEnter}, "enter")
		}
		m.pickerIndex = r.arg
		m.previewTheme()
	}
	return m, nil
}
