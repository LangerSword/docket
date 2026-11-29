package main

// The release workspace: every panel is a card on one canvas, laid out by arithmetic so the same
// numbers place the mouse's hit rectangles. Wide terminals get three columns, medium two, narrow
// one with the audit swapped in beside the detail.

import (
	"fmt"
	"math"
	"sort"
	"strings"

	"github.com/charmbracelet/lipgloss"
)

type roomStats struct {
	cases, good, bad, waiting int
	pass, warn, fail          int
	shoppers                  int
}

func (m Model) roomStats() roomStats {
	var s roomStats
	for i := range m.docket.Cases {
		c := &m.docket.Cases[i]
		s.cases++
		switch stateTone(c.State) {
		case "good":
			s.good++
		case "bad":
			s.bad++
		default:
			s.waiting++
		}
		for _, check := range c.Checks {
			switch stateTone(check.Status) {
			case "good":
				s.pass++
			case "bad":
				s.fail++
			default:
				s.warn++
			}
		}
		s.shoppers += c.shoppers()
	}
	return s
}

func checkGlyph(status string) string {
	switch stateTone(status) {
	case "good":
		return styleGreen.Render("✓")
	case "bad":
		return styleRed.Render("✗")
	}
	return styleRedLt.Render("!")
}

// auditRow is one check across every experiment: its name, and its result in each case.
type auditRow struct {
	name  string
	cells []Check // one per case, in case order; Status is "" where the check did not run
	worst int     // 0 failing somewhere, 1 warning, 2 passing everywhere
}

func severityOf(status string) int {
	switch stateTone(status) {
	case "bad":
		return 0
	case "good":
		return 2
	}
	return 1
}

// auditRows lays the checks of every experiment out as a matrix, worst row first, so the top of
// the list is what needs attention anywhere in the release.
func auditRows(cases []Case) []auditRow {
	var rows []auditRow
	index := map[string]int{}
	for ci := range cases {
		for _, check := range cases[ci].Checks {
			i, ok := index[check.Name]
			if !ok {
				i = len(rows)
				index[check.Name] = i
				rows = append(rows, auditRow{name: check.Name, cells: make([]Check, len(cases)), worst: 2})
			}
			rows[i].cells[ci] = check
			if sv := severityOf(check.Status); sv < rows[i].worst {
				rows[i].worst = sv
			}
		}
	}
	sort.SliceStable(rows, func(i, j int) bool { return rows[i].worst < rows[j].worst })
	return rows
}

func chanceText(v *float64) string {
	if v == nil {
		return "n/a"
	}
	return fmt.Sprintf("%.1f%%", *v*100)
}

// ---- KPI strip ------------------------------------------------------------------------------

type tile struct {
	label, value, sub, act string
	arg                    int
	selected               bool
}

func (m Model) tiles(s roomStats) []tile {
	state := m.docket.State
	if state == "" {
		state = "not_ready"
	}
	verdict := stateStamp(state) + styleMuted.Render(fmt.Sprintf("  exit %d", m.docket.ExitCode))
	if m.busy {
		verdict = styleAccent.Render(m.spinner.View() + " checking")
	}
	firstBad := 0
	for i, c := range m.visibleCases() {
		if stateTone(c.State) == "bad" {
			firstBad = i
			break
		}
	}
	auditValue := fmt.Sprintf("%d/%d", s.pass, s.pass+s.warn+s.fail)
	auditStyle := styleGreen
	if s.fail > 0 {
		auditStyle = styleRed
	} else if s.warn > 0 {
		auditStyle = styleRedLt
	}
	record, recordSub := styleMuted.Render("none yet"), "check, then ship"
	if m.record != nil {
		record = styleGreen.Render("✓ signed")
		recordSub = "key " + sanitize(m.record.Signature.KeyID, 24)
	}
	return []tile{
		{"verdict", verdict, fmt.Sprintf("%d of %d cleared · %d blocking", s.good, s.cases, s.bad), "case", firstBad, false},
		{"experiments", styleBold.Render(fmt.Sprintf("%d", s.cases)), fmt.Sprintf("%d win · %d blocked · %d wait", s.good, s.bad, s.waiting), "case", 0, false},
		{"audit", auditStyle.Bold(true).Render(auditValue) + styleMuted.Render(" checks pass"), fmt.Sprintf("%d failing · %d warnings", s.fail, s.warn), "pane", 1, false},
		{"shoppers", styleBold.Render(num(s.shoppers)), "across every arm", "", 0, false},
		{"record", record, recordSub, "key:v", 0, false},
	}
}

