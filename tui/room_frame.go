package main

// The frame around every screen: a tab bar on top, a status line and a key bar underneath, all
// on one painted canvas. The key bar is real: every item is a button you can click.

import (
	"fmt"
	"regexp"
	"strings"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"
)

var ansiRe = regexp.MustCompile(`\x1b\[[0-9;]*[a-zA-Z]`)

func stripANSI(s string) string { return ansiRe.ReplaceAllString(s, "") }

// roomScreen reports whether the screen is one of the three workspace tabs.
func (m Model) roomScreen() bool {
	return m.screen == screenHome || m.screen == screenDecision || m.screen == screenLedger
}

// tabIndex is the tab a screen belongs to; modal screens keep the tab they were opened from.
func (m Model) tabIndex() int {
	screen := m.screen
	switch screen {
	case screenPicker:
		screen = m.pickerReturn
	case screenHelp:
		screen = m.helpReturn
	case screenConnect:
		return 2
	}
	switch screen {
	case screenLedger:
		return 1
	case screenHome:
		return 2
	}
	return 0
}

func (m Model) topBar(w int) string {
	names := []string{"Release", "Ledger", "Connections"}
	switch {
	case w < 44:
		names = []string{"", "", ""}
	case w < 76:
		names = []string{"Rel", "Led", "Con"}
	}
	active := m.tabIndex()
	activeStyle := lipgloss.NewStyle().Foreground(readableOn(string(activeTheme.BarAccent))).Background(activeTheme.BarAccent).Bold(true)

	var b strings.Builder
	x := 0
	add := func(s string) {
		b.WriteString(s)
		x += lipgloss.Width(s)
	}
	add(styleBarBrand.Render(" docket. "))
	for i, name := range names {
		label := fmt.Sprintf(" %d %s ", i+1, name)
		if name == "" {
			label = fmt.Sprintf(" %d ", i+1)
		}
		width := lipgloss.Width(label)
		style := styleBarMuted
		switch {
		case i == active:
			style = activeStyle
		case m.hovered(x, 0, width, 1):
			style = styleBarBrand
		}
		m.hits.add(x, 0, width, 1, "tab", i)
		add(style.Render(label))
		add(" ")
	}
	themeLabel := " ◐ " + m.theme + " "
	mode := "DEMO"
	if m.live {
		mode = "LIVE"
	}
	right := styleBarMuted.Render(mode)
	themeStyle := styleBarMuted
	themeX := w - lipgloss.Width(themeLabel) - 1
	if m.hovered(themeX, 0, lipgloss.Width(themeLabel), 1) {
		themeStyle = styleBarBrand
	}
	if w >= 60 {
		gap := w - x - lipgloss.Width(right) - lipgloss.Width(themeLabel) - 2
		if gap >= 1 {
			if m.screen == screenDecision && gap > 12 {
				release := " ▸ " + sanitize(m.docket.Release, 40)
				add(styleBarMuted.Render(fitLine(release, gap-8)))
				gap = w - x - lipgloss.Width(right) - lipgloss.Width(themeLabel) - 2
			}
			add(strings.Repeat(" ", max(1, gap)))
			add(right)
			add(" ")
			m.hits.add(x, 0, lipgloss.Width(themeLabel), 1, "theme", 0)
			add(themeStyle.Render(themeLabel))
		}
	}
	return b.String()
}

type keyItem struct {
	key, label, act string
	dim             bool
}

