package main

import (
	"fmt"
	"os"
	"strings"
	"time"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"
)

type homeKind int

const (
	homeDemo homeKind = iota
	homeProfile
	homeNew
)

type homeEntry struct {
	Kind   homeKind
	Name   string
	Detail string
}

func (m Model) homeEntries() []homeEntry {
	entries := []homeEntry{{
		Kind:   homeDemo,
		Name:   "demo",
		Detail: fmt.Sprintf("recorded release  ·  %s", strings.ToLower(m.demo.Release.State)),
	}}
	for _, profile := range m.config.Profiles {
		entries = append(entries, homeEntry{
			Kind:   homeProfile,
			Name:   profile.Name,
			Detail: strings.TrimPrefix(strings.TrimPrefix(profile.Base, "https://"), "http://"),
		})
	}
	entries = append(entries, homeEntry{Kind: homeNew, Name: "new connection", Detail: "API, target, release"})
	return entries
}

func (m Model) homeView(height int) string {
	entries := m.homeEntries()
	if m.homeIndex >= len(entries) {
		m.homeIndex = len(entries) - 1
	}
	width := min(88, max(52, m.width-8))
	logo := []string{
		"  ██████╗  ██████╗  ██████╗██╗  ██╗███████╗████████╗",
		"  ██╔══██╗██╔═══██╗██╔════╝██║ ██╔╝██╔════╝╚══██╔══╝",
		"  ██║  ██║██║   ██║██║     █████╔╝ █████╗     ██║   ",
		"  ██║  ██║██║   ██║██║     ██╔═██╗ ██╔══╝     ██║   ",
		"  ██████╔╝╚██████╔╝╚██████╗██║  ██╗███████╗   ██║   ",
		"  ╚═════╝  ╚═════╝  ╚═════╝╚═╝  ╚═╝╚══════╝   ╚═╝   ",
	}
	var lines []string
	switch {
	case m.width >= 116:
		for _, line := range logo {
			lines = append(lines, styleBrand.Render(fitLine(line, width-4)))
		}
		lines = append(lines, styleMuted.Render("  release decisions for Flagsmith experiments"))
	case width >= 58:
		lines = append(lines, styleAccent.Render("  docket"))
		lines = append(lines, styleMuted.Render(fitLine("  release decisions for Flagsmith experiments", width-8)))
		lines = append(lines, styleDim.Render("  "+strings.Repeat("─", max(8, width-12))))
	default:
		lines = append(lines, styleBrand.Render("  docket."))
		lines = append(lines, styleMuted.Render("  release decisions"))
	}
	lines = append(lines, "")

	if m.width >= 96 {
		leftWidth := min(40, width/2)
		rightWidth := width - leftWidth - 1
		left := m.homeRail(leftWidth, height-9)
		right := m.homeStartCard(rightWidth, height-9)
		lines = append(lines, lipgloss.JoinHorizontal(lipgloss.Top, left, styleDim.Render("│"), right))
	} else {
		lines = append(lines, m.homeRail(width-4, height-8))
		lines = append(lines, "")
		lines = append(lines, styleMuted.Render(fitLine("  enter  n new  t theme  ? help  q", width-4)))
	}
	panel := stylePanel.Width(max(20, width-4)).Render(strings.Join(lines, "\n"))
	body := lipgloss.Place(max(1, m.width-1), height, lipgloss.Center, lipgloss.Top, panel)
	return body
}

func (m Model) homeRail(width, height int) string {
	entries := m.homeEntries()
	lines := []string{styleMuted.Render("  PROFILES"), ""}
	for i, entry := range entries {
		marker := "  "
		if i == m.homeIndex {
			marker = styleRed.Render("▌ ")
		}
		line := marker + styleBold.Render(entry.Name)
		if entry.Kind == homeProfile {
			line += styleMuted.Render("  live target")
		}
		lines = append(lines, fitLine(line, width))
		lines = append(lines, styleMuted.Render(fitLine("   "+entry.Detail, width)))
		if i != len(entries)-1 {
			lines = append(lines, "")
		}
	}
	for len(lines) < height {
		lines = append(lines, "")
	}
	return strings.Join(lines[:min(len(lines), height)], "\n")
}

