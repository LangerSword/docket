package main

// The ledger and connections tabs. Same rules as the release tab: cards on the canvas, rows you
// can click, and no card stretched over empty space. A small list gets a small card, and what is
// left goes to something worth reading: the signed record itself, or the config a connection runs.

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"strings"

	"github.com/charmbracelet/lipgloss"
)

func (m Model) ledgerCounts() (valid, invalid, unchecked, unsigned int) {
	for _, e := range m.ledger {
		switch {
		case !e.Signed:
			unsigned++
		case e.Verified == "valid":
			valid++
		case e.Verified == "invalid":
			invalid++
		default:
			unchecked++
		}
	}
	return
}

func (m Model) ledgerList(x, y, w, h, sel int) []string {
	var lines []string
	hl := map[int]lipgloss.Color{}
	n := len(m.ledger)
	if n == 0 {
		lines = []string{styleBold.Render("The ledger is empty."), "", styleMuted.Render("A ship saves its signed record here."), styleMuted.Render("Press i to import records from a file."), styleMuted.Render("The CLI and the desktop app share this file.")}
	}
	rows := max(1, (h-2)/2)
	start, end := window(n, sel, rows)
	for i := start; i < end; i++ {
		e := m.ledger[i]
		row := len(lines)
		marker := " "
		if i == sel {
			marker = styleAccent.Render("▌")
		}
		lines = append(lines,
			spread(marker+" "+styleBold.Render(sanitize(e.Release, 40)), stateStyle(e.State).Render(stateLabel(e.State)), w-4),
			"    "+verificationBadge(e)+styleMuted.Render("   "+shortTime(e.GeneratedAt)))
		switch {
		case i == sel:
			hl[row], hl[row+1] = selectedBg(), selectedBg()
		case m.hovered(x+1, y+1+row, w-2, 2):
			hl[row], hl[row+1] = hoverBg(), hoverBg()
		}
		m.hits.add(x+1, y+1+row, w-2, 2, "ledger", i)
	}
	right := fmt.Sprintf("%d", n)
	if n > 0 {
		right = fmt.Sprintf("%d/%d", sel+1, n)
	}
	return card{title: "records", right: right, focused: true, hl: hl}.render(w, h, lines)
}

// ledgerDetailLines builds the selected record's facts and returns where the button row is.
func (m Model) ledgerDetailLines(inner, sel int) (lines []string, buttonRow int) {
	e := m.ledger[sel]
	var rec Record
	shape := json.Unmarshal(e.Raw, &rec) == nil
	lines = []string{
		stateStamp(e.State) + "  " + verificationBadge(e),
		"",
		styleMuted.Render("RELEASE      ") + styleBold.Render(sanitize(e.Release, 60)),
		styleMuted.Render("GENERATED    ") + shortTime(e.GeneratedAt),
		styleMuted.Render("ACTOR        ") + sanitize(e.Actor, 40) + styleMuted.Render("   env ") + sanitize(e.Environment, 40),
		styleMuted.Render("RECORD ID    ") + e.ID,
	}
	if e.Signed {
		lines = append(lines, styleMuted.Render("SIGNED WITH  ")+sanitize(rec.Signature.Alg, 24)+styleMuted.Render("   key ")+sanitize(e.KeyID, 40))
	}
	if e.Message != "" {
		style := styleGreen
		if e.Verified == "invalid" {
			style = styleRed
		}
		lines = append(lines, "")
		for _, line := range wrapText(e.Message, inner) {
			lines = append(lines, style.Render(line))
		}
	}
	lines = append(lines, "", styleMuted.Render(fmt.Sprintf("EXPERIMENTS  %d", e.Experiments)))
	if shape {
		for _, ex := range rec.Experiments {
			var lift *float64
			state := ""
			if ex.Verdict != nil {
				state = ex.Verdict.State
				lift = ex.Verdict.Inference[ex.Verdict.Winner].Lift
			}
			lines = append(lines, spread(styleBold.Render(fmt.Sprintf("%d", ex.ID))+"  "+sanitize(ex.Label, 50),
				stateStyle(state).Render(stateLabel(state))+styleMuted.Render("  "+pct(lift)), inner))
		}
	} else {
		lines = append(lines, styleMuted.Render("Unexpected shape: its experiments cannot be listed. The record is untouched."))
	}
	lines = append(lines, "")
	buttonRow = len(lines)
	lines = append(lines, styleAccent.Render("v")+styleMuted.Render(" verify this      ")+styleAccent.Render("V")+styleMuted.Render(" verify all"))
	return lines, buttonRow
}

