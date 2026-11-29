package search

import (
	"strings"
	"testing"

	"github.com/babarot/zsh-history/internal/config"
	"github.com/babarot/zsh-history/internal/history"
)

// vimRun opens a search in vim mode with query and types keys, one message
// each; the search starts in insert, so "\x1b" goes to normal.
func vimRun(t *testing.T, query string, keys ...string) []frame {
	t.Helper()
	m := New(Of(commands), history.Global, query, 80, 30)
	m.SetVim(true, false)
	return run(t, m, keys...)
}

func TestVimEditing(t *testing.T) {
	for _, tt := range []struct {
		name, start, keys, query, cursor string
	}{
		{"esc steps back", "git log", "\x1b", "git log", "6"},
		{"x", "git log --oneline", "\x1b0x", "it log --oneline", "0"},
		{"dw", "git log --oneline", "\x1b0dw", "log --oneline", "0"},
		{"d2w", "git log --oneline", "\x1b0d2w", "--oneline", "0"},
		{"2dw", "git log --oneline", "\x1b02dw", "--oneline", "0"},
		{"cw is ce", "git log --oneline", "\x1b0wcwshow\x1b", "git show --oneline", "7"},
		{"b then dw", "git log --oneline", "\x1bbdw", "git log --", "9"},
		{"e", "git log --oneline", "\x1b0e", "git log --oneline", "2"},
		{"W and B", "git log --oneline", "\x1b0WWB", "git log --oneline", "4"},
		{"D", "git log --oneline", "\x1b0wD", "git ", "3"},
		{"C", "git log --oneline", "\x1b0wCshow\x1b", "git show", "7"},
		{"s", "git log", "\x1b0sG\x1b", "Git log", "0"},
		{"S", "git log", "\x1bSls\x1b", "ls", "1"},
		{"dd", "git log", "\x1bdd", "", "0"},
		{"yiw P", "git log --oneline", "\x1b0yiwP", "gitgit log --oneline", "2"},
		{"yw p", "git log", "\x1b0ywp", "ggit it log", "4"},
		{"f and ;", "git log --oneline", "\x1b0fl;", "git log --oneline", "13"},
		{"t and ,", "git log --oneline", "\x1b0tl$,", "git log --oneline", "14"},
		{"dt", "git log --oneline", "\x1b0dt-", "--oneline", "0"},
		{"df", "git log --oneline", "\x1b0dfg", " --oneline", "0"},
		{"~", "git log", "\x1b0~~", "GIt log", "2"},
		{"r", "git log", "\x1b0rX", "Xit log", "0"},
		{"2r", "git log", "\x1b02rX", "XXt log", "1"},
		{"u", "git log --oneline", "\x1b0dwdwu", "log --oneline", "0"},
		{"u twice", "git log --oneline", "\x1b0dwdwuu", "git log --oneline", "0"},
		{"u after insert", "git", "\x1bAx y\x1bu", "git", "2"},
		{".", "git log --oneline", "\x1b0dw.", "--oneline", "0"},
		{". after an insert", "a b", "\x1b0ix\x1bw.", "xa xb", "3"},
		{"ci\"", `echo "hello world" x`, "\x1b0ci\"hi\x1b", `echo "hi" x`, "7"},
		{"da\"", `echo "hello world" x`, "\x1b0fhda\"", `echo x`, "5"},
		{"ci(", "echo $(date +%F) done", "\x1b0fdci(x\x1b", "echo $(x) done", "7"},
		{"diw", "git log --oneline", "\x1b0wdiw", "git  --oneline", "4"},
		{"daw", "git log --oneline", "\x1b0wdaw", "git --oneline", "4"},
		{"I and A", "log", "\x1bIgit \x1bA -p\x1b", "git log -p", "9"},
		{"a", "gt", "\x1b0ai\x1b", "git", "1"},
		{"0 and $", "git log", "\x1b0$", "git log", "6"},
		{"^", "  git", "\x1b0^", "  git", "2"},
		{"v and d", "git log --oneline", "\x1b0vllld", "log --oneline", "0"},
		{"v o", "git log", "\x1b0vllohd", " log", "0"},
		{"v iw y P", "git log", "\x1b0wviwy0P", "loggit log", "2"},
		{"V d", "git log", "\x1bVd", "", "0"},
		{"v c", "git log", "\x1b0vllcls\x1b", "ls log", "1"},
		{"v ~", "git log", "\x1b0vll~", "GIT log", "0"},
		{"esc cancels an operator", "git log", "\x1b0d\x1bx", "it log", "0"},
		{"pasted text goes in", "git", "\x1b0\x1b[200~xy\x1b[201~", "xygit", "2"},
		{"cw at the end of a word", "git log", "\x1b0ecwX\x1b", "giX log", "2"},
		{"cw on a one-letter word", "a b c", "\x1b0cwX\x1b", "X b c", "0"},
		{"c2w", "git log --oneline", "\x1b0c2wX\x1b", "X --oneline", "0"},
		{". after a visual change", "abc def", "\x1b0vllcX\x1bw.", "X X", "2"},
		{". after a visual delete", "abcdef", "\x1b0vld.", "ef", "0"},
		{"u takes back the first insert", "", "abc\x1bu", "", "0"},
		{"p after a paste on nothing", "a", "\x1bdd\x1b[200~xyz\x1b[201~p", "xyza", "3"},
		{"u takes back a paste in normal", "ab", "\x1b0\x1b[200~xy\x1b[201~u", "ab", "0"},
		{"a paste drops a waiting operator", "ab cd", "\x1b0d\x1b[200~x\x1b[201~l", "xab cd", "2"},
		{". makes a pasted insert again", "aa bb", "\x1b0cw\x1b[200~xyz\x1b[201~\x1bw.", "xyz xyz", "6"},
		{"s on nothing", "", "\x1bsab\x1b", "ab", "1"},
		{"C on nothing", "", "\x1bCab\x1b", "ab", "1"},
		{". stops where its text object is not", `a "b" cc dd`, "\x1b0ci\"x\x1b$.", `a "x" cc dd`, "10"},
		{". stops where its find fails", "ab cb", "\x1b0cfbx\x1b$.", "x cb", "3"},
		{"j after f in visual", "aj bc", "\x1b0vfjd", " bc", "0"},
		{". typed as text does not recurse", "aj bc", "\x1b0vfjcd.\x1b0.", "d. bc", "0"},
		{"a pasted key name is text", "aa bb", "\x1b0i\x1b[200~enter\x1b[201~\x1bw.", "enteraa enterbb", "12"},
		{". makes the first insert again", "", "ab\x1b.", "aabb", "2"},
	} {
		t.Run(tt.name, func(t *testing.T) {
			f := vimRun(t, tt.start, splitKeys(tt.keys)...)
			got := f[len(f)-1]
			if got.query != tt.query || got.cursor != tt.cursor {
				t.Errorf("query %q cursor %s, want %q %s", got.query, got.cursor, tt.query, tt.cursor)
			}
		})
	}
}

