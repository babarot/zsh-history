package hash

import (
	"os"
	"os/exec"
	"strings"
	"testing"
)

// inputs are texts a command can have. None holds a NUL, which zsh cannot
// pass as an argument and a command line cannot hold.
var inputs = []string{
	"",
	"a",
	"git status",
	"echo 日本語",
	// ペ is e3 83 9a: 0x83 is the byte zsh metafies with
	"echo ペ",
	"echo 🍣 👨‍👩‍👧",
	"for f in *; do\n  echo $f\ndone",
	"printf 'a\tb'",
	"  leading and trailing  ",
	`echo \\ \" \$HOME`,
	// Not valid UTF-8
	"echo \xff\xfe",
	strings.Repeat("x", 1000),
}

func TestSum(t *testing.T) {
	// Values zsh gave, so the Go side is checked without zsh too
	for in, want := range map[string]string{
		"":         "811c9dc5dacd7450",
		"a":        "e40c292c3a2898d8",
		"echo 日本語": "d91c7c84f9d25fdd",
	} {
		if got := Sum(in); got != want {
			t.Errorf("Sum(%q) = %s, want %s", in, got, want)
		}
	}
}

// TestSumMatchesZsh runs _zhist_hash in zsh on the same texts. Where zsh is
// missing the test is skipped, unless ZHIST_TEST_ZSH is set, as CI does.
func TestSumMatchesZsh(t *testing.T) {
	zsh, err := exec.LookPath("zsh")
	if err != nil {
		if os.Getenv("ZHIST_TEST_ZSH") != "" {
			t.Fatal("ZHIST_TEST_ZSH is set but zsh is not found")
		}
		t.Skip("zsh is not found")
	}
	// The user's options must not change it either: force_float is one that
	// emulate -L leaves on
	script := Zsh + `
[[ -n $ZHIST_TEST_FORCE_FLOAT ]] && setopt force_float
for s in "$@"; do
  _zhist_hash "$s"
  print -r -- $REPLY
done`
	// The hash is of bytes, so the locale must not change it
	for _, tt := range []struct{ name, locale, forceFloat string }{
		{"C", "C", ""},
		{"UTF-8", utf8Locale(t, zsh), ""},
		{"force_float", "C", "1"},
	} {
		t.Run(tt.name, func(t *testing.T) {
			cmd := exec.Command(zsh, append([]string{"-f", "-c", script, "zsh"}, inputs...)...)
			cmd.Env = append(os.Environ(), "LC_ALL="+tt.locale, "ZHIST_TEST_FORCE_FLOAT="+tt.forceFloat)
			out, err := cmd.Output()
			if err != nil {
				t.Fatalf("zsh: %v", err)
			}
			got := strings.Split(strings.TrimSuffix(string(out), "\n"), "\n")
			if len(got) != len(inputs) {
				t.Fatalf("zsh printed %d hashes for %d texts: %q", len(got), len(inputs), out)
			}
			for i, in := range inputs {
				if want := Sum(in); got[i] != want {
					t.Errorf("zsh hashed %q to %s, Go to %s", in, got[i], want)
				}
			}
		})
	}
}

// utf8Locale is a UTF-8 locale that zsh takes: one where é is one character.
// Without one zsh would fall back to C, and the test would not try UTF-8.
func utf8Locale(t *testing.T, zsh string) string {
	t.Helper()
	for _, locale := range []string{"en_US.UTF-8", "C.UTF-8"} {
		cmd := exec.Command(zsh, "-f", "-c", `print -r -- ${#${:-é}}`)
		cmd.Env = append(os.Environ(), "LC_ALL="+locale)
		if out, err := cmd.Output(); err == nil && strings.TrimSpace(string(out)) == "1" {
			return locale
		}
	}
	t.Fatal("zsh takes no UTF-8 locale")
	return ""
}
