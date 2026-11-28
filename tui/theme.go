package main

import "github.com/charmbracelet/lipgloss"

type Theme struct {
	Name  string
	Field lipgloss.Color
	Paper lipgloss.Color
	Ink   lipgloss.Color
	Muted lipgloss.Color
	Line  lipgloss.Color
	Red   lipgloss.Color
	RedLt lipgloss.Color
	Mint  lipgloss.Color
	Green lipgloss.Color
	Pale  lipgloss.Color
}

var themeList = []Theme{
	{
		Name:  "paper",
		Field: "#101b74", Paper: "#f1ead9", Ink: "#0e100d", Muted: "#5b5d52",
		Line: "#33408f", Red: "#b83425", RedLt: "#ff9a86", Mint: "#a9e7bd",
		Green: "#2f6347", Pale: "#d6dbff",
	},
	{
		Name:  "ink",
		Field: "#08090d", Paper: "#d7d9e8", Ink: "#0b0c10", Muted: "#8a8fa3",
		Line: "#2b2f45", Red: "#ff7b68", RedLt: "#ff9d91", Mint: "#8de3b0",
		Green: "#72d39a", Pale: "#b9bed4",
	},
	{
		Name:  "high",
		Field: "#000000", Paper: "#ffffff", Ink: "#000000", Muted: "#bdbdbd",
		Line: "#5c5c5c", Red: "#ff3b30", RedLt: "#ff7a70", Mint: "#00ff87",
		Green: "#00c96a", Pale: "#ffffff",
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
	colRed = theme.Red
	colRedLt = theme.RedLt
	colMint = theme.Mint
	colGreen = theme.Green
	colPale = theme.Pale
	colBlue = theme.Line

	styleBrand = lipgloss.NewStyle().Foreground(colPaper).Bold(true)
	stylePale = lipgloss.NewStyle().Foreground(colPale)
	styleMuted = lipgloss.NewStyle().Foreground(colMuted)
	styleRed = lipgloss.NewStyle().Foreground(colRed)
	styleRedLt = lipgloss.NewStyle().Foreground(colRedLt)
	styleMint = lipgloss.NewStyle().Foreground(colMint)
	styleGreen = lipgloss.NewStyle().Foreground(colGreen)
	styleDim = lipgloss.NewStyle().Foreground(colLine)
	styleBold = lipgloss.NewStyle().Bold(true)

	styleHeader = lipgloss.NewStyle().Background(colField).Foreground(colPaper).Padding(0, 1)
	styleFooter = lipgloss.NewStyle().Foreground(colPale)
	stylePaper = lipgloss.NewStyle().Background(colPaper).Foreground(colInk)
	stylePanel = stylePaper.Copy().Padding(1, 2)
	styleStamp = lipgloss.NewStyle().Foreground(colPaper).Background(colRed).Bold(true).Padding(0, 1)
	styleStampGreen = lipgloss.NewStyle().Foreground(colPaper).Background(colGreen).Bold(true).Padding(0, 1)
	styleBadge = lipgloss.NewStyle().Foreground(colPale).Border(lipgloss.NormalBorder()).BorderForeground(colLine).Padding(0, 1)
	styleInk = lipgloss.NewStyle().Foreground(colInk)
}