// splitKeys splits typed keys into messages: an escape sequence whole, a
// paste whole, each other key alone.
func splitKeys(s string) []string {
	var out []string
	for len(s) > 0 {
		switch {
		case strings.HasPrefix(s, "\x1b[200~"):
			i := strings.Index(s, "\x1b[201~") + len("\x1b[201~")
			out, s = append(out, s[:i]), s[i:]
		case strings.HasPrefix(s, "\x1b["):
			i := 2
			for i < len(s) && (s[i] < 0x40 || s[i] > 0x7e) {
				i++
			}
			out, s = append(out, s[:i+1]), s[i+1:]
		default:
			r := []rune(s)[0]
			out, s = append(out, string(r)), s[len(string(r)):]
		}
	}
	return out
}

func TestVimList(t *testing.T) {
	f := vimRun(t, "", "\x1b", "j", "j", "k", "G", "g", "g", "3", "j")
	for i, want := range []string{"", "git status", "git log --oneline", "make test", "git log --oneline", "", "", "git status", "", "", "for f in *; do⏎ echo $f⏎done"} {
		if i >= len(f) || want == "" {
			continue
		}
		if got := selected(f[i].rows); got != want {
			t.Errorf("frame %d selects %q, want %q", i, got, want)
		}
	}
}

// shownMode is the mode the help row shows, as the default look writes
// it: vim: normal; "" for none.
func shownMode(rows []string) string {
	help := rows[len(rows)-1]
	for _, mode := range []string{"visual line", "visual", "normal", "insert"} {
		if strings.Contains(help, "vim: "+mode+" ") {
			return mode
		}
	}
	return ""
}

