package main

import (
	"fmt"
	"regexp"
	"strconv"
	"strings"
	"testing"

	"github.com/charmbracelet/lipgloss"
	"github.com/muesli/termenv"
)

var sgr = regexp.MustCompile(`\x1b\[([0-9;]*)m`)

type cell struct {
	r     rune
	col   int
	bg    string // "#rrggbb", or "" for the terminal's own background
	space bool
}

// cells walks ANSI output the way a terminal does and reports each visible character with the
// background it is drawn on. Only background matters here, so only SGR 0, 49 and 48;2 are tracked.
func cells(line string) []cell {
	var out []cell
	bg := ""
	col := 0
	for len(line) > 0 {
		if loc := sgr.FindStringIndex(line); loc != nil && loc[0] == 0 {
			params := strings.Split(sgr.FindStringSubmatch(line)[1], ";")
			for i := 0; i < len(params); i++ {
				switch params[i] {
				case "", "0", "49":
					bg = ""
				case "38": // foreground colour: its components (which may be 0) are not resets
					if i+1 < len(params) && params[i+1] == "2" {
						i += 4
					} else if i+1 < len(params) && params[i+1] == "5" {
						i += 2
					}
				case "48":
					if i+4 < len(params) && params[i+1] == "2" {
						r, _ := strconv.Atoi(params[i+2])
						g, _ := strconv.Atoi(params[i+3])
						b, _ := strconv.Atoi(params[i+4])
						bg = fmt.Sprintf("#%02x%02x%02x", r, g, b)
						i += 4
					}
				}
			}
			line = line[loc[1]:]
			continue
		}
		r := []rune(line)[0]
		out = append(out, cell{r: r, col: col, bg: bg, space: r == ' '})
		col += lipgloss.Width(string(r))
		line = line[len(string(r)):]
	}
	return out
}

// sameColour allows the 1/255 rounding the colour library introduces converting hex to RGB.
func sameColour(a, b string) bool {
	ar, ag, ab, okA := parseHex(a)
	br, bg, bb, okB := parseHex(b)
	if !okA || !okB {
		return a == b
	}
	near := func(x, y float64) bool { return x-y <= 2 && y-x <= 2 }
	return near(ar, br) && near(ag, bg) && near(ab, bb)
}

func withTrueColor(t *testing.T) {
	t.Helper()
	old := lipgloss.ColorProfile()
	lipgloss.SetColorProfile(termenv.TrueColor)
	t.Cleanup(func() { lipgloss.SetColorProfile(old); applyTheme("hermes") })
}

// The whole screen is painted: no cell may fall through to the terminal's own colour (the old bug
// was text on black patches after every styled word), and text may only sit on a surface this
// design uses: the panel, the canvas, the selected row, a status stamp, or the active tab.
func TestEveryCellIsPaintedAndTextSitsOnAKnownSurface(t *testing.T) {
	withTrueColor(t)
	type screenSetup struct {
		name  string
		setup func(m Model) Model
	}
	setups := []screenSetup{
		{"release", func(m Model) Model { return m }},
		{"release-case17", func(m Model) Model { m.index = 1; m.pane = 1; return m }},
		{"ledger", func(m Model) Model { m.screen = screenLedger; m.ledger = manyEntries(3); return m }},
		{"connections", func(m Model) Model { m.screen = screenHome; return m }},
		{"help", func(m Model) Model { m.screen = screenHelp; return m }},
		{"themes", func(m Model) Model { m.screen = screenPicker; m.pickerKind = "themes"; return m }},
		{"palette", func(m Model) Model { m.palette = true; return m }},
	}
	var failures []string
	for _, themeName := range []string{"hermes", "paper", "omh", "pixel", "high", "hermes-light"} {
		for _, s := range setups {
			for _, size := range [][2]int{{170, 46}, {120, 36}, {90, 28}} {
				m := demoModel(t)
				applyTheme(themeName)
				m.theme = themeName
				m.width, m.height = size[0], size[1]
				m = s.setup(m)
				g := guarded(themeAt(themeName))
				allowed := []string{string(g.Paper), string(g.Field), string(selectedBg()), string(hoverBg()),
					string(g.Red), string(g.Green), string(g.RedLt), string(g.Muted), string(g.BarAccent)}
				ok := func(bg string) bool {
					for _, a := range allowed {
						if sameColour(bg, a) {
							return true
						}
					}
					return false
				}
				for row, line := range strings.Split(m.compose(), "\n") {
					bare, bad := 0, map[string]int{}
					for _, c := range cells(line) {
						if c.bg == "" {
							bare++
						} else if !c.space && !ok(c.bg) {
							bad[c.bg]++
						}
					}
					if bare > 0 {
						failures = append(failures, fmt.Sprintf("%s/%s %dx%d row %d: %d cells on the terminal's own colour", themeName, s.name, size[0], size[1], row, bare))
					}
					for bg, n := range bad {
						failures = append(failures, fmt.Sprintf("%s/%s %dx%d row %d: %d characters on %s", themeName, s.name, size[0], size[1], row, n, bg))
					}
				}
			}
		}
	}
	report(t, failures)
}
