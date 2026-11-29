package main

// The signed-record ledger: one JSON object per line, append-only, the same file the Python CLI
// (`docket ledger`, `--ledger`) and the desktop app read and extend. Lines that cannot be read are
// reported with their number and skipped; they are never rewritten.

import (
	"bytes"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"strings"
)

type LedgerEntry struct {
	Raw         json.RawMessage
	ID          string
	Release     string
	Environment string
	Actor       string
	GeneratedAt string
	State       string
	KeyID       string
	Signed      bool
	Experiments int
	// Verified is "", "valid" or "invalid". Message is the verifier's own wording.
	Verified string
	Message  string
}

// dataDir matches the desktop app's directory (the Rust `directories` crate), so both programs
// share one ledger. DOCKET_DESKTOP_HOME moves everything into one directory for both.
func dataDir() string {
	if v := os.Getenv("DOCKET_DESKTOP_HOME"); v != "" {
		return v
	}
	if dir := portableDir(); dir != "" {
		return dir
	}
	home, _ := os.UserHomeDir()
	switch runtime.GOOS {
	case "windows":
		return filepath.Join(os.Getenv("APPDATA"), "langersword", "Docket", "data")
	case "darwin":
		return filepath.Join(home, "Library", "Application Support", "in.langersword.Docket")
	}
	if xdg := os.Getenv("XDG_DATA_HOME"); filepath.IsAbs(xdg) {
		return filepath.Join(xdg, "docket")
	}
	return filepath.Join(home, ".local", "share", "docket")
}

func ledgerPath() string {
	if v := os.Getenv("DOCKET_LEDGER"); v != "" {
		return v
	}
	return filepath.Join(dataDir(), "ledger.jsonl")
}

const maxFieldRunes = 120

func text(m map[string]any, key string) string {
	switch v := m[key].(type) {
	case nil:
		return ""
	case string:
		return sanitize(v, maxFieldRunes)
	default:
		return sanitize(fmt.Sprint(v), maxFieldRunes)
	}
}

// entryFromRaw builds a display entry field by field, so one wrongly-typed field blanks only
// itself and never the whole record. Every string is sanitized; Raw stays untouched.
func entryFromRaw(raw []byte) (LedgerEntry, error) {
	record, err := decodeObject(raw)
	if err != nil {
		return LedgerEntry{}, err
	}
	entry := LedgerEntry{
		Raw:         append(json.RawMessage(nil), raw...),
		ID:          fingerprint(raw),
		Release:     text(record, "release"),
		Environment: text(record, "environment"),
		Actor:       text(record, "actor"),
		GeneratedAt: text(record, "generated_at"),
	}
	if aggregate, ok := record["aggregate"].(map[string]any); ok {
		entry.State = text(aggregate, "state")
	}
	if sig, ok := record[signatureField].(map[string]any); ok {
		entry.Signed = true
		entry.KeyID = text(sig, "key_id")
	}
	if experiments, ok := record["experiments"].([]any); ok {
		entry.Experiments = len(experiments)
	}
	return entry, nil
}

func parseLedger(content, origin string) ([]LedgerEntry, []string) {
	var entries []LedgerEntry
	var warnings []string
	for i, line := range strings.Split(content, "\n") {
		line = strings.TrimSpace(line)
		if line == "" {
			continue
		}
		entry, err := entryFromRaw([]byte(line))
		if err != nil {
			warnings = append(warnings, fmt.Sprintf("%s:%d: %s", origin, i+1, sanitize(err.Error(), 80)))
			continue
		}
		entries = append(entries, entry)
	}
	return entries, warnings
}

func loadLedger(path string) ([]LedgerEntry, []string, error) {
	data, err := os.ReadFile(path)
	if os.IsNotExist(err) {
		return nil, nil, nil
	}
	if err != nil {
		return nil, nil, err
	}
	entries, warnings := parseLedger(string(data), path)
	return entries, warnings, nil
}

// appendLedger stores one record. It returns false when an identical record is already there.
func appendLedger(path string, raw []byte) (bool, error) {
	record, err := decodeObject(raw)
	if err != nil || record == nil {
		return false, fmt.Errorf("not a record: %v", err)
	}
	existing, _, err := loadLedger(path)
	if err != nil {
		return false, err
	}
	id := fingerprint(raw)
	for _, e := range existing {
		if e.ID == id {
			return false, nil
		}
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		return false, err
	}
	var line bytes.Buffer
	if err := json.Compact(&line, raw); err != nil {
		return false, err
	}
	// Keep the file line-oriented even if a previous writer left no final newline.
	if prior, err := os.ReadFile(path); err == nil && len(prior) > 0 && prior[len(prior)-1] != '\n' {
		line.Reset()
		line.WriteByte('\n')
		if err := json.Compact(&line, raw); err != nil {
			return false, err
		}
	}
	line.WriteByte('\n')
	f, err := os.OpenFile(path, os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0o600)
	if err != nil {
		return false, err
	}
	defer f.Close()
	if _, err := f.Write(line.Bytes()); err != nil {
		return false, err
	}
	return true, f.Sync()
}

// importLedger reads a JSONL ledger, a single record or an array of records.
func importLedger(dest, source string) (added, skipped int, err error) {
	data, err := os.ReadFile(source)
	if err != nil {
		return 0, 0, err
	}
	var records [][]byte
	trimmed := bytes.TrimSpace(data)
	switch {
	case len(trimmed) > 0 && trimmed[0] == '[':
		var items []json.RawMessage
		if err := json.Unmarshal(trimmed, &items); err != nil {
			return 0, 0, fmt.Errorf("%s: %v", source, err)
		}
		for _, item := range items {
			records = append(records, item)
		}
	case bytes.IndexByte(trimmed, '\n') < 0 || json.Valid(trimmed):
		records = [][]byte{trimmed}
	default:
		for _, line := range bytes.Split(trimmed, []byte("\n")) {
			if line = bytes.TrimSpace(line); len(line) > 0 {
				records = append(records, line)
			}
		}
	}
	if len(records) == 0 {
		return 0, 0, fmt.Errorf("%s: no records found", source)
	}
	for _, record := range records {
		ok, err := appendLedger(dest, record)
		if err != nil {
			return added, skipped, err
		}
		if ok {
			added++
		} else {
			skipped++
		}
	}
	return added, skipped, nil
}

// verifyEntry checks one entry's signature on this machine; the key never leaves it.
func verifyEntry(e *LedgerEntry, key string) {
	ok, message := verifyRecord(e.Raw, key)
	e.Message = sanitize(message, 200)
	if ok {
		e.Verified = "valid"
	} else {
		e.Verified = "invalid"
	}
}

// sanitize makes untrusted text safe to draw: bounded length, no control characters, and no
// bidirectional overrides (which can make one string read as another).
func sanitize(s string, max int) string {
	var b strings.Builder
	count := 0
	for _, r := range s {
		if count >= max {
			b.WriteRune('…')
			break
		}
		count++
		switch {
		case r < 0x20 || r == 0x7f || (r >= 0x80 && r < 0xa0),
			r >= 0x202a && r <= 0x202e, r >= 0x2066 && r <= 0x2069:
			b.WriteRune('·')
		default:
			b.WriteRune(r)
		}
	}
	return b.String()
}
