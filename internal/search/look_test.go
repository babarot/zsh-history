package search

import (
	"fmt"
	"image/color"
	"slices"
	"strings"
	"syscall"
	"testing"
	"time"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"

	"github.com/babarot/zsh-history/internal/history"
)

func TestTokens(t *testing.T) {
	for _, tt := range []struct {
		in   string
		want []string // text:kind, blanks left out
	}{
		{"git status", []string{"git:cmd", "status:arg"}},
		{"git log --oneline -n 20", []string{"git:cmd", "log:arg", "--oneline:flag", "-n:flag", "20:num"}},
		{`echo "a b" 'c' $HOME ${X}`, []string{"echo:cmd", `"a b":str`, "'c':str", "$HOME:var", "${X}:var"}},
		{"ls | grep x && make", []string{"ls:cmd", "|:op", "grep:cmd", "x:arg", "&&:op", "make:cmd"}},
		{"cat < in.txt > ./out", []string{"cat:cmd", "<:op", "in.txt:arg", ">:op", "./out:path"}},
		{"echo $(date +%F)", []string{"echo:cmd", "$(:op", "date:cmd", "+%F:arg", "):op"}},
		{"for f in *; do⏎  jq . $f⏎done", []string{"for:op", "f:plain", "in:op", "*:plain", ";:op", "do:op", "jq:cmd", ".:path", "$f:var", "done:op"}},
		{"FOO=1 go test ~/x", []string{"FOO=1:plain", "go:cmd", "test:arg", "~/x:path"}},
	} {
		var got []string
		for _, tk := range tokens(tt.in) {
			if strings.TrimSpace(strings.ReplaceAll(tk.text, "⏎", "")) == "" {
				continue
			}
			got = append(got, tk.text+":"+[]string{"plain", "cmd", "arg", "flag", "str", "var", "op", "path", "num"}[tk.kind])
		}
		if !slices.Equal(got, tt.want) {
			t.Errorf("%q:\ngot  %q\nwant %q", tt.in, got, tt.want)
		}
		// The pieces put back together are the command
		var b strings.Builder
		for _, tk := range tokens(tt.in) {
			b.WriteString(tk.text)
		}
		if b.String() != tt.in {
			t.Errorf("%q came back as %q", tt.in, b.String())
		}
	}
}

// at is a model with its clock at a fixed time, for ages and days.
var at = time.Date(2026, 11, 28, 15, 0, 0, 0, time.Local)

func lookModel(t *testing.T, scope history.Scope, look Look, query string) *Model {
	t.Helper()
	ago := func(d time.Duration) int64 { return at.Add(-d).Unix() }
	list := []history.Command{
		{Text: "git status", InScope: true, Last: ago(2 * time.Minute), Where: "/home/u/src/acme/rocket"},
		{Text: "go test ./...", InScope: true, Last: ago(3 * time.Hour), Where: "/home/u/src/acme/rocket/sub"},
		{Text: "make lint", InScope: true, Last: ago(26 * time.Hour), Where: "/home/u/src/acme/rocket"},
		{Text: "docker ps", InScope: true, Last: ago(20 * 24 * time.Hour), Where: "/tmp"},
		{Text: "htop"},
	}
	m := New(Of(list), scope, query, 90, 30)
	m.SetLook(look)
	m.SetPlace(history.Where{Dir: "/home/u/src/acme/rocket", Repo: "github.com/acme/rocket"})
	m.home = "/home/u"
	m.now = func() time.Time { return at }
	return m
}

func plain(row []seg) string {
	var b strings.Builder
	for _, s := range row {
		b.WriteString(s.text)
	}
	return b.String()
}