func (m Model) kpiTiles(x, y, w int) []string {
	all := m.tiles(m.roomStats())
	n := 5
	switch {
	case w < 74:
		n = 3
	case w < 104:
		n = 4
	}
	if n == 4 { // drop shoppers first, it is context rather than a decision
		all = []tile{all[0], all[1], all[2], all[4]}
	} else {
		all = all[:n]
	}
	return m.tileRow(x, y, w, all)
}

// tileRow draws tiles of equal width side by side, four rows tall, and registers their clicks.
func (m Model) tileRow(x, y, w int, all []tile) []string {
	n := len(all)
	gap := 1
	tw := (w - gap*(n-1)) / n
	var cols [][]string
	cx := x
	for i, t := range all {
		width := tw
		if i == n-1 {
			width = w - (tw+gap)*(n-1)
		}
		bg := map[int]lipgloss.Color{}
		if m.hovered(cx, y, width, 4) && t.act != "" {
			bg[0], bg[1] = hoverBg(), hoverBg()
		}
		cols = append(cols, card{title: t.label, hl: bg, focused: t.selected}.render(width, 4, []string{t.value, styleMuted.Render(t.sub)}))
		if t.act != "" {
			m.hits.add(cx, y, width, 4, t.act, t.arg)
		}
		cx += width + gap
	}
	return hjoin(gap, cols...)
}

// kpiLine is the same facts on one row, for windows too short for tiles.
func (m Model) kpiLine(w int) string {
	s := m.roomStats()
	state := m.docket.State
	if state == "" {
		state = "not_ready"
	}
	parts := []string{
		stateStamp(state) + styleBarMuted.Render(fmt.Sprintf(" exit %d", m.docket.ExitCode)),
		styleBarMuted.Render(fmt.Sprintf("%d of %d cleared", s.good, s.cases)),
		styleBarMuted.Render(fmt.Sprintf("%d/%d checks", s.pass, s.pass+s.warn+s.fail)),
	}
	if m.record != nil {
		parts = append(parts, styleBarBrand.Render("✓ signed"))
	}
	return " " + fitLine(strings.Join(parts, styleBarDim.Render("  ·  ")), max(1, w-2))
}

// ---- left column ----------------------------------------------------------------------------

func (m Model) expCard(x, y, w, h int, cases []Case, sel int) []string {
	var lines []string
	hl := map[int]lipgloss.Color{}
	extra := 0
	if strings.TrimSpace(m.filter) != "" {
		lines = append(lines, styleAccent.Render("/ "+sanitize(m.filter, 30))+styleMuted.Render("  esc clears"))
		extra = 1
	}
	if len(cases) == 0 {
		msg := "No experiments in this release."
		if extra == 1 {
			msg = "No experiment matches the filter."
		}
		lines = append(lines, styleMuted.Render(msg))
	}
	// Three lines a case (title, verdict, the case's own interval), and a gap when there is room.
	per := 3
	gap := 0
	if len(cases)*4 <= h-2-extra {
		gap = 1
	}
	rows := max(1, (h-2-extra+gap)/(per+gap))
	a := forestAxis(cases)
	start, end := window(len(cases), sel, rows)
	for i := start; i < end; i++ {
		c := &cases[i]
		row := len(lines)
		marker := " "
		if i == sel {
			marker = styleAccent.Render("▌")
		}
		_, inf, _ := c.leader()
		title := marker + " " + stateStyle(c.State).Render("●") + " " + styleBold.Render(fmt.Sprintf("%d", c.ID)) + "  " + sanitize(c.Label, 60)
		sub := "    " + stateStyle(c.State).Render(stateLabel(c.State)) + styleMuted.Render("  "+pct(inf.Lift)+"  ·  "+c.ChecksSummary())
		lines = append(lines, title, sub, "  "+forestBar(c, a, max(6, w-4-4)))
		switch {
		case i == sel:
			hl[row], hl[row+1], hl[row+2] = selectedBg(), selectedBg(), selectedBg()
		case m.hovered(x+1, y+1+row, w-2, per):
			hl[row], hl[row+1], hl[row+2] = hoverBg(), hoverBg(), hoverBg()
		}
		m.hits.add(x+1, y+1+row, w-2, per, "case", i)
		if gap == 1 && i < end-1 {
			lines = append(lines, "")
		}
	}
	right := fmt.Sprintf("%d", len(cases))
	if len(cases) > 0 {
		right = fmt.Sprintf("%d/%d", sel+1, len(cases))
	}
	return card{title: "experiments", right: right, focused: m.pane == 0, hl: hl}.render(w, h, lines)
}

