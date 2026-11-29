package main

import (
	"sort"
	"strings"
	"sync"

	"github.com/charmbracelet/lipgloss"
)

// Theme is one palette in the roles the TUI draws with. Field is the canvas behind the header and
// the footer, Paper the raised surface behind panels and Ink the text on it.
//
// Three families share the one type: the built-in Docket palettes, the desktop app's themes (so a
// theme looks the same in both programs) and Hermes skins, which are plain YAML files.
type Theme struct {
	Name   string
	Origin string // "docket", "desktop" or "hermes skin"
	Desc   string
	Field  lipgloss.Color
	Paper  lipgloss.Color
	Ink    lipgloss.Color
	Muted  lipgloss.Color
	Line   lipgloss.Color
	Accent lipgloss.Color
	Red    lipgloss.Color
	RedLt  lipgloss.Color
	Mint   lipgloss.Color
	Green  lipgloss.Color
	Pale   lipgloss.Color

	// Bar* are the same roles guarded against the canvas instead of the panel surface. They are
	// set by guarded(); a theme with a dark header over light panels needs both versions.
	BarAccent lipgloss.Color
	BarMuted  lipgloss.Color
	BarRed    lipgloss.Color
	BarLine   lipgloss.Color

	// Optional identity from a skin: the prompt symbol, spinner faces and busy verbs.
	Prompt string
	Faces  []string
	Verbs  []string
}

// builtinThemes: the first is the default. Hermes dark and light are the seed colours of the
// Hermes TUI (navy canvas, navy surface, warm text, gold primary, bronze border); high is the
// fallback for hostile terminals.
var builtinThemes = []Theme{
	{
		Name: "hermes", Origin: "docket", Desc: "navy and gold, the Hermes TUI seeds",
		Field: "#101014", Paper: "#1a1a2e", Ink: "#FFF8DC", Muted: "#9a9aad", Line: "#CD7F32",
		Accent: "#FFD700", Red: "#ef5350", RedLt: "#ffa726", Mint: "#8FBC8F", Green: "#8FBC8F", Pale: "#FFF8DC",
	},
	{
		Name: "hermes-light", Origin: "docket", Desc: "the Hermes light-terminal seeds",
		Field: "#ffffff", Paper: "#ffffff", Ink: "#3D2F13", Muted: "#6b5d45", Line: "#A56628",
		Accent: "#956E00", Red: "#C14240", RedLt: "#A65A00", Mint: "#367E39", Green: "#367E39", Pale: "#3D2F13",
	},
	{
		Name: "paper", Origin: "docket", Desc: "ink on cream over blue",
		Field: "#101b74", Paper: "#f1ead9", Ink: "#0e100d", Muted: "#5b5d52", Line: "#33408f",
		Accent: "#b83425", Red: "#b83425", RedLt: "#ff9a86", Mint: "#a9e7bd", Green: "#2f6347", Pale: "#d6dbff",
	},
	{
		Name: "high", Origin: "docket", Desc: "maximum contrast",
		Field: "#000000", Paper: "#ffffff", Ink: "#000000", Muted: "#bdbdbd", Line: "#5c5c5c",
		Accent: "#00ff87", Red: "#ff3b30", RedLt: "#ff7a70", Mint: "#00ff87", Green: "#00c96a", Pale: "#ffffff",
	},
}

