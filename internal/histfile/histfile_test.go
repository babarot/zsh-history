package histfile

import (
	"errors"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strconv"
	"testing"
	"time"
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

func TestReadSettledWaitsForLockFile(t *testing.T) {
	path := filepath.Join(t.TempDir(), "history")
	if err := os.WriteFile(path, []byte("ls\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	defer func(w time.Duration) { settleWait = w }(settleWait)
	settleWait = 300 * time.Millisecond
	if err := os.WriteFile(path+".LOCK", nil, 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := ReadSettled(path); !errors.Is(err, ErrBusy) {
		t.Errorf("read while %s.LOCK was there: %v", path, err)
	}
	// Gone in time, the file is read, and the lock file it made is gone
	go func() {
		time.Sleep(100 * time.Millisecond)
		os.Remove(path + ".LOCK")
	}()
	if got, err := ReadSettled(path); err != nil || !slices.Equal(got, []string{"ls"}) {
		t.Errorf("got %q, %v", got, err)
	}
	if _, err := os.Lstat(path + ".LOCK"); !os.IsNotExist(err) {
		t.Errorf("%s.LOCK is left: %v", path, err)
	}
	// A stale lock file, as zsh judges one, is taken over
	if err := os.WriteFile(path+".LOCK", nil, 0o600); err != nil {
		t.Fatal(err)
	}
	old := time.Now().Add(-time.Minute)
	if err := os.Chtimes(path+".LOCK", old, old); err != nil {
		t.Fatal(err)
	}
	if _, err := ReadSettled(path); err != nil {
		t.Errorf("a stale lock file stopped the read: %v", err)
	}
}

// TestReadSettledWhileZshRewrites has zsh write its history again and again
// in place, as without hist_save_by_copy, with each of its two ways to lock
// it: every read sees all of it, never a part.
func TestReadSettledWhileZshRewrites(t *testing.T) {
	zsh, err := exec.LookPath("zsh")
	if err != nil {
		if os.Getenv("ZHIST_TEST_ZSH") != "" {
			t.Fatal("ZHIST_TEST_ZSH is set but zsh is not found")
		}
		t.Skip("zsh is not found")
	}
	for _, opt := range []string{"no_hist_fcntl_lock", "hist_fcntl_lock"} {
		t.Run(opt, func(t *testing.T) {
			path := filepath.Join(t.TempDir(), "history")
			const n = 3000
			script := `HISTFILE=$1 HISTSIZE=10000 SAVEHIST=10000
setopt no_hist_save_by_copy ` + opt + `
for i in {1..` + strconv.Itoa(n) + `}; do print -s -r -- "command number $i with some words"; done
fc -W
print ready
for i in {1..8}; do fc -W; done`
			cmd := exec.Command(zsh, "-f", "-i", "-c", script, "zsh", path)
			out, err := cmd.StdoutPipe()
			if err != nil {
				t.Fatal(err)
			}
			if err := cmd.Start(); err != nil {
				t.Fatal(err)
			}
			buf := make([]byte, 6)
			if _, err := io.ReadFull(out, buf); err != nil {
				t.Fatal(err)
			}
			done := make(chan error, 1)
			go func() { done <- cmd.Wait() }()
			reads := 0
			for {
				select {
				case err := <-done:
					if err != nil {
						t.Fatal(err)
					}
					if reads == 0 {
						t.Error("no read while zsh wrote")
					}
					return
				default:
				}
				got, err := ReadSettled(path)
				if err != nil {
					t.Fatal(err)
				}
				reads++
				if len(got) != n {
					t.Fatalf("read %d commands of %d, on read %d", len(got), n, reads)
				}
			}
		})
	}
}

// TestReadSettledReadsAgain changes what readLocked checks, once, between
// its read and its check: ReadSettled reads again, and returns the whole.
func TestReadSettledReadsAgain(t *testing.T) {
	for name, change := range map[string]func(path string){
		// Another shell's way of locking removed the lock file
		"lock file gone": func(path string) { os.Remove(path + ".LOCK") },
		"lock file taken over": func(path string) {
			os.Remove(path + ".LOCK")
			_ = os.WriteFile(path+".LOCK", []byte("other"), 0o644)
			go func() { time.Sleep(50 * time.Millisecond); os.Remove(path + ".LOCK") }()
		},
		// A shell wrote the file meanwhile
		"file written": func(path string) {
			_ = os.WriteFile(path, []byte("ls\npwd\n"), 0o600)
		},
	} {
		t.Run(name, func(t *testing.T) {
			path := filepath.Join(t.TempDir(), "history")
			if err := os.WriteFile(path, []byte("ls\n"), 0o600); err != nil {
				t.Fatal(err)
			}
			calls := 0
			afterRead = func() {
				calls++
				if calls == 1 {
					change(path)
				}
			}
			defer func() { afterRead = nil }()
			got, err := ReadSettled(path)
			if err != nil || calls < 2 {
				t.Fatalf("got %q, %v after %d reads", got, err, calls)
			}
			if want, _ := Read(path); !slices.Equal(got, want) {
				t.Errorf("got %q, want %q", got, want)
			}
		})
	}
}

// TestReadSettledStaleLockStays has a stale lock file that cannot be
// removed: ReadSettled gives up rather than loop.
func TestReadSettledStaleLockStays(t *testing.T) {
	if os.Getuid() == 0 {
		t.Skip("root removes it anyway")
	}
	dir := t.TempDir()
	path := filepath.Join(dir, "history")
	if err := os.WriteFile(path, []byte("ls\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path+".LOCK", nil, 0o600); err != nil {
		t.Fatal(err)
	}
	old := time.Now().Add(-time.Minute)
	if err := os.Chtimes(path+".LOCK", old, old); err != nil {
		t.Fatal(err)
	}
	if err := os.Chmod(dir, 0o500); err != nil {
		t.Fatal(err)
	}
	defer func() { _ = os.Chmod(dir, 0o700) }()
	done := make(chan error, 1)
	go func() { _, err := ReadSettled(path); done <- err }()
	select {
	case err := <-done:
		if err == nil {
			t.Error("read past a lock file it could not remove")
		}
	case <-time.After(5 * time.Second):
		t.Fatal("ReadSettled did not return")
	}
}

// TestReadSettledWantsAQuietWholeFile takes a file as whole only when it
// ends in a newline and has not been written for a moment.
func TestReadSettledWantsAQuietWholeFile(t *testing.T) {
	defer func(w time.Duration) { settleWait = w }(settleWait)
	settleWait = 300 * time.Millisecond
	path := filepath.Join(t.TempDir(), "history")
	// Cut in the middle of a line, as a rewrite may leave it
	if err := os.WriteFile(path, []byte("ls\npw"), 0o600); err != nil {
		t.Fatal(err)
	}
	old := time.Now().Add(-time.Minute)
	if err := os.Chtimes(path, old, old); err != nil {
		t.Fatal(err)
	}
	if _, err := ReadSettled(path); !errors.Is(err, ErrBusy) {
		t.Errorf("read a file cut mid-line: %v", err)
	}
	// Written just now, and kept being written: busy
	if err := os.WriteFile(path, []byte("ls\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	stop, stopped := make(chan struct{}), make(chan struct{})
	go func() {
		defer close(stopped)
		for {
			select {
			case <-stop:
				return
			case <-time.After(50 * time.Millisecond):
				now := time.Now()
				_ = os.Chtimes(path, now, now)
			}
		}
	}()
	_, err := ReadSettled(path)
	// Wait for the writer to end: one that had woken would otherwise make
	// the file new again after it is made old below
	close(stop)
	<-stopped
	if !errors.Is(err, ErrBusy) {
		t.Errorf("read a file being written: %v", err)
	}
	// Quiet for long enough, it is read
	if err := os.Chtimes(path, old, old); err != nil {
		t.Fatal(err)
	}
	if got, err := ReadSettled(path); err != nil || !slices.Equal(got, []string{"ls"}) {
		t.Errorf("got %q, %v", got, err)
	}
}

func TestParseTimed(t *testing.T) {
	data := []byte(": 100:0;git status\n" +
		": 200:3;for f in *; do\\\n  echo $f\\\ndone\n" +
		"ls -la\n" +
		": 300:-1;make\n" +
		": 400:0;git status\n")
	got := ParseTimed(data)
	want := []Command{
		{"git status", 400}, // its last place counts
		{"make", 300},       // a negative elapsed time
		{"ls -la", 0},       // no prefix, no time
		{"for f in *; do\n  echo $f\ndone", 200},
	}
	if !slices.Equal(got, want) {
		t.Errorf("got %+v\nwant %+v", got, want)
	}
	if texts := Parse(data); len(texts) != 4 || texts[0] != "git status" {
		t.Errorf("Parse %q", texts)
	}
}

func TestReadTimedUntil(t *testing.T) {
	path := filepath.Join(t.TempDir(), "hist")
	data := ": 100:0;git status\n" +
		": 200:0;make\n" +
		"ls -la\n" +
		": 300:0;git status\n" +
		": 400:0;docker ps\n"
	if err := os.WriteFile(path, []byte(data), 0o600); err != nil {
		t.Fatal(err)
	}
	for _, tt := range []struct {
		until int64
		want  []Command
	}{
		{0, []Command{{"docker ps", 400}, {"git status", 300}, {"ls -la", 0}, {"make", 200}}},
		// Run again since: it comes with the time of its place before
		{250, []Command{{"ls -la", 0}, {"make", 200}, {"git status", 100}}},
		// The second itself is in
		{300, []Command{{"git status", 300}, {"ls -la", 0}, {"make", 200}}},
	} {
		got, err := ReadTimedUntil(path, tt.until)
		if err != nil {
			t.Fatal(err)
		}
		if !slices.Equal(got, tt.want) {
			t.Errorf("until %d: got %+v\nwant %+v", tt.until, got, tt.want)
		}
	}
}
