package main

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	tea "github.com/charmbracelet/bubbletea"
)

func fixtureRecord(t *testing.T) (Record, pythonFixture) {
	t.Helper()
	f := loadPythonFixture(t)
	var record Record
	if err := json.Unmarshal(f.Record, &record); err != nil {
		t.Fatal(err)
	}
	return record, f
}

func run(t *testing.T, m Model, input string) Model {
	t.Helper()
	m.command.SetValue(input)
	next, _ := m.executeCommand()
	return next.(Model)
}

// Quitting while a ship is in flight would lose the signed record of a change the server may
// already have made. Ctrl+C and the quit command must wait for the answer.
func TestCtrlCAndQuitWaitForAShipInFlight(t *testing.T) {
	m := demoModel(t)
	m.shipping = true
	_, cmd := m.updateKey(tea.KeyMsg{Type: tea.KeyCtrlC})
	if cmd != nil {
		t.Fatal("ctrl+c quit while a ship was in flight")
	}
	next, cmd := m.updateKey(tea.KeyMsg{Type: tea.KeyCtrlC})
	if !strings.Contains(next.(Model).status, "in flight") {
		t.Fatalf("the user should be told why nothing happened: %q", next.(Model).status)
	}
	m = run(t, m, "quit")
	if !strings.Contains(m.status, "in flight") {
		t.Fatalf("quit while shipping: %q", m.status)
	}
	m.shipping = false
	_, cmd = m.updateKey(tea.KeyMsg{Type: tea.KeyCtrlC})
	if cmd == nil || cmd() != tea.Quit() {
		t.Fatal("ctrl+c must quit when nothing is in flight")
	}
}

func TestSubmitShipMarksTheShipInFlightUntilTheAnswerArrives(t *testing.T) {
	m := demoModel(t)
	m.live = true
	m.signingKey = "key"
	m.docket.State = "cleared"
	next, _ := m.submitShip()
	m = next.(Model)
	if !m.shipping {
		t.Fatal("shipping flag not set")
	}
	next, _ = m.Update(shipDoneMsg{err: os.ErrInvalid})
	m = next.(Model)
	if m.shipping || m.shipped {
		t.Fatalf("a refused ship must clear the flag and not count as shipped: shipping=%v shipped=%v", m.shipping, m.shipped)
	}
	if !strings.Contains(m.status, "No flags were changed") {
		t.Fatalf("status: %q", m.status)
	}
}

func TestAShippedReleaseIsSavedToTheLedgerLockedAndVerifiable(t *testing.T) {
	record, fixture := fixtureRecord(t)
	m := demoModel(t)
	m.live = true
	m.docket.State = "cleared"
	m.shipping = true

	next, _ := m.Update(shipDoneMsg{record: record})
	m = next.(Model)
	if m.shipping || !m.shipped {
		t.Fatalf("after a ship: shipping=%v shipped=%v", m.shipping, m.shipped)
	}
	if !strings.Contains(m.status, "saved to") || !strings.Contains(m.status, "ledger.jsonl") {
		t.Fatalf("the status must say where the record went: %q", m.status)
	}
	if m.err != "" {
		t.Fatalf("unexpected error: %s", m.err)
	}
	// What was saved is the signed record byte for byte: it verifies against the Python key.
	entries, _, err := loadLedger(ledgerPath())
	if err != nil || len(entries) != 1 {
		t.Fatalf("ledger: %v %d", err, len(entries))
	}
	if ok, msg := verifyRecord(entries[0].Raw, fixture.Key); !ok {
		t.Fatalf("the saved record no longer verifies: %s", msg)
	}

	// A second ship is locked until the release is checked again.
	m = run(t, m, "ship")
	if m.screen == screenConfirm || !strings.Contains(m.status, "already shipped") {
		t.Fatalf("a shipped release must not offer to ship again: screen=%v status=%q", m.screen, m.status)
	}
	next, _ = m.Update(checkDoneMsg{docket: m.docket})
	m = next.(Model)
	if m.shipped {
		t.Fatal("a fresh check should unlock the release state")
	}
}

func TestALedgerWriteFailureIsReportedNotHidden(t *testing.T) {
	record, _ := fixtureRecord(t)
	blocker := filepath.Join(t.TempDir(), "file-not-dir")
	if err := os.WriteFile(blocker, []byte("x"), 0o600); err != nil {
		t.Fatal(err)
	}
	m := demoModel(t)
	t.Setenv("DOCKET_LEDGER", filepath.Join(blocker, "ledger.jsonl")) // cannot create a file under a file
	m.live = true
	next, _ := m.Update(shipDoneMsg{record: record})
	m = next.(Model)
	if !m.shipped {
		t.Fatal("the ship itself succeeded")
	}
	if !strings.Contains(m.err, "ledger write failed") || !strings.Contains(m.err, "write") {
		t.Fatalf("the user must be told the record was not saved, and how to save it: %q", m.err)
	}
}

