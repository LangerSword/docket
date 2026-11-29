package main

import (
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
)

func TestEveryThemeIsReadableAfterTheGuard(t *testing.T) {
	for _, theme := range allThemes() {
		g := guarded(theme)
		field, paper := string(g.Field), string(g.Paper)
		checks := []struct {
			name, color, on string
			min             float64
		}{
			{"Ink on Paper", string(g.Ink), paper, 7},
			{"Pale on Field", string(g.Pale), field, 7},
			{"Muted on Paper", string(g.Muted), paper, 4.5},
			{"Accent on Paper", string(g.Accent), paper, 4.5},
			{"Red on Paper", string(g.Red), paper, 4.5},
			{"Warn on Paper", string(g.RedLt), paper, 4.5},
			{"Green on Paper", string(g.Green), paper, 4.5},
			{"Mint on Paper", string(g.Mint), paper, 4.5},
			{"Rules on Paper", string(g.Line), paper, 3},
			{"Header and prompt accent on Field", string(g.BarAccent), field, 4.5},
			{"Footer keys on Field", string(g.BarMuted), field, 4.5},
			{"Footer error on Field", string(g.BarRed), field, 4.5},
			{"Header rule on Field", string(g.BarLine), field, 3},
		}
		for _, c := range checks {
			if got := contrastRatio(c.color, c.on); got < c.min-0.01 {
				t.Errorf("%s / %s: %s on %s is %.2f, needs %.1f", theme.Name, c.name, c.color, c.on, got, c.min)
			}
		}
	}
}

func TestTheGuardLeavesGoodColoursAloneAndRepairsBadOnes(t *testing.T) {
	if got := ensureContrast("#ffffff", "#000000", 7); got != "#ffffff" {
		t.Fatalf("a passing colour was changed to %s", got)
	}
	fixed := ensureContrast("#333344", "#222233", 4.5)
	if contrastRatio(fixed, "#222233") < 4.5 {
		t.Fatalf("not repaired: %s", fixed)
	}
	// On a light surface the repair goes darker, not lighter.
	darker := ensureContrast("#cccccc", "#ffffff", 4.5)
	r, _, _, _ := parseHex(darker)
	if r >= 0xcc || contrastRatio(darker, "#ffffff") < 4.5 {
		t.Fatalf("expected a darker colour on white, got %s", darker)
	}
	if got := readableOn("#ff0000"); got != "#000000" {
		t.Fatalf("black reads better on red, got %s", got)
	}
	if got := readableOn("#101030"); got != "#ffffff" {
		t.Fatalf("white reads better on navy, got %s", got)
	}
}

func TestThemeNamesAreUniqueAndCoverAllThreeFamilies(t *testing.T) {
	seen := map[string]bool{}
	origins := map[string]int{}
	for _, theme := range allThemes() {
		if seen[theme.Name] {
			t.Fatalf("duplicate theme name %q", theme.Name)
		}
		seen[theme.Name] = true
		origins[theme.Origin]++
	}
	for _, want := range []string{"hermes", "hermes-light", "paper", "high",
		"dark", "light", "contrast", "midnight", "terminal", "amber", "pixel",
		"omh", "omh-amber", "omh-crimson", "omh-mono"} {
		if !seen[want] {
			t.Errorf("theme %q is missing", want)
		}
	}
	if origins["docket"] != 4 || origins["desktop"] != 7 || origins["hermes skin"] < 4 {
		t.Fatalf("unexpected theme families: %v", origins)
	}
	if allThemes()[0].Name != "hermes" {
		t.Fatal("the default theme must stay first")
	}
}

func TestOMHSkinsAreEmbeddedAndMapped(t *testing.T) {
	t.Setenv("HERMES_HOME", t.TempDir()) // no user skins: only the embedded ones
	t.Cleanup(reloadThemes)
	reloadThemes()
	omh := themeAt("omh")
	if omh.Name != "omh" || omh.Origin != "hermes skin" {
		t.Fatalf("omh skin not loaded: %+v", omh)
	}
	if !strings.EqualFold(string(omh.Accent), "#00CED1") {
		t.Fatalf("the skin's accent should be the OMH turquoise, got %s", omh.Accent)
	}
	if omh.Prompt != "❯" || len(omh.Faces) == 0 || len(omh.Verbs) == 0 {
		t.Fatalf("branding and spinner not carried over: %+v", omh)
	}
	if amber := themeAt("omh-amber"); !strings.EqualFold(string(amber.Accent), "#FFB300") {
		t.Fatalf("omh-amber accent: %s", amber.Accent)
	}
	if themeAt("omh-crimson").Red == themeAt("omh-crimson").Accent {
		t.Fatal("the crimson skin keeps error and accent apart on purpose")
	}
}