func (m Model) releaseCard(w, h int) []string {
	inner := w - 4
	state := m.docket.State
	if state == "" {
		state = "not_ready"
	}
	lines := []string{styleBold.Render(sanitize(m.docket.Release, 60)), stateStamp(state) + styleMuted.Render(fmt.Sprintf("  exit %d", m.docket.ExitCode)), ""}
	blocking := 0
	for i := range m.docket.Cases {
		c := &m.docket.Cases[i]
		if stateTone(c.State) != "bad" {
			continue
		}
		if blocking == 0 {
			lines = append(lines, styleMuted.Render("BLOCKED BY"))
		}
		blocking++
		lines = append(lines, styleBold.Render(fitLine(fmt.Sprintf("%d  %s", c.ID, sanitize(c.Label, 40)), inner)))
		if c.Verdict != nil {
			if reasons := c.Verdict.reasons(); len(reasons) > 0 {
				for _, line := range wrapText(sanitize(reasons[len(reasons)-1], 300), inner-2) {
					lines = append(lines, styleRed.Render("  "+line))
				}
			}
		}
	}
	if blocking == 0 && m.docket.State != "" {
		lines = append(lines, styleGreen.Render("Nothing blocks this release."))
	}
	mode := "demo · read only"
	if m.live {
		mode = "live · " + endpoint(m.apiBase)
	}
	lines = append(lines, "",
		styleMuted.Render("MODE     ")+fitLine(mode, inner-9),
		styleMuted.Render("RECORDS  ")+fmt.Sprintf("%d in the shared ledger", len(m.history)),
		styleMuted.Render("THEME    ")+m.theme)
	if !m.lastCheck.IsZero() {
		lines = append(lines, styleMuted.Render("CHECKED  ")+m.lastCheck.Format("15:04:05"))
	}
	return card{title: "release"}.render(w, h, lines)
}

func (m Model) leftColumn(x, y, w, h int, cases []Case, sel int) []string {
	eh := min(4*len(cases)+2, h*60/100)
	eh = max(eh, 7)
	if h-eh < 9 {
		return m.expCard(x, y, w, h, cases, sel)
	}
	return append(m.expCard(x, y, w, eh, cases, sel), m.releaseCard(w, h-eh)...)
}

// ---- centre: forest plot and detail -----------------------------------------------------------

type axis struct{ lo, hi float64 }

func finite(v float64) bool { return !math.IsNaN(v) && !math.IsInf(v, 0) && math.Abs(v) < 1e6 }

func forestAxis(cases []Case) axis {
	lo, hi := 0.0, 0.0
	for i := range cases {
		_, inf, ok := cases[i].leader()
		if !ok || inf.CILow == nil || inf.CIHigh == nil || inf.Lift == nil {
			continue
		}
		for _, v := range []float64{*inf.CILow, *inf.CIHigh, *inf.Lift} {
			if finite(v) {
				lo, hi = math.Min(lo, v), math.Max(hi, v)
			}
		}
	}
	pad := (hi - lo) * 0.05
	if pad <= 0 {
		pad = 0.05
	}
	return axis{lo - pad, hi + pad}
}

func (a axis) cell(v float64, width int) int {
	return clamp(int(math.Round((v-a.lo)/(a.hi-a.lo)*float64(width-1))), 0, width-1)
}

// forestBar draws one interval on the shared axis: ┆ no effect, █ the 95% interval, ◆ the lift.
func forestBar(c *Case, a axis, width int) string {
	width = max(6, width)
	_, inf, ok := c.leader()
	valid := ok && inf.CILow != nil && inf.CIHigh != nil && inf.Lift != nil &&
		finite(*inf.CILow) && finite(*inf.CIHigh) && finite(*inf.Lift)
	zero := a.cell(0, width)
	lo, hi, point := -1, -1, -1
	if valid {
		lo, hi, point = a.cell(*inf.CILow, width), a.cell(*inf.CIHigh, width), a.cell(*inf.Lift, width)
	}
	tone := stateStyle(c.State)
	var b strings.Builder
	for i := 0; i < width; i++ {
		switch {
		case valid && i == point:
			b.WriteString(lipgloss.NewStyle().Foreground(colInk).Bold(true).Render("◆"))
		case i == zero:
			b.WriteString(styleMuted.Render("┆"))
		case valid && i >= lo && i <= hi:
			b.WriteString(tone.Render("█"))
		default:
			b.WriteString(styleDim.Render("─"))
		}
	}
	return b.String()
}

