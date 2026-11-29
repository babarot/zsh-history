// Package config reads zhist's config file, ~/.config/zhist/config.yaml.
// It checks how the file is written: YAML, known keys, types. What the
// values mean is checked where they are used.
package config

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"

	"github.com/goccy/go-yaml"
)

// EnvConfig names the config file instead of the usual place.
const EnvConfig = "ZHIST_CONFIG"

// Config is the config file. A key left out is nil or empty, so that the
// one who uses it keeps the default.
type Config struct {
	UI       UI       `yaml:"ui"`
	Controls Controls `yaml:"controls"`
}

// UI is how the search looks.
type UI struct {
	Theme       string    `yaml:"theme"`
	Syntax      string    `yaml:"syntax"`
	Match       string    `yaml:"match"`
	Columns     *[]string `yaml:"columns"`
	DayHeadings *bool     `yaml:"day_headings"`
	CursorRow   *bool     `yaml:"cursor_row"`
	Scopes      string    `yaml:"scopes"`
}

// Controls is how the search is driven: the mouse, the keys, vim mode.
type Controls struct {
	Mouse *bool `yaml:"mouse"`
	Vim   Vim   `yaml:"vim"`
	// Keys are the keys of the default mode and vim's insert, by action
	Keys map[string][]string `yaml:"keys"`
}

// Vim is vim mode: whether it is on, the mode the search opens in, how the
// mode shows, and the cursor's shape in each mode.
type Vim struct {
	Enabled     *bool       `yaml:"enabled"`
	Start       string      `yaml:"start"`
	Indicator   Indicator   `yaml:"indicator"`
	CursorStyle CursorStyle `yaml:"cursor_style"`
	// Keys are the keys of vim mode, by action
	Keys map[string][]string `yaml:"keys"`
}

// Indicator is how vim mode's mode shows: its style, whether insert shows
// too, where it is, and its colors.
type Indicator struct {
	Style      string `yaml:"style"`
	ShowInsert *bool  `yaml:"show_insert"`
	Place      string `yaml:"place"`
	Color      string `yaml:"color"`
}

// CursorStyle is the cursor's shape in insert, and in normal and visual.
type CursorStyle struct {
	Insert string `yaml:"insert"`
	Normal string `yaml:"normal"`
}

// Path is where the config file is: $ZHIST_CONFIG, or config.yaml under
// $XDG_CONFIG_HOME/zhist or ~/.config/zhist.
func Path() (string, error) {
	if p := os.Getenv(EnvConfig); p != "" {
		return p, nil
	}
	dir := os.Getenv("XDG_CONFIG_HOME")
	if dir == "" {
		home, err := os.UserHomeDir()
		if err != nil {
			return "", err
		}
		dir = filepath.Join(home, ".config")
	}
	return filepath.Join(dir, "zhist", "config.yaml"), nil
}

// Load reads the config file at path. A file that is not there is no
// error: zhist runs with its defaults. An error names the file, and the
// line where YAML gives one.
func Load(path string) (Config, error) {
	var c Config
	b, err := os.ReadFile(path)
	if errors.Is(err, fs.ErrNotExist) {
		return c, nil
	}
	if err != nil {
		return c, err
	}
	if err := yaml.UnmarshalWithOptions(b, &c, yaml.Strict()); err != nil {
		return Config{}, fmt.Errorf("%s: %s", path, yaml.FormatError(err, false, false))
	}
	return c, nil
}
