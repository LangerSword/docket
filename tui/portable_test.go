package main

import (
	"os"
	"path/filepath"
	"testing"
)

func TestPortableModeFollowsTheMarkerOrTheEnvironment(t *testing.T) {
	dir := t.TempDir()
	if got := portableDirFor(dir, false); got != "" {
		t.Fatalf("no marker, not portable, got %q", got)
	}
	if got := portableDirFor(dir, true); got != filepath.Join(dir, "docket-data") {
		t.Fatalf("DOCKET_PORTABLE should force it, got %q", got)
	}
	// A directory named like the marker is not the marker.
	if err := os.Mkdir(filepath.Join(dir, "docket-portable"), 0o755); err != nil {
		t.Fatal(err)
	}
	if got := portableDirFor(dir, false); got != "" {
		t.Fatalf("a directory is not a marker file, got %q", got)
	}
	os.Remove(filepath.Join(dir, "docket-portable"))
	if err := os.WriteFile(filepath.Join(dir, "docket-portable"), nil, 0o644); err != nil {
		t.Fatal(err)
	}
	if got := portableDirFor(dir, false); got != filepath.Join(dir, "docket-data") {
		t.Fatalf("marker present, got %q", got)
	}
	if portableDirFor("", true) != "" {
		t.Fatal("an unknown executable directory must not become the current directory")
	}
}

// Everything the program writes must land beside it, and the explicit settings must still win.
func TestPortableModeMovesTheLedgerAndTheConfigBesideTheProgram(t *testing.T) {
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "docket-portable"), nil, 0o644); err != nil {
		t.Fatal(err)
	}
	old := exePath
	exePath = func() (string, error) { return filepath.Join(dir, "docket-tui"), nil }
	t.Cleanup(func() { exePath = old })
	t.Setenv("DOCKET_DESKTOP_HOME", "")
	t.Setenv("DOCKET_LEDGER", "")

	data := filepath.Join(dir, "docket-data")
	if got := ledgerPath(); got != filepath.Join(data, "ledger.jsonl") {
		t.Fatalf("ledger: %s", got)
	}
	if got := userConfigPath(); got != filepath.Join(data, "config.json") {
		t.Fatalf("config: %s", got)
	}
	cfg := UserConfig{Theme: "omh"}
	if err := saveUserConfig(cfg); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join(data, "config.json")); err != nil {
		t.Fatalf("the saved theme must land beside the program: %v", err)
	}

	explicit := filepath.Join(t.TempDir(), "elsewhere")
	t.Setenv("DOCKET_DESKTOP_HOME", explicit)
	if got := ledgerPath(); got != filepath.Join(explicit, "ledger.jsonl") {
		t.Fatalf("DOCKET_DESKTOP_HOME must beat portable mode: %s", got)
	}
	file := filepath.Join(t.TempDir(), "mine.jsonl")
	t.Setenv("DOCKET_LEDGER", file)
	if got := ledgerPath(); got != file {
		t.Fatalf("DOCKET_LEDGER must beat everything: %s", got)
	}
}

func TestARegularRunIsNotPortable(t *testing.T) {
	old := exePath
	exePath = func() (string, error) { return filepath.Join(t.TempDir(), "docket-tui"), nil }
	t.Cleanup(func() { exePath = old })
	t.Setenv("DOCKET_PORTABLE", "")
	if portableDir() != "" {
		t.Fatal("no marker beside the program, so it must use the platform directories")
	}
	t.Setenv("DOCKET_PORTABLE", "0")
	if portableDir() != "" {
		t.Fatal("DOCKET_PORTABLE=0 means off")
	}
}