// jsonLines pretty-prints a record for reading. Every line is bounded and sanitized: the file is
// not trusted.
func jsonLines(raw []byte) []string {
	var buf bytes.Buffer
	if err := json.Indent(&buf, raw, "", "  "); err != nil {
		return []string{styleMuted.Render("This line is not valid JSON.")}
	}
	var out []string
	for _, line := range strings.Split(buf.String(), "\n") {
		line = sanitize(line, 400)
		trimmed := strings.TrimLeft(line, " ")
		indent := line[:len(line)-len(trimmed)]
		if i := strings.Index(trimmed, `": `); strings.HasPrefix(trimmed, `"`) && i > 0 {
			out = append(out, indent+styleMuted.Render(trimmed[:i+2])+" "+styleInk.Render(trimmed[i+3:]))
		} else {
			out = append(out, indent+styleInk.Render(trimmed))
		}
	}
	return out
}

func (m Model) rawCard(w, h int, title string, lines []string) []string {
	right := ""
	if len(lines) > h-2 {
		right = "pgup/pgdn"
	}
	return card{title: title, right: right}.render(w, h, m.scrolled(lines, h-2))
}

func (m Model) ledgerTiles() []tile {
	valid, invalid, unchecked, unsigned := m.ledgerCounts()
	latest, latestSub := styleMuted.Render("none yet"), "a ship saves its record here"
	if len(m.ledger) > 0 {
		e := m.ledger[0]
		latest = stateStamp(e.State)
		latestSub = sanitize(e.Release, 24) + " · " + shortTime(e.GeneratedAt)
	}
	invalidStyle := styleMuted
	if invalid > 0 {
		invalidStyle = styleRed
	}
	return []tile{
		{"records", styleBold.Render(fmt.Sprintf("%d", len(m.ledger))), fitLine(ledgerPath(), 60), "", 0, false},
		{"verified", styleGreen.Bold(true).Render(fmt.Sprintf("%d", valid)), fmt.Sprintf("%d signed, not checked", unchecked), "key:V", 0, false},
		{"not valid", invalidStyle.Bold(true).Render(fmt.Sprintf("%d", invalid)), fmt.Sprintf("%d unsigned", unsigned), "", 0, false},
		{"latest", latest, latestSub, "", 0, false},
	}
}

