package records

import (
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
	"time"
)

func TestHideCommand(t *testing.T) {
	path := filepath.Join(t.TempDir(), "zhist", "records.tsv")
	if err := HideCommand(path, h1, time.Unix(7, 0)); err != nil {
		t.Fatal(err)
	}
	if err := HideCommand(path, h2, time.Unix(8, 0)); err != nil {
		t.Fatal(err)
	}
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if want := "v\t1\nh\t7\t" + h1 + "\nh\t8\t" + h2 + "\n"; string(data) != want {
		t.Errorf("wrote %q, want %q", data, want)
	}
	rec, err := Read(path)
	if err != nil || !reflect.DeepEqual(rec.Hides, []Hide{{7, h1}, {8, h2}}) {
		t.Errorf("read back %+v, %v", rec, err)
	}
	for name, mode := range map[string]os.FileMode{"records.tsv": 0o600, "records.lock": 0o600, ".": 0o700 | os.ModeDir} {
		fi, err := os.Stat(filepath.Join(filepath.Dir(path), name))
		if err != nil || fi.Mode() != mode {
			t.Errorf("%s: %v, %v, want %v", name, fi.Mode(), err, mode)
		}
	}
	if err := HideCommand(path, "nothash", time.Now()); err == nil {
		t.Error("a bad hash was written")
	}
}

// zsh holds the lock as the hook and gc do, with zsystem flock.
func zshHolding(t *testing.T, lockPath string, exclusive bool) func() {
	t.Helper()
	zsh, err := exec.LookPath("zsh")
	if err != nil {
		if os.Getenv("ZHIST_TEST_ZSH") != "" {
			t.Fatal("ZHIST_TEST_ZSH is set but zsh is not found")
		}
		t.Skip("zsh is not found")
	}
	opt := "-r"
	if exclusive {
		opt = ""
	}
	cmd := exec.Command(zsh, "-f", "-c", "zmodload zsh/system; zsystem flock "+opt+" -f fd "+lockPath+" || exit 1; print locked; read -t 10 _")
	stdin, _ := cmd.StdinPipe()
	stdout, _ := cmd.StdoutPipe()
	if err := cmd.Start(); err != nil {
		t.Fatal(err)
	}
	buf := make([]byte, 7)
	if _, err := stdout.Read(buf); err != nil || string(buf) != "locked\n" {
		t.Fatalf("zsh said %q, %v", buf, err)
	}
	return func() {
		stdin.Close()
		_ = cmd.Wait()
	}
}

// TestLockExcludesZsh checks that the locks of Go and of zsh exclude each
// other, as gc and the hook need: both are fcntl locks.
func TestLockExcludesZsh(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "zhist")
	path := filepath.Join(dir, "records.tsv")
	if err := os.MkdirAll(dir, 0o700); err != nil {
		t.Fatal(err)
	}
	lockPath := filepath.Join(dir, "records.lock")
	if err := os.WriteFile(lockPath, nil, 0o600); err != nil {
		t.Fatal(err)
	}

	t.Run("zsh exclusive, Go shared", func(t *testing.T) {
		release := zshHolding(t, lockPath, true)
		defer release()
		if _, err := lockFile(path, false, 300*time.Millisecond); !errors.Is(err, ErrLocked) {
			t.Errorf("Go took a shared lock while zsh held the exclusive one: %v", err)
		}
	})
	t.Run("zsh shared, Go shared", func(t *testing.T) {
		release := zshHolding(t, lockPath, false)
		defer release()
		l, err := lockFile(path, false, 300*time.Millisecond)
		if err != nil {
			t.Fatalf("Go could not share the lock: %v", err)
		}
		if err := l.Unlock(); err != nil {
			t.Fatal(err)
		}
		if _, err := lockFile(path, true, 300*time.Millisecond); !errors.Is(err, ErrLocked) {
			t.Errorf("Go took the exclusive lock while zsh held a shared one: %v", err)
		}
	})
	t.Run("zsh exclusive, hiding", func(t *testing.T) {
		release := zshHolding(t, lockPath, true)
		defer release()
		start := time.Now()
		if err := HideCommand(path, h1, time.Now()); !errors.Is(err, ErrLocked) {
			t.Errorf("hid while zsh held the exclusive lock: %v", err)
		}
		// Well within the widget's 2 seconds for a frame
		if d := time.Since(start); d > time.Second {
			t.Errorf("waited %v", d)
		}
	})
	t.Run("Go exclusive, zsh shared", func(t *testing.T) {
		l, err := lockFile(path, true, time.Second)
		if err != nil {
			t.Fatal(err)
		}
		defer func() { _ = l.Unlock() }()
		out, _ := exec.Command("zsh", "-f", "-c", "zmodload zsh/system; zsystem flock -r -t 0.2 -f fd "+lockPath+" && print took || print waited").CombinedOutput()
		if strings.TrimSpace(string(out)) != "waited" {
			t.Errorf("zsh: %q while Go held the exclusive lock", out)
		}
	})
}
