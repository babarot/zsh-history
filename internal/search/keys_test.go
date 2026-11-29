package search

import (
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"

	"github.com/babarot/zsh-history/internal/history"
)

// keysModel is a search with keys from a config.
func keysModel(t *testing.T, keys, vimKeys map[string][]string, vim bool) *Model {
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
	m := keysModel(t, map[string][]string{"down": {"tab"}, "accept": {"ctrl+o"}}, nil, false)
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
	m := keysModel(t, map[string][]string{"hide": {"ctrl+r"}}, nil, false)
	hidden := 0
	m.OnHide(func(history.Command) error { hidden++; return nil }, 0)
	f := run(t, m, "\x12", "\x18")
	if hidden != 1 || scopeOf(f[2]) != "global" {
		t.Errorf("hidden %d, scope %q", hidden, scopeOf(f[2]))
	}
	// An empty list unbinds
	m = keysModel(t, map[string][]string{"cancel": {}}, nil, false)
	if f := run(t, m, "\x1b"); f[1].end != "" {
		t.Errorf("esc still cancels")
	}
}

func TestKeysVim(t *testing.T) {
	m := keysModel(t, nil, map[string][]string{"down": {"ctrl+j"}, "normal": {"ctrl+o"}, "top": {}}, true)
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
	if f := run(t, keysModel(t, nil, map[string][]string{"normal": {"ctrl+o"}}, true), "\x1b"); f[1].end != "x" {
		t.Errorf("esc in insert: %+v", f[1])
	}
}

func TestKeysDotIgnoresListActions(t *testing.T) {
	// hide on ctrl+g, pressed during an insert, is not made again by .
	m := keysModel(t, map[string][]string{"hide": {"ctrl+g"}}, nil, true)
	hidden := 0
	m.OnHide(func(history.Command) error { hidden++; return nil }, 0)
	run(t, m, "a", "\x07", "\x1b", ".")
	if hidden != 1 {
		t.Errorf("hidden %d times", hidden)
	}
	// . ends in normal with a rebound normal key too
	m = keysModel(t, nil, map[string][]string{"normal": {"ctrl+o"}}, true)
	f := run(t, m, "a", "\x0f", ".")
	if last := f[len(f)-1]; last.query != "aa" || shownMode(last.rows) != "normal" {
		t.Errorf("query %q, help %q", last.query, last.rows[len(last.rows)-1])
	}
}

func TestKeysMouseIgnoresKeys(t *testing.T) {
	// Clicks accept and move whatever keys are rebound
	m := keysModel(t, map[string][]string{"accept": {"tab"}, "hide": {"enter"}}, nil, false)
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
	for _, tt := range []struct {
		keys, vim map[string][]string
		want      string
	}{
		{map[string][]string{"hid": {"ctrl+x"}}, nil, `controls.keys: unknown action "hid"`},
		{map[string][]string{"hide": {"shift+enter"}}, nil, `controls.keys.hide: "shift+enter" is not a key a terminal sends`},
		{map[string][]string{"hide": {"alt+["}}, nil, `"alt+[" is not a key`},
		{map[string][]string{"hide": {"j"}}, nil, `controls.keys.hide: "j" types text`},
		{map[string][]string{"scope": {"space"}}, nil, `"space" types text`},
		{map[string][]string{"hide": {"ctrl+g"}, "scope": {"ctrl+g"}}, nil, `"ctrl+g" is written for both`},
		{map[string][]string{"hide": {"ctrl+m"}, "accept": {"enter"}}, nil, `"enter" is written for both`},
		{nil, map[string][]string{"down": {"w"}}, `controls.vim.keys.down: "w" is a key of vim's grammar`},
		{nil, map[string][]string{"down": {"jj"}}, `only gg, for top`},
		{nil, map[string][]string{"normal": {"q"}}, `"q" types text in insert`},
		{nil, map[string][]string{"top": {"left"}}, `"left" is a key of vim's grammar`},
	} {
		km, err := KeysFrom(tt.keys, tt.vim)
		if err == nil || !strings.Contains(err.Error(), tt.want) {
			t.Errorf("%v %v: %v", tt.keys, tt.vim, err)
		}
		// The defaults, with hide on no key
		if km.mainAction("enter") != actAccept || km.mainAction("ctrl+x") != "" || km.vimAction("ctrl+x") != "" {
			t.Errorf("%v: not the defaults without hide", tt.keys)
		}
	}
	// Copying the default cancel does not take esc from normal
	if km, err := KeysFrom(nil, map[string][]string{"cancel": {"esc", "ctrl+c"}}); err != nil || !km.isNormal("esc") {
		t.Errorf("cancel copied: %v", err)
	}
}

func TestKeysMoreRow(t *testing.T) {
	var list []history.Command
	for i := range 30 {
		list = append(list, history.Command{Text: strings.Repeat("x", i+1)})
	}
	row := func(keys map[string][]string) string {
		km, _ := KeysFrom(keys, nil)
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
	m := keysModel(t, nil, map[string][]string{"cancel": {"q"}}, true)
	m.query, m.pos = []rune("aqb"), 3
	f := run(t, m, "\x1b", "0", "d", "f", "q")
	if last := f[len(f)-1]; last.query != "b" || last.end != "" {
		t.Errorf("query %q end %q", last.query, last.end)
	}
}