// timelineCard shows how decisions went over time: one block per record, oldest on the left, and
// a count per outcome. With a long ledger it is a trend; with a short one it is still the truth.
func (m Model) timelineCard(w, h int) []string {
	inner := w - 4
	n := len(m.ledger)
	if n == 0 {
		return card{title: "decisions"}.render(w, h, []string{styleMuted.Render("Nothing decided yet.")})
	}
	shown := min(n, inner)
	unit := clamp(inner/shown, 1, 4)
	shown = min(shown, inner/unit)
	counts := map[string]int{}
	var order []string
	for i := 0; i < n; i++ {
		state := m.ledger[i].State
		if counts[state] == 0 {
			order = append(order, state)
		}
		counts[state]++
	}
	// m.ledger is newest first; the strip reads oldest to newest, one block per record.
	var strip strings.Builder
	for i := shown - 1; i >= 0; i-- {
		block := strings.Repeat("█", unit)
		if unit > 1 {
			block = strings.Repeat("█", unit-1) + " "
		}
		strip.WriteString(stateStyle(m.ledger[i].State).Render(block))
	}
	oldest, newest := shortTime(m.ledger[shown-1].GeneratedAt), shortTime(m.ledger[0].GeneratedAt)
	lines := []string{strip.String(), spread(styleMuted.Render(fitLine(oldest, inner/2-1)), styleMuted.Render(fitLine(newest, inner/2-1)), inner), ""}
	barW := clamp(inner-22, 6, 40)
	for _, state := range order {
		filled := max(1, counts[state]*barW/n)
		lines = append(lines, fitPad(stateStyle(state).Render(stateLabel(state)), 11)+stateStyle(state).Render(strings.Repeat("█", filled))+styleDim.Render(strings.Repeat("─", barW-filled))+styleBold.Render(fmt.Sprintf(" %d", counts[state])))
	}

	// Who signed, and who acted: an audit question a ledger should answer at a glance.
	breakdown := func(title string, pick func(LedgerEntry) string) {
		seen := map[string]int{}
		var names []string
		for _, e := range m.ledger {
			key := pick(e)
			if key == "" {
				key = "(none)"
			}
			if seen[key] == 0 {
				names = append(names, key)
			}
			seen[key]++
		}
		lines = append(lines, "", styleMuted.Render(title))
		for i, name := range names {
			if i == 4 {
				lines = append(lines, styleMuted.Render(fmt.Sprintf("+%d more", len(names)-4)))
				break
			}
			lines = append(lines, spread(sanitize(name, 40), styleBold.Render(fmt.Sprintf("%d", seen[name])), inner))
		}
	}
	breakdown("SIGNED WITH KEY", func(e LedgerEntry) string { return e.KeyID })
	breakdown("ACTORS", func(e LedgerEntry) string { return e.Actor })
	breakdown("ENVIRONMENTS", func(e LedgerEntry) string { return e.Environment })
	return card{title: "decisions over time", right: fmt.Sprintf("last %d", shown)}.render(w, h, lines)
}

func (m Model) ledgerBody(w, h, ox, oy int) []string {
	n := len(m.ledger)
	sel := clamp(m.ledgerIndex, 0, max(0, n-1))
	var out []string
	top := 0
	if h >= 20 && w >= 64 {
		out = append(out, m.tileRow(ox, oy, w, m.ledgerTiles())...)
		top = 4
	}
	y, rest := oy+top, h-top
	if w >= 96 {
		lw := clamp(w*38/100, 38, 60)
		rw := w - lw - 1
		listH := min(rest, max(8, 2*n+3))
		var left []string
		if rest-listH >= 8 {
			left = append(m.ledgerList(ox, y, lw, listH, sel), m.timelineCard(lw, rest-listH)...)
		} else {
			left = m.ledgerList(ox, y, lw, rest, sel)
		}
		if len(m.ledgerWarn) > 0 && rest >= 14 {
			warn := card{title: "unreadable lines"}.render(lw, 4, []string{styleRedLt.Render(fmt.Sprintf("%d line%s skipped; the file is untouched", len(m.ledgerWarn), pluralS(len(m.ledgerWarn))))})
			left = append(left[:len(left)-4], warn...)
		}
		if n == 0 {
			return append(out, hjoin(1, left, card{title: "record"}.render(rw, rest, []string{styleMuted.Render("Select a record to read it.")}))...)
		}
		lines, buttonRow := m.ledgerDetailLines(rw-4, sel)
		dh := min(len(lines)+2, rest*60/100)
		dh = max(dh, min(rest, 10))
		if rest-dh < 6 {
			dh = rest
		}
		detail := card{title: "record"}.render(rw, dh, lines)
		m.hits.add(ox+lw+1+2, y+1+buttonRow, 13, 1, "key:v", 0)
		m.hits.add(ox+lw+1+2+19, y+1+buttonRow, 12, 1, "key:V", 0)
		if rest-dh >= 6 {
			detail = append(detail, m.rawCard(rw, rest-dh, "signed record · json", jsonLines(m.ledger[sel].Raw))...)
		}
		return append(out, hjoin(1, left, detail)...)
	}
	lh := clamp(rest*45/100, 6, max(6, rest-6))
	list := m.ledgerList(ox, y, w, lh, sel)
	var detail []string
	if n == 0 {
		detail = card{title: "record"}.render(w, rest-lh, []string{styleMuted.Render("Select a record to read it.")})
	} else {
		lines, _ := m.ledgerDetailLines(w-4, sel)
		detail = card{title: "record"}.render(w, rest-lh, m.scrolled(lines, rest-lh-2))
	}
	return headLines(padLines(append(append(out, list...), detail...), h), h)
}

