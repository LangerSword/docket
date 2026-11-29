package main

import (
	"os"
	"path/filepath"
)

// Portable mode keeps everything beside the program, so a copy on a USB stick takes its profiles,
// theme and ledger with it. It is on when a file named docket-portable sits next to the executable
// (the portable zip ships one) or DOCKET_PORTABLE is set. The desktop app uses the same marker and
// the same folder, so the two programs side by side share one ledger.

const portableMarker = "docket-portable"
const portableData = "docket-data"

// exePath is replaceable so a test can pretend to run from somewhere else.
var exePath = os.Executable

// portableDirFor is the data folder for a program in exeDir, or "" when it is not portable.
func portableDirFor(exeDir string, envFlag bool) string {
	if exeDir == "" {
		return ""
	}
	if !envFlag {
		if info, err := os.Stat(filepath.Join(exeDir, portableMarker)); err != nil || !info.Mode().IsRegular() {
			return ""
		}
	}
	return filepath.Join(exeDir, portableData)
}

func portableDir() string {
	path, err := exePath()
	if err != nil {
		return ""
	}
	flag := os.Getenv("DOCKET_PORTABLE")
	return portableDirFor(filepath.Dir(path), flag != "" && flag != "0")
}
