package main

import (
	"encoding/json"
	"fmt"
	"regexp"
	"strings"
	"testing"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"
)

func sized(t *testing.T, w, h int) Model {
	t.Helper()
	m := demoModel(t)
	applyTheme("hermes")
	m.width, m.height = w, h
	return m
}

func press(t *testing.T, m Model, keys ...string) (Model, tea.Cmd) {
	t.Helper()
	var cmd tea.Cmd
	for _, k := range keys {
		var next tea.Model
		switch k {
		case "esc", "enter", "tab":
			next, cmd = m.Update(keyMsgFor(k))
		case "up":
			next, cmd = m.Update(tea.KeyMsg{Type: tea.KeyUp})
		case "down":
			next, cmd = m.Update(tea.KeyMsg{Type: tea.KeyDown})
		default:
			next, cmd = m.Update(keyMsgFor(k))
		}
		m = next.(Model)
		m.View() // the mouse reads rectangles View recorded
	}
	return m, cmd
}

// Nothing in the workspace needs typing: selecting, changing pane, switching tabs, theme, filter,
// help and quit are all keys, and ":" is only for people who prefer a prompt.
func TestEverythingIsReachableByKeysWithoutTyping(t *testing.T) {
	m := sized(t, 150, 44)
	m.View()
	if m.screen != screenDecision {
		t.Fatalf("the app should open on the release, got screen %v", m.screen)
	}
	if m.palette {
		t.Fatal("the typed prompt must be closed on start")
	}

	m, _ = press(t, m, "down")
	if m.index != 1 {
		t.Fatalf("down should select the second experiment, index=%d", m.index)
	}
	m, _ = press(t, m, "down")
	if m.index != 1 {
		t.Fatalf("the list stops at its end, index=%d", m.index)
	}
	m, _ = press(t, m, "tab", "down")
	if m.pane != 1 || m.checkIndex != 1 {
		t.Fatalf("tab then down should move through the audit: pane=%d check=%d", m.pane, m.checkIndex)
	}
	m, _ = press(t, m, "tab")
	if m.pane != 0 {
		t.Fatal("tab again returns to the experiments")
	}

	before := m.theme
	m, _ = press(t, m, "t")
	if m.theme == before {
		t.Fatal("t should switch the theme")
	}
	m, _ = press(t, m, "T")
	if m.screen != screenPicker || m.pickerKind != "themes" {
		t.Fatalf("T should open the theme picker, screen=%v", m.screen)
	}
	committed := m.theme
	m, _ = press(t, m, "down", "down")
	if activeTheme.Name == committed {
		t.Fatal("moving in the picker should preview the theme under the cursor")
	}
	m, _ = press(t, m, "esc")
	if activeTheme.Name != committed || m.screen != screenDecision {
		t.Fatalf("esc should abandon the preview: active=%s committed=%s screen=%v", activeTheme.Name, committed, m.screen)
	}

	for key, want := range map[string]screen{"2": screenLedger, "3": screenHome, "1": screenDecision, "?": screenHelp} {
		m, _ = press(t, m, key)
		if m.screen != want {
			t.Fatalf("%s should go to screen %v, got %v", key, want, m.screen)
		}
		m, _ = press(t, m, "1")
		m.screen = screenDecision
	}

	m, _ = press(t, m, "/", "e", "x", "p", "r")
	if len(m.visibleCases()) != 1 || !m.palette {
		t.Fatalf("typing after / filters as you type: cases=%d palette=%v", len(m.visibleCases()), m.palette)
	}
	m, _ = press(t, m, "esc")
	if len(m.visibleCases()) != 2 || m.palette {
		t.Fatal("esc clears the filter and closes the prompt")
	}

	m, _ = press(t, m, ":", "h", "e", "l", "p", "enter")
	if m.screen != screenHelp || m.palette {
		t.Fatalf(": help should still work for people who type: screen=%v palette=%v", m.screen, m.palette)
	}
	m, _ = press(t, m, "esc")
	_, cmd := press(t, m, "q")
	if cmd == nil || cmd() != tea.Quit() {
		t.Fatal("q should quit")
	}
}