func TestUserSkinsOverrideAndBadOnesAreSkippedWithAWarning(t *testing.T) {
	t.Cleanup(reloadThemes)
	home := t.TempDir()
	t.Setenv("HERMES_HOME", home)
	dir := filepath.Join(home, "skins")
	if err := os.MkdirAll(dir, 0o700); err != nil {
		t.Fatal(err)
	}
	write := func(name, body string) {
		if err := os.WriteFile(filepath.Join(dir, name), []byte(body), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	write("omh.yaml", "name: omh\ndescription: edited\ncolors:\n  completion_menu_bg: \"#101010\"\n  ui_accent: \"#123456\"\n")
	write("fresh.yaml", "name: fresh\ncolors:\n  status_bar_bg: \"#202020\"\n  banner_text: \"#eeeeee\"\n  ui_accent: \"#ff00ff\"\n")
	write("broken.yaml", "name: [unclosed\n  colors: {")
	write("nocolors.yaml", "name: bare\n")
	write("nosurface.yaml", "name: floating\ncolors:\n  ui_accent: \"#ff00ff\"\n")
	write("clash.yaml", "name: hermes\ncolors:\n  status_bar_bg: \"#202020\"\n")
	reloadThemes()

	if got := themeAt("omh"); string(got.Accent) != "#123456" {
		t.Fatalf("the user's skin must win over the embedded one, got %s", got.Accent)
	}
	if !hasTheme("fresh") {
		t.Fatal("a new user skin was not picked up")
	}
	for _, bad := range []string{"bare", "floating"} {
		if hasTheme(bad) {
			t.Fatalf("skin %q should have been skipped", bad)
		}
	}
	if themeAt("hermes").Origin != "docket" {
		t.Fatal("a skin must not replace a built-in theme")
	}
	warnings := strings.Join(registryWarn, "\n")
	for _, want := range []string{"broken.yaml", "no colors", "no surface colour", "built-in"} {
		if !strings.Contains(warnings, want) {
			t.Errorf("expected a warning mentioning %q, got:\n%s", want, warnings)
		}
	}
	if !hasTheme("omh-mono") {
		t.Fatal("the other embedded skins should survive a user override")
	}
}

// One name means one look in both programs. The desktop palettes live in Rust; if either side
// changes a colour, this test says which.
func TestDesktopThemesMatchTheDesktopAppPalettes(t *testing.T) {
	source, err := os.ReadFile("../desktop-native/src/theme.rs")
	if err != nil {
		t.Skip("the desktop app source is not next to the TUI")
	}
	names := map[string]string{"Dark": "dark", "Light": "light", "Contrast": "contrast", "Midnight": "midnight",
		"Terminal": "terminal", "Amber": "amber", "Pixel": "pixel"}
	field := regexp.MustCompile(`(\w+): hex\(0x([0-9a-fA-F]{6})\)`)
	for rust, name := range names {
		start := strings.Index(string(source), "ThemeChoice::"+rust+" => Palette {")
		if start < 0 {
			t.Fatalf("no %s palette found in theme.rs", rust)
		}
		block := string(source)[start:]
		if end := strings.Index(block, "style:"); end > 0 {
			block = block[:end]
		}
		colors := map[string]string{}
		for _, match := range field.FindAllStringSubmatch(block, -1) {
			colors[match[1]] = "#" + strings.ToLower(match[2])
		}
		theme := themeAt(name)
		for _, c := range []struct{ role, want, got string }{
			{"surface to Field", colors["surface"], string(theme.Field)},
			{"elevated to Paper", colors["elevated"], string(theme.Paper)},
			{"text to Ink", colors["text"], string(theme.Ink)},
			{"muted to Muted", colors["muted"], string(theme.Muted)},
			{"border to Line", colors["border"], string(theme.Line)},
			{"accent to Accent", colors["accent"], string(theme.Accent)},
			{"bad to Red", colors["bad"], string(theme.Red)},
			{"warn to Warn", colors["warn"], string(theme.RedLt)},
			{"good to Green", colors["good"], string(theme.Green)},
		} {
			if c.want == "" || !strings.EqualFold(c.want, c.got) {
				t.Errorf("%s: %s is %q in Rust but %q here", name, c.role, c.want, c.got)
			}
		}
	}
}

func TestThemeCommandSwitchesAndRefusesUnknownNamesWithoutTouchingTheRealConfig(t *testing.T) {
	m := demoModel(t)
	t.Cleanup(func() { applyTheme("hermes") })
	for _, name := range []string{"omh-amber", "pixel", "paper", "hermes"} {
		m.command.SetValue("theme " + name)
		next, _ := m.executeCommand()
		m = next.(Model)
		if m.err != "" || m.theme != name {
			t.Fatalf("theme %s: theme=%q err=%q", name, m.theme, m.err)
		}
	}
	m.command.SetValue("theme no-such-theme")
	next, _ := m.executeCommand()
	m = next.(Model)
	if m.err == "" || m.theme != "hermes" {
		t.Fatalf("an unknown theme must be refused and leave the theme alone: theme=%q err=%q", m.theme, m.err)
	}
	if strings.Contains(m.err, "omh-crimson") {
		t.Fatalf("the error should point at the list, not print every theme: %q", m.err)
	}
	// The sandbox, not ~/.config, received the saved theme.
	if raw, err := os.ReadFile(userConfigPath()); err != nil || !strings.Contains(string(raw), `"hermes"`) {
		t.Fatalf("saved config: %v %s", err, raw)
	}
}

func TestThemePickerShowsEveryThemeWithSwatchesAndAppliesTheChoice(t *testing.T) {
	m := demoModel(t)
	t.Cleanup(func() { applyTheme("hermes") })
	items := func() []pickerItem { m.pickerKind = "themes"; return m.pickerItems() }()
	if len(items) != len(allThemes()) {
		t.Fatalf("%d items for %d themes", len(items), len(allThemes()))
	}
	for _, item := range items {
		if item.Swatch == "" || item.Value == "" || item.Action != "theme" {
			t.Fatalf("incomplete picker item: %+v", item)
		}
	}
	m.command.SetValue("themes")
	next, _ := m.executeCommand()
	m = next.(Model)
	if m.screen != screenPicker || m.pickerKind != "themes" {
		t.Fatalf("themes should open the picker, got screen %v kind %q", m.screen, m.pickerKind)
	}
	for i, item := range m.pickerItems() {
		if item.Value == "omh-crimson" {
			m.pickerIndex = i
		}
	}
	next, _ = m.updatePickerKey(key("enter"), "enter")
	m = next.(Model)
	if m.theme != "omh-crimson" {
		t.Fatalf("choosing a theme did not apply it, theme is %q", m.theme)
	}
}

func TestPromptSymbolComesFromTheSkinAndFallsBack(t *testing.T) {
	t.Cleanup(func() { applyTheme("hermes") })
	applyTheme("omh")
	if promptSymbol() != "❯" {
		t.Fatalf("got %q", promptSymbol())
	}
	activeTheme.Prompt = "λ"
	if promptSymbol() != "λ" {
		t.Fatal("the skin's own prompt symbol must be used")
	}
	applyTheme("hermes")
	if promptSymbol() != "❯" {
		t.Fatal("themes without one fall back to the default")
	}
}

func TestACleanedReleaseIsDrawnAsGoodNotAsFailure(t *testing.T) {
	for _, state := range []string{"cleared", "winner", "pass"} {
		if stateTone(state) != "good" {
			t.Errorf("%s must be the good tone", state)
		}
	}
	for _, state := range []string{"blocked", "guardrail", "broken", "losing", "block"} {
		if stateTone(state) != "bad" {
			t.Errorf("%s must be the bad tone", state)
		}
	}
	for _, state := range []string{"not_ready", "collecting", "inconclusive"} {
		if stateTone(state) != "warn" {
			t.Errorf("%s must be the waiting tone", state)
		}
	}
	if stateTone("") != "neutral" || stateLabel("") != "UNKNOWN" {
		t.Fatal("an empty state is unknown, never an empty stamp")
	}
	// The stamp for "cleared" must not render with the failure colours (the old code drew every
	// non-winner state, including cleared, in the blocked style).
	if stateStamp("cleared") == stateStamp("blocked") {
		t.Fatal("cleared and blocked stamps are identical")
	}
}
