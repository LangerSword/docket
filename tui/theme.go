package main

import "github.com/charmbracelet/lipgloss"

type Theme struct {
	Name   string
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
}

// The first theme is the skinless default. Hermes dark and light are the seed
// values used by the Hermes TUI: navy canvas, navy surface, warm text, gold
// primary and bronze border. High is the fallback for hostile terminals.
var themeList = []Theme{
	{
		Name: "hermes", Field: "#101014", Paper: "#1a1a2e", Ink: "#FFF8DC",
		Muted: "#9a9aad", Line: "#CD7F32", Accent: "#FFD700", Red: "#ef5350",
		RedLt: "#ffa726", Mint: "#8FBC8F", Green: "#8FBC8F", Pale: "#FFF8DC",
	},
	{
		Name: "hermes-light", Field: "#ffffff", Paper: "#ffffff", Ink: "#3D2F13",
		Muted: "#6b5d45", Line: "#A56628", Accent: "#956E00", Red: "#C14240",
		RedLt: "#A65A00", Mint: "#367E39", Green: "#367E39", Pale: "#3D2F13",
	},
	{
		Name: "paper", Field: "#101b74", Paper: "#f1ead9", Ink: "#0e100d",
		Muted: "#5b5d52", Line: "#33408f", Accent: "#b83425", Red: "#b83425",
		RedLt: "#ff9a86", Mint: "#a9e7bd", Green: "#2f6347", Pale: "#d6dbff",
	},
	{
		Name: "high", Field: "#000000", Paper: "#ffffff", Ink: "#000000",
		Muted: "#bdbdbd", Line: "#5c5c5c", Accent: "#00ff87", Red: "#ff3b30",
		RedLt: "#ff7a70", Mint: "#00ff87", Green: "#00c96a", Pale: "#ffffff",
	},
}

func themeNames() []string {
	names := make([]string, 0, len(themeList))
	for _, theme := range themeList {
		names = append(names, theme.Name)
	}
	return names
}

func themeAt(name string) Theme {
	if name == "ink" {
		name = "hermes"
	}
	for _, theme := range themeList {
		if theme.Name == name {
			return theme
		}
	}
	return themeList[0]
}

func nextTheme(name string) string {
	for i, theme := range themeList {
		if theme.Name == name {
			return themeList[(i+1)%len(themeList)].Name
		}
	}
	return themeList[0].Name
}

func applyTheme(name string) {
	theme := themeAt(name)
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
	stylePanel = stylePaper.Copy().Padding(1, 2)
	styleStamp = lipgloss.NewStyle().Foreground(lipgloss.Color("#000000")).Background(colRed).Bold(true).Padding(0, 1)
	styleStampGreen = lipgloss.NewStyle().Foreground(lipgloss.Color("#000000")).Background(colGreen).Bold(true).Padding(0, 1)
	styleBadge = lipgloss.NewStyle().Foreground(colPale).Border(lipgloss.NormalBorder()).BorderForeground(colLine).Padding(0, 1)
	styleInk = lipgloss.NewStyle().Foreground(colInk)
	styleCommand = lipgloss.NewStyle().Foreground(colAccent).Bold(true)
}
