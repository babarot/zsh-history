package search

import (
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"

	"github.com/babarot/zsh-history/internal/config"
	"github.com/babarot/zsh-history/internal/history"
)

// keysModel is a search with keys from a config.
func keysModel(t *testing.T, keys map[string][]string, vimKeys config.VimKeys, vim bool) *Model {
	t.Helper()
	km, err := KeysFrom(keys, vimKeys)
	if err != nil {
		t.Fatal(err)
	}
	list := []history.Command{{Text: "aa"}, {Text: "bb"}, {Text: "cc"}}
	m := New(Of(list), history.Global, "", 80, 30)
	m.SetKeys(km)
	m.SetVim(vim, false)
	return m
}

func TestKeysRebind(t *testing.T) {
	m := keysModel(t, map[string][]string{"down": {"tab"}, "accept": {"ctrl+o"}}, config.VimKeys{}, false)
	f := run(t, m, "\t", "\x1b[B", "\r", "\x0f")
	if got := selected(f[1].rows); got != "bb" {
		t.Errorf("tab selects %q", got)
	}
	// down has only tab now: the arrow does nothing; enter does nothing
	if got := selected(f[2].rows); got != "bb" || f[3].end != "" {
		t.Errorf("arrow selects %q, enter ends %q", got, f[3].end)
	}
	if f[4].end != "r" || f[4].result != "bb" {
		t.Errorf("ctrl+o: %+v", f[4])
	}
	// The help shows the first key of each action
	if help := f[0].rows[len(f[0].rows)-1]; !strings.Contains(help, "↑/tab select") || !strings.Contains(help, "^o accept") {
		t.Errorf("help %q", help)
	}
}

func TestKeysWrittenBeatsDefault(t *testing.T) {
	// hide takes ctrl+r from scope, which is not written
	m := keysModel(t, map[string][]string{"hide": {"ctrl+r"}}, config.VimKeys{}, false)
	hidden := 0
	m.OnHide(func(history.Command) error { hidden++; return nil }, 0)
	f := run(t, m, "\x12", "\x18")
	if hidden != 1 || scopeOf(f[2]) != "global" {
		t.Errorf("hidden %d, scope %q", hidden, scopeOf(f[2]))
	}
	// An empty list unbinds
	m = keysModel(t, map[string][]string{"cancel": {}}, config.VimKeys{}, false)
	if f := run(t, m, "\x1b"); f[1].end != "" {
		t.Errorf("esc still cancels")
	}
}

func TestKeysVim(t *testing.T) {
	m := keysModel(t, nil, config.VimKeys{Normal: map[string][]string{"down": {"ctrl+j"}, "top": {}}, ToNormal: &[]string{"ctrl+o"}}, true)
	f := run(t, m, "\x0f", "\x0a", "g", "g")
	// ctrl+o leaves insert (esc, no longer normal, cancels as controls.keys has it)
	if shownMode(f[1].rows) != "normal" {
		t.Fatalf("ctrl+o: help %q", f[1].rows[len(f[1].rows)-1])
	}
	if got := selected(f[2].rows); got != "bb" {
		t.Errorf("ctrl+j selects %q", got)
	}
	// gg is unbound: g g does not go to the top
	if got := selected(f[4].rows); got != "bb" {
		t.Errorf("gg selects %q", got)
	}
	if f := run(t, keysModel(t, nil, toNormal("ctrl+o"), true), "\x1b"); f[1].end != "x" {
		t.Errorf("esc in insert: %+v", f[1])
	}
}

func TestKeysDotIgnoresListActions(t *testing.T) {
	// hide on ctrl+g, pressed during an insert, is not made again by .
	m := keysModel(t, map[string][]string{"hide": {"ctrl+g"}}, config.VimKeys{}, true)
	hidden := 0
	m.OnHide(func(history.Command) error { hidden++; return nil }, 0)
	run(t, m, "a", "\x07", "\x1b", ".")
	if hidden != 1 {
		t.Errorf("hidden %d times", hidden)
	}
	// . ends in normal with a rebound normal key too
	m = keysModel(t, nil, toNormal("ctrl+o"), true)
	f := run(t, m, "a", "\x0f", ".")
	if last := f[len(f)-1]; last.query != "aa" || shownMode(last.rows) != "normal" {
		t.Errorf("query %q, help %q", last.query, last.rows[len(last.rows)-1])
	}
}

