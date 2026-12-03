package history

import (
	"fmt"
	"slices"
	"testing"

	"github.com/babarot/zsh-history/internal/hash"
	"github.com/babarot/zsh-history/internal/records"
)

func run(t int64, text, dir, repo string) records.Run {
	return records.Run{Time: t, Hash: hash.Sum(text), Dir: dir, Repo: repo}
}

func texts(cs []Command) []string {
	out := make([]string, len(cs))
	for i, c := range cs {
		out[i] = c.Text
	}
	return out
}

// The commands newest first, as histfile.Read gives them
var commands = []string{"make", "ls", "git log", "go test ./...", "git status", "vim"}

var rec = records.Records{
	Runs: []records.Run{
		run(10, "git status", "/src/a", "github.com/x/a"),
		run(11, "go test ./...", "/src/a/sub", "github.com/x/a"),
		run(12, "git log", "/src/b", "github.com/x/b"),
		run(13, "git status", "/src/b", "github.com/x/b"),
		run(14, "make", "/tmp", ""),
		run(15, "go test ./...", "/src/a", "github.com/x/a"),
		// Run without a place zhist offers it in: hidden
		run(16, "vim", "/src/a", "github.com/x/a"),
	},
	Hides: []records.Hide{{Time: 17, Hash: hash.Sum("vim")}},
}

func TestIn(t *testing.T) {
	h := New(commands, rec)
	for _, tt := range []struct {
		name  string
		scope Scope
		where Where
		want  []string
	}{
		// ls has no record, and comes in its place in $HISTFILE
		{"global", Global, Where{}, []string{"make", "ls", "git log", "go test ./...", "git status"}},
		// Run there last first, then ls, which has no record. git log and
		// make were run only elsewhere
		{"dir", Dir, Where{Dir: "/src/a"}, []string{"go test ./...", "git status", "ls"}},
		{"another dir", Dir, Where{Dir: "/src/b"}, []string{"git status", "git log", "ls"}},
		{"dir with nothing run", Dir, Where{Dir: "/nowhere"}, []string{"ls"}},
		{"repo", Repo, Where{Dir: "/src/a/sub", Repo: "github.com/x/a"}, []string{"go test ./...", "git status", "ls"}},
		// Outside a repository, /tmp's make with an empty repo is not in it
		{"outside a repo", Repo, Where{Dir: "/tmp"}, []string{"ls"}},
	} {
		t.Run(tt.name, func(t *testing.T) {
			if got := texts(h.In(tt.scope, tt.where)); !slices.Equal(got, tt.want) {
				t.Errorf("got %q, want %q", got, tt.want)
			}
		})
	}
}

func TestInMarksAndTimes(t *testing.T) {
	got := New(commands, rec).In(Dir, Where{Dir: "/src/a"})
	want := []Command{
		{Text: "go test ./...", Hash: hash.Sum("go test ./..."), InScope: true, Last: 15, Where: "/src/a", lower: "go test ./..."},
		{Text: "git status", Hash: hash.Sum("git status"), InScope: true, Last: 10, Where: "/src/a", lower: "git status"},
		{Text: "ls", Hash: hash.Sum("ls"), lower: "ls"},
	}
	if !slices.Equal(got, want) {
		t.Errorf("got %+v, want %+v", got, want)
	}
	for _, c := range New(commands, rec).In(Global, Where{}) {
		if c.InScope != (c.Text != "ls") {
			t.Errorf("global: %q has InScope %v", c.Text, c.InScope)
		}
	}
}

func TestInKeepsOrderOfTies(t *testing.T) {
	rec := records.Records{Runs: []records.Run{run(5, "a", "/d", ""), run(5, "b", "/d", ""), run(5, "c", "/d", "")}}
	if got := texts(New([]string{"b", "c", "a"}, rec).In(Dir, Where{Dir: "/d"})); !slices.Equal(got, []string{"b", "c", "a"}) {
		t.Errorf("got %q", got)
	}
}

func TestMatch(t *testing.T) {
	cs := []Command{{Text: "git status"}, {Text: "git log --oneline"}, {Text: "Make build"}, {Text: "echo 日本語"}}
	for _, tt := range []struct {
		query string
		want  []string
	}{
		{"", []string{"git status", "git log --oneline", "Make build", "echo 日本語"}},
		{"  ", []string{"git status", "git log --oneline", "Make build", "echo 日本語"}},
		{"git", []string{"git status", "git log --oneline"}},
		{"git one", []string{"git log --oneline"}},
		{"one git", []string{"git log --oneline"}},
		{"make", []string{"Make build"}},
		{"Make", []string{"Make build"}},
		{"MAKE", nil},
		{"日本", []string{"echo 日本語"}},
		{"git nope", nil},
	} {
		if got := texts(Match(cs, tt.query)); !slices.Equal(got, tt.want) {
			t.Errorf("%q: got %q, want %q", tt.query, got, tt.want)
		}
	}
}