func TestDayHeadings(t *testing.T) {
	m := lookModel(t, history.Repo, DefaultLook, "")
	var got []string
	for _, r := range m.layout() {
		if p := plain(r); strings.HasPrefix(p, "──") {
			got = append(got, strings.Join(strings.Fields(strings.ReplaceAll(p, "─", "")), " "))
		}
	}
	want := []string{"Today 2 commands", "Yesterday 1 command", "Sun, Nov 8 1 command", "No record 1 command"}
	if !slices.Equal(got, want) {
		t.Errorf("headings %q, want %q", got, want)
	}
	// Not in global, nor when turned off
	for _, m := range []*Model{lookModel(t, history.Global, DefaultLook, ""), lookModel(t, history.Repo, Look{Columns: []string{"place", "time"}}, "")} {
		for _, r := range m.layout() {
			if strings.HasPrefix(plain(r), "──") {
				t.Errorf("a heading: %q", plain(r))
			}
		}
	}
}

func TestRightColumn(t *testing.T) {
	row := func(m *Model, text string) string {
		for _, r := range m.layout() {
			if p := plain(r); strings.Contains(p, text) {
				return strings.Join(strings.Fields(p), " ")
			}
		}
		return ""
	}
	repo := lookModel(t, history.Repo, DefaultLook, "")
	for text, want := range map[string]string{
		"git status": "▎ git status ~/src/acme/rocket 2m",
		"go test":    "go test ./... ~/src/acme/rocket/sub 3h",
		"htop":       "htop —",
	} {
		if got := row(repo, text); got != want {
			t.Errorf("repo: %q, want %q", got, want)
		}
	}
	// dir: the place is where one is, so only the time
	if got := row(lookModel(t, history.Dir, DefaultLook, ""), "git status"); got != "▎ git status 2m" {
		t.Errorf("dir: %q", got)
	}
	// time only, and none
	if got := row(lookModel(t, history.Repo, Look{Columns: []string{"time"}}, ""), "go test"); got != "go test ./... 3h" {
		t.Errorf("time: %q", got)
	}
	if got := row(lookModel(t, history.Repo, Look{Columns: []string{}}, ""), "go test"); got != "go test ./..." {
		t.Errorf("none: %q", got)
	}
}

func TestLookChoices(t *testing.T) {
	styleOf := func(m *Model, text string) []style {
		var out []style
		for _, r := range m.layout() {
			for _, s := range r {
				if s.text == text {
					out = append(out, s.st)
				}
			}
		}
		return out
	}
	for _, tt := range []struct {
		match string
		want  style
	}{
		{"background", themes[DefaultLook.Theme].MatchBg},
		{"color", themes[DefaultLook.Theme].MatchColor},
	} {
		m := lookModel(t, history.Global, Look{Match: tt.match, Syntax: "none"}, "lint")
		m.sel = 1 // off the row with the match, whose background differs
		if got := styleOf(m, "lint"); len(got) == 0 || got[0] != tt.want {
			t.Errorf("%s: %+v, want %+v", tt.match, got, tt.want)
		}
	}
	m := lookModel(t, history.Global, Look{Match: "underline", Syntax: "tokyonight"}, "lint")
	m.sel = 1
	if got := styleOf(m, "lint"); len(got) == 0 || !got[0].underline || got[0].fg != themes["tokyonight"].Syntax[kArg] {
		t.Errorf("underline: %+v", got)
	}
	// The syntax colors the command
	if got := styleOf(lookModel(t, history.Global, DefaultLook, ""), "make"); len(got) == 0 || got[0].fg != themes["tokyonight"].Syntax[kCommand] {
		t.Errorf("syntax: %+v", got)
	}
	// The selected row's background, or only its bar
	bgOf := func(m *Model) string {
		for _, r := range m.layout() {
			if strings.HasPrefix(plain(r), "▎") {
				return r[len(r)-1].st.bg
			}
		}
		return "none"
	}
	if bg := bgOf(lookModel(t, history.Global, DefaultLook, "")); bg != themes[DefaultLook.Theme].CursorRow {
		t.Errorf("cursor row background %q", bg)
	}
	if bg := bgOf(lookModel(t, history.Global, Look{Columns: []string{"place", "time"}}, "")); bg != "" {
		t.Errorf("bar only, background %q", bg)
	}
	// The scopes: the name, or all three
	if title := plain(lookModel(t, history.Dir, Look{Scopes: "tabs"}, "").layout()[0]); !strings.HasSuffix(title, " global │ dir │ repo ") || !strings.Contains(title, "~/src/acme/rocket") {
		t.Errorf("tabs: %q", title)
	}
}