// axisLabels prints the ends and the zero of the axis under a bar that starts `offset` cells in.
func axisLabels(a axis, width, offset int) string {
	cells := []rune(strings.Repeat(" ", width))
	free := func(at, n int) bool {
		if at < 0 || at+n > width {
			return false
		}
		for i := max(0, at-1); i < min(width, at+n+1); i++ {
			if cells[i] != ' ' {
				return false
			}
		}
		return true
	}
	put := func(at int, text string) {
		runes := []rune(text)
		if free(at, len(runes)) {
			copy(cells[at:], runes)
		}
	}
	// The zero is the label that matters; the ends only give the scale and give way to it.
	zero := a.cell(0, width)
	put(zero, "0")
	right := pct(&a.hi)
	put(width-len([]rune(right)), right)
	put(0, pct(&a.lo))
	return strings.Repeat(" ", offset) + styleMuted.Render(string(cells))
}

func (m Model) forestCard(x, y, w, h int, cases []Case, sel int) []string {
	inner := w - 4
	a := forestAxis(cases)
	var lines []string
	hl := map[int]lipgloss.Color{}
	if len(cases) == 0 {
		return card{title: "lift · 95% interval", focused: m.pane == 0}.render(w, h, []string{styleMuted.Render("Nothing to plot.")})
	}
	paint := func(row, rows, i int) {
		switch {
		case i == sel:
			for r := row; r < row+rows; r++ {
				hl[r] = selectedBg()
			}
		case m.hovered(x+1, y+1+row, w-2, rows):
			for r := row; r < row+rows; r++ {
				hl[r] = hoverBg()
			}
		}
		m.hits.add(x+1, y+1+row, w-2, rows, "case", i)
	}
	avail := h - 2 - 2 // axis labels and legend
	n := len(cases)
	thick := 1
	for t := 3; t >= 2 && h >= 13; t-- { // thick bars only when the plot has a tall card to spend
		if avail >= n*(1+t)+(n-1) {
			thick = t
			break
		}
	}
	switch {
	case avail >= 3*n-1: // label row, bar rows, a gap between cases
		for i := range cases {
			c := &cases[i]
			_, inf, _ := c.leader()
			marker := " "
			if i == sel {
				marker = styleAccent.Render("▌")
			}
			left := marker + " " + styleBold.Render(fmt.Sprintf("%d", c.ID)) + "  " + sanitize(c.Label, 60)
			right := stateStyle(c.State).Render(stateLabel(c.State)) + "  " + styleBold.Render(pct(inf.Lift))
			if inner >= 66 && inf.CILow != nil && inf.CIHigh != nil {
				right += styleMuted.Render("   " + pct(inf.CILow) + " … " + pct(inf.CIHigh))
			}
			row := len(lines)
			lines = append(lines, spread(left, right, inner))
			for t := 0; t < thick; t++ {
				lines = append(lines, forestBar(c, a, inner))
			}
			paint(row, 1+thick, i)
			if i < n-1 {
				lines = append(lines, "")
			}
		}
	default: // one row per case
		lw := clamp(inner/3, 12, 28)
		bw := max(6, inner-lw-1-9)
		start, end := window(n, sel, max(1, avail))
		for i := start; i < end; i++ {
			c := &cases[i]
			_, inf, _ := c.leader()
			marker := " "
			if i == sel {
				marker = styleAccent.Render("▌")
			}
			label := fitPad(marker+" "+styleBold.Render(fmt.Sprintf("%d", c.ID))+" "+sanitize(c.Label, 40), lw)
			row := len(lines)
			lines = append(lines, label+" "+forestBar(c, a, bw)+" "+stateStyle(c.State).Render(fmt.Sprintf("%8s", pct(inf.Lift))))
			paint(row, 1, i)
		}
	}
	for len(lines) < h-2-2 {
		lines = append(lines, "")
	}
	lines = lines[:h-2-2]
	offset, width := 0, inner
	if avail < 3*n-1 {
		offset = clamp(inner/3, 12, 28) + 1
		width = max(6, inner-offset+0-9)
	}
	lines = append(lines, axisLabels(a, width, offset))
	lines = append(lines, styleMuted.Render("┆ no effect   ")+tone("█")+styleMuted.Render(" 95% interval   ")+lipgloss.NewStyle().Foreground(colInk).Bold(true).Render("◆")+styleMuted.Render(" lift"))
	return card{title: "lift · 95% interval", right: "shared axis", focused: m.pane == 0, hl: hl}.render(w, h, lines)
}

