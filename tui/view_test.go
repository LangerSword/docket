package main

import (
	"encoding/json"
	"strings"
	"testing"

	tea "github.com/charmbracelet/bubbletea"
)

func demoModel(t *testing.T) Model {
	t.Helper()
	// NewModel reads the saved theme and profiles, and several commands save them or append to
	// the ledger. Point all of it at a throwaway directory so a test run never edits the real ones.
	sandbox := t.TempDir()
	t.Setenv("XDG_CONFIG_HOME", sandbox)
	t.Setenv("HOME", sandbox)
	t.Setenv("DOCKET_DESKTOP_HOME", sandbox)
	t.Setenv("DOCKET_LEDGER", "")
	var demo DemoFile
	if err := json.Unmarshal(demoBytes, &demo); err != nil {
		t.Fatal(err)
	}
	return NewModel(demo, "http://127.0.0.1:8765", "demo/docket.release.toml")
}

func TestRendersAtTerminalSizes(t *testing.T) {
	for _, size := range []struct {
		width, height int
	}{
		{120, 36}, {100, 30}, {80, 24}, {60, 20},
	} {
		m := demoModel(t)
		m.width, m.height = size.width, size.height
		out := m.View()
		if out == "" {
			t.Fatalf("%dx%d rendered empty", size.width, size.height)
		}
		if !strings.Contains(out, "BLOCKED") && !strings.Contains(out, "blocked") {
			t.Fatalf("%dx%d lost the release state:\n%s", size.width, size.height, out)
		}
		if strings.Contains(out, "\x00") {
			t.Fatalf("%dx%d contains a null", size.width, size.height)
		}
	}
}

func TestDemoCaseSwitching(t *testing.T) {
	m := demoModel(t)
	m.width, m.height = 120, 36
	m.screen = screenDecision
	m.command.SetValue("case 17")
	next, _ := m.executeCommand()
	m = next.(Model)
	if m.index != 1 {
		t.Fatalf("expected index 1, got %d", m.index)
	}
	if !strings.Contains(m.View(), "EXPRESS") && !strings.Contains(m.View(), "express") {
		t.Fatalf("second case not visible:\n%s", m.View())
	}
}

func TestAuditToggleAndTheme(t *testing.T) {
	m := demoModel(t)
	m.screen = screenDecision
	m.command.SetValue("audit")
	next, _ := m.executeCommand()
	m = next.(Model)
	if !m.auditOpen {
		t.Fatal("audit did not expand")
	}
	m.command.SetValue("audit")
	next, _ = m.executeCommand()
	m = next.(Model)
	if m.auditOpen {
		t.Fatal("audit did not fold")
	}
	before := m.theme
	if nextTheme(before) == before {
		t.Fatal("theme did not change")
	}
}

func TestConnectWizardAdvances(t *testing.T) {
	m := demoModel(t)
	m.screen = screenConnect
	m.connectStep = 0
	m.form[0].SetValue("http://127.0.0.1:8765")
	m.form[1].SetValue("http://localhost:8000")
	next, _ := m.nextConnectStep()
	m = next.(Model)
	if m.connectStep != 1 {
		t.Fatalf("expected step 1, got %d", m.connectStep)
	}
	if m.formFocus != 2 {
		t.Fatalf("expected focus on the environment field, got %d", m.formFocus)
	}
}

func TestConnectFormRejectsIncompleteTarget(t *testing.T) {
	m := demoModel(t)
	m.screen = screenConnect
	m.connectStep = 0
	m.form[0].SetValue("http://127.0.0.1:8765")
	m.form[1].SetValue("")
	next, _ := m.submitConnect()
	m = next.(Model)
	if m.err == "" {
		t.Fatal("incomplete form should be rejected")
	}
}

func TestShipIsLockedForBlockedRelease(t *testing.T) {
	m := demoModel(t)
	m.live = true
	m.docket.State = "blocked"
	next, _ := m.startShip()
	m = next.(Model)
	if m.screen == screenConfirm {
		t.Fatal("blocked release opened the ship confirm")
	}
	if !strings.Contains(m.status, "locked") {
		t.Fatalf("expected locked status, got %q", m.status)
	}
}

func key(s string) tea.KeyMsg {
	return tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune(s)}
}
func TestCommandFocusAndDemo(t *testing.T) {
	m := demoModel(t)
	if m.palette || m.command.Focused() {
		t.Fatal("the typed prompt must be closed until asked for")
	}
	next, _ := m.updateKey(key(":"))
	m = next.(Model)
	if !m.palette || !m.command.Focused() {
		t.Fatal(": should open and focus the prompt")
	}
	m.command.SetValue("demo")
	next, _ = m.executeCommand()
	m = next.(Model)
	if !m.busy {
		t.Fatalf("demo did not start: screen=%v status=%q err=%q", m.screen, m.status, m.err)
	}
}

func TestCommandSearchFiltersCases(t *testing.T) {
	m := demoModel(t)
	m.screen = screenDecision
	m.command.SetValue("search express")
	next, _ := m.executeCommand()
	m = next.(Model)
	if len(m.visibleCases()) != 1 {
		t.Fatalf("expected one matching case, got %d", len(m.visibleCases()))
	}
	c, _ := m.currentCase()
	if c == nil || c.ID != 17 {
		t.Fatalf("expected case 17, got %+v", c)
	}
	m.command.SetValue("search")
	next, _ = m.executeCommand()
	m = next.(Model)
	if len(m.visibleCases()) != 2 {
		t.Fatalf("filter did not clear")
	}
}