// TestRowsFit draws every look at a few widths and checks that no row is
// wider than the screen less two columns.
func TestRowsFit(t *testing.T) {
	looks := []Look{DefaultLook}
	for _, sy := range []string{"", "nord", "none"} {
		for _, cols := range [][]string{{}, {"time"}, {"place", "time"}, {"time", "place"}, {"place"}} {
			for _, sc := range []string{"name", "tabs"} {
				looks = append(looks, Look{Syntax: sy, Match: "color", Columns: cols, Scopes: sc, DayHeadings: true, CursorRow: true})
			}
		}
	}
	for _, l := range looks {
		for _, scope := range history.Scopes {
			for _, w := range []int{30, 60, 120} {
				m := lookModel(t, scope, l, "t")
				m.width = w
				for _, r := range m.layout() {
					n := 0
					for _, c := range plain(r) {
						n += ansi.StringWidth(string(c))
					}
					if n > w-2 {
						t.Errorf("%+v %v width %d: row %q is %d columns", l, scope, w, plain(r), n)
					}
				}
			}
		}
	}
}

func TestKeepsSelectedInView(t *testing.T) {
	var list []history.Command
	for i := range 40 {
		list = append(list, history.Command{Text: fmt.Sprintf("cmd %02d", i), InScope: true, Last: at.Add(-time.Duration(i) * 20 * time.Hour).Unix()})
	}
	m := New(Of(list), history.Dir, "", 80, 12)
	m.now = func() time.Time { return at }
	for i := range 40 {
		m.sel = i
		found := false
		for _, r := range m.layout() {
			if strings.HasPrefix(plain(r), "▎") && strings.Contains(plain(r), fmt.Sprintf("cmd %02d", i)) {
				found = true
			}
		}
		if !found {
			t.Fatalf("cmd %02d selected but not shown", i)
		}
	}
}

// TestNarrowKeepsCommand checks that on a narrow screen the right column
// gives way, so that the command can still be read.
func TestNarrowKeepsCommand(t *testing.T) {
	for _, w := range []int{30, 40, 50} {
		m := lookModel(t, history.Repo, DefaultLook, "")
		m.width = w
		for _, r := range m.layout() {
			p := plain(r)
			if strings.Contains(p, "go test") && !strings.Contains(p, "go test ./...") && w >= 40 {
				t.Errorf("width %d: %q", w, p)
			}
		}
		found := false
		for _, r := range m.layout() {
			if strings.Contains(plain(r), "git status") {
				found = true
			}
		}
		if !found {
			t.Errorf("width %d: git status cut off", w)
		}
	}
}

// TestShortPathPrintable checks that a path in NFD, as macOS makes, loses
// its combining marks, which ZLE would draw wider than counted.
func TestShortPathPrintable(t *testing.T) {
	nfd := "/home/u/ドキュメント" // ドキュメント with a combining mark
	got := shortPath(nfd, 40)
	if strings.ContainsRune(got, '゙') || !strings.Contains(got, "ドキュメント") {
		t.Errorf("shortPath(%q) = %q", nfd, got)
	}
}

func TestGlobalDays(t *testing.T) {
	headings := func(m *Model) (out []string) {
		for _, r := range m.layout() {
			if p := plain(r); strings.HasPrefix(p, "──") {
				out = append(out, strings.Fields(strings.ReplaceAll(p, "─", ""))[0])
			}
		}
		return out
	}
	m := lookModel(t, history.Global, DefaultLook, "")
	if h := headings(m); len(h) != 0 {
		t.Errorf("headings without times: %q", h)
	}
	m.SetGlobalDays(true)
	if h := headings(m); !slices.Equal(h, []string{"Today", "Yesterday", "Sun,", "No"}) || !strings.Contains(strings.Join(func() (s []string) {
		for _, r := range m.layout() {
			s = append(s, plain(r))
		}
		return
	}(), "\n"), "No date") {
		t.Errorf("headings %q", h)
	}
}