func tone(s string) string { return styleGreen.Render(s) }

func armNames(arms map[string]Arm, leader string) []string {
	names := make([]string, 0, len(arms))
	for name := range arms {
		names = append(names, name)
	}
	sort.Strings(names)
	rank := func(name string) int {
		switch name {
		case "control":
			return 0
		case leader:
			return 1
		}
		return 2
	}
	sort.SliceStable(names, func(i, j int) bool { return rank(names[i]) < rank(names[j]) })
	return names
}

func (m Model) detailLines(inner int, c *Case) []string {
	leader, inf, _ := c.leader()
	toneStyle := stateStyle(c.State)
	head := stateStamp(c.State)
	if leader != "" {
		head += styleMuted.Render("  leading arm  ") + styleBold.Render(sanitize(leader, 30))
	}
	lines := []string{head, ""}

	srm := "n/a"
	if c.Verdict != nil && c.Verdict.SRMP != nil {
		srm = fmt.Sprintf("%.2f", *c.Verdict.SRMP)
	}
	cells := []struct{ label, value string }{
		{"LIFT", toneStyle.Render(pct(inf.Lift))},
		{"WIN CHANCE", styleBold.Render(chanceText(inf.ChanceToWin))},
		{"SHOPPERS", styleBold.Render(num(c.shoppers()))},
		{"SRM p", styleBold.Render(srm)},
	}
	if inner < 46 {
		cells = cells[:2]
	}
	cw := inner / len(cells)
	var labelRow, valueRow strings.Builder
	for _, cell := range cells {
		labelRow.WriteString(fitPad(styleMuted.Render(cell.label), cw))
		valueRow.WriteString(fitPad(cell.value, cw))
	}
	lines = append(lines, labelRow.String(), valueRow.String())
	if inf.CILow != nil && inf.CIHigh != nil {
		lines = append(lines, styleMuted.Render("95% interval  ")+pct(inf.CILow)+styleMuted.Render(" … ")+pct(inf.CIHigh))
	}

	if c.Verdict != nil && len(c.Verdict.Arms) > 0 {
		names := armNames(c.Verdict.Arms, leader)

		// Where the shoppers went. A lopsided split is what the SRM check is about.
		total := 0
		for _, arm := range c.Verdict.Arms {
			total += arm.N
		}
		if total > 0 && len(names) > 1 {
			palette := []lipgloss.Style{styleMuted, toneStyle, styleAccent, styleRedLt}
			var bar, legend strings.Builder
			used := 0
			for i, name := range names {
				arm := c.Verdict.Arms[name]
				cells := max(1, int(math.Round(float64(arm.N)/float64(total)*float64(inner))))
				if i == len(names)-1 {
					cells = max(1, inner-used)
				}
				used += cells
				bar.WriteString(palette[i%len(palette)].Render(strings.Repeat("█", cells)))
				legend.WriteString(palette[i%len(palette)].Render("█ ") + styleMuted.Render(fmt.Sprintf("%s %s (%.1f%%)   ", sanitize(name, 16), num(arm.N), float64(arm.N)/float64(total)*100)))
			}
			lines = append(lines, "", styleMuted.Render("TRAFFIC SPLIT"), bar.String(), legend.String())
		}

		lines = append(lines, "", styleMuted.Render("CONVERSION BY ARM"))
		maxMean := 0.0
		for _, arm := range c.Verdict.Arms {
			maxMean = math.Max(maxMean, arm.Mean)
		}
		nameW, numW := 9, 28
		barW := clamp(inner-nameW-numW-2, 6, 48)
		for _, name := range names {
			arm := c.Verdict.Arms[name]
			filled := 0
			if maxMean > 0 {
				filled = clamp(int(math.Round(arm.Mean/maxMean*float64(barW))), 0, barW)
			}
			style := styleMuted
			if name == leader {
				style = toneStyle
			}
			bar := style.Render(strings.Repeat("█", filled)) + styleDim.Render(strings.Repeat("─", barW-filled))
			lines = append(lines, fitPad(sanitize(name, nameW-1), nameW)+bar+styleBold.Render(fmt.Sprintf(" %6.2f%%", arm.Mean*100))+styleMuted.Render(fmt.Sprintf("  %s / %s", num(int(math.Round(arm.Total))), num(arm.N))))
		}
		if control, ok := c.Verdict.Arms["control"]; ok && leader != "" && leader != "control" && control.N > 0 {
			lead := c.Verdict.Arms[leader]
			delta := (lead.Mean - control.Mean) * 1000
			style := styleGreen
			if delta < 0 {
				style = styleRed
			}
			lines = append(lines, styleMuted.Render("per 1,000 shoppers  ")+fmt.Sprintf("%.0f", control.Mean*1000)+styleMuted.Render(" → ")+fmt.Sprintf("%.0f", lead.Mean*1000)+"   "+style.Render(fmt.Sprintf("%+.0f conversions", delta)))
		}
	}

	if c.Verdict != nil {
		if reasons := c.Verdict.reasons(); len(reasons) > 0 {
			lines = append(lines, "", styleMuted.Render("WHY"))
			for _, reason := range reasons {
				style := styleInk
				if strings.Contains(reason, "guardrail") {
					style = styleRed
				}
				for i, line := range wrapText(sanitize(reason, 400), inner-2) {
					prefix := "  "
					if i == 0 {
						prefix = "• "
					}
					lines = append(lines, style.Render(prefix+line))
				}
			}
		}
	}

	lines = append(lines, "", styleMuted.Render("NEXT"))
	var next string
	switch stateTone(c.State) {
	case "good":
		next = "This experiment is clear."
		if m.docket.State == "cleared" && m.live {
			next = "The release is cleared. Press s to ship."
		} else if !m.live {
			next = "This experiment is clear. The demo is read only; press n to connect a live target."
		}
	case "bad":
		next = "Blocked. Fix what the reasons name, then press c to check again."
	default:
		next = "Not enough evidence yet."
		if c.Verdict != nil && c.Verdict.MoreTraffic != nil {
			next = fmt.Sprintf("Not enough evidence yet. About %s more shoppers are needed.", num(*c.Verdict.MoreTraffic))
		}
	}
	for _, line := range wrapText(next, inner) {
		lines = append(lines, styleBold.Render(line))
	}
	if c.Verdict != nil && c.Verdict.AsOf != "" {
		lines = append(lines, "", styleMuted.Render("results as of "+shortTime(c.Verdict.AsOf)))
	}
	if m.err != "" {
		lines = append(lines, "", styleRed.Render(fitLine(m.err, inner)))
	}
	return lines
}