func TestVimModes(t *testing.T) {
	f := vimRun(t, "git", "\x1b", "v", "\x1b", "i", "\x1b", "V")
	for i, want := range []string{"insert", "normal", "visual", "normal", "insert", "normal", "visual line"} {
		if got := shownMode(f[i].rows); got != want {
			t.Errorf("frame %d shows %q, want %q: %q", i, got, want, f[i].rows[len(f[i].rows)-1])
		}
	}
	if help := f[1].rows[len(f[1].rows)-1]; !strings.Contains(help, "j/k select") || !strings.Contains(help, "i insert") {
		t.Errorf("normal help %q", help)
	}
	if help := f[0].rows[len(f[0].rows)-1]; !strings.Contains(help, "esc normal") {
		t.Errorf("insert help %q", help)
	}
	// Visual shows what it selects on the query
	if !strings.Contains(strings.Join(f[2].hl, "\n"), "2\t3\t") {
		t.Errorf("visual highlight %q", f[2].hl)
	}
	// Esc in normal cancels, Enter accepts
	if f := vimRun(t, "git", "\x1b", "\x1b"); f[2].end != "x" {
		t.Errorf("esc in normal: %+v", f[2])
	}
	if f := vimRun(t, "make", "\x1b", "\r"); f[2].end != "r" || f[2].result != "make test" {
		t.Errorf("enter in normal: %+v", f[2])
	}
	// Without vim mode, Esc cancels at once
	if f := run(t, New(Of(commands), history.Global, "git", 80, 30), "\x1b"); f[1].end != "x" {
		t.Errorf("esc without vim: %+v", f[1])
	}
}

func TestTextObjects(t *testing.T) {
	for _, tt := range []struct {
		q      string
		p      int
		around bool
		obj    rune
		want   string // what the range covers; "-" for none
	}{
		{`a "b c" d`, 0, false, '"', "b c"}, // before the quotes: the next pair
		{`a "b c" d`, 4, true, '"', `"b c" `},
		{`a "b" "c" d`, 6, false, '"', "c"},
		{`f(a(b)c)`, 4, false, '(', "b"},
		{`f(a(b)c)`, 6, false, ')', "a(b)c"},
		{`f(a(b)c)`, 1, true, 'b', "(a(b)c)"},
		{`x [a] y`, 3, false, ']', "a"},
		{`{a}`, 1, true, 'B', "{a}"},
		{`no brackets`, 3, false, '(', "-"},
		{`one`, 1, true, 'w', "one"},
		{`a  b`, 0, true, 'w', "a  "},
		{`a b`, 2, true, 'w', " b"},
		{`foo-bar baz`, 1, false, 'w', "foo"},
		{`foo-bar baz`, 1, false, 'W', "foo-bar"},
	} {
		s, e, ok := textObject([]rune(tt.q), tt.p, tt.around, tt.obj)
		got := "-"
		if ok {
			got = string([]rune(tt.q)[s:e])
		}
		if got != tt.want {
			t.Errorf("%q at %d %v %c: %q, want %q", tt.q, tt.p, tt.around, tt.obj, got, tt.want)
		}
	}
}

