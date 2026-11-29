package main

import (
	_ "embed"
	"encoding/json"
	"fmt"
	"os"
	"strconv"
	"strings"

	tea "github.com/charmbracelet/bubbletea"
)

// version is set at build time: -ldflags "-X main.version=1.2.3". A plain `go build` is "dev".
var version = "dev"

//go:embed demo.json
var demoBytes []byte

//go:embed example.release.toml
var exampleConfig string

func main() {
	var demo DemoFile
	if err := json.Unmarshal(demoBytes, &demo); err != nil {
		fmt.Fprintln(os.Stderr, "docket tui: embedded demo is invalid:", err)
		os.Exit(1)
	}

	apiBase := ""
	configPath := ""
	snapshot := false
	screenName := ""
	themeArg := ""
	width, height := 120, 36
	for i := 1; i < len(os.Args); i++ {
		switch os.Args[i] {
		case "--api":
			if i+1 < len(os.Args) {
				i++
				apiBase = os.Args[i]
			}
		case "--config":
			if i+1 < len(os.Args) {
				i++
				configPath = os.Args[i]
			}
		case "--snapshot":
			snapshot = true
		case "--theme":
			if i+1 < len(os.Args) {
				i++
				themeArg = os.Args[i]
			}
		case "--screen":
			if i+1 < len(os.Args) {
				i++
				screenName = os.Args[i]
			}
		case "--width":
			if i+1 < len(os.Args) {
				i++
				width, _ = strconv.Atoi(os.Args[i])
			}
		case "--height":
			if i+1 < len(os.Args) {
				i++
				height, _ = strconv.Atoi(os.Args[i])
			}
		case "--version", "-V":
			fmt.Println("docket-tui " + version)
			return
		case "--help", "-h":
			fmt.Println("docket-tui [flags]")
			fmt.Println()
			fmt.Println("  --api URL       Docket API (default $DOCKET_API, then http://127.0.0.1:8765)")
			fmt.Println("  --config FILE   release config (default $DOCKET_CONFIG, then demo/docket.release.toml)")
			fmt.Println("  --version       print the version and exit")
			fmt.Println("  --theme NAME    use a theme for this run without saving it")
			fmt.Println("  --snapshot      print one screen as text and exit; with --screen decision|ledger|home|connect|confirm|")
			fmt.Println("                  help|picker|themes, --width N and --height N")
			fmt.Println()
			fmt.Println("Themes: " + strings.Join(themeNames(), ", "))
			fmt.Println("Hermes skins in $HERMES_HOME/skins/*.yaml are themes too (default ~/.hermes/skins).")
			fmt.Println("The recorded demo is embedded and opens first. Arrows and the mouse do everything: ? lists the keys,")
			fmt.Println("n connects a Flagsmith target, : opens an optional command prompt.")
			return
		default:
			fmt.Fprintf(os.Stderr, "unknown argument %q\n", os.Args[i])
			os.Exit(2)
		}
	}

	model := NewModel(demo, apiBase, configPath)
	if themeArg != "" {
		if !hasTheme(themeArg) {
			fmt.Fprintf(os.Stderr, "docket tui: no theme named %q. Themes: %s\n", themeArg, strings.Join(themeNames(), ", "))
			os.Exit(2)
		}
		model.theme = themeArg
		applyTheme(themeArg)
	}
	if snapshot {
		model.width, model.height = width, height
		switch screenName {
		case "home":
			model.screen = screenHome
		case "decision":
			model.screen = screenDecision
		case "connect":
			model.screen = screenConnect
			model.form[0].Focus()
		case "confirm":
			model.screen = screenConfirm
			model.shipInput.Focus()
		case "help":
			model.screen = screenHelp
		case "picker":
			model.screen = screenPicker
			model.pickerKind = "profiles"
		case "themes":
			model.screen = screenPicker
			model.pickerKind = "themes"
		case "ledger":
			if next, _ := model.openLedger(); next != nil {
				model = next.(Model)
			}
		}
		fmt.Print(model.View())
		return
	}
	program := tea.NewProgram(model, tea.WithAltScreen(), tea.WithMouseCellMotion())
	if _, err := program.Run(); err != nil {
		fmt.Fprintln(os.Stderr, "docket tui:", err)
		os.Exit(1)
	}
}