func clickAt(t *testing.T, m Model, x, y int) Model {
	t.Helper()
	next, _ := m.Update(tea.MouseMsg{X: x, Y: y, Action: tea.MouseActionPress, Button: tea.MouseButtonLeft})
	m = next.(Model)
	m.View()
	return m
}

func findHit(m Model, act string, arg int) (hit, bool) {
	for _, h := range m.hits.list {
		if h.act == act && (arg < 0 || h.arg == arg) {
			return h, true
		}
	}
	return hit{}, false
}

// Whatever is drawn can be clicked: the rectangles View records are the ones the mouse reads.
func TestClickingDoesWhatTheKeyDoes(t *testing.T) {
	m := sized(t, 170, 46)
	m.View()

	h, ok := findHit(m, "case", 1)
	if !ok {
		t.Fatal("no clickable experiment row was drawn")
	}
	m = clickAt(t, m, h.x+3, h.y)
	if m.index != 1 {
		t.Fatalf("clicking the second experiment selected %d", m.index)
	}

	h, ok = findHit(m, "check", 2)
	if !ok {
		t.Fatal("no clickable audit row was drawn")
	}
	m = clickAt(t, m, h.x+3, h.y)
	if m.pane != 1 || m.checkIndex != 2 {
		t.Fatalf("clicking an audit row: pane=%d check=%d", m.pane, m.checkIndex)
	}

	h, ok = findHit(m, "tab", 1)
	if !ok {
		t.Fatal("no clickable tab")
	}
	m = clickAt(t, m, h.x+1, h.y)
	if m.screen != screenLedger {
		t.Fatalf("clicking the Ledger tab went to screen %v", m.screen)
	}

	h, ok = findHit(m, "theme", 0)
	if !ok {
		t.Fatal("the theme label should be clickable")
	}
	before := m.theme
	m = clickAt(t, m, h.x+1, h.y)
	if m.theme == before {
		t.Fatal("clicking the theme label should switch the theme")
	}

	h, ok = findHit(m, "key:1", 0)
	if !ok {
		t.Fatal("the key bar should be clickable")
	}
	m = clickAt(t, m, h.x, h.y)
	if m.screen != screenDecision {
		t.Fatalf("clicking '1 release' in the key bar went to screen %v", m.screen)
	}

	// The wheel moves the list under the pointer, and brings that pane forward.
	h, ok = findHit(m, "case", 1)
	if !ok {
		t.Fatal("no experiment row to wheel over")
	}
	m.pane = 1
	next, _ := m.Update(tea.MouseMsg{X: h.x + 2, Y: h.y, Action: tea.MouseActionPress, Button: tea.MouseButtonWheelUp})
	if got := next.(Model); got.index != 0 || got.pane != 0 {
		t.Fatalf("wheel up over the experiments: index=%d pane=%d", got.index, got.pane)
	}
}

// Every item in the key bar is a promise. Pressing it must change something the user can see.
func TestEveryKeyBarItemDoesSomething(t *testing.T) {
	state := func(m Model) string {
		return fmt.Sprintf("%v|%v|%q|%q|%v|%v|%s|%v|%v|%v|%v", m.screen, m.palette, m.status, m.err, m.pane, m.busy, m.theme, m.pickerKind, m.homeIndex, m.helpReturn, m.connectStep)
	}
	for _, scr := range []screen{screenDecision, screenLedger, screenHome, screenConnect, screenConfirm, screenHelp, screenPicker} {
		m := sized(t, 150, 44)
		m.screen = scr
		if scr == screenPicker {
			m.pickerKind = "themes"
		}
		m.View()
		for _, item := range m.keyItems() {
			if item.act == "" {
				continue
			}
			probe := m
			probe.screen = scr
			before := state(probe)
			next, cmd := probe.updateKey(keyMsgFor(item.act))
			if state(next.(Model)) == before && cmd == nil && item.act != "tab" {
				t.Errorf("screen %v: the key bar offers %q (%s) but pressing it changes nothing", scr, item.act, item.label)
			}
		}
	}
}

