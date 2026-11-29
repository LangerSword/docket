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

	// Header, footer and prompt text sits on the canvas, not on a panel; see guarded().
	styleBarBrand = lipgloss.NewStyle().Foreground(colAccent).Bold(true)
	styleBarMuted = lipgloss.NewStyle().Foreground(colMuted)
	styleBarRed   = lipgloss.NewStyle().Foreground(colRed).Bold(true)
	styleBarDim   = lipgloss.NewStyle().Foreground(colLine)

	styleHeader       = lipgloss.NewStyle().Background(colField).Foreground(colPaper).Padding(0, 1)
	styleFooter       = lipgloss.NewStyle().Foreground(colPale)
	stylePaper        = lipgloss.NewStyle().Background(colPaper).Foreground(colInk)
	stylePanel        = stylePaper.Copy().Padding(1, 2)
	styleStamp        = lipgloss.NewStyle().Foreground(colPaper).Background(colRed).Bold(true).Padding(0, 1)
	styleStampGreen   = lipgloss.NewStyle().Foreground(colPaper).Background(colGreen).Bold(true).Padding(0, 1)
	styleStampWarn    = lipgloss.NewStyle().Foreground(colInk).Background(colRedLt).Bold(true).Padding(0, 1)
	styleStampNeutral = lipgloss.NewStyle().Foreground(colInk).Background(colMuted).Bold(true).Padding(0, 1)
	styleBadge        = lipgloss.NewStyle().Foreground(colPale).Border(lipgloss.NormalBorder()).BorderForeground(colLine).Padding(0, 1)
	styleInk          = lipgloss.NewStyle().Foreground(colInk)
	styleCommand      = lipgloss.NewStyle().Foreground(colAccent).Bold(true)
)

// stateTone sorts every release, case and record state into good, bad or waiting. "cleared" and
// "winner" are the good outcomes; the verdict is always also written out as text.
func stateTone(state string) string {
	switch state {
	case "winner", "cleared", "pass":
		return "good"
	case "guardrail", "blocked", "broken", "losing", "block":
		return "bad"
	case "collecting", "inconclusive", "not_ready", "warn", "manual":
		return "warn"
	}
	return "neutral"
}

func stateStyle(state string) lipgloss.Style {
	switch stateTone(state) {
	case "good":
		return lipgloss.NewStyle().Foreground(colGreen).Bold(true)
	case "bad":
		return lipgloss.NewStyle().Foreground(colRed).Bold(true)
	case "warn":
		return lipgloss.NewStyle().Foreground(colRedLt).Bold(true)
	}
	return lipgloss.NewStyle().Foreground(colMuted).Bold(true)
}

func stateStamp(state string) string {
	label := " " + stateLabel(state) + " "
	switch stateTone(state) {
	case "good":
		return styleStampGreen.Render(label)
	case "warn":
		return styleStampWarn.Render(label)
	case "bad":
		return styleStamp.Render(label)
	}
	return styleStampNeutral.Render(label)
}