func TestLedgerCommandsEndToEnd(t *testing.T) {
	record, fixture := fixtureRecord(t)
	signed, _ := json.Marshal(record)
	m := demoModel(t) // first: it sandboxes the paths that ledgerPath() answers from
	for _, raw := range [][]byte{rec("first"), signed, rec("third")} {
		if _, err := appendLedger(ledgerPath(), raw); err != nil {
			t.Fatal(err)
		}
	}
	m = run(t, m, "ledger")
	if m.screen != screenLedger || len(m.ledger) != 3 {
		t.Fatalf("screen=%v entries=%d err=%q", m.screen, len(m.ledger), m.err)
	}
	if m.ledger[0].Release != "third" {
		t.Fatalf("newest must come first, got %q", m.ledger[0].Release)
	}

	m = run(t, m, "verify")
	if !strings.Contains(m.err, "DOCKET_SIGNING_KEY") {
		t.Fatalf("without a key the user needs to be told how to supply one: %q", m.err)
	}

	m.signingKey = fixture.Key
	m = run(t, m, "verify all")
	if !strings.Contains(m.status, "1 valid, 2 not valid") {
		t.Fatalf("verify all: %q", m.status)
	}
	var verified *LedgerEntry
	for i := range m.ledger {
		if m.ledger[i].Verified == "valid" {
			verified = &m.ledger[i]
		}
	}
	if verified == nil || !verified.Signed || verified.KeyID != keyID(fixture.Key) {
		t.Fatalf("the Python-signed record should verify offline: %+v", verified)
	}
	m.width, m.height = 100, 30
	if out := plain(m.View()); !strings.Contains(out, "✓ verified") || !strings.Contains(out, "unsigned") {
		t.Fatalf("the list should show the unsigned records plainly:\n%s", out)
	}

	m.ledgerIndex = 2
	m = run(t, m, "next")
	if m.ledgerIndex != 0 {
		t.Fatalf("next must wrap, got %d", m.ledgerIndex)
	}
	m = run(t, m, "prev")
	if m.ledgerIndex != 2 {
		t.Fatalf("prev must wrap, got %d", m.ledgerIndex)
	}

	// Paths are case-sensitive: the argument must not be lowercased on its way to the file system.
	upper := filepath.Join(t.TempDir(), "MixedCase")
	if err := os.MkdirAll(upper, 0o700); err != nil {
		t.Fatal(err)
	}
	source := filepath.Join(upper, "Records.JSON")
	if err := os.WriteFile(source, rec("imported"), 0o600); err != nil {
		t.Fatal(err)
	}
	m = run(t, m, "import "+source)
	if m.err != "" || !strings.Contains(m.status, "Imported 1 record") || len(m.ledger) != 4 {
		t.Fatalf("import: err=%q status=%q entries=%d", m.err, m.status, len(m.ledger))
	}
	m = run(t, m, "import")
	if m.err == "" {
		t.Fatal("import without a path must say what is missing")
	}

	m = run(t, m, "back")
	if m.screen != screenHome {
		t.Fatalf("back should leave the ledger, got screen %v", m.screen)
	}
}

func TestACommandPickedOnTheLedgerRunsOnTheLedger(t *testing.T) {
	m := demoModel(t)
	m = run(t, m, "ledger")
	m = run(t, m, "commands")
	for i, item := range m.pickerItems() {
		if item.Label == "verify" {
			m.pickerIndex = i
		}
	}
	next, _ := m.updatePickerKey(key("enter"), "enter")
	m = next.(Model)
	if m.screen != screenLedger {
		t.Fatalf("picking verify on the ledger sent the user to screen %v", m.screen)
	}
}

func TestHelpScrollsAndClosesOnEsc(t *testing.T) {
	m := demoModel(t)
	m = run(t, m, "help")
	m.width, m.height = 44, 16
	seen := ""
	for page := 0; page < 20; page++ {
		seen += plain(m.View())
		next := m.pageScroll(1)
		if next == m.scroll {
			break
		}
		m.scroll = next
	}
	for _, want := range []string{"COMMANDS", "ledger", "themes", "quit", "esc close"} {
		if !strings.Contains(seen, want) {
			t.Errorf("the help sheet never showed %q", want)
		}
	}
	next, _ := m.updateKey(tea.KeyMsg{Type: tea.KeyEsc})
	if next.(Model).screen == screenHelp {
		t.Fatal("esc must close help")
	}
}

func mapKeys(m map[string]bool) []string {
	out := make([]string, 0, len(m))
	for k := range m {
		out = append(out, k)
	}
	return out
}