func (m Model) keyItems() []keyItem {
	switch m.screen {
	case screenDecision:
		shippable := m.live && !m.shipped && m.docket.State == "cleared"
		return []keyItem{
			{"↑↓", "select", "", false},
			{"tab", "pane", "tab", false},
			{"c", "check", "c", false},
			{"s", "ship", "s", !shippable},
			{"v", "verify", "v", m.record == nil},
			{"w", "write", "w", m.record == nil},
			{"/", "filter", "/", false},
			{"t", "theme", "t", false},
			{":", "command", ":", false},
			{"?", "help", "?", false},
			{"q", "quit", "q", false},
		}
	case screenLedger:
		return []keyItem{
			{"↑↓", "select", "", false},
			{"v", "verify", "v", len(m.ledger) == 0},
			{"V", "verify all", "V", len(m.ledger) == 0},
			{"i", "import", "i", false},
			{"1", "release", "1", false},
			{"t", "theme", "t", false},
			{":", "command", ":", false},
			{"?", "help", "?", false},
			{"q", "quit", "q", false},
		}
	case screenHome:
		return []keyItem{
			{"↑↓", "select", "", false},
			{"enter", "open", "enter", false},
			{"n", "new", "n", false},
			{"d", "demo", "d", false},
			{"1", "release", "1", false},
			{"t", "theme", "t", false},
			{"?", "help", "?", false},
			{"q", "quit", "q", false},
		}
	case screenConnect:
		return []keyItem{{"tab", "next field", "tab", false}, {"enter", "continue", "enter", false}, {"esc", "back", "esc", false}}
	case screenConfirm:
		return []keyItem{{"enter", "ship", "enter", false}, {"esc", "cancel", "esc", false}}
	case screenHelp:
		return []keyItem{{"↑↓", "scroll", "", false}, {"esc", "close", "esc", false}}
	case screenPicker:
		return []keyItem{{"↑↓", "choose", "", false}, {"enter", "apply", "enter", false}, {"esc", "close", "esc", false}}
	}
	return nil
}

func (m Model) keyBar(w, y int) string {
	items := m.keyItems()
	if m.composerScreen() {
		items = []keyItem{{"enter", "run", "enter", false}, {"esc", "close", "esc", false}}
	}
	tail := 0
	if len(items) >= 2 && items[len(items)-1].key == "q" {
		tail = 2 // help and quit always stay
	}
	render := func(it keyItem, x int) (string, int) {
		keyStyle, labelStyle := styleBarBrand, styleBarMuted
		if it.dim {
			keyStyle, labelStyle = styleBarDim, styleBarDim
		}
		text := keyStyle.Render(it.key) + " " + labelStyle.Render(it.label)
		width := lipgloss.Width(text)
		if it.act != "" && m.hovered(x, y, width, 1) {
			text = styleBarBrand.Render(it.key) + " " + styleBarBrand.Render(it.label)
		}
		return text, width
	}
	reserve := 0
	for _, it := range items[len(items)-tail:] {
		_, width := render(it, 0)
		reserve += width + 3
	}
	var b strings.Builder
	b.WriteString(" ")
	x := 1
	place := func(it keyItem) {
		text, width := render(it, x)
		if it.act != "" {
			m.hits.add(x, y, width, 1, "key:"+it.act, 0)
		}
		b.WriteString(text + styleBarDim.Render("   "))
		x += width + 3
	}
	for _, it := range items[:len(items)-tail] {
		_, width := render(it, x)
		if x+width+3+reserve > w {
			break
		}
		place(it)
	}
	for _, it := range items[len(items)-tail:] {
		place(it)
	}
	return b.String()
}

func (m Model) statusLine(w int) string {
	text := m.status
	style := styleFooter
	if m.busy {
		text = m.spinner.View() + " " + m.status
	}
	if m.err != "" {
		text, style = m.err, styleBarRed
	}
	return style.Render(" " + fitLine(text, max(10, w-2)))
}

func (m Model) commandView() string {
	m.command.Placeholder = m.commandHint()
	m.command.Width = max(8, m.width-8)
	glyph := ":"
	if m.paletteMode == "/" {
		glyph = "/"
	}
	return " " + styleCommand.Render(glyph+" ") + m.command.View()
}

// headerView is the tab bar, kept under its old name for callers that only want the top row.
func (m Model) headerView() string { return m.topBar(m.width) }

