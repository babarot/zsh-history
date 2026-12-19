package search

import (
	"encoding/hex"
	"errors"
	"fmt"
	"slices"
	"strings"
	"testing"
	"time"
	"unicode"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"

	"github.com/babarot/zsh-history/internal/history"
	"github.com/babarot/zsh-history/internal/records"
)

var commands = []history.Command{
	{Text: "git status", InScope: true},
	{Text: "git log --oneline", InScope: true},
	{Text: "make test"},
	{Text: "echo 日本語"},
	{Text: "for f in *; do\n\techo $f\ndone"},
}

// frame is one frame as zsh reads it.
type frame struct {
	n      int
	query  string
	cursor string
	rows   []string
	hl     []string
	result string
	end    string // "r", "x" or ""
	tick   string // the ms of t, when a tick is asked for
	shape  string // the n of k, the cursor's shape; "" for the terminal's own
}

func parse(t *testing.T, out string) []frame {
	t.Helper()
	var frames []frame
	var f *frame
	for line := range strings.SplitSeq(strings.TrimSuffix(out, "\n"), "\n") {
		kind, rest, _ := strings.Cut(line, "\t")
		if kind != "s" && f == nil {
			t.Fatalf("%q before s: %q", line, out)
		}
		switch kind {
		case "s":
			f = &frame{}
			if _, err := fmt.Sscan(rest, &f.n); err != nil {
				t.Fatalf("s %q: %v", rest, err)
			}
		case "q":
			f.query = unescape(t, rest)
		case "c":
			f.cursor = rest
		case "p":
			f.rows = append(f.rows, unescape(t, rest))
		case "h":
			f.hl = append(f.hl, rest)
		case "r":
			f.end, f.result = "r", unescape(t, rest)
		case "x":
			f.end = "x"
		case "t":
			f.tick = rest
		case "k":
			f.shape = rest
		case "m", "a":
		case "e":
			frames = append(frames, *f)
			f = nil
		default:
			t.Fatalf("unknown line %q", line)
		}
	}
	if f != nil {
		t.Fatalf("a frame without its end: %q", out)
	}
	return frames
}

func unescape(t *testing.T, s string) string {
	t.Helper()
	u, ok := records.Unescape(s)
	if !ok {
		t.Fatalf("bad escape in %q", s)
	}
	return u
}

