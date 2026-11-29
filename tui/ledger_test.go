package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func rec(name string) []byte {
	return []byte(`{"tool":"docket","release":"` + name + `","generated_at":"2026-11-29T00:00:00+00:00","environment":"e","aggregate":{"state":"cleared","exit_code":0},"experiments":[],"actor":"t"}`)
}

func TestLedgerAppendPersistsAndReopensInOrder(t *testing.T) {
	path := filepath.Join(t.TempDir(), "sub", "ledger.jsonl")
	for _, name := range []string{"r1", "r2"} {
		if ok, err := appendLedger(path, rec(name)); err != nil || !ok {
			t.Fatalf("append %s: ok=%v err=%v", name, ok, err)
		}
	}
	entries, warnings, err := loadLedger(path)
	if err != nil || len(warnings) != 0 {
		t.Fatalf("reopen: %v %v", err, warnings)
	}
	if len(entries) != 2 || entries[0].Release != "r1" || entries[1].Release != "r2" {
		t.Fatalf("wrong entries: %+v", entries)
	}
	raw, _ := os.ReadFile(path)
	if strings.Count(string(raw), "\n") != 2 {
		t.Fatalf("expected two lines, file is:\n%s", raw)
	}
}

func TestLedgerRefusesDuplicatesEvenWithDifferentNumberFormatting(t *testing.T) {
	path := filepath.Join(t.TempDir(), "l.jsonl")
	if ok, _ := appendLedger(path, []byte(`{"n": 179.0}`)); !ok {
		t.Fatal("first append refused")
	}
	if ok, _ := appendLedger(path, []byte(`{"n":179}`)); ok {
		t.Fatal("179 and 179.0 are the same record and must not be stored twice")
	}
}

func TestLedgerReportsBadLinesWithNumbersAndKeepsThemOnDisk(t *testing.T) {
	path := filepath.Join(t.TempDir(), "l.jsonl")
	content := string(rec("a")) + "\n\nnot json\n[1]\n" + string(rec("b")) // no trailing newline
	if err := os.WriteFile(path, []byte(content), 0o600); err != nil {
		t.Fatal(err)
	}
	entries, warnings, _ := loadLedger(path)
	if len(entries) != 2 || len(warnings) != 2 {
		t.Fatalf("entries=%d warnings=%v", len(entries), warnings)
	}
	if !strings.Contains(warnings[0], ":3:") || !strings.Contains(warnings[1], ":4:") {
		t.Fatalf("warnings must carry line numbers: %v", warnings)
	}
	// The next append must not glue itself onto the unterminated last line.
	if ok, err := appendLedger(path, rec("c")); err != nil || !ok {
		t.Fatal(err)
	}
	after, _, _ := loadLedger(path)
	if len(after) != 3 {
		t.Fatalf("append glued onto the last line: %d entries", len(after))
	}
	raw, _ := os.ReadFile(path)
	if !strings.Contains(string(raw), "not json") {
		t.Fatal("an unreadable line was rewritten away")
	}
}

func TestLedgerImportAcceptsRecordArrayAndJSONL(t *testing.T) {
	dir := t.TempDir()
	dest := filepath.Join(dir, "l.jsonl")
	write := func(name, body string) string {
		p := filepath.Join(dir, name)
		if err := os.WriteFile(p, []byte(body), 0o600); err != nil {
			t.Fatal(err)
		}
		return p
	}
	if a, s, err := importLedger(dest, write("one.json", "{\n \"release\": \"x\"\n}")); err != nil || a != 1 || s != 0 {
		t.Fatalf("single: %d %d %v", a, s, err)
	}
	if a, s, err := importLedger(dest, write("many.json", `[{"release":"x"},{"release":"y"}]`)); err != nil || a != 1 || s != 1 {
		t.Fatalf("array: %d %d %v", a, s, err)
	}
	if a, s, err := importLedger(dest, write("lines.jsonl", `{"release":"p"}`+"\n"+`{"release":"q"}`+"\n")); err != nil || a != 2 || s != 0 {
		t.Fatalf("jsonl: %d %d %v", a, s, err)
	}
	if _, _, err := importLedger(dest, write("junk.txt", "hello")); err == nil {
		t.Fatal("junk must be refused")
	}
	if entries, _, _ := loadLedger(dest); len(entries) != 4 {
		t.Fatalf("expected 4 stored, got %d", len(entries))
	}
}

func TestHostileRecordTextIsBoundedDefangedAndNeverBlanksTheRecord(t *testing.T) {
	raw := `{"release":"` + strings.Repeat("A", 200000) + `","actor":"a\u0000b\u0007c\u202ed","generated_at":5,` +
		`"experiments":"nope","signature":"x","aggregate":{"state":7},"environment":"prod"}`
	e, err := entryFromRaw([]byte(raw))
	if err != nil {
		t.Fatal(err)
	}
	if got := len([]rune(e.Release)); got != maxFieldRunes+1 || !strings.HasSuffix(e.Release, "…") {
		t.Fatalf("release not bounded: %d runes", got)
	}
	if e.Actor != "a·b·c·d" {
		t.Fatalf("control and bidi characters must be replaced, got %q", e.Actor)
	}
	if e.GeneratedAt != "5" || e.State != "7" {
		t.Fatalf("a wrongly-typed field should still show, got %q / %q", e.GeneratedAt, e.State)
	}
	if e.Environment != "prod" {
		t.Fatal("one bad field blanked a good one")
	}
	if e.Signed {
		t.Fatal("a signature that is not an object must not count as signed")
	}
}

func TestLedgerVerifiesOfflineAgainstThePythonSignature(t *testing.T) {
	f := loadPythonFixture(t)
	entry, err := entryFromRaw(f.Record)
	if err != nil {
		t.Fatal(err)
	}
	verifyEntry(&entry, f.Key)
	if entry.Verified != "valid" {
		t.Fatalf("genuine record: %s %s", entry.Verified, entry.Message)
	}
	verifyEntry(&entry, "wrong")
	if entry.Verified != "invalid" {
		t.Fatal("wrong key must not verify")
	}
	if !entry.Signed || entry.KeyID != keyID(f.Key) {
		t.Fatalf("signature facts wrong: signed=%v key=%s", entry.Signed, entry.KeyID)
	}
}

func TestLedgerPathHonoursOverrides(t *testing.T) {
	t.Setenv("DOCKET_LEDGER", "")
	home := filepath.Join(t.TempDir(), "docket-home-x")
	t.Setenv("DOCKET_DESKTOP_HOME", home)
	if got, want := ledgerPath(), filepath.Join(home, "ledger.jsonl"); got != want {
		t.Fatalf("got %s, want %s", got, want)
	}
	explicit := filepath.Join(t.TempDir(), "explicit.jsonl")
	t.Setenv("DOCKET_LEDGER", explicit)
	if got := ledgerPath(); got != explicit {
		t.Fatalf("got %s, want %s", got, explicit)
	}
}

func TestSanitize(t *testing.T) {
	if got := sanitize("日本語", 10); got != "日本語" {
		t.Fatalf("multibyte text must pass through: %q", got)
	}
	if got := sanitize(strings.Repeat("x", 300), 50); len([]rune(got)) != 51 {
		t.Fatalf("not bounded: %d", len([]rune(got)))
	}
	if got := sanitize("a\x1b[31mred\x00", 40); strings.ContainsAny(got, "\x1b\x00") {
		t.Fatalf("an escape sequence got through: %q", got)
	}
}