func (m Model) compose() string {
	m.hits.reset()
	w, h := m.width, m.height
	top := m.topBar(w)
	palette := ""
	if m.composerScreen() {
		palette = m.commandView()
	}
	bodyH := max(1, h-1-2)
	if palette != "" {
		bodyH--
	}
	lines := []string{top}
	lines = append(lines, headLines(padLines(m.bodyLines(w, bodyH, 1), bodyH), bodyH)...)
	if palette != "" {
		lines = append(lines, palette)
	}
	lines = append(lines, m.statusLine(w), m.keyBar(w, h-1))
	return paintCanvas(lines, w, h)
}

func (m Model) bodyLines(w, h, oy int) []string {
	var s string
	switch m.screen {
	case screenDecision:
		return m.releaseBody(w, h, 0, oy)
	case screenLedger:
		return m.ledgerBody(w, h, 0, oy)
	case screenHome:
		return m.homeBody(w, h, 0, oy)
	case screenHelp:
		return m.helpBody(w, h)
	case screenPicker:
		return m.pickerBody(w, h, oy)
	case screenConnect:
		s = m.connectView(h)
	case screenConfirm:
		s = m.confirmView(h)
	}
	return strings.Split(fitBlock(s, w, h), "\n")
}

// ---- help -------------------------------------------------------------------------------------------

func (m Model) helpBody(w, h int) []string {
	keyLine := func(key, text string) string {
		return styleAccent.Render(fitPad(key, 12)) + styleInk.Render(text)
	}
	keys := []string{
		styleMuted.Render("MOVE"),
		keyLine("↑ ↓  j k", "select an experiment, record or connection"),
		keyLine("← →  h l", "switch between experiments and audit"),
		keyLine("tab", "switch pane"),
		keyLine("1 2 3", "release, ledger, connections"),
		keyLine("pgup pgdn", "scroll the detail panel"),
		keyLine("click", "select, open, or press any key in the bar"),
		keyLine("wheel", "move the selection"),
		"",
		styleMuted.Render("ACT"),
		keyLine("c", "check the release (demo: reopen it)"),
		keyLine("s", "ship a cleared live release; asks for SHIP"),
		keyLine("v  V", "verify the record; V verifies the whole ledger"),
		keyLine("w", "write the record to docket-record.json"),
		keyLine("i", "import records into the ledger"),
		keyLine("n  o  d", "new connection, open a profile, demo"),
		"",
		styleMuted.Render("LOOK"),
		keyLine("t  T", "next theme, theme picker with live preview"),
		keyLine("/", "filter experiments as you type"),
		keyLine("esc", "clear the filter, or leave a screen"),
		"",
		keyLine(":", "type a command instead (list on the right)"),
		keyLine("?  q", "this sheet, quit"),
	}
	cmds := []string{styleMuted.Render("press : first. Every key on the left is also a command."), ""}
	for _, row := range helpRows {
		cmds = append(cmds, styleAccent.Render(fitPad(row.command, helpColumn))+styleInk.Render(row.description))
	}
	cmds = append(cmds, "", styleMuted.Render("A check never writes flags."), styleMuted.Render("A ship needs a cleared release and a typed SHIP."), styleMuted.Render("Tokens live in the process, never in the profile file."))

	avail := h - 2
	total := max(len(keys), len(cmds))
	h = min(h, total+2) // a reference sheet is as tall as its content
	if w < 100 {
		all := append(append([]string{}, keys...), "")
		all = append(all, cmds...)
		total = len(all)
		if m.scrollInfo != nil {
			m.scrollInfo.avail, m.scrollInfo.total = avail, total
		}
		off := clamp(m.scroll, 0, max(0, total-avail))
		return card{title: "keys and commands", right: scrollHint(total, avail)}.render(w, h, all[off:min(total, off+avail)])
	}
	if m.scrollInfo != nil {
		m.scrollInfo.avail, m.scrollInfo.total = avail, total
	}
	off := clamp(m.scroll, 0, max(0, total-avail))
	slice := func(lines []string) []string {
		if off >= len(lines) {
			return nil
		}
		return lines[off:min(len(lines), off+avail)]
	}
	lw := w * 45 / 100
	return hjoin(1,
		card{title: "keys", right: scrollHint(total, avail)}.render(lw, h, slice(keys)),
		card{title: "commands"}.render(w-lw-1, h, slice(cmds)),
	)
}

