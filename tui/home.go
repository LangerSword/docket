package main

import (
	"fmt"
	"os"
	"strings"
	"time"

	tea "github.com/charmbracelet/bubbletea"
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
