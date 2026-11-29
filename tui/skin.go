package main

// Hermes skins are pure-data YAML (`$HERMES_HOME/skins/*.yaml`, see hermes_cli/skin_engine.py).
// The four OH-MY-HERMES skins are embedded so `theme omh` works on a machine without Hermes; a
// skin of the same name in the user's skin directory wins, so `omh setup` refreshing the file is
// picked up without rebuilding Docket.

import (
	"embed"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/charmbracelet/lipgloss"
	"gopkg.in/yaml.v3"
)

//go:embed skins/*.yaml
var embeddedSkins embed.FS

type skinFile struct {
	Name        string            `yaml:"name"`
	Description string            `yaml:"description"`
	Colors      map[string]string `yaml:"colors"`
	Spinner     struct {
		WaitingFaces  []string `yaml:"waiting_faces"`
		ThinkingFaces []string `yaml:"thinking_faces"`
		ThinkingVerbs []string `yaml:"thinking_verbs"`
	} `yaml:"spinner"`
	Branding struct {
		PromptSymbol string `yaml:"prompt_symbol"`
	} `yaml:"branding"`
}

func skinDir() string {
	home := os.Getenv("HERMES_HOME")
	if home == "" {
		userHome, err := os.UserHomeDir()
		if err != nil {
			return ""
		}
		home = filepath.Join(userHome, ".hermes")
	}
	return filepath.Join(home, "skins")
}

// loadSkins returns the embedded skins overlaid with the user's. A skin that cannot be read or has
// no colours is reported and skipped; one bad file never hides the others.
func loadSkins() ([]Theme, []string) {
	byName := map[string]Theme{}
	var warnings []string
	add := func(origin, name string, raw []byte) {
		theme, err := themeFromSkin(raw)
		if err != nil {
			warnings = append(warnings, fmt.Sprintf("skin %s: %v", origin, err))
			return
		}
		byName[theme.Name] = theme
	}
	if entries, err := embeddedSkins.ReadDir("skins"); err == nil {
		for _, entry := range entries {
			if raw, err := embeddedSkins.ReadFile("skins/" + entry.Name()); err == nil {
				add(entry.Name(), entry.Name(), raw)
			}
		}
	}
	if dir := skinDir(); dir != "" {
		files, _ := filepath.Glob(filepath.Join(dir, "*.yaml"))
		for _, path := range files {
			raw, err := os.ReadFile(path)
			if err != nil {
				warnings = append(warnings, fmt.Sprintf("skin %s: %v", filepath.Base(path), err))
				continue
			}
			add(filepath.Base(path), path, raw)
		}
	}
	themes := make([]Theme, 0, len(byName))
	for _, t := range byName {
		themes = append(themes, t)
	}
	return themes, warnings
}

func pick(colors map[string]string, keys ...string) string {
	for _, key := range keys {
		if v := strings.TrimSpace(colors[key]); validHex(v) {
			return v
		}
	}
	return ""
}

func validHex(v string) bool {
	_, _, _, ok := parseHex(v)
	return ok && strings.HasPrefix(v, "#")
}

// themeFromSkin maps a skin's colour tokens onto Docket's roles. A skin sets no background on
// purpose (so the terminal's own shows through), so the surface comes from its status-bar and
// menu colours and the canvas is that surface, darkened.
func themeFromSkin(raw []byte) (Theme, error) {
	var skin skinFile
	if err := yaml.Unmarshal(raw, &skin); err != nil {
		return Theme{}, fmt.Errorf("not valid YAML: %v", err)
	}
	name := strings.TrimSpace(skin.Name)
	if name == "" {
		return Theme{}, fmt.Errorf("it has no name")
	}
	if len(skin.Colors) == 0 {
		return Theme{}, fmt.Errorf("%s has no colors", name)
	}
	c := skin.Colors
	paper := pick(c, "completion_menu_bg", "status_bar_bg", "voice_status_bg")
	if paper == "" {
		return Theme{}, fmt.Errorf("%s has no surface colour (completion_menu_bg or status_bar_bg)", name)
	}
	r, g, b, _ := parseHex(paper)
	field := toHex(r*0.55, g*0.55, b*0.55)
	if luminance(r, g, b) > 0.5 { // a light skin: the canvas is the lighter of the two
		field = toHex(r+(255-r)*0.5, g+(255-g)*0.5, b+(255-b)*0.5)
	}
	text := pick(c, "banner_text", "prompt", "status_bar_text")
	accent := pick(c, "ui_accent", "banner_accent")
	theme := Theme{
		Name:   name,
		Origin: "hermes skin",
		Desc:   strings.TrimSpace(skin.Description),
		Field:  lipgloss.Color(field),
		Paper:  lipgloss.Color(paper),
		Ink:    lipgloss.Color(orDefault(text, "#e8e8e8")),
		Pale:   lipgloss.Color(orDefault(pick(c, "prompt", "banner_text"), "#e8e8e8")),
		Muted:  lipgloss.Color(orDefault(pick(c, "status_bar_dim", "banner_dim"), "#8a8a8a")),
		Line:   lipgloss.Color(orDefault(pick(c, "banner_border", "input_rule"), "#6e6e6e")),
		Accent: lipgloss.Color(orDefault(accent, "#00ced1")),
		Red:    lipgloss.Color(orDefault(pick(c, "ui_error", "status_bar_critical"), "#ef5350")),
		RedLt:  lipgloss.Color(orDefault(pick(c, "ui_warn"), "#ffa726")),
		Green:  lipgloss.Color(orDefault(pick(c, "ui_ok"), "#4caf50")),
		Mint:   lipgloss.Color(orDefault(pick(c, "status_bar_good", "ui_ok"), "#6ed7b0")),
		Prompt: sanitize(strings.TrimSpace(skin.Branding.PromptSymbol), 3),
		Faces:  cleanList(skin.Spinner.WaitingFaces, 8, 6),
		Verbs:  cleanList(skin.Spinner.ThinkingVerbs, 12, 28),
	}
	return theme, nil
}

func orDefault(v, fallback string) string {
	if v == "" {
		return fallback
	}
	return v
}

func cleanList(items []string, maxItems, maxRunes int) []string {
	var out []string
	for _, item := range items {
		if item = strings.TrimSpace(sanitize(item, maxRunes)); item != "" {
			out = append(out, item)
		}
		if len(out) >= maxItems {
			break
		}
	}
	return out
}