// desktopThemes mirror the seven themes of the desktop app (desktop-native/src/theme.rs), so one
// name means one look in both programs. Field is the surface, Paper the elevated surface.
var desktopThemes = []Theme{
	{Name: "dark", Origin: "desktop", Desc: "warm charcoal with an orange accent",
		Field: "#121316", Paper: "#1a1c20", Ink: "#ece8df", Muted: "#a3a29b", Line: "#6b7079",
		Accent: "#ff9d4d", Red: "#ff6f61", RedLt: "#e8c547", Mint: "#62d48c", Green: "#62d48c", Pale: "#ece8df"},
	{Name: "light", Origin: "desktop", Desc: "paper white with a rust accent",
		Field: "#f6f3ec", Paper: "#fffdf8", Ink: "#1d1c1a", Muted: "#5b5953", Line: "#8f8878",
		Accent: "#a64b00", Red: "#b3261e", RedLt: "#7d5500", Mint: "#17683a", Green: "#17683a", Pale: "#1d1c1a"},
	{Name: "contrast", Origin: "desktop", Desc: "black, white and yellow",
		Field: "#000000", Paper: "#0a0a0a", Ink: "#ffffff", Muted: "#dcdcdc", Line: "#ffffff",
		Accent: "#ffd400", Red: "#ff8a80", RedLt: "#ffd400", Mint: "#5dff95", Green: "#5dff95", Pale: "#ffffff"},
	{Name: "midnight", Origin: "desktop", Desc: "deep navy with a cyan accent",
		Field: "#0b1020", Paper: "#121a30", Ink: "#e6ecff", Muted: "#a3b0d6", Line: "#6577b0",
		Accent: "#5ec8ff", Red: "#ff8294", RedLt: "#f0c860", Mint: "#5fe0a0", Green: "#5fe0a0", Pale: "#e6ecff"},
	{Name: "terminal", Origin: "desktop", Desc: "green phosphor",
		Field: "#040a05", Paper: "#08120a", Ink: "#b8ffc4", Muted: "#7fd892", Line: "#2f9a4a",
		Accent: "#6dff8a", Red: "#ff8576", RedLt: "#ffe36d", Mint: "#6dff8a", Green: "#6dff8a", Pale: "#b8ffc4"},
	{Name: "amber", Origin: "desktop", Desc: "amber CRT",
		Field: "#0a0600", Paper: "#120b02", Ink: "#ffd68a", Muted: "#cf9f55", Line: "#a8741a",
		Accent: "#ffb000", Red: "#ff7a5c", RedLt: "#ffd24d", Mint: "#b4e86a", Green: "#b4e86a", Pale: "#ffd68a"},
	{Name: "pixel", Origin: "desktop", Desc: "PICO-8 navy and orange",
		Field: "#1d2b53", Paper: "#141f42", Ink: "#fff1e8", Muted: "#c2c3c7", Line: "#9a8fb5",
		Accent: "#ffa300", Red: "#ff77a8", RedLt: "#ffec27", Mint: "#00e436", Green: "#00e436", Pale: "#fff1e8"},
}

var (
	registryOnce sync.Once
	registry     []Theme
	registryWarn []string
)

// allThemes is the built-in themes, the desktop themes, then every Hermes skin found. Loaded once.
func allThemes() []Theme {
	registryOnce.Do(func() { registry, registryWarn = buildRegistry() })
	return registry
}

// reloadThemes re-reads the skin directory (tests, and a skin installed while the TUI runs).
func reloadThemes() {
	registryOnce.Do(func() {})
	registry, registryWarn = buildRegistry()
}

func buildRegistry() ([]Theme, []string) {
	themes := append([]Theme{}, builtinThemes...)
	themes = append(themes, desktopThemes...)
	skins, warnings := loadSkins()
	taken := map[string]bool{}
	for _, t := range themes {
		taken[t.Name] = true
	}
	sort.Slice(skins, func(i, j int) bool { return skins[i].Name < skins[j].Name })
	for _, s := range skins {
		if taken[s.Name] {
			warnings = append(warnings, "skin "+s.Name+" has the name of a built-in theme and was skipped")
			continue
		}
		taken[s.Name] = true
		themes = append(themes, s)
	}
	return themes, warnings
}

func themeNames() []string {
	names := make([]string, 0, len(allThemes()))
	for _, theme := range allThemes() {
		names = append(names, theme.Name)
	}
	return names
}

func themeAt(name string) Theme {
	if name == "ink" {
		name = "hermes"
	}
	for _, theme := range allThemes() {
		if theme.Name == name {
			return theme
		}
	}
	return allThemes()[0]
}

func hasTheme(name string) bool {
	for _, theme := range allThemes() {
		if theme.Name == name {
			return true
		}
	}
	return false
}

func nextTheme(name string) string {
	themes := allThemes()
	for i, theme := range themes {
		if theme.Name == name {
			return themes[(i+1)%len(themes)].Name
		}
	}
	return themes[0].Name
}