func TestKeysMouseIgnoresKeys(t *testing.T) {
	// Clicks accept and move whatever keys are rebound
	m := keysModel(t, map[string][]string{"accept": {"tab"}, "hide": {"enter"}}, config.VimKeys{}, false)
	hidden := 0
	m.OnHide(func(history.Command) error { hidden++; return nil }, 0)
	m.SetMouse(true)
	_ = m.WriteFrame(&strings.Builder{}, 0)
	m.Update(CursorMsg{X: 2, Y: 5})
	click(m, 5, 7)
	m.Update(tea.MouseReleaseMsg{X: 5, Y: 7, Button: tea.MouseLeft})
	if r, ok, done := m.Done(); !done || !ok || r != "aa" || hidden != 0 {
		t.Errorf("click: %q %v %v, hidden %d", r, ok, done, hidden)
	}
}

func TestKeysErrors(t *testing.T) {
	normal := func(keys map[string][]string) config.VimKeys { return config.VimKeys{Normal: keys} }
	for _, tt := range []struct {
		keys map[string][]string
		vim  config.VimKeys
		want string
	}{
		{map[string][]string{"hid": {"ctrl+x"}}, config.VimKeys{}, `controls.keys: unknown action "hid"`},
		{map[string][]string{"hide": {"shift+enter"}}, config.VimKeys{}, `controls.keys.hide: "shift+enter" is not a key a terminal sends`},
		{map[string][]string{"hide": {"alt+["}}, config.VimKeys{}, `"alt+[" is not a key`},
		{map[string][]string{"hide": {"j"}}, config.VimKeys{}, `controls.keys.hide: "j" types text`},
		{map[string][]string{"scope": {"space"}}, config.VimKeys{}, `"space" types text`},
		{map[string][]string{"hide": {"ctrl+g"}, "scope": {"ctrl+g"}}, config.VimKeys{}, `"ctrl+g" is written for both controls.keys.hide and controls.keys.scope`},
		{map[string][]string{"hide": {"ctrl+m"}, "accept": {"enter"}}, config.VimKeys{}, `"enter" is written for both`},
		{nil, normal(map[string][]string{"down": {"w"}}), `controls.vim.keys.normal.down: "w" is a key of vim's grammar`},
		{nil, normal(map[string][]string{"down": {"jj"}}), `only gg, for top`},
		{nil, toNormal("q"), `controls.vim.keys.to_normal: "q" types text in insert`},
		{nil, normal(map[string][]string{"top": {"left"}}), `"left" is a key of vim's grammar`},
		{nil, normal(map[string][]string{"delete": {"ctrl+d"}}), `controls.vim.keys.normal: unknown action "delete"`},
		{nil, config.VimKeys{Insert: map[string][]string{"down": {"j"}}}, `controls.vim.keys.insert.down: "j" types text`},
		{nil, config.VimKeys{Insert: map[string][]string{"top": {"ctrl+t"}}}, `controls.vim.keys.insert: unknown action "top"`},
		// insert and controls.keys on one key: both places are told
		{map[string][]string{"hide": {"ctrl+d"}}, config.VimKeys{Insert: map[string][]string{"down": {"ctrl+d"}}}, `"ctrl+d" is written for both controls.vim.keys.insert.down and controls.keys.hide`},
		// The keys of v0.2.0 are told where they go
		{nil, config.VimKeys{Stray: []string{"normal"}}, `are now controls.vim.keys.to_normal`},
		{nil, config.VimKeys{Stray: []string{"down"}}, `controls.vim.keys.down: the actions of normal and visual are now under controls.vim.keys.normal`},
		{nil, config.VimKeys{Stray: []string{"visual"}}, `controls.vim.keys: unknown key "visual" (to_normal, insert, normal)`},
	} {
		km, err := KeysFrom(tt.keys, tt.vim)
		if err == nil || !strings.Contains(err.Error(), tt.want) {
			t.Errorf("%v %+v: %v", tt.keys, tt.vim, err)
		}
		// The defaults, with hide on no key
		if km.mainAction("enter") != actAccept || km.mainAction("ctrl+x") != "" || km.insertAction("ctrl+x") != "" || km.normalAction("ctrl+x") != "" {
			t.Errorf("%v: not the defaults without hide", tt.keys)
		}
	}
	// An error of controls.keys is told once, not again for insert
	if _, err := KeysFrom(map[string][]string{"hide": {"j"}, "up": {"ctrl+g"}, "down": {"ctrl+g"}}, config.VimKeys{}); err == nil || strings.Count(err.Error(), `"j"`) != 1 || strings.Count(err.Error(), `"ctrl+g"`) != 1 {
		t.Errorf("told twice: %v", err)
	}
	// Copying the default cancel does not take esc from normal
	if km, err := KeysFrom(nil, config.VimKeys{Normal: map[string][]string{"cancel": {"esc", "ctrl+c"}}}); err != nil || !km.isToNormal("esc") {
		t.Errorf("cancel copied: %v", err)
	}
}