func TestVimRepeatSkipsListKeys(t *testing.T) {
	// The scope changed and the list moved in an insert are not made
	// again by .: only the change to the query is
	f := vimRun(t, "aa bb cc", splitKeys("\x1b0cwx\x12\x12\x1b[A\x1bw.")...)
	last := f[len(f)-1]
	if last.query != "x x cc" || scopeOf(last) != "dir" {
		t.Errorf("query %q, title %q", last.query, last.rows[0])
	}
}

func TestVimRepeatSkipsListKeysInVisual(t *testing.T) {
	// ctrl+x and j in visual are not made again by .: only the delete
	list := []history.Command{{Text: "xyz a"}, {Text: "xyz b"}, {Text: "xyz c"}, {Text: "xyz d"}}
	m := New(Of(list), history.Global, "xyz", 80, 30)
	hidden := 0
	m.OnHide(func(history.Command) error { hidden++; return nil }, 0)
	m.SetVim(true, false)
	f := run(t, m, splitKeys("\x1b0v\x18jd.")...)
	if last := f[len(f)-1]; last.query != "z" || hidden != 1 {
		t.Errorf("query %q, hidden %d", last.query, hidden)
	}
}

func TestVimFailedRepeatEndsInNormal(t *testing.T) {
	f := vimRun(t, "aj bc", splitKeys("\x1b0vfjcd.\x1b0.")...)
	if last := f[len(f)-1]; shownMode(last.rows) != "normal" {
		t.Errorf("help %q", last.rows[len(last.rows)-1])
	}
}

func TestVimCounts(t *testing.T) {
	// A count is at most maxCount, so a huge one does not hang
	f := vimRun(t, "aa bb", splitKeys("\x1b0999999999999w")...)
	if last := f[len(f)-1]; last.cursor != "4" {
		t.Errorf("cursor %s", last.cursor)
	}
	// The count of a list key in visual is not recorded with it
	f = vimRun(t, "aa bb", splitKeys("\x1b0v100j100kwd.")...)
	if last := f[len(f)-1]; last.query != "" {
		t.Errorf("query %q", last.query)
	}
}

func TestVimVisualDigitsAreKeys(t *testing.T) {
	// A 0 that moves and a digit f finds stay in the record when a list
	// key is left out
	f := vimRun(t, "aa bb cc", splitKeys("\x1b$v0\x12du$.")...)
	if last := f[len(f)-1]; last.query != "" {
		t.Errorf("0: query %q", last.query)
	}
	f = vimRun(t, "a3 bb cc dd", splitKeys("\x1b0vf3\x12cxyz\x1bu0.")...)
	if last := f[len(f)-1]; last.query != "xyz bb cc dd" {
		t.Errorf("f3: query %q", last.query)
	}
}

func TestVimHugeCountsStaySmall(t *testing.T) {
	f := vimRun(t, "abcde", splitKeys("\x1byy9999p")...)
	if q := f[len(f)-1].query; len(q) > maxQuery {
		t.Errorf("p made %d runes", len(q))
	}
}

func TestVimPasteDropsHeldCount(t *testing.T) {
	f := vimRun(t, "aa bb cc dd ee ff", splitKeys("\x1b0v3\x1b[200~x\x1b[201~u0vldu.")...)
	// . deletes the two characters vl selected, not four
	if last := f[len(f)-1]; len(last.query) != len("aa bb cc dd ee ff")-2 {
		t.Errorf("query %q", last.query)
	}
}

func TestVimStartsInNormal(t *testing.T) {
	m := New(Of(commands), history.Global, "git log", 80, 30)
	m.SetVim(true, true)
	f := run(t, m, "j", "0", "x")
	if shownMode(f[0].rows) != "normal" || f[0].cursor != "6" {
		t.Errorf("first frame: help %q cursor %s", f[0].rows[len(f[0].rows)-1], f[0].cursor)
	}
	if got := selected(f[1].rows); got != "git log --oneline" {
		t.Errorf("j selects %q", got)
	}
	if last := f[len(f)-1]; last.query != "it log" {
		t.Errorf("query %q", last.query)
	}
}

