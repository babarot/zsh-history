package histfile

import (
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"testing"
)

func TestParse(t *testing.T) {
	for _, tt := range []struct {
		name string
		data string
		want []string
	}{
		{"empty", "", []string{}},
		{"plain", "ls\ngit status\n", []string{"git status", "ls"}},
		{"extended", ": 1700000000:0;ls\n: 1700000001:12;git status\n", []string{"git status", "ls"}},
		{"not quite extended", ": 17x:0;ls\n: 1:2\n:1:2;x\n", []string{":1:2;x", ": 1:2", ": 17x:0;ls"}},
		{"no newline at the end", "ls\npwd", []string{"pwd", "ls"}},
		{"newest place counts", "a\nb\na\n", []string{"a", "b"}},
		{"multi-line", "for f in a b; do\\\n  echo $f\\\ndone\n", []string{"for f in a b; do\n  echo $f\ndone"}},
		{"multi-line extended", ": 1:0;echo a\\\n: 2:0;b\n", []string{"echo a\n: 2:0;b"}},
		{"ends in an empty line", "x\\\n\n", []string{"x\n"}},
		{"ends in a backslash", "echo a\\ \n", []string{"echo a\\"}},
		{"ends in a backslash and spaces", "echo a\\   \n", []string{"echo a\\  "}},
		{"ends in spaces", "echo a  \n", []string{"echo a  "}},
		{"ends in a backslash and a tab", "echo a\\\t\n", []string{"echo a\\\t"}},
		{"backslash at the end of the file", "echo a\\", []string{"echo a\\"}},
		{"continued past the end of the file", ": 1:0;a\n: 2:0;for x; do\\\n", []string{"a"}},
		{"negative elapsed", ": 100:-5;neg\n", []string{"neg"}},
		{"colon escaped", "\\: 1:0;x\n\\ls\n: 1:0;\\: y\n", []string{"\\: y", "\\ls", ": 1:0;x"}},
		{"metafied", "echo \xe3\x83\xa3\x83\xba\n", []string{"echo ペ"}},
		{"metafied NUL", "a\x83\x20b\n", []string{"a\x00b"}},
	} {
		t.Run(tt.name, func(t *testing.T) {
			if got := Parse([]byte(tt.data)); !slices.Equal(got, tt.want) {
				t.Errorf("got %q, want %q", got, tt.want)
			}
		})
	}
}

func TestRead(t *testing.T) {
	path := filepath.Join(t.TempDir(), "history")
	if _, err := Read(path); err == nil {
		t.Error("reading a missing file gave no error")
	}
	if err := os.WriteFile(path, []byte(": 1:0;ls\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	got, err := Read(path)
	if err != nil || !slices.Equal(got, []string{"ls"}) {
		t.Errorf("got %q, %v", got, err)
	}
}

// written are what TestParseMatchesZsh has zsh write. None holds a NUL,
// which zsh cannot pass as an argument.
var written = []string{
	"git status",
	"echo 日本語",
	// ペ is e3 83 9a, both of which zsh metafies
	"echo ペ",
	"echo 🍣",
	"for f in a b; do\n  echo $f\ndone",
	"printf 'a\tb'",
	"echo a\\",
	"echo a\\\\",
	"echo a\\ ",
	"echo a\\  ",
	"echo a\\\nb",
	"x\\\n",
	"echo a ",
	"git status",
	": 1:0;not a prefix",
	":c",
	"echo \xff",
}

// TestParseMatchesZsh has zsh write written to a HISTFILE, with and without
// extended_history, and reads it back. Where zsh is missing the test is
// skipped, unless ZHIST_TEST_ZSH is set, as CI does.
func TestParseMatchesZsh(t *testing.T) {
	zsh, err := exec.LookPath("zsh")
	if err != nil {
		if os.Getenv("ZHIST_TEST_ZSH") != "" {
			t.Fatal("ZHIST_TEST_ZSH is set but zsh is not found")
		}
		t.Skip("zsh is not found")
	}
	// The newest place of each command, newest first
	var want []string
	for _, c := range slices.Backward(written) {
		if !slices.Contains(want, c) {
			want = append(want, c)
		}
	}
	const script = `HISTFILE=$1; shift
HISTSIZE=1000 SAVEHIST=1000
[[ -n $ZHIST_TEST_EXTENDED ]] && setopt extended_history
for c in "$@"; do print -s -r -- "$c"; done
fc -W`
	for _, extended := range []string{"", "1"} {
		t.Run("extended="+extended, func(t *testing.T) {
			path := filepath.Join(t.TempDir(), "history")
			// print -s keeps history only in an interactive shell
			cmd := exec.Command(zsh, append([]string{"-f", "-i", "-c", script, "zsh", path}, written...)...)
			cmd.Env = append(os.Environ(), "LC_ALL=en_US.UTF-8", "ZHIST_TEST_EXTENDED="+extended)
			if out, err := cmd.CombinedOutput(); err != nil {
				t.Fatalf("zsh: %v: %s", err, out)
			}
			got, err := Read(path)
			if err != nil {
				t.Fatal(err)
			}
			if !slices.Equal(got, want) {
				t.Errorf("read back\n%q\nwant\n%q", got, want)
			}
		})
	}
}
