package app

import (
	"bytes"
	"encoding/hex"
	"strings"
	"testing"
)

func TestSearch(t *testing.T) {
	setup(t, testHistfile, recs())
	in := "1 " + hex.EncodeToString([]byte("go")) + "\n2 " + hex.EncodeToString([]byte("\r")) + "\n"
	var out, errOut bytes.Buffer
	code := Run([]string{"search", "--zle", "--query", "", "--columns", "60", "--lines", "20"}, strings.NewReader(in), &out, &errOut)
	if code != 0 || errOut.Len() > 0 {
		t.Fatalf("exit %d, stderr %q", code, errOut.String())
	}
	frames := strings.Split(strings.TrimSuffix(out.String(), "\ne\n"), "\ne\n")
	if len(frames) != 3 {
		t.Fatalf("%d frames: %q", len(frames), out.String())
	}
	if !strings.HasPrefix(frames[0], "s\t0\nq\t\n") || !strings.HasPrefix(frames[1], "s\t1\nq\tgo\n") {
		t.Errorf("frames %q", frames[:2])
	}
	if frames[2] != "s\t2\nr\tgo test ./..." {
		t.Errorf("last frame %q", frames[2])
	}
}

func TestSearchWithoutZLE(t *testing.T) {
	setup(t, testHistfile, recs())
	if _, stderr, code := zhist(t, "search"); code != 2 || !strings.Contains(stderr, "--zle") {
		t.Errorf("exit %d, stderr %q", code, stderr)
	}
	if stdout, _, _ := zhist(t, "--help"); strings.Contains(stdout, "\n  search ") {
		t.Errorf("search is in the help: %q", stdout)
	}
}

// TestSearchScopes checks that Tab narrows to the directory zhist runs in,
// which is the shell's, and then to the repository the shell passes.
func TestSearchScopes(t *testing.T) {
	here := t.TempDir()
	setup(t, "pwd\nls\nmake\n", "v\t1\n"+c(1, "pwd", here, "")+c(2, "ls", "/elsewhere", "github.com/x/r"))
	t.Chdir(here)
	t.Setenv("PWD", here)
	t.Setenv(EnvRepo, "github.com/x/r")
	for _, tt := range []struct{ keys, want string }{
		{"\r", "make"},
		{"\t\r", "pwd"},
		{"\t\t\r", "ls"},
	} {
		in := "1 " + hex.EncodeToString([]byte(tt.keys)) + "\n"
		var out, errOut bytes.Buffer
		if code := Run([]string{"search", "--zle"}, strings.NewReader(in), &out, &errOut); code != 0 {
			t.Fatalf("exit %d, stderr %q", code, errOut.String())
		}
		if !strings.HasSuffix(out.String(), "r\t"+tt.want+"\ne\n") {
			t.Errorf("%q: %q", tt.keys, out.String())
		}
	}
}

// TestSearchHide hides a command with ctrl+d: it is recorded, and left out
// of the next list.
func TestSearchHide(t *testing.T) {
	setup(t, testHistfile, recs())
	in := "1 " + hex.EncodeToString([]byte("\x04")) + "\n"
	var out, errOut bytes.Buffer
	if code := Run([]string{"search", "--zle"}, strings.NewReader(in), &out, &errOut); code != 0 {
		t.Fatalf("exit %d, stderr %q", code, errOut.String())
	}
	stdout, _, code := zhist(t, "list")
	if code != 0 || strings.Contains(stdout, "go test") || !strings.Contains(stdout, "git status") {
		t.Errorf("list after hiding the newest: exit %d, %q", code, stdout)
	}
}
