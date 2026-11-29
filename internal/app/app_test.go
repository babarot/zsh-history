package app

import (
	"bytes"
	"strings"
	"testing"

	"github.com/babarot/zsh-history/internal/version"
)

// zhist runs zhist and returns what it printed and its exit code.
func zhist(t *testing.T, args ...string) (stdout, stderr string, code int) {
	t.Helper()
	var out, errOut bytes.Buffer
	code = Run(args, strings.NewReader(""), &out, &errOut)
	return out.String(), errOut.String(), code
}

func TestVersion(t *testing.T) {
	for _, arg := range []string{"version", "--version", "-v"} {
		t.Run(arg, func(t *testing.T) {
			stdout, stderr, code := zhist(t, arg)
			if code != 0 || stderr != "" {
				t.Fatalf("exit %d, stderr %q", code, stderr)
			}
			if want := version.String() + "\n"; stdout != want {
				t.Errorf("stdout is %q, want %q", stdout, want)
			}
		})
	}
}

func TestHelp(t *testing.T) {
	stdout, _, code := zhist(t, "--help")
	if code != 0 || !strings.Contains(stdout, "search your zsh history") {
		t.Errorf("exit %d, stdout %q", code, stdout)
	}
}

func TestCalledWrongly(t *testing.T) {
	for _, tt := range []struct {
		name string
		args []string
		want string
	}{
		{"unknown command", []string{"nope"}, `unknown command "nope"`},
		{"unknown flag", []string{"--nope"}, "unknown flag: --nope"},
		{"arguments to version", []string{"version", "x"}, "unknown command"},
	} {
		t.Run(tt.name, func(t *testing.T) {
			stdout, stderr, code := zhist(t, tt.args...)
			if code != 2 {
				t.Errorf("exit %d, want 2", code)
			}
			if stdout != "" {
				t.Errorf("stdout is %q, want nothing", stdout)
			}
			if !strings.Contains(stderr, tt.want) {
				t.Errorf("stderr %q does not say %q", stderr, tt.want)
			}
		})
	}
}

func TestInit(t *testing.T) {
	stdout, stderr, code := zhist(t, "init", "zsh")
	if code != 0 || stderr != "" || !strings.Contains(stdout, "function zhist {") {
		t.Errorf("exit %d, stderr %q, stdout %q", code, stderr, stdout)
	}
	for _, args := range [][]string{{"init"}, {"init", "bash"}, {"init", "zsh", "x"}} {
		if _, stderr, code := zhist(t, args...); code != 2 || !strings.Contains(stderr, "only zsh") {
			t.Errorf("%v: exit %d, stderr %q", args, code, stderr)
		}
	}
}
