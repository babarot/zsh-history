package app

import (
	"bytes"
	"encoding/hex"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/babarot/zsh-history/internal/hash"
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

// TestSearchScopes checks that ctrl+r narrows to the directory zhist runs in,
// which is the shell's, and then to the repository the shell passes.
func TestSearchScopes(t *testing.T) {
	here := t.TempDir()
	setup(t, "pwd\nls\nmake\n", "v\t1\n"+c(1, "pwd", here, "")+c(2, "ls", "/elsewhere", "github.com/x/r"))
	t.Chdir(here)
	t.Setenv("PWD", here)
	t.Setenv(EnvRepo, "github.com/x/r")
	for _, tt := range []struct{ keys, want string }{
		{"\r", "make"},
		// The first ctrl+r shows the scopes, each after goes to the next
		{"\x12\x12\r", "pwd"},
		{"\x12\x12\x12\r", "ls"},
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

// TestSearchPending checks that the run the widget passes as pending, which
// the records do not hold yet, counts as one: the command comes first in the
// directory it was run in. A pending run of a command $HISTFILE does not
// have, and a line that is not a run, change nothing.
func TestSearchPending(t *testing.T) {
	here := t.TempDir()
	setup(t, "pwd\nls\nmake\n", "v\t1\n"+c(1, "pwd", here, "")+c(2, "ls", here, ""))
	t.Chdir(here)
	t.Setenv("PWD", here)
	for _, tt := range []struct{ pending, want string }{
		{"", "ls"},
		{strings.TrimSuffix(c(3, "make", here, ""), "\n") + "\t1", "make"},
		// Before the newest record: by its time, as a record would be
		{strings.TrimSuffix(c(1, "make", here, ""), "\n"), "ls"},
		{strings.TrimSuffix(c(3, "make", "/elsewhere", ""), "\n"), "ls"},
		// Not saved by zsh, so not in $HISTFILE
		{strings.TrimSuffix(c(3, " make", here, ""), "\n"), "ls"},
		// Only a run is taken: this does not hide ls
		{"h\t3\t" + hash.Sum("ls"), "ls"},
		{"not a record", "ls"},
	} {
		t.Setenv(EnvPending, tt.pending)
		// The first ctrl+r shows the scopes, the second goes to dir
		in := "1 " + hex.EncodeToString([]byte("\x12\x12\r")) + "\n"
		var out, errOut bytes.Buffer
		if code := Run([]string{"search", "--zle"}, strings.NewReader(in), &out, &errOut); code != 0 {
			t.Fatalf("exit %d, stderr %q", code, errOut.String())
		}
		if !strings.HasSuffix(out.String(), "r\t"+tt.want+"\ne\n") {
			t.Errorf("pending %q: %q", tt.pending, out.String())
		}
	}
}

// TestSearchHide hides a command with ctrl+x: it is recorded, and left out
// of the next list.
func TestSearchHide(t *testing.T) {
	setup(t, testHistfile, recs())
	in := "1 " + hex.EncodeToString([]byte("\x18")) + "\n"
	var out, errOut bytes.Buffer
	if code := Run([]string{"search", "--zle"}, strings.NewReader(in), &out, &errOut); code != 0 {
		t.Fatalf("exit %d, stderr %q", code, errOut.String())
	}
	stdout, _, code := zhist(t, "list")
	if code != 0 || strings.Contains(stdout, "go test") || !strings.Contains(stdout, "git status") {
		t.Errorf("list after hiding the newest: exit %d, %q", code, stdout)
	}
}

func TestGC(t *testing.T) {
	setup(t, "git status\nls\n", "v\t1\n"+c(1, "git status", "/a", "")+c(2, "git status", "/b", "")+c(3, "gone", "/a", "")+"junk\n")
	stdout, stderr, code := zhist(t, "gc")
	if code != 0 || !strings.Contains(stdout, "kept 2 runs and 0 hidden; dropped 1 records and 1 lines") {
		t.Fatalf("exit %d, stdout %q, stderr %q", code, stdout, stderr)
	}
	t.Run("most would go", func(t *testing.T) {
		setup(t, "ls\n", "v\t1\n"+c(1, "git status", "/a", "")+c(2, "make", "/a", ""))
		if _, stderr, code := zhist(t, "gc"); code != 1 || !strings.Contains(stderr, "--force") {
			t.Errorf("exit %d, stderr %q", code, stderr)
		}
		if stdout, _, code := zhist(t, "gc", "--force"); code != 0 || !strings.Contains(stdout, "kept 0 runs") {
			t.Errorf("forced: exit %d, %q", code, stdout)
		}
	})
	t.Run("empty HISTFILE", func(t *testing.T) {
		setup(t, "", "v\t1\n"+c(1, "git status", "/a", ""))
		if _, stderr, code := zhist(t, "gc"); code != 1 || !strings.Contains(stderr, "nothing cleaned") {
			t.Errorf("exit %d, stderr %q", code, stderr)
		}
	})
	t.Run("no HISTFILE", func(t *testing.T) {
		setup(t, "ls\n", "")
		t.Setenv(EnvHistfile, "")
		if _, _, code := zhist(t, "gc"); code != 1 {
			t.Errorf("exit %d", code)
		}
	})
	t.Run("no records", func(t *testing.T) {
		setup(t, "ls\n", "")
		data := os.Getenv("XDG_DATA_HOME")
		if err := os.Remove(filepath.Join(data, "zhist", "records.tsv")); err != nil {
			t.Fatal(err)
		}
		if stdout, _, code := zhist(t, "gc"); code != 0 || stdout != "no records yet\n" {
			t.Errorf("exit %d, %q", code, stdout)
		}
	})
}

// TestGCHoldsTheLockBriefly runs gc right after $HISTFILE was written, as
// typing zhist gc does: it waits for the file to be quiet before it takes
// the records' lock, so a shell appending meanwhile, which waits 0.2 s as
// the hook does, still gets the lock.
func TestGCHoldsTheLockBriefly(t *testing.T) {
	zsh, err := exec.LookPath("zsh")
	if err != nil {
		if os.Getenv("ZHIST_TEST_ZSH") != "" {
			t.Fatal("ZHIST_TEST_ZSH is set but zsh is not found")
		}
		t.Skip("zsh is not found")
	}
	setup(t, "git status\nls\n", "v\t1\n"+c(1, "git status", "/a", "")+c(2, "gone", "/a", "")+c(3, "ls", "/a", ""))
	lock := filepath.Join(os.Getenv("XDG_DATA_HOME"), "zhist", "records.lock")
	// As the hook leaves it after its first record
	if err := os.WriteFile(lock, nil, 0o600); err != nil {
		t.Fatal(err)
	}
	got := make(chan string, 1)
	go func() {
		time.Sleep(150 * time.Millisecond)
		out, _ := exec.Command(zsh, "-f", "-c", "zmodload zsh/system; zsystem flock -r -t 0.2 -f fd "+lock+" && print took || print timed-out").CombinedOutput()
		got <- strings.TrimSpace(string(out))
	}()
	// The shell's save of the line just now
	now := time.Now()
	if err := os.Chtimes(os.Getenv(EnvHistfile), now, now); err != nil {
		t.Fatal(err)
	}
	if _, stderr, code := zhist(t, "gc"); code != 0 {
		t.Fatalf("exit %d, stderr %q", code, stderr)
	}
	if r := <-got; r != "took" {
		t.Errorf("a shell appending during gc: %s", r)
	}
}

// TestGCWaitsForHistfileLockOutside holds zsh's lock on $HISTFILE, as a
// shell writing it does, while gc runs: gc waits for it holding no lock of
// its own, so a shell appending meanwhile gets the records' lock.
func TestGCWaitsForHistfileLockOutside(t *testing.T) {
	zsh, err := exec.LookPath("zsh")
	if err != nil {
		if os.Getenv("ZHIST_TEST_ZSH") != "" {
			t.Fatal("ZHIST_TEST_ZSH is set but zsh is not found")
		}
		t.Skip("zsh is not found")
	}
	setup(t, "git status\nls\n", "v\t1\n"+c(1, "git status", "/a", "")+c(2, "gone", "/a", "")+c(3, "ls", "/a", ""))
	hist := os.Getenv(EnvHistfile)
	old := time.Now().Add(-time.Minute)
	if err := os.Chtimes(hist, old, old); err != nil {
		t.Fatal(err)
	}
	lock := filepath.Join(os.Getenv("XDG_DATA_HOME"), "zhist", "records.lock")
	if err := os.WriteFile(lock, nil, 0o600); err != nil {
		t.Fatal(err)
	}
	// A shell writing $HISTFILE for 0.8 s
	if err := os.WriteFile(hist+".LOCK", []byte("1 host\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	go func() {
		time.Sleep(800 * time.Millisecond)
		os.Remove(hist + ".LOCK")
	}()
	got := make(chan string, 1)
	go func() {
		time.Sleep(300 * time.Millisecond)
		out, _ := exec.Command(zsh, "-f", "-c", "zmodload zsh/system; zsystem flock -r -t 0.2 -f fd "+lock+" && print took || print timed-out").CombinedOutput()
		got <- strings.TrimSpace(string(out))
	}()
	stdout, stderr, code := zhist(t, "gc")
	if code != 0 || !strings.Contains(stdout, "dropped 1 records") {
		t.Fatalf("exit %d, stdout %q, stderr %q", code, stdout, stderr)
	}
	if r := <-got; r != "took" {
		t.Errorf("a shell appending while gc waited for $HISTFILE: %s", r)
	}
}