func (m Model) detailCard(x, y, w, h int, c *Case) []string {
	if c == nil {
		return card{title: "case"}.render(w, h, []string{styleBold.Render("No experiment selected.")})
	}
	lines := m.detailLines(w-4, c)
	right := ""
	if len(lines) > h-2 {
		right = "pgup/pgdn"
	}
	lines = m.scrolled(lines, h-2)
	m.hits.add(x+1, y+1, w-2, h-2, "scroll", 0)
	return card{title: fmt.Sprintf("case %d · %s", c.ID, sanitize(c.Label, 40)), right: right}.render(w, h, lines)
}

// ---- audit and record ---------------------------------------------------------------------------

func (m Model) checksCard(x, y, w, h int, cases []Case, sel int) []string {
	inner := w - 4
	rows := auditRows(cases)
	if len(cases) == 0 || len(rows) == 0 {
		return card{title: "audit", focused: m.pane == 1}.render(w, h, []string{styleMuted.Render("No checks to show.")})
	}
	pick := clamp(m.checkIndex, 0, len(rows)-1)

	// Columns: one per experiment, as many as fit, always including the selected one.
	colW := 4
	nameW := max(10, inner-3-2)
	maxCols := clamp((inner-14)/colW, 1, len(cases))
	nameW = max(8, inner-3-maxCols*colW)
	c0 := clamp(sel-maxCols/2, 0, len(cases)-maxCols)
	cols := make([]int, 0, maxCols)
	for i := c0; i < c0+maxCols; i++ {
		cols = append(cols, i)
	}

	// The header names the columns; clicking one selects that experiment.
	var head strings.Builder
	head.WriteString(fitPad(styleMuted.Render("   check"), nameW+3))
	for i, ci := range cols {
		label := fmt.Sprintf("%d", cases[ci].ID)
		cell := fitPad(label, colW-1) + " "
		if ci == sel {
			head.WriteString(styleAccent.Render(cell))
		} else {
			head.WriteString(styleMuted.Render(cell))
		}
		m.hits.add(x+2+nameW+3+i*colW, y+1, colW, 1, "case", ci)
	}
	lines := []string{head.String()}

	type block struct{ start, count int }
	blocks := make([]block, len(rows))
	pass, fail := 0, 0
	for i, row := range rows {
		blocks[i].start = len(lines)
		marker := " "
		if i == pick {
			marker = styleAccent.Render("▌")
		}
		var b strings.Builder
		b.WriteString(fitPad(marker+" "+sanitize(row.name, 40), nameW+3))
		for _, ci := range cols {
			cell := row.cells[ci]
			glyph := styleMuted.Render("·")
			if cell.Status != "" {
				glyph = checkGlyph(cell.Status)
			}
			b.WriteString(fitPad(" "+glyph, colW))
		}
		lines = append(lines, b.String())
		if i == pick {
			for _, line := range m.auditDetail(row, sel, inner) {
				lines = append(lines, line)
			}
		}
		blocks[i].count = len(lines) - blocks[i].start
		if row.worst == 0 {
			fail++
		} else if row.worst == 2 {
			pass++
		}
	}

	avail := h - 2
	offset := 0
	if len(lines) > avail {
		offset = clamp(blocks[pick].start-2, 0, len(lines)-avail)
	}
	if offset > 0 { // keep the header while the rows scroll under it
		lines[offset] = head.String()
	}
	view := lines[offset:min(len(lines), offset+avail)]
	hl := map[int]lipgloss.Color{}
	for i, b := range blocks {
		top, bottom := max(b.start, offset+boolInt(offset > 0)), min(b.start+b.count, offset+avail)
		if bottom <= top {
			continue
		}
		bg := lipgloss.Color("")
		switch {
		case i == pick:
			bg = selectedBg()
		case m.hovered(x+1, y+1+top-offset, w-2, bottom-top):
			bg = hoverBg()
		}
		for r := top; r < bottom; r++ {
			if bg != "" {
				hl[r-offset] = bg
			}
		}
		m.hits.add(x+1, y+1+top-offset, w-2, bottom-top, "check", i)
	}
	right := fmt.Sprintf("%d ✓", pass)
	if fail > 0 {
		right = fmt.Sprintf("%d ✗  %d ✓", fail, pass)
	}
	return card{title: "audit", right: right, focused: m.pane == 1, hl: hl}.render(w, h, view)
}