// TestTinyHeights checks that the rows that say how many more never make
// the frame taller than the terminal.
func TestTinyHeights(t *testing.T) {
	var list []history.Command
	for i := range 10 {
		list = append(list, history.Command{Text: fmt.Sprintf("cmd %d", i)})
	}
	for lines := 1; lines <= 12; lines++ {
		for sel := range 10 {
			m := New(Of(list), history.Global, "", 80, lines)
			m.sel = sel
			if got := len(m.layout()); got != m.rows+2 {
				t.Errorf("%d lines, sel %d: %d rows, want %d", lines, sel, got, m.rows+2)
			}
		}
	}
}

// TestFailed checks which rows show exit N: a status other than 0, but not
// one of a command stopped with ^C or ^Z, nor one not known.
func TestFailed(t *testing.T) {
	if stopped != 128+int(syscall.SIGTSTP) || interrupted != 128+int(syscall.SIGINT) {
		t.Fatalf("stopped %d, interrupted %d, want 128+%d and 128+%d", stopped, interrupted, syscall.SIGTSTP, syscall.SIGINT)
	}
	ago := func(d time.Duration) int64 { return at.Add(-d).Unix() }
	cmd := func(text string, status int, known bool) history.Command {
		return history.Command{Text: text, InScope: true, Last: ago(time.Hour), Where: "/home/u/src/acme/rocket", Status: status, HasStatus: known}
	}
	list := []history.Command{
		cmd("ok", 0, true),
		cmd("make test", 2, true),
		cmd("gti status", 127, true),
		cmd("npm run dev", interrupted, true),
		cmd("vim x", stopped, true),
		cmd("python3 train.py", 137, true),
		cmd("make lint", 0, false),
	}
	want := map[string]string{"make test": "exit 2", "gti status": "exit 127", "python3 train.py": "exit 137"}
	for _, failedOn := range []bool{true, false} {
		look := DefaultLook
		look.Failed = failedOn
		m := New(Of(list), history.Repo, "", 90, 20)
		m.SetLook(look)
		m.SetPlace(history.Where{Dir: "/home/u/src/acme/rocket", Repo: "github.com/acme/rocket"})
		m.home, m.now = "/home/u", func() time.Time { return at }
		for _, r := range m.layout() {
			p := plain(r)
			for _, c := range list {
				if !strings.HasPrefix(strings.TrimLeft(p, " ▎"), c.Text+" ") {
					continue
				}
				exit, ok := want[c.Text]
				if has := strings.Contains(p, c.Text+"  exit "); has != (ok && failedOn) {
					t.Errorf("failed %v: %q", failedOn, p)
				}
				if ok && failedOn && !strings.Contains(p, c.Text+"  "+exit+" ") {
					t.Errorf("want %q in %q", exit, p)
				}
				if ok && failedOn {
					for _, s := range r {
						if s.text == "  "+exit && s.st.fg != themes[look.Theme].Failure {
							t.Errorf("%q in %s, want the failure color", exit, s.st.fg)
						}
					}
				}
			}
		}
	}
}

