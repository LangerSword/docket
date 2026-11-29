package main

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
)

type Profile struct {
	Name        string `json:"name"`
	API         string `json:"api"`
	Base        string `json:"base"`
	Environment string `json:"environment"`
	Config      string `json:"config"`
}

type UserConfig struct {
	Theme    string    `json:"theme"`
	Profiles []Profile `json:"profiles"`
}

func userConfigPath() string {
	if dir := portableDir(); dir != "" {
		return filepath.Join(dir, "config.json")
	}
	dir, err := os.UserConfigDir()
	if err != nil || dir == "" {
		dir = filepath.Join(os.Getenv("HOME"), ".config")
	}
	return filepath.Join(dir, "docket", "config.json")
}

func loadUserConfig() UserConfig {
	var cfg UserConfig
	raw, err := os.ReadFile(userConfigPath())
	if err == nil {
		_ = json.Unmarshal(raw, &cfg)
	}
	if cfg.Theme == "" {
		cfg.Theme = "hermes"
	}
	return cfg
}

func saveUserConfig(cfg UserConfig) error {
	path := userConfigPath()
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		return err
	}
	raw, err := json.MarshalIndent(cfg, "", "  ")
	if err != nil {
		return err
	}
	return os.WriteFile(path, append(raw, '\n'), 0o600)
}

func (c *UserConfig) putProfile(profile Profile) {
	profile.Name = strings.TrimSpace(profile.Name)
	if profile.Name == "" {
		profile.Name = "local"
	}
	for i := range c.Profiles {
		if c.Profiles[i].Name == profile.Name {
			c.Profiles[i] = profile
			return
		}
	}
	c.Profiles = append(c.Profiles, profile)
}

func (c UserConfig) profile(name string) (Profile, bool) {
	for _, profile := range c.Profiles {
		if profile.Name == name {
			return profile, true
		}
	}
	return Profile{}, false
}

func profileFromTarget(name string, target Target, configPath string) Profile {
	return Profile{
		Name:        name,
		API:         target.API,
		Base:        target.Base,
		Environment: target.Environment,
		Config:      configPath,
	}
}