func boolInt(b bool) int {
	if b {
		return 1
	}
	return 0
}

// auditDetail is what the selected check says for the selected experiment.
func (m Model) auditDetail(row auditRow, caseIndex, inner int) []string {
	var out []string
	cell := Check{}
	if caseIndex >= 0 && caseIndex < len(row.cells) {
		cell = row.cells[caseIndex]
	}
	if cell.Status == "" {
		return []string{"    " + styleMuted.Render("not run for this experiment")}
	}
	for _, line := range wrapText(sanitize(cell.Detail, 300), inner-4) {
		out = append(out, "    "+styleMuted.Render(line))
	}
	if strings.TrimSpace(cell.Fix) != "" {
		for j, line := range wrapText(sanitize(cell.Fix, 300), inner-9) {
			prefix := "        "
			if j == 0 {
				prefix = "    " + styleAccent.Render("fix") + " "
			}
			out = append(out, prefix+line)
		}
	}
	return out
}

func (m Model) checksHeight(inner int, cases []Case, sel int) int {
	rows := auditRows(cases)
	if len(rows) == 0 {
		return 4
	}
	pick := clamp(m.checkIndex, 0, len(rows)-1)
	return 2 + 1 + len(rows) + len(m.auditDetail(rows[pick], sel, inner))
}

func (m Model) recordCard(x, y, w, h int) []string {
	var lines []string
	if m.record == nil {
		lines = []string{styleMuted.Render("none yet"), styleMuted.Render("a ship writes a signed record")}
	} else {
		lines = []string{
			styleGreen.Render("✓ signed") + styleMuted.Render("  "+sanitize(m.record.Signature.Alg, 20)),
			styleMuted.Render("key ") + sanitize(m.record.Signature.KeyID, 32),
			"",
			styleAccent.Render("v") + styleMuted.Render(" verify    ") + styleAccent.Render("w") + styleMuted.Render(" write file"),
		}
		m.hits.add(x+2, y+1+3, 10, 1, "key:v", 0)
		m.hits.add(x+2+13, y+1+3, 12, 1, "key:w", 0)
	}
	return card{title: "record"}.render(w, h, lines)
}