// TestFailedNarrow checks that on a narrow screen a failed row gives up its
// place before exit N, and cuts a long command before it, while a row that
// did not fail keeps the place.
func TestFailedNarrow(t *testing.T) {
	ago := at.Add(-time.Hour).Unix()
	long := "docker run --rm -it -v $PWD:/work -w /work golang go test ./..."
	list := []history.Command{
		{Text: long, InScope: true, Last: ago, Where: "/home/u/src/acme/rocket", Status: 1, HasStatus: true},
		{Text: "make test", InScope: true, Last: ago, Where: "/home/u/src/acme/rocket", Status: 2, HasStatus: true},
		{Text: "git status", InScope: true, Last: ago, Where: "/home/u/src/acme/rocket", Status: 0, HasStatus: true},
	}
	for _, w := range []int{50, 64, 90} {
		m := New(Of(list), history.Repo, "", w, 20)
		m.SetLook(DefaultLook)
		m.SetPlace(history.Where{Dir: "/home/u/src/acme/rocket", Repo: "github.com/acme/rocket"})
		m.home, m.now = "/home/u", func() time.Time { return at }
		for _, r := range m.layout() {
			p := plain(r)
			switch {
			case strings.Contains(p, "docker run"):
				if !strings.Contains(p, "…  exit 1 ") {
					t.Errorf("width %d: %q, want the command cut before exit 1", w, p)
				}
				// At 50 the place goes, so that the command keeps minBody
				// columns before exit 1
				if strings.Contains(p, "rocket") != (w > 50) {
					t.Errorf("width %d: %q, want the place only above 50", w, p)
				}
				if body := strings.TrimLeft(p[:strings.Index(p, "…")], " ▎"); cells(body) < 19 {
					t.Errorf("width %d: %q leaves the command %d columns", w, p, cells(body))
				}
			case strings.Contains(p, "make test"):
				if !strings.Contains(p, "make test  exit 2") || !strings.Contains(p, "rocket") {
					t.Errorf("width %d: %q, want exit 2 and the place", w, p)
				}
			case strings.Contains(p, "git status"):
				if !strings.Contains(p, "rocket") {
					t.Errorf("width %d: %q, want the place", w, p)
				}
			}
			if cells(p) > w-2 {
				t.Errorf("width %d: %q is %d columns", w, p, cells(p))
			}
		}
	}
}

// TestBackground checks that a look with a pair asks the terminal its
// background in the first frame only, when the widget can, and takes the
// light or the dark theme by the answer.
func TestBackground(t *testing.T) {
	pair := DefaultLook
	frame := func(m *Model, n int) string {
		var b strings.Builder
		_ = m.WriteFrame(&b, n)
		return b.String()
	}
	asks := func(f string) bool { return strings.Contains("\n"+f, "\nb\n") }
	for _, tt := range []struct {
		name  string
		color color.Color
		want  string
	}{
		{"light", color.RGBA{0xe1, 0xe2, 0xe7, 0xff}, "tokyonight-day"},
		{"dark", color.RGBA{0x1a, 0x1b, 0x26, 0xff}, "tokyonight"},
		{"no answer", nil, "tokyonight"},
	} {
		t.Run(tt.name, func(t *testing.T) {
			m := lookModel(t, history.Global, pair, "")
			m.SetAskBackground(true)
			if !asks(frame(m, 0)) {
				t.Fatal("the first frame does not ask")
			}
			m.Update(BackgroundMsg{Color: tt.color})
			if f := frame(m, 1); asks(f) || m.th().Title != themes[tt.want].Title {
				t.Errorf("asks again: %v; title %s, want %s's", asks(f), m.th().Title, tt.want)
			}
		})
	}
	// A widget that cannot ask: the dark one, and nothing asked
	m := lookModel(t, history.Global, pair, "")
	if asks(frame(m, 0)) || m.look.Theme != "tokyonight" {
		t.Error("asked a widget that cannot")
	}
	// A theme named alone: nothing asked
	one := DefaultLook
	one.Light, one.Dark = "", ""
	m = lookModel(t, history.Global, one, "")
	m.SetAskBackground(true)
	if asks(frame(m, 0)) {
		t.Error("asked for a theme named alone")
	}
}

func TestBackgroundMsg(t *testing.T) {
	var got []tea.Msg
	readMessages(strings.NewReader(fmt.Sprintf("1 bg %x\n2 bg\n3 bg zz\n", "\x1b]11;rgb:ffff/ffff/ffff\x1b\\")), func(m tea.Msg) { got = append(got, m) })
	var bgs []BackgroundMsg
	for _, m := range got {
		if b, ok := m.(BackgroundMsg); ok {
			bgs = append(bgs, b)
		}
	}
	if len(bgs) != 3 || bgs[0].Color == nil || isDark(bgs[0].Color) || bgs[1].Color != nil || bgs[2].Color != nil {
		t.Errorf("%+v", bgs)
	}
}
