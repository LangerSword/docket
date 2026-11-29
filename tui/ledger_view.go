package main

import (
	"fmt"
	"os"
	"strings"

	tea "github.com/charmbracelet/bubbletea"
)

func pluralS(n int) string {
	if n == 1 {
		return ""
	}
	return "s"
}

// shortTime turns 2026-11-29T14:02:11.123+00:00 into 2026-11-29 14:02:11 UTC. The text is
// untrusted, so it is cut by runes, never by bytes.
func shortTime(iso string) string {
	runes := []rune(iso)
	if len(runes) < 19 {
		return iso
	}
	head := strings.Replace(string(runes[:19]), "T", " ", 1)
	if strings.HasSuffix(iso, "Z") || strings.HasSuffix(iso, "+00:00") {
		return head + " UTC"
	}
	return head
}

func (m Model) openLedger() (tea.Model, tea.Cmd) {
	path := ledgerPath()
	entries, warnings, err := loadLedger(path)
	if err != nil {
		m.err = "Cannot read the ledger: " + sanitize(err.Error(), 120)
		return m, nil
	}
	// Newest first.
	for i, j := 0, len(entries)-1; i < j; i, j = i+1, j-1 {
		entries[i], entries[j] = entries[j], entries[i]
	}
	m.ledger, m.ledgerWarn, m.ledgerIndex = entries, warnings, 0
	m.screen = screenLedger
	m.scroll = 0
	m.err = ""
	m.focusCommand()
	m.status = fmt.Sprintf("%d record%s in %s", len(entries), pluralS(len(entries)), path)
	return m, nil
}

func (m Model) importIntoLedger(path string) (tea.Model, tea.Cmd) {
	if strings.TrimSpace(path) == "" {
		m.err = "Give the file to import: import <path>"
		return m, nil
	}
	added, skipped, err := importLedger(ledgerPath(), path)
	if err != nil {
		m.err = "Import failed: " + sanitize(err.Error(), 140)
		return m, nil
	}
	next, _ := m.openLedger()
	m = next.(Model)
	m.status = fmt.Sprintf("Imported %d record%s, skipped %d duplicate%s.", added, pluralS(added), skipped, pluralS(skipped))
	return m, nil
}

func (m Model) signingKeyForVerify() string {
	if key := strings.TrimSpace(m.signingKey); key != "" {
		return key
	}
	return strings.TrimSpace(os.Getenv("DOCKET_SIGNING_KEY"))
}

func (m Model) verifyLedger() (tea.Model, tea.Cmd) { return m.verifyLedgerArg("") }

// verifyLedgerArg checks the selected record, or every record for "all". It runs on this machine;
// the signing key is never sent anywhere.
func (m Model) verifyLedgerArg(arg string) (tea.Model, tea.Cmd) {
	if len(m.ledger) == 0 {
		m.status = "The ledger is empty."
		return m, nil
	}
	key := m.signingKeyForVerify()
	if key == "" {
		m.err = "Set DOCKET_SIGNING_KEY, or type new and add a signing key, to verify."
		return m, nil
	}
	m.err = ""
	if arg == "all" {
		valid := 0
		for i := range m.ledger {
			verifyEntry(&m.ledger[i], key)
			if m.ledger[i].Verified == "valid" {
				valid++
			}
		}
		m.status = fmt.Sprintf("Verified here: %d valid, %d not valid.", valid, len(m.ledger)-valid)
		return m, nil
	}
	m.ledgerIndex = clamp(m.ledgerIndex, 0, len(m.ledger)-1)
	verifyEntry(&m.ledger[m.ledgerIndex], key)
	m.status = m.ledger[m.ledgerIndex].Message
	return m, nil
}

func verificationBadge(e LedgerEntry) string {
	switch {
	case !e.Signed:
		return styleMuted.Render("unsigned")
	case e.Verified == "valid":
		return styleGreen.Render("✓ verified")
	case e.Verified == "invalid":
		return styleRed.Render("✗ NOT VALID")
	}
	return styleMuted.Render("signed · unchecked")
}

// loadHistory reads the shared ledger for the release tab's history card. A missing or unreadable
// ledger is simply no history; the ledger tab is where problems with the file are reported.
func (m *Model) loadHistory() {
	entries, _, err := loadLedger(ledgerPath())
	if err != nil {
		m.history = nil
		return
	}
	for i, j := 0, len(entries)-1; i < j; i, j = i+1, j-1 {
		entries[i], entries[j] = entries[j], entries[i]
	}
	m.history = entries
}