func scrollHint(total, avail int) string {
	if total > avail {
		return "↑↓ scroll"
	}
	return ""
}

// ---- picker ------------------------------------------------------------------------------------------

func (m Model) pickerCard(x, y, w, h int, items []pickerItem) []string {
	title := "profiles"
	switch m.pickerKind {
	case "cases":
		title = "cases"
	case "commands":
		title = "commands"
	case "themes":
		title = "themes"
	}
	inner := w - 4
	perItem := 1
	for _, item := range items {
		if item.Detail != "" {
			perItem = 2
			break
		}
	}
	idx := clamp(m.pickerIndex, 0, max(0, len(items)-1))
	rows := max(1, (h-2)/perItem)
	start, end := window(len(items), idx, rows)
	var lines []string
	hl := map[int]lipgloss.Color{}
	for i := start; i < end; i++ {
		item := items[i]
		row := len(lines)
		marker := " "
		style := styleInk
		if i == idx {
			marker = styleAccent.Render("▌")
			style = styleBold
		}
		text := sanitize(item.Label, 60)
		label := marker + " " + style.Render(text)
		if item.Swatch != "" {
			label += strings.Repeat(" ", max(1, swatchColumn-lipgloss.Width(text))) + item.Swatch
		}
		lines = append(lines, fitLine(label, inner))
		if item.Detail != "" {
			lines = append(lines, "  "+styleMuted.Render(fitLine(sanitize(item.Detail, 100), inner-2)))
		}
		span := len(lines) - row
		switch {
		case i == idx:
			for r := row; r < row+span; r++ {
				hl[r] = selectedBg()
			}
		case m.hovered(x+1, y+1+row, w-2, span):
			for r := row; r < row+span; r++ {
				hl[r] = hoverBg()
			}
		}
		m.hits.add(x+1, y+1+row, w-2, span, "pick", i)
	}
	if len(items) == 0 {
		lines = append(lines, styleMuted.Render("no items"))
	}
	right := ""
	if len(items) > 0 {
		right = fmt.Sprintf("%d/%d", idx+1, len(items))
	}
	return card{title: title, right: right, focused: true, hl: hl}.render(w, h, lines)
}

func (m Model) pickerBody(w, h, oy int) []string {
	items := m.pickerItems()
	if m.pickerKind == "themes" && w >= 110 {
		lw := 44
		list := m.pickerCard(0, oy, lw, h, items)
		mark := len(m.hits.list)
		// The room behind the list is drawn in the theme under the cursor, so a choice is seen,
		// not imagined. It is a preview: nothing in it is clickable.
		preview := m.releaseBody(w-lw-1, h, lw+1, oy)
		m.hits.list = m.hits.list[:mark]
		return hjoin(1, list, preview)
	}
	if w >= 100 {
		lw := min(64, w*45/100)
		keys := []string{
			styleAccent.Render("↑ ↓") + styleMuted.Render("  move"),
			styleAccent.Render("enter") + styleMuted.Render("  choose"),
			styleAccent.Render("esc") + styleMuted.Render("  close"),
			styleAccent.Render("click") + styleMuted.Render("  choose a row"),
		}
		side := card{title: "keys"}.render(w-lw-1, h, keys)
		return hjoin(1, m.pickerCard(0, oy, lw, h, items), side)
	}
	return m.pickerCard(0, oy, w, h, items)
}

// keyMsgFor turns a key-bar name into the message the keyboard would have sent.
func keyMsgFor(name string) tea.KeyMsg {
	switch name {
	case "esc":
		return tea.KeyMsg{Type: tea.KeyEsc}
	case "enter":
		return tea.KeyMsg{Type: tea.KeyEnter}
	case "tab":
		return tea.KeyMsg{Type: tea.KeyTab}
	}
	return tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune(name)}
}