func TestVimFrom(t *testing.T) {
	yes, no := true, false
	if on, normal, look, err := VimFrom(config.Vim{Enabled: &yes, Start: "normal"}); !on || !normal || look != DefaultVimLook || err != nil {
		t.Errorf("normal: %v %v %+v %v", on, normal, look, err)
	}
	if on, normal, look, err := VimFrom(config.Vim{}); on || normal || look != DefaultVimLook || err != nil {
		t.Errorf("none: %v %v %+v %v", on, normal, look, err)
	}
	if _, _, _, err := VimFrom(config.Vim{Start: "visual"}); err == nil || !strings.Contains(err.Error(), `controls.vim.start: unknown value "visual" (insert, normal)`) {
		t.Errorf("unknown: %v", err)
	}
	// What is set is taken; what is unknown keeps the default and is said
	_, _, look, err := VimFrom(config.Vim{
		Indicator:   config.Indicator{Style: "badge", ShowInsert: &no, Place: "bottom", Color: "fixed"},
		CursorStyle: config.CursorStyle{Insert: "keep", Normal: "beam"},
	})
	want := VimLook{Style: "badge", ShowInsert: false, Place: "help", Color: "fixed", InsertCursor: "keep", NormalCursor: "block"}
	if look != want {
		t.Errorf("look %+v, want %+v", look, want)
	}
	for _, msg := range []string{
		`controls.vim.indicator.place: unknown value "bottom" (title, scope, help)`,
		`controls.vim.cursor_style.normal: unknown value "beam" (keep, block, bar, underline)`,
	} {
		if err == nil || !strings.Contains(err.Error(), msg) {
			t.Errorf("error %v, want %s", err, msg)
		}
	}
}

// indicatorModel is a model in vim mode, opening in normal or insert, with
// the look l.
func indicatorModel(l VimLook, normal bool, width int) *Model {
	m := New(Of(commands), history.Repo, "", width, 30)
	m.SetVim(true, normal)
	m.SetVimLook(l)
	return m
}

func TestVimIndicator(t *testing.T) {
	d := DefaultVimLook
	with := func(f func(*VimLook)) VimLook { l := d; f(&l); return l }
	for _, tt := range []struct {
		name   string
		look   VimLook
		normal bool
		title  string // in the title; "" for nothing of the mode there
		help   string // in the help row
	}{
		{"default insert", d, false, "", "  vim: insert  ↑/↓ select"},
		{"default normal", d, true, "", "  vim: normal  j/k select"},
		{"insert hidden", with(func(l *VimLook) { l.ShowInsert = false }), false, "", "  ↑/↓ select"},
		{"text in the title", with(func(l *VimLook) { l.Style, l.Place = "text", "title" }), true, "of 5  NORMAL", "  j/k select"},
		{"statusline", with(func(l *VimLook) { l.Style = "statusline" }), true, "", "  -- NORMAL --  j/k select"},
		{"badge before the scope", with(func(l *VimLook) { l.Style, l.Place = "badge", "scope" }), false, " INSERT   no repository  scope: repo", "  ↑/↓ select"},
	} {
		f := run(t, indicatorModel(tt.look, tt.normal, 90))
		title, help := f[0].rows[0], f[0].rows[len(f[0].rows)-1]
		if tt.title != "" && !strings.Contains(title, tt.title) {
			t.Errorf("%s: title %q, want %q", tt.name, title, tt.title)
		}
		for _, mode := range []string{"INSERT", "NORMAL", "insert", "normal"} {
			if tt.title == "" && strings.Contains(title, mode) {
				t.Errorf("%s: title %q shows the mode", tt.name, title)
			}
		}
		if !strings.HasPrefix(help, tt.help) {
			t.Errorf("%s: help %q, want %q", tt.name, help, tt.help)
		}
	}
	// No mode without vim mode
	m := New(Of(commands), history.Repo, "", 90, 30)
	if f := run(t, m); strings.Contains(f[0].rows[len(f[0].rows)-1], "vim:") {
		t.Errorf("no vim: %q", f[0].rows[len(f[0].rows)-1])
	}
}