// ---- connections -------------------------------------------------------------------------------------

func (m Model) demoStats() roomStats {
	saved := m.docket
	m.docket = m.demo.Release
	s := m.roomStats()
	m.docket = saved
	return s
}

func (m Model) homeDetailLines(inner int, entry homeEntry) []string {
	paragraph := func(text string, style lipgloss.Style) []string {
		var out []string
		for _, line := range wrapText(text, inner) {
			out = append(out, style.Render(line))
		}
		return out
	}
	var lines []string
	switch entry.Kind {
	case homeDemo:
		s := m.demoStats()
		lines = append(lines, styleBold.Render("The recorded release"))
		lines = append(lines, paragraph("A real blocked docket, read only. Nothing is contacted and nothing can be written.", styleMuted)...)
		lines = append(lines, "", stateStamp(m.demo.Release.State), styleMuted.Render(fmt.Sprintf("%d experiments · %d cleared · %d blocking", s.cases, s.good, s.bad)))
		lines = append(lines, "", styleAccent.Render("enter")+styleMuted.Render(" open it"))
	case homeNew:
		lines = append(lines, styleBold.Render("Connect a live Flagsmith target"), "",
			styleMuted.Render("1  the Docket API and the Flagsmith base URL"),
			styleMuted.Render("2  the environment key and an admin token"),
			styleMuted.Render("3  the release config and a profile name"), "")
		lines = append(lines, paragraph("Tokens and signing keys come from the environment or are typed here. They stay in memory and are never written to the profile.", styleMuted)...)
		lines = append(lines, "", styleAccent.Render("enter")+styleMuted.Render(" start"))
	default:
		profile, ok := m.config.profile(entry.Name)
		if !ok {
			return []string{styleRed.Render("This profile no longer exists.")}
		}
		token := styleRedLt.Render("not set in DOCKET_TOKEN; you will be asked")
		if strings.TrimSpace(os.Getenv("DOCKET_TOKEN")) != "" {
			token = styleGreen.Render("set in DOCKET_TOKEN")
		}
		lines = append(lines, styleBold.Render(sanitize(profile.Name, 40)), "",
			styleMuted.Render("API          ")+fitLine(sanitize(profile.API, 80), inner-13),
			styleMuted.Render("FLAGSMITH    ")+fitLine(sanitize(profile.Base, 80), inner-13),
			styleMuted.Render("ENVIRONMENT  ")+fitLine(sanitize(profile.Environment, 60), inner-13),
			styleMuted.Render("CONFIG       ")+fitLine(sanitize(profile.Config, 80), inner-13),
			styleMuted.Render("TOKEN        ")+token, "",
			styleAccent.Render("enter")+styleMuted.Render(" connect and run a check"))
	}
	lines = append(lines, "", styleMuted.Render(strings.Repeat("─", min(inner, 40))), styleMuted.Render("THIS MACHINE"))
	lines = append(lines,
		styleMuted.Render("theme     ")+m.theme,
		styleMuted.Render("ledger    ")+fitLine(ledgerPath(), inner-10),
		styleMuted.Render("profiles  ")+fitLine(userConfigPath(), inner-10), "")
	lines = append(lines, paragraph("A check never writes flags. A ship needs a cleared release and a typed SHIP.", styleMuted)...)
	return lines
}

// readCapped reads at most limit bytes of a text file for display.
func readCapped(path string, limit int64) (string, error) {
	f, err := os.Open(path)
	if err != nil {
		return "", err
	}
	defer f.Close()
	data, err := io.ReadAll(io.LimitReader(f, limit))
	return string(data), err
}

