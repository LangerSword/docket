package main

import "github.com/charmbracelet/lipgloss"

var (
	colField  = lipgloss.Color("#101b74")
	colBlue   = lipgloss.Color("#1b2bb5")
	colPaper  = lipgloss.Color("#f1ead9")
	colInk    = lipgloss.Color("#0e100d")
	colMuted  = lipgloss.Color("#5b5d52")
	colAccent = lipgloss.Color("#FFD700")
	colPale   = lipgloss.Color("#d6dbff")
	colRed    = lipgloss.Color("#b83425")
	colRedLt  = lipgloss.Color("#ff9a86")
	colMint   = lipgloss.Color("#a9e7bd")
	colGreen  = lipgloss.Color("#2f6347")
	colLine   = lipgloss.Color("#33408f")

	styleBrand  = lipgloss.NewStyle().Foreground(colPaper).Bold(true)
	stylePale   = lipgloss.NewStyle().Foreground(colPale)
	styleMuted  = lipgloss.NewStyle().Foreground(colMuted)
	styleAccent = lipgloss.NewStyle().Foreground(colAccent).Bold(true)
	styleRed    = lipgloss.NewStyle().Foreground(colRed)
	styleRedLt  = lipgloss.NewStyle().Foreground(colRedLt)
	styleMint   = lipgloss.NewStyle().Foreground(colMint)
	styleGreen  = lipgloss.NewStyle().Foreground(colGreen)
	styleDim    = lipgloss.NewStyle().Foreground(colLine)
	styleBold   = lipgloss.NewStyle().Bold(true)

	styleHeader     = lipgloss.NewStyle().Background(colField).Foreground(colPaper).Padding(0, 1)
	styleFooter     = lipgloss.NewStyle().Foreground(colPale)
	stylePaper      = lipgloss.NewStyle().Background(colPaper).Foreground(colInk)
	stylePanel      = stylePaper.Copy().Padding(1, 2)
	styleStamp      = lipgloss.NewStyle().Foreground(colPaper).Background(colRed).Bold(true).Padding(0, 1)
	styleStampGreen = lipgloss.NewStyle().Foreground(colPaper).Background(colGreen).Bold(true).Padding(0, 1)
	styleBadge      = lipgloss.NewStyle().Foreground(colPale).Border(lipgloss.NormalBorder()).BorderForeground(colLine).Padding(0, 1)
	styleInk        = lipgloss.NewStyle().Foreground(colInk)
	styleCommand    = lipgloss.NewStyle().Foreground(colAccent).Bold(true)
)

func stateStyle(state string) lipgloss.Style {
	switch state {
	case "winner":
		return lipgloss.NewStyle().Foreground(colGreen).Bold(true)
	case "guardrail", "blocked", "broken", "losing":
		return lipgloss.NewStyle().Foreground(colRed).Bold(true)
	case "collecting", "inconclusive", "not_ready":
		return lipgloss.NewStyle().Foreground(lipgloss.Color("#7a641d")).Bold(true)
	default:
		return lipgloss.NewStyle().Foreground(colMuted).Bold(true)
	}
}

func stateStamp(state string) string {
	label := stateLabel(state)
	if state == "winner" {
		return styleStampGreen.Render(" " + label + " ")
	}
	return styleStamp.Render(" " + label + " ")
}
