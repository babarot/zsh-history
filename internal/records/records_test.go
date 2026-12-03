package records

import (
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
)

const h1, h2 = "6b937bb3ea0a68a0", "811c9dc5dacd7450"

func TestParse(t *testing.T) {
	for _, tt := range []struct {
		name string
		data string
		want Records
	}{
		{"empty", "", Records{}},
		{"version only", "v\t1\n", Records{}},
		{"no version", "c\t10\t" + h1 + "\t/a\t\n", Records{Runs: []Run{{Time: 10, Hash: h1, Dir: "/a"}}}},
		{
			"records",
			"v\t1\nc\t10\t" + h1 + "\t/src/x\tgithub.com/a/x\nh\t11\t" + h2 + "\nc\t12\t" + h2 + "\t/tmp\t\n",
			Records{
				Runs:  []Run{{Time: 10, Hash: h1, Dir: "/src/x", Repo: "github.com/a/x"}, {Time: 12, Hash: h2, Dir: "/tmp"}},
				Hides: []Hide{{Time: 11, Hash: h2}},
			},
		},
		{"escaped", "c\t1\t" + h1 + "\t/a\\tb\\nc\\\\d\tpath:/a\\\\b\n", Records{Runs: []Run{{Time: 1, Hash: h1, Dir: "/a\tb\nc\\d", Repo: "path:/a\\b"}}}},
		{
			"status",
			"c\t1\t" + h1 + "\t/a\t\t0\nc\t2\t" + h1 + "\t/a\t\t130\nc\t3\t" + h1 + "\t/a\t\t\n",
			Records{Runs: []Run{
				{Time: 1, Hash: h1, Dir: "/a", HasStatus: true},
				{Time: 2, Hash: h1, Dir: "/a", Status: 130, HasStatus: true},
				{Time: 3, Hash: h1, Dir: "/a"}, // empty: not known
			}},
		},
		{
			// Columns a newer zhist added are kept; empty ones at the end
			// are not known, and dropped
			"columns after those known",
			"c\t1\t" + h1 + "\t/a\t\t1\tx\t\ty\t\nc\t2\t" + h1 + "\t/a\t\t\tx\nh\t3\t" + h2 + "\tz\nh\t4\t" + h2 + "\t\t\n",
			Records{
				Runs: []Run{
					{Time: 1, Hash: h1, Dir: "/a", Status: 1, HasStatus: true, Extra: []string{"x", "", "y"}},
					{Time: 2, Hash: h1, Dir: "/a", Extra: []string{"x"}},
				},
				Hides: []Hide{{Time: 3, Hash: h2, Extra: []string{"z"}}, {Time: 4, Hash: h2}},
			},
		},
		{"last line not ended", "c\t1\t" + h1 + "\t/a\t\nc\t2\t" + h2 + "\t/use", Records{Runs: []Run{{Time: 1, Hash: h1, Dir: "/a"}}, Skipped: 1}},
		{
			"not records",
			strings.Join([]string{
				"",
				"x\t1",
				"c\t1\t" + h1 + "\t/a",                    // too few fields
				"c\t1\t" + h1 + "\t/a\t\t256",             // status out of range
				"c\t1\t" + h1 + "\t/a\t\t-1",              // status below 0
				"c\t1\t" + h1 + "\t/a\t\t+1",              // status with a sign
				"c\t1\t" + h1 + "\t/a\t\tx",               // status not a number
				"c\t1\t" + h1 + "\t/a\t\t0001",            // status too long
				"c\tnow\t" + h1 + "\t/a\t",                // not a time
				"c\t-1\t" + h1 + "\t/a\t",                 // before 1970
				"c\t1\t" + strings.ToUpper(h1) + "\t/a\t", // not lowercase
				"c\t1\tabc\t/a\t",                         // too short
				"c\t1\t" + h1 + "\trelative\t",            // not absolute
				"c\t1\t" + h1 + "\t/a\\x\t",               // unknown escape
				"c\t1\t" + h1 + "\t/a\t\\",                // backslash at the end
				"h\t1\t" + h1[1:],                         // h with a short hash
				"v\t1",                                    // not first
			}, "\n") + "\n",
			Records{Skipped: 17},
		},
	} {
		t.Run(tt.name, func(t *testing.T) {
			got, err := Parse(strings.NewReader(tt.data))
			if err != nil {
				t.Fatal(err)
			}
			if !reflect.DeepEqual(got, tt.want) {
				t.Errorf("got %+v, want %+v", got, tt.want)
			}
		})
	}
}

func TestParseNewerFormat(t *testing.T) {
	for _, data := range []string{"v\t2\n", "v\n", "v\t1\tx\n"} {
		if _, err := Parse(strings.NewReader(data)); err == nil {
			t.Errorf("%q: no error", data)
		}
	}
}

func TestRead(t *testing.T) {
	path := filepath.Join(t.TempDir(), "records.tsv")
	if rec, err := Read(path); err != nil || !reflect.DeepEqual(rec, Records{}) {
		t.Errorf("missing file: %+v, %v", rec, err)
	}
	if err := os.WriteFile(path, []byte("v\t1\nh\t5\t"+h1+"\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	rec, err := Read(path)
	if err != nil || !reflect.DeepEqual(rec, Records{Hides: []Hide{{Time: 5, Hash: h1}}}) {
		t.Errorf("got %+v, %v", rec, err)
	}
	if _, err := Read(t.TempDir()); err == nil {
		t.Error("reading a directory gave no error")
	}
}

func TestEscape(t *testing.T) {
	for _, s := range []string{"", "/plain", "a\tb", "a\nb", `a\b`, `\t`, "\\\t\n\\n", "日本"} {
		e := Escape(s)
		if strings.ContainsAny(e, "\t\n") {
			t.Errorf("Escape(%q) = %q, which holds a tab or newline", s, e)
		}
		if got, ok := Unescape(e); !ok || got != s {
			t.Errorf("Unescape(Escape(%q)) = %q, %v", s, got, ok)
		}
	}
}

func TestPath(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	for _, tt := range []struct{ xdg, want string }{
		{"/data", "/data/zhist/records.tsv"},
		{"", filepath.Join(home, ".local/share/zhist/records.tsv")},
		{"relative", filepath.Join(home, ".local/share/zhist/records.tsv")},
	} {
		t.Setenv("XDG_DATA_HOME", tt.xdg)
		if got, err := Path(); err != nil || got != tt.want {
			t.Errorf("XDG_DATA_HOME=%q: %q, %v, want %q", tt.xdg, got, err, tt.want)
		}
	}
}
