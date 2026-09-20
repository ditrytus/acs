package main

import (
	"bytes"
	"fmt"
	"os"
	"path/filepath"

	"gopkg.in/yaml.v3"
)

// userConfigPath is ~/.config/acs/config.yaml: a human's own display
// preferences, never part of a project.
func userConfigPath() (string, error) {
	home, err := os.UserHomeDir()
	if err != nil {
		return "", err
	}
	return filepath.Join(home, ".config", "acs", "config.yaml"), nil
}

// A showConfig is `show:` in the user config file: `acs show`'s personal
// defaults for a human's own terminal. Sections and Color are empty when
// the file sets neither, so a flag or the built-in default still applies.
type showConfig struct {
	Sections []string `yaml:"sections"`
	Color    string   `yaml:"color"`
}

// A userConfig is the content of the user config file.
type userConfig struct {
	Show showConfig `yaml:"show"`
}

// loadUserConfig reads the user config file. A missing file is not an
// error: it returns the zero value, so every `acs show` default falls
// back to a flag or to its built-in value. The caller reads it only when
// its output goes to a terminal, so an agent's output never depends on
// it.
func loadUserConfig() (userConfig, error) {
	var cfg userConfig
	path, err := userConfigPath()
	if err != nil {
		return cfg, err
	}
	data, err := os.ReadFile(path)
	if err != nil {
		if os.IsNotExist(err) {
			return cfg, nil
		}
		return cfg, err
	}
	dec := yaml.NewDecoder(bytes.NewReader(data))
	dec.KnownFields(true)
	if err := dec.Decode(&cfg); err != nil {
		return cfg, fmt.Errorf("%s: %w", path, err)
	}
	for _, name := range cfg.Show.Sections {
		if !isKnownSection(name) {
			return cfg, fmt.Errorf("%s: %w", path, unknownSectionError(name))
		}
	}
	return cfg, nil
}