func TestMatchFromIn(t *testing.T) {
	h := New([]string{"Make Build", "git status"}, records.Records{})
	if got := texts(Match(h.In(Global, Where{}), "build")); !slices.Equal(got, []string{"Make Build"}) {
		t.Errorf("got %q", got)
	}
}

func BenchmarkMatch(b *testing.B) {
	cmds := make([]string, 100000)
	for i := range cmds {
		cmds[i] = fmt.Sprintf("kubectl get pods -n Namespace%d -o wide | grep Running", i)
	}
	all := New(cmds, records.Records{}).In(Global, Where{})
	for b.Loop() {
		Match(all, "get running")
	}
}

func TestParseScope(t *testing.T) {
	for _, s := range Scopes {
		if got, err := ParseScope(s.String()); err != nil || got != s {
			t.Errorf("%v: %v, %v", s, got, err)
		}
	}
	if _, err := ParseScope("all"); err == nil {
		t.Error("all: no error")
	}
}

func TestHide(t *testing.T) {
	h := New(commands, rec)
	if h.Hidden() != 1 {
		t.Errorf("hidden %d, want 1 (vim)", h.Hidden())
	}
	h.Hide(hash.Sum("make"))
	if got := texts(h.In(Global, Where{})); slices.Contains(got, "make") || h.Hidden() != 2 {
		t.Errorf("after hiding make: %q, hidden %d", got, h.Hidden())
	}
	h.Hide(hash.Sum("not there"))
	if h.Hidden() != 2 {
		t.Errorf("hiding what is not there counted: %d", h.Hidden())
	}
}

func TestGlobalByTime(t *testing.T) {
	rec := records.Records{Runs: []records.Run{
		run(150, "b", "/src/b", ""), // recorded later than $HISTFILE says
		run(100, "c", "/src/c", ""), // $HISTFILE says it ran since, elsewhere
		run(395, "d", "/src/d", ""), // recorded a little before $HISTFILE's time
	}}
	// Newest first by $HISTFILE, but its order disagrees with its times
	saved := []Saved{{"a", 300}, {"b", 120}, {"c", 500}, {"d", 400}, {"e", 0}}
	h := NewTimed(saved, rec)
	if !h.Timed() {
		t.Fatal("not timed")
	}
	got := h.In(Global, Where{})
	var order []string
	for _, c := range got {
		order = append(order, fmt.Sprintf("%s:%d:%s", c.Text, c.Last, c.Where))
	}
	want := []string{"c:500:", "d:400:/src/d", "a:300:", "b:150:/src/b", "e:0:"}
	if !slices.Equal(order, want) {
		t.Errorf("got %q\nwant %q", order, want)
	}
	// Dir uses the records only
	if dir := h.In(Dir, Where{Dir: "/src/c"}); len(dir) == 0 || dir[0].Text != "c" || dir[0].Last != 100 {
		t.Errorf("dir %+v", dir)
	}
	// Without times, global keeps the order of $HISTFILE
	untimed := New([]string{"a", "b", "c"}, rec).In(Global, Where{})
	if untimed[0].Text != "a" || untimed[1].Text != "b" || New(nil, rec).Timed() {
		t.Errorf("untimed %+v", untimed)
	}
}

// TestInStatus checks that a command carries the exit status of the run
// that set Last in the scope, and none when that run has none or $HISTFILE
// has a run after the records.
func TestInStatus(t *testing.T) {
	ran := func(at int64, text, dir string, status int) records.Run {
		r := run(at, text, dir, "")
		r.Status, r.HasStatus = status, true
		return r
	}
	rec := records.Records{Runs: []records.Run{
		ran(10, "make test", "/src/a", 2),
		ran(20, "make test", "/src/b", 0),
		run(30, "old", "/src/a", ""), // recorded before the status was
		ran(40, "gone", "/src/a", 1), // $HISTFILE says it ran since
	}}
	h := NewTimed([]Saved{{"make test", 20}, {"old", 30}, {"gone", 500}}, rec)
	status := func(cs []Command, text string) string {
		for _, c := range cs {
			if c.Text == text {
				return fmt.Sprintf("%d:%v", c.Status, c.HasStatus)
			}
		}
		return "none"
	}
	for _, tt := range []struct {
		scope      Scope
		where      Where
		text, want string
	}{
		{Global, Where{}, "make test", "0:true"},
		{Dir, Where{Dir: "/src/a"}, "make test", "2:true"},
		{Dir, Where{Dir: "/src/b"}, "make test", "0:true"},
		{Dir, Where{Dir: "/src/a"}, "old", "0:false"},
		{Dir, Where{Dir: "/src/a"}, "gone", "1:true"},
		{Global, Where{}, "gone", "0:false"},
	} {
		if got := status(h.In(tt.scope, tt.where), tt.text); got != tt.want {
			t.Errorf("%v %q: %s, want %s", tt.scope, tt.text, got, tt.want)
		}
	}
}