func (m Model) homeStartCard(width, height int) string {
	lines := []string{
		styleMuted.Render("  START HERE"),
		"",
		"  " + styleBold.Render("Open the recorded docket"),
		"  " + styleMuted.Render("See a blocked release without a server."),
		"",
		"  " + styleAccent.Render("demo") + styleMuted.Render("   open the recorded docket"),
		"  " + styleAccent.Render("new") + styleMuted.Render("    start a connection"),
		"  " + styleAccent.Render("open <profile>") + styleMuted.Render("  connect a saved target"),
		"",
		"  " + styleBold.Render("Already have a profile?"),
		"  " + styleMuted.Render("Select it on the left. Tokens are read from"),
		"  " + styleMuted.Render("DOCKET_TOKEN, never from this list."),
		"",
		"  " + styleMuted.Render("theme  ") + stylePale.Render(m.theme),
		"  " + styleMuted.Render("config ") + stylePale.Render(userConfigPath()),
	}
	for len(lines) < height {
		lines = append(lines, "")
	}
	return strings.Join(lines[:min(len(lines), height)], "\n")
}

func (m Model) openHomeSelection() (tea.Model, tea.Cmd) {
	entries := m.homeEntries()
	if len(entries) == 0 {
		return m, nil
	}
	if m.homeIndex >= len(entries) {
		m.homeIndex = len(entries) - 1
	}
	entry := entries[m.homeIndex]
	switch entry.Kind {
	case homeDemo:
		m.busy = true
		m.err = ""
		m.status = "Opening the recorded docket..."
		return m, tea.Batch(m.spinner.Tick, tea.Tick(420*time.Millisecond, func(time.Time) tea.Msg {
			return demoDoneMsg{}
		}))
	case homeNew:
		m.blurCommand()
		m.form = newConnectForm(m.apiBase, m.configPath)
		m.connectStep = 0
		m.profileName = "local"
		m.screen = screenConnect
		m.err = ""
		m.status = "New connection. Start with the API and the Flagsmith target."
		m.focusConnectStep()
		return m, nil
	default:
		profile, ok := m.config.profile(entry.Name)
		if !ok {
			m.err = "profile disappeared"
			return m, nil
		}
		m.profileName = profile.Name
		m.form = newConnectForm(profile.API, profile.Config)
		m.form[1].SetValue(profile.Base)
		m.form[2].SetValue(profile.Environment)
		m.form[4].SetValue(profile.Config)
		m.form[6].SetValue(profile.Name)
		m.apiBase = profile.API
		m.client = newClient(profile.API)
		m.configPath = profile.Config
		configText, readErr := os.ReadFile(profile.Config)
		if readErr != nil {
			m.connectStep = 2
			m.screen = screenConnect
			m.err = "Profile config is missing: " + readErr.Error()
			m.status = "Fix the release config path for this profile."
			m.focusConnectStep()
			return m, nil
		}
		m.target = Target{
			API:         profile.API,
			Base:        profile.Base,
			Environment: profile.Environment,
			Token:       os.Getenv("DOCKET_TOKEN"),
			Config:      string(configText),
			EventsURL:   strings.TrimRight(profile.Base, "/") + "/api/",
		}
		if m.target.Token == "" {
			m.blurCommand()
			m.connectStep = 1
			m.screen = screenConnect
			m.err = ""
			m.status = "Profile loaded. Add the admin token to run the check."
			m.focusConnectStep()
			return m, nil
		}
		m.startCheck()
		return m, nil
	}
}

func centerText(text string, width int) string {
	text = fitLine(text, width)
	pad := max(0, width-lipgloss.Width(text))
	left := pad / 2
	return strings.Repeat(" ", left) + text + strings.Repeat(" ", pad-left)
}