// run sends each element of keys as one message and returns the frames.
func run(t *testing.T, m *Model, keys ...string) []frame {
	t.Helper()
	var in strings.Builder
	for i, k := range keys {
		fmt.Fprintf(&in, "%d %s\n", i+1, hex.EncodeToString([]byte(k)))
	}
	var out strings.Builder
	done := make(chan error, 1)
	go func() { done <- Run(strings.NewReader(in.String()), &out, m) }()
	select {
	case err := <-done:
		if err != nil {
			t.Fatal(err)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("Run did not return")
	}
	return parse(t, out.String())
}

// texts are the commands of the candidate rows, between the title and the
// help: without the bar, the headings, the blank rows and the right column.
func texts(rows []string) []string {
	var out []string
	for _, r := range rows[1 : len(rows)-1] {
		t := strings.TrimSpace(r)
		if t == "" || strings.HasPrefix(t, "──") || strings.HasPrefix(t, "↑ ") || strings.HasPrefix(t, "↓ ") {
			continue
		}
		t = strings.TrimSpace(strings.TrimPrefix(t, "▎"))
		// The right column, apart from the command by three blanks or more
		if i := strings.Index(t, "   "); i >= 0 {
			t = t[:i]
		}
		out = append(out, strings.TrimSuffix(strings.TrimSpace(t), " —"))
	}
	return out
}

// selected is the command of the selected row.
func selected(rows []string) string {
	for _, r := range rows[1 : len(rows)-1] {
		if strings.HasPrefix(r, "▎") {
			return texts([]string{"", r, ""})[0]
		}
	}
	return ""
}

func TestFirstFrame(t *testing.T) {
	f := run(t, New(Of(commands), history.Global, "", 80, 30))
	if len(f) != 1 || f[0].n != 0 {
		t.Fatalf("frames %+v", f)
	}
	got := f[0]
	if got.query != "" || got.cursor != "0" {
		t.Errorf("query %q cursor %s", got.query, got.cursor)
	}
	if !strings.HasPrefix(got.rows[0], " zhist  5 of 5 ") || !strings.HasSuffix(got.rows[0], "scope: global") {
		t.Errorf("title %q", got.rows[0])
	}
	want := []string{"git status", "git log --oneline", "make test", "echo 日本語", "for f in *; do⏎ echo $f⏎done"}
	if g := texts(got.rows); strings.Join(g, "|") != strings.Join(want, "|") {
		t.Errorf("candidates %q, want %q", g, want)
	}
	if selected(got.rows) != "git status" {
		t.Errorf("the first is not selected: %q", got.rows[1])
	}
	if help := got.rows[len(got.rows)-1]; !strings.HasPrefix(help, "  ↑/↓ select • enter accept • ^r scope • esc cancel ") || !strings.HasSuffix(help, "1/5") {
		t.Errorf("help %q", help)
	}
	// Rows up to the height, so that the help stays where it is
	if len(got.rows) != 1+maxRows+1 {
		t.Errorf("%d rows", len(got.rows))
	}
}

func TestKeysOfAMessageMakeOneFrame(t *testing.T) {
	// Typed fast: g, i, t, down and space in one message
	f := run(t, New(Of(commands), history.Global, "", 80, 30), "git\x1b[B ", "l")
	if len(f) != 3 {
		t.Fatalf("%d frames, want 3: %+v", len(f), f)
	}
	if f[1].n != 1 || f[1].query != "git " || f[1].cursor != "4" {
		t.Errorf("frame 1: n %d query %q cursor %s", f[1].n, f[1].query, f[1].cursor)
	}
	// The down was before the space, which filtered again
	if selected(f[1].rows) != "git status" {
		t.Errorf("frame 1 selects %q", selected(f[1].rows))
	}
	if g := texts(f[2].rows); len(g) != 1 || g[0] != "git log --oneline" {
		t.Errorf("frame 2 candidates %q", g)
	}
}

func TestAccept(t *testing.T) {
	f := run(t, New(Of(commands), history.Global, "make", 80, 30), "\x1b[A", "\r", "never read")
	if len(f) != 3 || f[2].end != "r" || f[2].result != "make test" || f[2].n != 2 {
		t.Fatalf("frames %+v", f)
	}
	// A multi-line command comes back whole
	f = run(t, New(Of(commands), history.Global, "for", 80, 30), "\r")
	if f[1].result != "for f in *; do\n\techo $f\ndone" {
		t.Errorf("result %q", f[1].result)
	}
	// With no candidate, the query
	f = run(t, New(Of(commands), history.Global, "nothing like it", 80, 30), "\r")
	if f[1].end != "r" || f[1].result != "nothing like it" {
		t.Errorf("frame %+v", f[1])
	}
}

func TestCancel(t *testing.T) {
	for _, key := range []string{"\x1b", "\x03"} {
		f := run(t, New(Of(commands), history.Global, "git", 80, 30), "x", key, "never read")
		if len(f) != 3 || f[2].end != "x" {
			t.Errorf("%q: frames %+v", key, f)
		}
	}
}

func TestEndOfInput(t *testing.T) {
	f := run(t, New(Of(commands), history.Global, "", 80, 30), "g")
	if len(f) != 2 || f[1].end != "" {
		t.Errorf("frames %+v", f)
	}
}

func TestEditing(t *testing.T) {
	for _, tt := range []struct {
		name, start, keys, query, cursor string
	}{
		{"backspace", "gitx", "\x7f", "git", "3"},
		{"left and insert", "gt", "\x1b[Di", "git", "2"},
		{"ctrl+a and insert", "it", "\x01g", "git", "1"},
		{"ctrl+e", "git", "\x01\x05", "git", "3"},
		{"ctrl+w", "git log --one", "\x17", "git log ", "8"},
		{"ctrl+w over spaces", "git log  ", "\x17", "git ", "4"},
		{"ctrl+u", "git log", "\x1b[D\x1b[D\x15", "og", "0"},
		{"ctrl+k", "git log", "\x01\x1b[C\x1b[C\x1b[C\x0b", "git", "3"},
		{"delete", "gixt", "\x01\x1b[C\x1b[C\x1b[3~", "git", "2"},
		{"multibyte", "echo 日本", "語", "echo 日本語", "8"},
		{"paste with a newline", "", "\x1b[200~git\nlog\x1b[201~", "git log", "7"},
		{"tab in a paste", "", "\x1b[200~a\tb\x1b[201~", "a b", "3"},
		{"alt+b", "git log --one", "\x1bb", "git log --one", "10"},
		{"alt+b twice", "git log --one", "\x1bb\x1bb", "git log --one", "4"},
		{"alt+f", "git log --one", "\x01\x1bf", "git log --one", "3"},
		{"alt+f over a dash", "git log --one", "\x01\x1bf\x1bf\x1bf", "git log --one", "13"},
		{"alt+d", "git log --one", "\x01\x1bd", " log --one", "0"},
		{"alt+d from a space", "git log --one", "\x01\x1bf\x1bd", "git --one", "3"},
		// Keys given up: none edits the query
		{"ctrl+h, ctrl+d, tab", "git", "\x08\x01\x04\t", "git", "0"},
	} {
		t.Run(tt.name, func(t *testing.T) {
			f := run(t, New(Of(commands), history.Global, tt.start, 80, 30), tt.keys)
			if got := f[len(f)-1]; got.query != tt.query || got.cursor != tt.cursor {
				t.Errorf("query %q cursor %s, want %q %s", got.query, got.cursor, tt.query, tt.cursor)
			}
		})
	}
}

func TestSelection(t *testing.T) {
	m := New(Of(commands), history.Global, "", 80, 30)
	f := run(t, m, "\x1b[B\x1b[B", "\x10", "\x0e\x0e\x0e\x0e\x0e\x0e")
	sel := func(fr frame) string { return selected(fr.rows) }
	for i, want := range []string{"git status", "make test", "git log --oneline", "for f in *; do⏎ echo $f⏎done"} {
		if got := sel(f[i]); got != want {
			t.Errorf("frame %d selects %q, want %q", i, got, want)
		}
	}
}

func TestScroll(t *testing.T) {
	var many []history.Command
	for i := range 50 {
		many = append(many, history.Command{Text: fmt.Sprintf("cmd %02d", i)})
	}
	// 10 lines leave 6 rows for the list: 4 candidates, and a row above and
	// below that says how many are there
	f := run(t, New(Of(many), history.Global, "", 80, 10), strings.Repeat("\x1b[B", 8), strings.Repeat("\x1b[A", 8), strings.Repeat("\x1b[B", 60))
	g := texts(f[1].rows)
	rows := strings.Join(f[1].rows, "\n")
	if len(g) != 4 || g[0] != "cmd 05" || g[3] != "cmd 08" || !strings.Contains(rows, "↑ 5 more  pgup") || !strings.Contains(rows, "↓ 41 more  pgdn") {
		t.Errorf("rows %q", f[1].rows)
	}
	// Back at the top, nothing above
	if rows := strings.Join(f[2].rows, "\n"); strings.Contains(rows, "   ↑ ") || !strings.Contains(rows, "↓ 45 more") || texts(f[2].rows)[0] != "cmd 00" {
		t.Errorf("top %q", f[2].rows)
	}
	// At the end, nothing below
	if rows := strings.Join(f[3].rows, "\n"); strings.Contains(rows, "   ↓ ") || !strings.Contains(rows, "↑ 45 more") || selected(f[3].rows) != "cmd 49" {
		t.Errorf("end %q", f[3].rows)
	}
}

func TestUnknownInScope(t *testing.T) {
	f := run(t, New(Of(commands), history.Dir, "", 80, 30))
	// make test has no record: dimmed in dir, not in global
	// make test has no record: dimmed, after a dash, in dir; not in global
	if !strings.Contains(strings.Join(f[0].rows, "\n"), "make test") || !strings.Contains(strings.Join(f[0].rows, "\n"), "—") {
		t.Errorf("no row of no record in dir: %q", f[0].rows)
	}
	f = run(t, New(Of(commands), history.Global, "", 80, 30))
	if strings.Contains(strings.Join(f[0].rows, "\n"), "—") {
		t.Errorf("a row of no record in global: %q", f[0].rows)
	}
}

func TestHideUnrecorded(t *testing.T) {
	hide := func(scope history.Scope, query string) *Model {
		m := New(Of(commands), scope, query, 80, 30)
		l := DefaultLook
		l.Unrecorded = "hide"
		m.SetLook(l)
		return m
	}
	// In dir, those with no record go, and the title says how many
	f := run(t, hide(history.Dir, ""))
	if g := texts(f[0].rows); strings.Join(g, "|") != "git status|git log --oneline" {
		t.Errorf("dir: %q", f[0].rows)
	}
	if !strings.Contains(f[0].rows[0], "2 of 2 ⋅ 3 no record") {
		t.Errorf("title %q", f[0].rows[0])
	}
	// A query that only they match lists them, dimmed, as dim does
	f = run(t, hide(history.Dir, "make"))
	if g := texts(f[0].rows); strings.Join(g, "|") != "make test" || !strings.Contains(f[0].rows[0], "1 of 5") || strings.Contains(f[0].rows[0], "no record") {
		t.Errorf("only unrecorded match: %q", f[0].rows)
	}
	// Typing a query that a command run here matches hides them again
	f = run(t, hide(history.Dir, ""), "l", "o", "g")
	if g := texts(f[3].rows); strings.Join(g, "|") != "git log --oneline" {
		t.Errorf("after typing: %q", f[3].rows)
	}
	// Global has no unrecorded: every command
	f = run(t, hide(history.Global, ""))
	if len(texts(f[0].rows)) != len(commands) || strings.Contains(f[0].rows[0], "no record") {
		t.Errorf("global: %q", f[0].rows)
	}
}

// TestHighlight checks that each region falls on the text it styles: the
// regions count characters from the start of BUFFER, then POSTDISPLAY with
// a newline before each row.
func TestHighlight(t *testing.T) {
	f := run(t, New(Of(commands), history.Global, "本 echo", 80, 30))[0]
	all := []rune(f.query + "\n" + strings.Join(f.rows, "\n"))
	var hits []string
	for _, h := range f.hl {
		var start, end int
		var st string
		if _, err := fmt.Sscanf(h, "%d\t%d\t%s", &start, &end, &st); err != nil {
			t.Fatalf("h %q: %v", h, err)
		}
		if start < 0 || end > len(all) || start >= end {
			t.Fatalf("region %q out of %d characters", h, len(all))
		}
		if strings.Contains(st, "bg="+themes[DefaultLook.Theme].MatchBg.bg) {
			hits = append(hits, string(all[start:end]))
		}
	}
	if strings.Join(hits, "|") != "echo|本" {
		t.Errorf("matched %q, want echo and 本", hits)
	}
	q := len([]rune(f.query))
	if got := string(all[q+1 : q+7]); got != " zhist" {
		t.Errorf("POSTDISPLAY starts %q", got)
	}
}

func TestEscaped(t *testing.T) {
	// A tab in the query and a newline in a row stay on one line each
	f := run(t, New(Of([]history.Command{{Text: "a\tb"}}), history.Global, "", 80, 30), "\x1b[200~x\x1b[201~")
	if f[1].query != "x" {
		t.Errorf("query %q", f[1].query)
	}
	f = run(t, New(Of([]history.Command{{Text: "a\\b"}}), history.Global, "a\\", 80, 30), "\r")
	if f[1].result != "a\\b" {
		t.Errorf("result %q", f[1].result)
	}
}

func TestClip(t *testing.T) {
	for _, text := range []string{
		strings.Repeat("あ", 50),
		// Joined emoji: ZLE shows each part and expands the joiners
		strings.Repeat("👨\u200d👩\u200d👧\u200d👦", 5),
		// Combining marks and a variation selector
		strings.Repeat("e\u0301❤\ufe0f", 20),
		// Skin tones and a decomposed が
		strings.Repeat("👍🏽か\u3099", 20),
	} {
		f := run(t, New(Of([]history.Command{{Text: text}}), history.Global, "", 20, 30))[0]
		for _, r := range f.rows {
			// Each character counted on its own, as ZLE does
			w := 0
			for _, c := range r {
				if unicode.In(c, unicode.Cf, unicode.Mn, unicode.Me) || c >= 0x1f3fb && c <= 0x1f3ff {
					t.Errorf("row %q holds %U, which ZLE may expand", r, c)
				}
				w += ansi.StringWidth(string(c))
			}
			if w > 18 {
				t.Errorf("row %q is %d columns", r, w)
			}
		}
		if !strings.HasSuffix(strings.TrimRight(f.rows[1], " "), "…") {
			t.Errorf("row %q is not marked as cut", f.rows[1])
		}
	}
}

func TestSplitEscape(t *testing.T) {
	// An arrow sent in two messages moves the selection and types nothing
	for _, parts := range [][]string{{"\x1b[", "B"}, {"\x1b[1;", "2B"}, {"\x1bO", "B"}} {
		f := run(t, New(Of(commands), history.Global, "", 80, 30), parts...)
		last := f[len(f)-1]
		if last.query != "" {
			t.Errorf("%q: typed %q", parts, last.query)
		}
		// shift+down is no key of the search; down moves
		if parts[1] == "B" && !strings.HasPrefix(last.rows[2], "▎") {
			t.Errorf("%q: rows %q", parts, last.rows[1:3])
		}
	}
	// The end of a paste split right after its ESC still ends the paste,
	// and the Enter after it accepts
	f := run(t, New(Of(commands), history.Global, "", 80, 30), "\x1b[200~make\x1b", "[201~\r")
	if last := f[len(f)-1]; last.end != "r" || last.result != "make test" {
		t.Errorf("split paste end: %+v", last)
	}
	// A lone ESC still cancels at once
	if f := run(t, New(Of(commands), history.Global, "", 80, 30), "\x1b", "never read"); f[1].end != "x" {
		t.Errorf("frames %+v", f)
	}
}

func TestBadMessageGetsAFrame(t *testing.T) {
	var out strings.Builder
	if err := Run(strings.NewReader("1 zz\n2 0\n"), &out, New(Of(commands), history.Global, "", 80, 30)); err != nil {
		t.Fatal(err)
	}
	if f := parse(t, out.String()); len(f) != 3 || f[1].n != 1 || f[2].n != 2 {
		t.Errorf("frames %+v", f)
	}
}

func TestPrintable(t *testing.T) {
	for in, want := range map[string]string{
		"a\u3000b\u00a0c": "a\u3000b\u00a0c",
		"rm 🗑 x":          "rm ? x",
		"ok 👍 x":          "ok 👍 x",
		"\ue0a0 branch":   "? branch",
	} {
		if got := printable(in); got != want {
			t.Errorf("printable(%q) = %q, want %q", in, got, want)
		}
	}
}

// BenchmarkPaste pastes 1000 characters into a search over 100k commands,
// as one message.
func BenchmarkPaste(b *testing.B) {
	all := make([]history.Command, 100000)
	for i := range all {
		all[i] = history.Command{Text: fmt.Sprintf("kubectl get pods -n namespace-%d -o wide", i)}
	}
	paste := "1 " + hex.EncodeToString([]byte("\x1b[200~"+strings.Repeat("x", 1000)+"\x1b[201~")) + "\n"
	for b.Loop() {
		var out strings.Builder
		if err := Run(strings.NewReader(paste), &out, New(Of(all), history.Global, "", 80, 30)); err != nil {
			b.Fatal(err)
		}
	}
}

func TestScope(t *testing.T) {
	lists := map[history.Scope][]history.Command{
		history.Global: {{Text: "git status", InScope: true}, {Text: "make test", InScope: true}, {Text: "ls"}},
		history.Dir:    {{Text: "make test", InScope: true}, {Text: "ls"}},
		history.Repo:   {{Text: "git status", InScope: true}, {Text: "make test", InScope: true}, {Text: "ls"}},
	}
	in := func(s history.Scope) []history.Command { return lists[s] }
	// The first ctrl+r shows the three; pressed while they show, the next
	f := run(t, New(in, history.Global, "", 80, 30), "\x12\x12", "s", "\x12", "\x12", "\t", "\x1b[Z")
	for i, want := range []struct {
		scope string
		rows  []string
	}{
		{"global", []string{"git status", "make test", "ls"}},
		{"dir", []string{"make test", "ls"}},
		// The query stays as the scope changes
		{"dir", []string{"make test", "ls"}},
		{"repo", []string{"git status", "make test", "ls"}},
		{"global", []string{"git status", "make test", "ls"}},
		// Tab and shift+Tab do nothing now
		{"global", []string{"git status", "make test", "ls"}},
		{"global", []string{"git status", "make test", "ls"}},
	} {
		if scopeOf(f[i]) != want.scope {
			t.Errorf("frame %d title %q, want scope %s", i, f[i].rows[0], want.scope)
		}
		if g := texts(f[i].rows); strings.Join(g, "|") != strings.Join(want.rows, "|") {
			t.Errorf("frame %d candidates %q, want %q", i, g, want.rows)
		}
	}
	if f[5].query != "s" {
		t.Errorf("query %q after the scopes changed", f[5].query)
	}
	// Enter takes the selected one of the scope
	f = run(t, New(in, history.Global, "", 80, 30), "\x12\x12\r")
	if f[1].result != "make test" {
		t.Errorf("accepted %q in dir", f[1].result)
	}
}

func TestHideKey(t *testing.T) {
	list := []history.Command{{Text: "a", Hash: "1"}, {Text: "b", Hash: "2"}, {Text: "c", Hash: "3"}}
	var hidden []string
	in := func(history.Scope) []history.Command {
		return slices.DeleteFunc(slices.Clone(list), func(c history.Command) bool { return slices.Contains(hidden, c.Hash) })
	}
	m := New(in, history.Global, "", 80, 30)
	m.OnHide(func(c history.Command) error {
		if c.Text == "c" {
			return errors.New("locked")
		}
		hidden = append(hidden, c.Hash)
		return nil
	}, 4)
	// Down to b, hide it: the selection stays at that place, now c; c fails
	f := run(t, m, "\x1b[B", "\x18", "\x18")
	if g := texts(f[2].rows); strings.Join(g, "|") != "a|c" || !strings.HasPrefix(f[2].rows[2], "▎") {
		t.Errorf("after hiding: %q", f[2].rows)
	}
	if !strings.Contains(f[2].rows[0], "⋅ 5 hidden") || !strings.Contains(f[0].rows[0], "⋅ 4 hidden") {
		t.Errorf("titles %q, %q", f[0].rows[0], f[2].rows[0])
	}
	if !strings.Contains(f[3].rows[0], "not hidden: locked") || len(texts(f[3].rows)) != 2 {
		t.Errorf("a failed hide: %q", f[3].rows)
	}
	if !strings.Contains(f[0].rows[len(f[0].rows)-1], "^x hide") {
		t.Errorf("help %q", f[0].rows[len(f[0].rows)-1])
	}
	// Without OnHide, ctrl+x does nothing
	if f := run(t, New(Of(list), history.Global, "", 80, 30), "\x18"); len(texts(f[1].rows)) != 3 {
		t.Errorf("ctrl+x hid without OnHide: %q", f[1].rows)
	}
}

func TestSizeMessage(t *testing.T) {
	var got []tea.Msg
	readMessages(strings.NewReader("1 size 40 12\n2 size x 12\n"), func(m tea.Msg) { got = append(got, m) })
	want := []tea.Msg{SizeMsg{Columns: 40, Lines: 12}, seqMsg(1), seqMsg(2)}
	if fmt.Sprint(got) != fmt.Sprint(want) {
		t.Errorf("got %v, want %v", got, want)
	}
	m := New(Of(commands), history.Global, "", 100, 30)
	m.Update(SizeMsg{Columns: 40, Lines: 12})
	for _, r := range m.layout() {
		if w := width(r); w > 38 {
			t.Errorf("row %d columns wide after resize", w)
		}
	}
	if m.rows != 8 {
		t.Errorf("%d rows after resize", m.rows)
	}
}

func TestNoticeStays(t *testing.T) {
	m := New(Of(commands), history.Global, "", 120, 30)
	m.SetNotice("config: ui.theme: unknown\nvalue")
	for i, fr := range run(t, m, "g", "\x1b[B", "\x7f") {
		if !strings.Contains(fr.rows[0], "config: ui.theme: unknown value") {
			t.Errorf("frame %d: %q", i, fr.rows[0])
		}
	}
}

func TestNoticeLeavesScope(t *testing.T) {
	m := New(Of(commands), history.Global, "", 80, 30)
	m.SetNotice("config.yaml: ui.theme: unknown value \"solarized\" (alucard, catppuccin, catppuccin-latte, dracula, gruvbox, gruvbox-light, nord, tokyonight, tokyonight-day)")
	title := run(t, m)[0].rows[0]
	if !strings.HasSuffix(title, "scope: global") || !strings.Contains(title, "config.yaml: ui.theme") || !strings.Contains(title, "…") {
		t.Errorf("%q", title)
	}
}

func TestKeysGivenUp(t *testing.T) {
	// ctrl+j no longer accepts, nor ctrl+g cancels
	for _, key := range []string{"\x0a", "\x07"} {
		f := run(t, New(Of(commands), history.Global, "git", 80, 30), key)
		if f[1].end != "" {
			t.Errorf("%q ended the search: %+v", key, f[1])
		}
	}
}

// scopeOf is the scope a frame's title shows: after "scope: ", or among
// the three, the one on the selected row's background.
func scopeOf(f frame) string {
	title := f.rows[0]
	if _, name, ok := strings.Cut(title, "scope: "); ok && !strings.Contains(name, "│") {
		return name
	}
	start := len([]rune(f.query)) + 1
	visual := themes[DefaultLook.Theme].CursorRow
	for _, h := range f.hl {
		var a, b int
		var st string
		if _, err := fmt.Sscanf(h, "%d\t%d\t%s", &a, &b, &st); err != nil || !strings.Contains(st, "bg="+visual) || a < start {
			continue
		}
		r := []rune(title)
		if b-start <= len(r) {
			return strings.TrimSpace(string(r[a-start : b-start]))
		}
	}
	return ""
}

func TestScopeFlash(t *testing.T) {
	now := time.Unix(1000, 0)
	m := New(Of(commands), history.Global, "", 100, 30)
	m.now = func() time.Time { return now }
	frame := func(n int) frame {
		var b strings.Builder
		_ = m.WriteFrame(&b, n)
		return parse(t, b.String())[0]
	}
	ctrlR := tea.KeyPressMsg{Code: 'r', Mod: tea.ModCtrl}
	// The first ctrl+r shows the three and changes nothing
	m.Update(ctrlR)
	f := frame(1)
	if !strings.HasSuffix(f.rows[0], "scope:  global │ dir │ repo ") || scopeOf(f) != "global" || f.tick != "2001" {
		t.Fatalf("first ctrl+r: title %q tick %q", f.rows[0], f.tick)
	}
	// Pressed while they show, the next; the moment starts again
	now = now.Add(time.Second)
	m.Update(ctrlR)
	if f := frame(2); scopeOf(f) != "dir" || f.tick != "2001" {
		t.Fatalf("second ctrl+r: scope %q tick %q", scopeOf(f), f.tick)
	}
	// Two seconds on, the tick the frame asked for brings the name back
	now = now.Add(2 * time.Second)
	m.Update(TickMsg{})
	if f := frame(3); !strings.HasSuffix(f.rows[0], "scope: dir") || f.tick != "" {
		t.Errorf("after the flash: title %q tick %q", f.rows[0], f.tick)
	}
	// Then the first press shows them again, without changing
	m.Update(ctrlR)
	if f := frame(4); scopeOf(f) != "dir" {
		t.Errorf("again: scope %q", scopeOf(f))
	}
	// With name the key changes at once and the three never show
	n := New(Of(commands), history.Global, "", 100, 30)
	n.SetLook(Look{Scopes: "name"})
	n.Update(ctrlR)
	var b strings.Builder
	_ = n.WriteFrame(&b, 1)
	if f := parse(t, b.String())[0]; !strings.HasSuffix(f.rows[0], "scope: dir") || f.tick != "" {
		t.Errorf("name: title %q tick %q", f.rows[0], f.tick)
	}
	// With tabs the three always show, the key changes at once, no tick
	tabs := New(Of(commands), history.Global, "", 100, 30)
	tabs.SetLook(Look{Scopes: "tabs"})
	tabs.Update(ctrlR)
	b.Reset()
	_ = tabs.WriteFrame(&b, 1)
	if f := parse(t, b.String())[0]; f.tick != "" || scopeOf(f) != "dir" {
		t.Errorf("tabs: tick %q scope %q", f.tick, scopeOf(f))
	}
}

func TestTickMessage(t *testing.T) {
	var got []tea.Msg
	readMessages(strings.NewReader("4 tick\n"), func(m tea.Msg) { got = append(got, m) })
	if fmt.Sprint(got) != fmt.Sprint([]tea.Msg{TickMsg{}, seqMsg(4)}) {
		t.Errorf("%v", got)
	}
}

func TestScopeFlashNarrow(t *testing.T) {
	// On a narrow screen the place gives way to the three scopes
	m := New(Of(commands), history.Repo, "", 60, 30)
	m.SetPlace(history.Where{Dir: "/x", Repo: "github.com/someone/a-long-repository-name"})
	m.Update(tea.KeyPressMsg{Code: 'r', Mod: tea.ModCtrl})
	title := plain(m.layout()[0])
	if !strings.HasSuffix(title, "scope:  global │ dir │ repo ") || strings.Contains(title, "someone") {
		t.Errorf("%q", title)
	}
	// Narrower still, the label goes too, the three staying
	m.width = 40
	if title := plain(m.layout()[0]); !strings.HasSuffix(title, " global │ dir │ repo ") || strings.Contains(title, "scope:") {
		t.Errorf("narrower: %q", title)
	}
}