func TestVimIndicatorColors(t *testing.T) {
	th := themes[DefaultLook.Theme]
	for _, tt := range []struct {
		color string
		keys  []string
		want  string
	}{
		{"per_mode", nil, th.ModeInsert},
		{"per_mode", []string{"\x1b"}, th.ModeNormal},
		{"per_mode", []string{"\x1b", "v"}, th.ModeVisual},
		{"fixed", nil, th.Scope},
		{"fixed", []string{"\x1b"}, th.Scope},
	} {
		l := DefaultVimLook
		l.Color = tt.color
		m := indicatorModel(l, false, 90)
		run(t, m, tt.keys...)
		if ind := m.indicator("help"); len(ind) != 2 || ind[1].st.fg != tt.want || !ind[1].st.bold {
			t.Errorf("%s after %q: %+v, want %s", tt.color, tt.keys, ind, tt.want)
		}
	}
	// A badge is the mode's color behind the theme's dark text
	l := DefaultVimLook
	l.Style = "badge"
	if ind := indicatorModel(l, true, 90).indicator("help"); len(ind) != 1 || ind[0].st.bg != th.ModeNormal || ind[0].st.fg != th.Visual.fg {
		t.Errorf("badge: %+v", ind)
	}
}

func TestVimIndicatorFits(t *testing.T) {
	// Every row stays in the width, for every style and place, in every
	// mode, the three scopes shown or not
	for _, style := range indicatorStyles {
		for _, place := range indicatorPlaces {
			for _, width := range []int{30, 50, 90} {
				l := DefaultVimLook
				l.Style, l.Place = style, place
				m := indicatorModel(l, false, width)
				for _, keys := range [][]string{nil, {"\x1b"}, {"V"}, {"\x12"}} {
					for _, f := range run(t, m, keys...) {
						for _, row := range f.rows {
							if n := cells(row); n > width-2 {
								t.Errorf("%s %s %d: %d columns: %q", style, place, width, n, row)
							}
						}
					}
				}
			}
		}
	}
}

func TestVimIndicatorScopeClick(t *testing.T) {
	// A click on the mode before the scope does not change the scope
	l := DefaultVimLook
	l.Style, l.Place = "badge", "scope"
	m := indicatorModel(l, true, 90)
	run(t, m)
	right := m.titleRightIn(88)
	start := 88 - width(right)
	m.clickTitle(start + 1)
	if m.showScopes() || m.scope != history.Repo {
		t.Errorf("click on the mode: scope %v, shown %v", m.scope, m.showScopes())
	}
	m.clickTitle(87)
	if !m.showScopes() {
		t.Errorf("click on the scope did not show the scopes")
	}
}

func TestVimCursorShape(t *testing.T) {
	// Insert's shape, then normal's, which visual shares, then insert's
	f := vimRun(t, "git", "\x1b", "v", "\x1b", "i")
	for i, want := range []string{"6", "2", "2", "2", "6"} {
		if f[i].shape != want {
			t.Errorf("frame %d shape %q, want %q", i, f[i].shape, want)
		}
	}
	// keep asks for none; underline is 4
	l := DefaultVimLook
	l.InsertCursor, l.NormalCursor = "keep", "underline"
	f = run(t, indicatorModel(l, false, 90), "\x1b")
	if f[0].shape != "" || f[1].shape != "4" {
		t.Errorf("keep, underline: %q %q", f[0].shape, f[1].shape)
	}
	// Without vim mode, none
	if f := run(t, New(Of(commands), history.Global, "", 90, 30)); f[0].shape != "" {
		t.Errorf("no vim: %q", f[0].shape)
	}
}
