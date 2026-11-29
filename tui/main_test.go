package main

import (
	"os"
	"strings"
	"testing"
)

var testSandbox string

// Every test runs against a throwaway home. The TUI reads and writes the user's config, ledger and
// Hermes skins, and an earlier version of one test appended three fake records to the real shared
// ledger because it asked for the ledger path before building a sandboxed model. A sandbox for the
// whole binary means no test, in any order, can reach a real file.
func TestMain(m *testing.M) {
	dir, err := os.MkdirTemp("", "docket-tui-test-")
	if err != nil {
		panic(err)
	}
	testSandbox = dir
	for key, value := range map[string]string{
		"HOME":                dir,
		"XDG_CONFIG_HOME":     dir + "/config",
		"XDG_DATA_HOME":       dir + "/data",
		"DOCKET_DESKTOP_HOME": dir + "/home",
		"HERMES_HOME":         dir + "/hermes",
		"APPDATA":             dir + "/appdata",
		"DOCKET_LEDGER":       "",
	} {
		_ = os.Setenv(key, value)
	}
	code := m.Run()
	_ = os.RemoveAll(dir)
	os.Exit(code)
}

func TestTheTestBinaryNeverSeesTheRealHome(t *testing.T) {
	for name, path := range map[string]string{
		"ledger":      ledgerPath(),
		"config":      userConfigPath(),
		"data dir":    dataDir(),
		"skin dir":    skinDir(),
		"saved theme": userConfigPath(),
	} {
		if !strings.HasPrefix(path, testSandbox) {
			t.Errorf("%s resolves to %s, outside the test sandbox %s", name, path, testSandbox)
		}
	}
}