func (m Model) historyCard(x, y, w, h int) []string {
	inner := w - 4
	var lines []string
	if len(m.history) == 0 {
		lines = []string{styleMuted.Render("No records yet."), styleMuted.Render("A ship saves its signed record to the shared ledger.")}
	}
	for i := 0; i < len(m.history) && len(lines) < h-2; i++ {
		e := m.history[i]
		glyph := styleMuted.Render("·")
		switch {
		case !e.Signed:
			glyph = styleMuted.Render("○")
		case e.Verified == "valid":
			glyph = styleGreen.Render("✓")
		case e.Verified == "invalid":
			glyph = styleRed.Render("✗")
		}
		when := shortTime(e.GeneratedAt)
		if len([]rune(when)) >= 16 {
			when = string([]rune(when)[5:16])
		}
		row := styleMuted.Render(when) + " " + glyph + " " + stateStyle(e.State).Render(fitPad(stateLabel(e.State), 8)) + " " + sanitize(e.Release, 40)
		m.hits.add(x+1, y+1+len(lines), w-2, 1, "hist", i)
		lines = append(lines, fitLine(row, inner))
	}
	right := fmt.Sprintf("%d", len(m.history))
	return card{title: "history", right: right}.render(w, h, lines)
}

func (m Model) rightColumn(x, y, w, h int, cases []Case, sel int) []string {
	const recordH = 7
	if h < 17 {
		return m.checksCard(x, y, w, h, cases, sel)
	}
	rest := h - recordH
	ch := min(m.checksHeight(w-4, cases, sel), rest)
	ch = max(ch, min(rest, 8))
	out := m.checksCard(x, y, w, ch, cases, sel)
	out = append(out, m.recordCard(x, y+ch, w, recordH)...)
	if left := h - ch - recordH; left >= 5 {
		out = append(out, m.historyCard(x, y+ch+recordH, w, left)...)
	} else if left > 0 {
		out = out[:0]
		out = append(out, m.checksCard(x, y, w, h-recordH, cases, sel)...)
		out = append(out, m.recordCard(x, y+h-recordH, w, recordH)...)
	}
	return out
}

// ---- assembling the body ---------------------------------------------------------------------------

func (m Model) forestHeight(n, rest int) int {
	need := 5*n + 3
	fh := min(need, rest*50/100)
	fh = max(fh, 8)
	if rest-fh < 8 {
		fh = rest - 8
	}
	return clamp(fh, 4, max(4, rest-3))
}

func (m Model) centerColumn(x, y, w, h int, cases []Case, sel int, cur *Case, split, toggle bool) []string {
	fh := m.forestHeight(len(cases), h)
	forest := m.forestCard(x, y, w, fh, cases, sel)
	ly, lh := y+fh, h-fh
	var lower []string
	switch {
	case lh < 3:
		return forest[:min(len(forest), h)]
	case split:
		cw := 38
		dw := w - cw - 1
		lower = hjoin(1, m.detailCard(x, ly, dw, lh, cur), m.checksCard(x+dw+1, ly, cw, lh, cases, sel))
	case toggle && m.pane == 1:
		lower = m.checksCard(x, ly, w, lh, cases, sel)
	default:
		lower = m.detailCard(x, ly, w, lh, cur)
	}
	return append(forest, lower...)
}

// releaseBody returns the release workspace as exactly h lines of w cells. ox and oy are the
// screen position of its top-left cell, so rectangles registered for the mouse are absolute.
func (m Model) releaseBody(w, h, ox, oy int) []string {
	cases := m.visibleCases()
	sel := clamp(m.index, 0, max(0, len(cases)-1))
	var cur *Case
	if len(cases) > 0 {
		cur = &cases[sel]
	}
	var out []string
	kpiH := 1
	if h >= 22 && w >= 56 {
		kpiH = 4
		out = append(out, m.kpiTiles(ox, oy, w)...)
	} else {
		out = append(out, m.kpiLine(w))
	}
	y, rest := oy+kpiH, h-kpiH
	switch {
	case w >= 150:
		leftW, rightW := 34, 46
		if w < 172 {
			rightW = 40
		}
		centerW := w - leftW - rightW - 2
		out = append(out, hjoin(1,
			m.leftColumn(ox, y, leftW, rest, cases, sel),
			m.centerColumn(ox+leftW+1, y, centerW, rest, cases, sel, cur, false, false),
			m.rightColumn(ox+leftW+centerW+2, y, rightW, rest, cases, sel),
		)...)
	case w >= 110:
		leftW := 32
		centerW := w - leftW - 1
		out = append(out, hjoin(1,
			m.leftColumn(ox, y, leftW, rest, cases, sel),
			m.centerColumn(ox+leftW+1, y, centerW, rest, cases, sel, cur, centerW >= 84, centerW < 84),
		)...)
	default:
		out = append(out, m.centerColumn(ox, y, w, rest, cases, sel, cur, false, true)...)
	}
	return headLines(padLines(out, h), h)
}
