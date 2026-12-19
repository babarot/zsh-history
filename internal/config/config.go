// Package config reads zhist's config file, ~/.config/zhist/config.yaml.
// It checks how the file is written: YAML, known keys, types. What the
// values mean is checked where they are used.
package config

import (
	"errors"
	"fmt"
	"io/fs"
	"maps"
	"os"
	"path/filepath"
	"slices"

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
	Theme       Theme     `yaml:"theme"`
	Syntax      string    `yaml:"syntax"`
	Match       string    `yaml:"match"`
	Columns     *[]string `yaml:"columns"`
	DayHeadings *bool     `yaml:"day_headings"`
	CursorRow   *bool     `yaml:"cursor_row"`
	Failed      *bool     `yaml:"failed"`
	Scopes      string    `yaml:"scopes"`
	Unrecorded  string    `yaml:"unrecorded"`
}

// Theme is ui.theme: the name of a theme, used whatever the background, or
// a pair of them by the background, written as a map of light and dark,
// both of them.
type Theme struct {
	Name        string
	Light, Dark string
}

// UnmarshalYAML reads a name, or a map with light and dark.
func (t *Theme) UnmarshalYAML(unmarshal func(any) error) error {
	var raw any
	if err := unmarshal(&raw); err != nil {
		return err
	}
	*t = Theme{}
	switch v := raw.(type) {
	case nil:
	case string:
		t.Name = v
	case map[string]any:
		for _, key := range slices.Sorted(maps.Keys(v)) {
			name, ok := v[key].(string)
			switch {
			case key != "light" && key != "dark":
				return fmt.Errorf("ui.theme: unknown key %q (light, dark)", key)
			case !ok || name == "":
				return fmt.Errorf("ui.theme.%s: the name of a theme", key)
			case key == "light":
				t.Light = name
			default:
				t.Dark = name
			}
		}
		if t.Light == "" || t.Dark == "" {
			return errors.New("ui.theme: both light and dark")
		}
	default:
		return errors.New("ui.theme: the name of a theme, or a map of light and dark")
	}
	return nil
}

// Controls is how the search is driven: the scope it opens in, the mouse,
// the keys, vim mode.
type Controls struct {
	StartScope string `yaml:"start_scope"`
	Mouse      *bool  `yaml:"mouse"`
	Vim        Vim    `yaml:"vim"`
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
	// Keys are the keys of vim mode: those that go to normal, and those of
	// each mode by action
	Keys VimKeys `yaml:"keys"`
}

// VimKeys are the keys of vim mode. ToNormal leave insert and visual for
// normal, nil when not written; Insert are written over controls.keys in
// insert; Normal act in normal and visual. Stray are the names written
// under it that are none of these, as the keys of v0.2.0, written right
// under it: what they mean is told where the keys are made.
type VimKeys struct {
	ToNormal *[]string
	Insert   map[string][]string
	Normal   map[string][]string
	Stray    []string
}

// UnmarshalYAML reads the keys of vim mode. A name that is none of its own
// is kept in Stray rather than failing the file, so that the rest of the
// config, vim mode among it, still holds.
func (k *VimKeys) UnmarshalYAML(unmarshal func(any) error) error {
	var raw map[string]any
	if err := unmarshal(&raw); err != nil {
		return err
	}
	*k = VimKeys{}
	for _, name := range slices.Sorted(maps.Keys(raw)) {
		value := raw[name]
		var err error
		switch {
		case name == "to_normal":
			var keys []string
			keys, err = keyList(value)
			k.ToNormal = &keys
		case name == "insert":
			k.Insert, err = keyMap(value)
		case name == "normal" && isMap(value):
			k.Normal, err = keyMap(value)
		default:
			k.Stray = append(k.Stray, name)
		}
		if err != nil {
			return fmt.Errorf("controls.vim.keys.%s%w", name, err)
		}
	}
	return nil
}

func isMap(v any) bool {
	_, ok := v.(map[string]any)
	return v == nil || ok
}

// keyMap is the keys of each action, which YAML gives as a map of lists.
func keyMap(v any) (map[string][]string, error) {
	if v == nil {
		return nil, nil
	}
	m, ok := v.(map[string]any)
	if !ok {
		return nil, errors.New(": a map of actions to their keys")
	}
	keys := map[string][]string{}
	for _, action := range slices.Sorted(maps.Keys(m)) {
		ks, err := keyList(m[action])
		if err != nil {
			return nil, fmt.Errorf(".%s%w", action, err)
		}
		keys[action] = ks
	}
	return keys, nil
}

// keyList is a list of keys; nothing written is no key.
func keyList(v any) ([]string, error) {
	if v == nil {
		return []string{}, nil
	}
	list, ok := v.([]any)
	if !ok {
		return nil, errors.New(": a list of keys")
	}
	keys := make([]string, 0, len(list))
	for _, e := range list {
		switch e.(type) {
		case string, int, uint64, int64, float64, bool:
			keys = append(keys, fmt.Sprint(e))
		default:
			return nil, errors.New(": a list of keys")
		}
	}
	return keys, nil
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