// previewLines is what the selected connection will run, so the choice is informed.
func (m Model) previewLines(entry homeEntry) (title string, lines []string) {
	switch entry.Kind {
	case homeDemo:
		raw, err := json.Marshal(m.demo.Release)
		if err != nil {
			return "recorded docket", []string{styleMuted.Render("The recorded docket cannot be shown.")}
		}
		return "recorded docket · json", jsonLines(raw)
	}
	path := m.configPath
	title = "release config"
	if entry.Kind == homeProfile {
		if profile, ok := m.config.profile(entry.Name); ok {
			path = profile.Config
		}
	} else {
		title = "example release config"
	}
	text, err := readCapped(path, 64<<10)
	if err != nil {
		if entry.Kind == homeNew {
			text, err, path = exampleConfig, nil, "built-in example"
		} else {
			return title, []string{styleMuted.Render("Cannot read " + sanitize(path, 80) + "."), styleMuted.Render(sanitize(err.Error(), 100))}
		}
	}
	lines = append(lines, styleMuted.Render(sanitize(path, 100)), "")
	for i, line := range strings.Split(strings.TrimRight(text, "\n"), "\n") {
		if i >= 300 {
			lines = append(lines, styleMuted.Render("…"))
			break
		}
		lines = append(lines, styleMuted.Render(fmt.Sprintf("%3d ", i+1))+styleInk.Render(sanitize(strings.ReplaceAll(line, "\t", "  "), 300)))
	}
	return title, lines
}

// connectionTiles turns each connection into a tile: the demo, every saved profile, and "new".
func (m Model) connectionTiles() []tile {
	var tiles []tile
	for i, entry := range m.homeEntries() {
		t := tile{label: entry.Name, act: "home", arg: i}
		switch entry.Kind {
		case homeDemo:
			t.value = stateStamp(m.demo.Release.State)
			t.sub = "recorded · read only"
		case homeNew:
			t.value = styleAccent.Render("+  connect a target")
			t.sub = "API, Flagsmith, release"
		default:
			t.value = styleBold.Render(sanitize(entry.Detail, 40))
			t.sub = "live target"
		}
		t.selected = i == m.homeIndex
		tiles = append(tiles, t)
	}
	return tiles
}

func (m Model) homeBody(w, h, ox, oy int) []string {
	entries := m.homeEntries()
	sel := clamp(m.homeIndex, 0, max(0, len(entries)-1))
	if len(entries) == 0 {
		return padLines(nil, h)
	}
	entry := entries[sel]
	tiles := m.connectionTiles()
	perRow := max(1, min(len(tiles), (w+1)/30))
	var out []string
	top := 0
	if h >= 16 && w >= 64 {
		for start := 0; start < len(tiles) && top+4 <= h/2; start += perRow {
			end := min(len(tiles), start+perRow)
			chunk := tiles[start:end]
			// A short last row keeps the same tile width as the rows above it.
			width := w
			if len(chunk) < perRow {
				width = (w+1)*len(chunk)/perRow - 1
			}
			out = append(out, hjoinPad(m.tileRow(ox, oy+top, max(20, width), chunk), w)...)
			top += 4
		}
	}
	y, rest := oy+top, h-top
	lines := m.homeDetailLines(w, entry)
	if w >= 90 {
		lw := clamp(w*34/100, 36, 52)
		rw := w - lw - 1
		lines = m.homeDetailLines(lw-4, entry)
		title, preview := m.previewLines(entry)
		detail := card{title: "details"}.render(lw, rest, lines)
		return append(out, hjoin(1, detail, m.rawCard(rw, rest, title, preview))...)
	}
	lines = m.homeDetailLines(w-4, entry)
	_ = y
	return headLines(padLines(append(out, card{title: "details"}.render(w, rest, lines)...), h), h)
}

// hjoinPad pads every line of a block on the right to w cells.
func hjoinPad(block []string, w int) []string {
	out := make([]string, len(block))
	for i, line := range block {
		out[i] = line + strings.Repeat(" ", max(0, w-lipgloss.Width(line)))
	}
	return out
}
