package main

import (
	_ "embed"
	"encoding/json"
	"fmt"
	"os"
	"strconv"

	tea "github.com/charmbracelet/bubbletea"
)

//go:embed demo.json
var demoBytes []byte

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
		case "--help", "-h":
			fmt.Println("docket-tui [--api http://127.0.0.1:8765] [--config demo/docket.release.toml]")
			fmt.Println("Demo docket is embedded. Press c to connect a Flagsmith target.")
			return
		default:
			fmt.Fprintf(os.Stderr, "unknown argument %q\n", os.Args[i])
			os.Exit(2)
		}
	}

	model := NewModel(demo, apiBase, configPath)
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