func TestKeysMoreRow(t *testing.T) {
	var list []history.Command
	for i := range 30 {
		list = append(list, history.Command{Text: strings.Repeat("x", i+1)})
	}
	row := func(keys map[string][]string) string {
		km, _ := KeysFrom(keys, config.VimKeys{})
		m := New(Of(list), history.Global, "", 80, 12)
		m.SetKeys(km)
		rows := m.layout()
		return plain(rows[len(rows)-2])
	}
	if got := row(nil); !strings.HasSuffix(got, "more  pgdn") {
		t.Errorf("default %q", got)
	}
	if got := row(map[string][]string{"page_down": {"ctrl+v"}}); !strings.HasSuffix(got, "more  ^v") {
		t.Errorf("rebound %q", got)
	}
	if got := row(map[string][]string{"page_down": {}}); !strings.HasSuffix(got, "more") {
		t.Errorf("unbound %q", got)
	}
}

func TestKeysCancelCharacterIsAnArgument(t *testing.T) {
	m := keysModel(t, nil, config.VimKeys{Normal: map[string][]string{"cancel": {"q"}}}, true)
	m.query, m.pos = []rune("aqb"), 3
	f := run(t, m, "\x1b", "0", "d", "f", "q")
	if last := f[len(f)-1]; last.query != "b" || last.end != "" {
		t.Errorf("query %q end %q", last.query, last.end)
	}
}

// toNormal is vim's keys with to_normal written.
func toNormal(keys ...string) config.VimKeys { return config.VimKeys{ToNormal: &keys} }

func TestKeysInsert(t *testing.T) {
	// insert's keys are used in insert only; the rest of controls.keys too
	vim := config.VimKeys{Insert: map[string][]string{"down": {"ctrl+j"}}}
	m := keysModel(t, map[string][]string{"up": {"ctrl+k"}}, vim, true)
	f := run(t, m, "\n", "\x0b")
	if got := selected(f[1].rows); got != "bb" {
		t.Errorf("ctrl+j in insert selects %q", got)
	}
	if got := selected(f[2].rows); got != "aa" {
		t.Errorf("ctrl+k in insert selects %q", got)
	}
	// down has only ctrl+j in insert, and the help says so
	if help := f[0].rows[len(f[0].rows)-1]; !strings.Contains(help, "^k/^j select") {
		t.Errorf("help %q", help)
	}
	// Not with vim off
	m = keysModel(t, nil, vim, false)
	if f := run(t, m, "\n"); selected(f[1].rows) != "aa" {
		t.Errorf("ctrl+j with vim off selects %q", selected(f[1].rows))
	}
	// Not in normal
	m = keysModel(t, nil, vim, true)
	if f := run(t, m, "\x1b", "\n"); selected(f[2].rows) != "aa" {
		t.Errorf("ctrl+j in normal selects %q", selected(f[2].rows))
	}
}

func TestKeysInsertAsIfWritten(t *testing.T) {
	// hide took ctrl+r from scope in controls.keys; insert writes hide
	// elsewhere, so ctrl+r is scope's again in insert
	km, err := KeysFrom(map[string][]string{"hide": {"ctrl+r"}}, config.VimKeys{Insert: map[string][]string{"hide": {"ctrl+g"}}})
	if err != nil {
		t.Fatal(err)
	}
	if km.mainAction("ctrl+r") != actHide || km.insertAction("ctrl+r") != actScope || km.insertAction("ctrl+g") != actHide {
		t.Errorf("main %q, insert %q %q", km.mainAction("ctrl+r"), km.insertAction("ctrl+r"), km.insertAction("ctrl+g"))
	}
	// An empty list leaves an action on no key in insert
	km, _ = KeysFrom(nil, config.VimKeys{Insert: map[string][]string{"delete_to_end": {}}})
	if km.insertAction("ctrl+k") != "" || km.mainAction("ctrl+k") != actDeleteToEnd {
		t.Errorf("ctrl+k: insert %q, main %q", km.insertAction("ctrl+k"), km.mainAction("ctrl+k"))
	}
}

func TestKeysToNormal(t *testing.T) {
	// to_normal leaves visual too
	m := keysModel(t, nil, toNormal("ctrl+o"), true)
	m.query, m.pos = []rune("ab"), 2
	f := run(t, m, "\x0f", "v", "\x0f")
	if shownMode(f[2].rows) != "visual" || shownMode(f[3].rows) != "normal" {
		t.Errorf("modes %q %q", shownMode(f[2].rows), shownMode(f[3].rows))
	}
	// On no key, esc does not leave insert: it is cancel there
	m = keysModel(t, nil, toNormal(), true)
	if f := run(t, m, "\x1b"); f[1].end != "x" {
		t.Errorf("esc in insert: %+v", f[1])
	}
}