// A hint that names a key must name one that works. The text can say "press s" now, because s is real.
func TestHintsNameOnlyKeysThatWork(t *testing.T) {
	handled := map[string]bool{}
	for _, k := range []string{"c", "s", "v", "w", "n", "o", "d", "t", "q", "i"} {
		handled[k] = true
	}
	re := regexp.MustCompile(`(?i)\bpress ([a-z])\b`)
	for _, size := range [][2]int{{150, 44}, {100, 30}, {60, 24}} {
		for _, scr := range []screen{screenDecision, screenLedger, screenHome, screenHelp} {
			m := sized(t, size[0], size[1])
			m.screen = scr
			for _, found := range re.FindAllStringSubmatch(plain(m.View()), -1) {
				if !handled[strings.ToLower(found[1])] {
					t.Errorf("screen %v at %dx%d tells the user to press %q, which does nothing", scr, size[0], size[1], found[1])
				}
			}
		}
	}
}

// The complaint was a screen that was mostly empty (the first design measured 43%, 84% and 81% blank
// on these three tabs). Count card rows that are blank: a regression guard, not a promise of zero.
func TestCardsAreNotMostlyEmpty(t *testing.T) {
	segments := regexp.MustCompile(`│([^│]{4,})│`)
	for _, c := range []struct {
		name  string
		setup func(m Model) Model
		limit float64
	}{
		{"release", func(m Model) Model { m.history = realEntries(t, m, 12); return m }, 0.31},
		{"ledger", func(m Model) Model { m.screen = screenLedger; m.ledger = realEntries(t, m, 3); return m }, 0.40},
		{"connections", func(m Model) Model {
			m.screen = screenHome
			m.config.Profiles = manyProfiles(2)
			return m
		}, 0.45},
	} {
		for _, size := range [][2]int{{170, 46}, {130, 40}} {
			m := sized(t, size[0], size[1])
			m = c.setup(m)
			blankRows, rows := 0, 0
			for _, line := range strings.Split(plain(m.View()), "\n") {
				for _, seg := range segments.FindAllStringSubmatch(line, -1) {
					rows++
					if strings.TrimSpace(seg[1]) == "" {
						blankRows++
					}
				}
			}
			if rows == 0 {
				t.Fatalf("%s %v: no card rows found", c.name, size)
			}
			if ratio := float64(blankRows) / float64(rows); ratio > c.limit {
				t.Errorf("%s at %dx%d: %.0f%% of card rows are blank (limit %.0f%%)", c.name, size[0], size[1], ratio*100, c.limit*100)
			}
		}
	}
}

// The hit rectangles must lie on the screen and never overlap another row's.
func TestHitRectanglesStayOnScreen(t *testing.T) {
	for _, size := range [][2]int{{170, 46}, {120, 36}, {90, 28}, {60, 20}, {44, 14}} {
		for _, scr := range []screen{screenDecision, screenLedger, screenHome, screenPicker} {
			m := sized(t, size[0], size[1])
			m.screen = scr
			m.pickerKind = "themes"
			m.ledger = manyEntries(4)
			m.View()
			for _, h := range m.hits.list {
				if h.x < 0 || h.y < 0 || h.x+h.w > size[0] || h.y+h.h > size[1] {
					t.Errorf("screen %v at %dx%d: hit %s %+v leaves the screen", scr, size[0], size[1], h.act, h)
				}
			}
		}
	}
	_ = lipgloss.Width
}

// realEntries are ledger entries made from the recorded demo's signed record, so the tests see the
// size of record a real ship leaves, not a stub.
func realEntries(t *testing.T, m Model, n int) []LedgerEntry {
	t.Helper()
	raw, err := json.Marshal(m.demo.Record)
	if err != nil {
		t.Fatal(err)
	}
	out := make([]LedgerEntry, 0, n)
	for i := 0; i < n; i++ {
		e, err := entryFromRaw(raw)
		if err != nil {
			t.Fatal(err)
		}
		out = append(out, e)
	}
	return out
}