// guarded returns the theme with every text colour lifted to a readable contrast against the
// surface it is drawn on. Hermes does the same for its skins: a palette is a starting point, not
// a promise that the text can be read. Panel text is guarded against the panel (Paper), header
// and footer text against the canvas (Field); the two can have opposite polarity, and no single
// colour reads on both.
func guarded(t Theme) Theme {
	field, paper := string(t.Field), string(t.Paper)
	onPaper := func(c lipgloss.Color, minimum float64) lipgloss.Color {
		return lipgloss.Color(ensureContrast(string(c), paper, minimum))
	}
	onField := func(c lipgloss.Color, minimum float64) lipgloss.Color {
		return lipgloss.Color(ensureContrast(string(c), field, minimum))
	}
	t.BarAccent, t.BarMuted, t.BarRed, t.BarLine = onField(t.Accent, 4.5), onField(t.Muted, 4.5), onField(t.Red, 4.5), onField(t.Line, 3)
	t.Pale = onField(t.Pale, 7)
	t.Ink = onPaper(t.Ink, 7)
	t.Muted = onPaper(t.Muted, 4.5)
	t.Accent = onPaper(t.Accent, 4.5)
	t.Red = onPaper(t.Red, 4.5)
	t.RedLt = onPaper(t.RedLt, 4.5)
	t.Green = onPaper(t.Green, 4.5)
	t.Mint = onPaper(t.Mint, 4.5)
	t.Line = onPaper(t.Line, 3)
	return t
}

func applyTheme(name string) {
	theme := guarded(themeAt(name))
	colField = theme.Field
	colPaper = theme.Paper
	colInk = theme.Ink
	colMuted = theme.Muted
	colLine = theme.Line
	colAccent = theme.Accent
	colRed = theme.Red
	colRedLt = theme.RedLt
	colMint = theme.Mint
	colGreen = theme.Green
	colPale = theme.Pale
	colBlue = theme.Line
	activeTheme = theme

	styleBrand = lipgloss.NewStyle().Foreground(colAccent).Bold(true)
	stylePale = lipgloss.NewStyle().Foreground(colPale)
	styleMuted = lipgloss.NewStyle().Foreground(colMuted)
	styleAccent = lipgloss.NewStyle().Foreground(colAccent).Bold(true)
	styleRed = lipgloss.NewStyle().Foreground(colRed)
	styleRedLt = lipgloss.NewStyle().Foreground(colRedLt)
	styleMint = lipgloss.NewStyle().Foreground(colMint)
	styleGreen = lipgloss.NewStyle().Foreground(colGreen)
	styleDim = lipgloss.NewStyle().Foreground(colLine)
	styleBold = lipgloss.NewStyle().Bold(true)

	styleHeader = lipgloss.NewStyle().Background(colField).Foreground(colPale).Padding(0, 1)
	styleFooter = lipgloss.NewStyle().Foreground(colPale)
	stylePaper = lipgloss.NewStyle().Background(colPaper).Foreground(colInk)
	stylePanel = stylePaper.Padding(1, 2)
	stampOn := func(bg lipgloss.Color) lipgloss.Style {
		return lipgloss.NewStyle().Foreground(readableOn(string(bg))).Background(bg).Bold(true).Padding(0, 1)
	}
	styleStamp = stampOn(colRed)
	styleStampGreen = stampOn(colGreen)
	styleStampWarn = stampOn(colRedLt)
	styleStampNeutral = stampOn(colMuted)
	styleBadge = lipgloss.NewStyle().Foreground(colPale).Border(lipgloss.NormalBorder()).BorderForeground(colLine).Padding(0, 1)
	styleInk = lipgloss.NewStyle().Foreground(colInk)
	styleCommand = lipgloss.NewStyle().Foreground(theme.BarAccent).Bold(true)
	styleBarBrand = lipgloss.NewStyle().Foreground(theme.BarAccent).Bold(true)
	styleBarMuted = lipgloss.NewStyle().Foreground(theme.BarMuted)
	styleBarRed = lipgloss.NewStyle().Foreground(theme.BarRed).Bold(true)
	styleBarDim = lipgloss.NewStyle().Foreground(theme.BarLine)
}

// activeTheme is the guarded theme currently applied; the prompt symbol and busy verbs read it.
var activeTheme = builtinThemes[0]

func promptSymbol() string {
	if p := strings.TrimSpace(activeTheme.Prompt); p != "" {
		return p
	}
	return "❯"
}
