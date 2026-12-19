package config

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

func write(t *testing.T, text string) string {
	t.Helper()
	p := filepath.Join(t.TempDir(), "config.yaml")
	if err := os.WriteFile(p, []byte(text), 0o600); err != nil {
		t.Fatal(err)
	}
	return p
}

func TestLoad(t *testing.T) {
	c, err := Load(write(t, "ui:\n  theme: nord\n  columns: []\n  day_headings: false\n  failed: false\ncontrols:\n  mouse: false\n  vim:\n    enabled: true\n    start: normal\n  keys:\n    hide: [ctrl+d]\n"))
	if err != nil {
		t.Fatal(err)
	}
	if c.UI.Theme.Name != "nord" || c.UI.Columns == nil || len(*c.UI.Columns) != 0 || c.UI.DayHeadings == nil || *c.UI.DayHeadings || c.UI.CursorRow != nil || c.UI.Failed == nil || *c.UI.Failed || c.Controls.Mouse == nil || *c.Controls.Mouse || c.Controls.Vim.Enabled == nil || !*c.Controls.Vim.Enabled || c.Controls.Vim.Start != "normal" || c.Controls.Keys["hide"][0] != "ctrl+d" {
		t.Errorf("%+v", c.UI)
	}
	// How vim mode's mode shows, and the cursor
	c, err = Load(write(t, "controls:\n  vim:\n    indicator:\n      style: badge\n      show_insert: false\n      place: title\n      color: fixed\n    cursor_style:\n      insert: keep\n      normal: underline\n"))
	if err != nil {
		t.Fatal(err)
	}
	if i, cs := c.Controls.Vim.Indicator, c.Controls.Vim.CursorStyle; i.Style != "badge" || i.ShowInsert == nil || *i.ShowInsert || i.Place != "title" || i.Color != "fixed" || cs.Insert != "keep" || cs.Normal != "underline" {
		t.Errorf("%+v %+v", i, cs)
	}
	// vim mode's keys
	c, err = Load(write(t, "controls:\n  vim:\n    keys:\n      to_normal: [ctrl+o]\n      insert:\n        down: [ctrl+j]\n      normal:\n        top: []\n"))
	if err != nil {
		t.Fatal(err)
	}
	if k := c.Controls.Vim.Keys; k.ToNormal == nil || len(*k.ToNormal) != 1 || k.Insert["down"][0] != "ctrl+j" || k.Normal["top"] == nil || len(k.Normal["top"]) != 0 || k.Stray != nil {
		t.Errorf("%+v", k)
	}
	// Those of v0.2.0, and names it does not know, are kept for the error
	c, err = Load(write(t, "controls:\n  vim:\n    keys:\n      normal: [esc]\n      down: [j]\n      visual: {}\n"))
	if err != nil || !slices.Equal(c.Controls.Vim.Keys.Stray, []string{"down", "normal", "visual"}) {
		t.Errorf("%+v %v", c.Controls.Vim.Keys, err)
	}
	// A pair of themes by the background
	c, err = Load(write(t, "ui:\n  theme:\n    light: tokyonight-day\n    dark: nord\n"))
	if err != nil || c.UI.Theme != (Theme{Light: "tokyonight-day", Dark: "nord"}) {
		t.Errorf("pair: %+v %v", c.UI.Theme, err)
	}
	// Not there: the defaults
	if c, err := Load(filepath.Join(t.TempDir(), "none.yaml")); err != nil || c.UI.Theme != (Theme{}) {
		t.Errorf("missing file: %+v %v", c, err)
	}
	// Empty
	if _, err := Load(write(t, "")); err != nil {
		t.Errorf("empty file: %v", err)
	}
}

func TestLoadErrors(t *testing.T) {
	for _, tt := range []struct{ text, want string }{
		{"ui:\n  theme: nord\n  tint: red\n", "tint"}, // unknown key
		{"uii:\n  theme: nord\n", "uii"},              // unknown section
		{"ui:\n  day_headings: maybe\n", "[2:"},       // wrong type
		{"ui:\n  columns: place\n", "[2:"},            // not a list
		{"ui:\n  theme: [nord\n", "["},                // broken YAML
		// A map, not a value
		{"controls:\n  vim:\n    indicator: badge\n", "[3:"},
		{"controls:\n  vim:\n    cursor_style: block\n", "[3:"},
		// vim mode's keys, not as lists
		{"controls:\n  vim:\n    keys:\n      insert:\n        down: ctrl+j\n", "controls.vim.keys.insert.down: a list of keys"},
		{"controls:\n  vim:\n    keys:\n      insert: [ctrl+j]\n", "controls.vim.keys.insert: a map of actions"},
		{"controls:\n  vim:\n    keys:\n      to_normal: esc\n", "controls.vim.keys.to_normal: a list of keys"},
		// ui.theme, as a pair
		{"ui:\n  theme:\n    light: tokyonight-day\n", "ui.theme: both light and dark"},
		{"ui:\n  theme:\n    light: a\n    dark: b\n    dim: c\n", `ui.theme: unknown key "dim"`},
		{"ui:\n  theme:\n    light: [a]\n    dark: b\n", "ui.theme.light: the name of a theme"},
		{"ui:\n  theme: [nord]\n", "ui.theme: the name of a theme, or a map"},
	} {
		p := write(t, tt.text)
		_, err := Load(p)
		if err == nil || !strings.Contains(err.Error(), p) || !strings.Contains(err.Error(), tt.want) {
			t.Errorf("%q: %v", tt.text, err)
		}
	}
	// The line is given
	if _, err := Load(write(t, "ui:\n  theme: nord\n  tint: red\n")); err == nil || !strings.Contains(err.Error(), "[3:") {
		t.Errorf("no line: %v", err)
	}
}

func TestPath(t *testing.T) {
	t.Setenv(EnvConfig, "")
	t.Setenv("XDG_CONFIG_HOME", "/x")
	if p, _ := Path(); p != "/x/zhist/config.yaml" {
		t.Errorf("%s", p)
	}
	t.Setenv(EnvConfig, "/y.yaml")
	if p, _ := Path(); p != "/y.yaml" {
		t.Errorf("%s", p)
	}
}
