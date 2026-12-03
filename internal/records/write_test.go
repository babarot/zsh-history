package records

import (
	"errors"
	"fmt"
	"maps"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/babarot/zsh-history/internal/hash"
	"github.com/babarot/zsh-history/internal/histfile"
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
	if err != nil || !reflect.DeepEqual(rec.Hides, []Hide{{Time: 7, Hash: h1}, {Time: 8, Hash: h2}}) {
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

func TestClean(t *testing.T) {
	path := filepath.Join(t.TempDir(), "zhist", "records.tsv")
	const gone = "0000000000000001"
	before := strings.Join([]string{
		"v\t1",
		"c\t1\t" + h1 + "\t/a\t",
		"c\t5\t" + h1 + "\t/a\t", // newer, same place
		"c\t3\t" + h1 + "\t/b\tgithub.com/x/y\t1",
		"c\t4\t" + h2 + "\t/a\t\t\tnewer", // a column after status
		"c\t2\t" + gone + "\t/a\t",        // no longer in $HISTFILE
		"not a record",
		"h\tx\t" + gone, // bad: not a time
		"h\t6\t" + gone,
		"h\t7\t" + gone, // again
		"h\t8\t" + h2 + "\tnewer",
	}, "\n") + "\n"
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(before), 0o600); err != nil {
		t.Fatal(err)
	}
	k, err := Clean(path, keepIf(func(h string) bool { return h != gone }), true)
	if err != nil {
		t.Fatal(err)
	}
	real, _ := filepath.EvalSymlinks(path)
	if want := (Kept{Runs: 3, Hides: 2, Dropped: 3, Bad: 2, Backup: real + ".bak"}); k != want {
		t.Errorf("kept %+v, want %+v", k, want)
	}
	after, _ := os.ReadFile(path)
	want := "v\t1\nc\t5\t" + h1 + "\t/a\t\nc\t3\t" + h1 + "\t/b\tgithub.com/x/y\t1\nc\t4\t" + h2 + "\t/a\t\t\tnewer\nh\t6\t" + gone + "\nh\t8\t" + h2 + "\tnewer\n"
	if string(after) != want {
		t.Errorf("after:\n%s\nwant:\n%s", after, want)
	}
	if bak, _ := os.ReadFile(path + ".bak"); string(bak) != before {
		t.Errorf("the backup is %q", bak)
	}
	if fi, err := os.Stat(path); err != nil || fi.Mode() != 0o600 {
		t.Errorf("records are %v, %v", fi.Mode(), err)
	}
	if left, _ := filepath.Glob(filepath.Join(filepath.Dir(path), ".records-*")); len(left) > 0 {
		t.Errorf("temporary files left: %q", left)
	}
}

func TestCleanWaitsForShells(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "zhist")
	path := filepath.Join(dir, "records.tsv")
	if err := os.MkdirAll(dir, 0o700); err != nil {
		t.Fatal(err)
	}
	lockPath := filepath.Join(dir, "records.lock")
	if err := os.WriteFile(lockPath, nil, 0o600); err != nil {
		t.Fatal(err)
	}
	defer func(w time.Duration) { gcWait = w }(gcWait)
	gcWait = 300 * time.Millisecond
	release := zshHolding(t, lockPath, false)
	defer release()
	if _, err := Clean(path, keepIf(func(string) bool { return true }), true); !errors.Is(err, ErrLocked) {
		t.Errorf("cleaned while a shell held the lock: %v", err)
	}
}

// TestCleanLosesNoAppend has shells do what the hook does, save a command
// to $HISTFILE and then append its record under the shared lock, while gc
// cleans again and again with what it reads of $HISTFILE: every record is
// there at the end.
func TestCleanLosesNoAppend(t *testing.T) {
	zsh, err := exec.LookPath("zsh")
	if err != nil {
		if os.Getenv("ZHIST_TEST_ZSH") != "" {
			t.Fatal("ZHIST_TEST_ZSH is set but zsh is not found")
		}
		t.Skip("zsh is not found")
	}
	tmp := t.TempDir()
	dir := filepath.Join(tmp, "zhist")
	path := filepath.Join(dir, "records.tsv")
	histPath := filepath.Join(tmp, "hist")
	if err := os.MkdirAll(dir, 0o700); err != nil {
		t.Fatal(err)
	}
	for _, f := range []string{path, filepath.Join(dir, "records.lock"), histPath} {
		if err := os.WriteFile(f, nil, 0o600); err != nil {
			t.Fatal(err)
		}
	}
	// The lock waits as long as it takes, so that no record is dropped and
	// every one must be found
	script := hash.Zsh + `
zmodload zsh/system
for i in {1..150}; do
  print -r -- "cmd $1 $i" >>` + histPath + `
  _zhist_hash "cmd $1 $i"
  zsystem flock -r -f fd ` + filepath.Join(dir, "records.lock") + `
  print -r -- "c	$i	$REPLY	/s$1	" >>` + path + `
  zsystem flock -u $fd
done`
	const shells = 4
	done := make(chan error, shells)
	for s := range shells {
		go func() { done <- exec.Command(zsh, "-f", "-c", script, "zsh", fmt.Sprint(s)).Run() }()
	}
	load := func() (func(string) bool, error) {
		commands, err := histfile.Read(histPath)
		if err != nil {
			return nil, err
		}
		keep := map[string]bool{}
		for _, c := range commands {
			keep[hash.Sum(c)] = true
		}
		return func(h string) bool { return keep[h] }, nil
	}
	stop := make(chan struct{})
	cleaned := make(chan int)
	go func() {
		n := 0
		for {
			select {
			case <-stop:
				cleaned <- n
				return
			default:
			}
			if _, err := Clean(path, load, true); err == nil {
				n++
			}
		}
	}()
	for range shells {
		if err := <-done; err != nil {
			t.Fatal(err)
		}
	}
	close(stop)
	n := <-cleaned
	rec, err := Read(path)
	if err != nil {
		t.Fatal(err)
	}
	if len(rec.Runs) != shells*150 || rec.Skipped != 0 {
		t.Errorf("%d records and %d bad lines after %d cleanings, want %d", len(rec.Runs), rec.Skipped, n, shells*150)
	}
	if n == 0 {
		t.Error("gc never ran while the shells appended")
	}
}

func keepIf(keep func(string) bool) func() (func(string) bool, error) {
	return func() (func(string) bool, error) { return keep, nil }
}

// TestCleanReadsHistfileUnderTheLock checks that what is kept is decided
// under the lock: a record appended before it, for a command saved before
// it, stays.
func TestCleanReadsHistfileUnderTheLock(t *testing.T) {
	path := filepath.Join(t.TempDir(), "zhist", "records.tsv")
	if err := HideCommand(path, h2, time.Unix(1, 0)); err != nil {
		t.Fatal(err)
	}
	saved := map[string]bool{}
	// A shell saves h1 and appends its record; then gc takes the lock
	saved[h1] = true
	if err := appendLine(path, "c\t2\t"+h1+"\t/a\t", time.Second); err != nil {
		t.Fatal(err)
	}
	k, err := Clean(path, func() (func(string) bool, error) {
		snapshot := maps.Clone(saved)
		return func(h string) bool { return snapshot[h] }, nil
	}, true)
	if err != nil || k.Runs != 1 {
		t.Errorf("kept %+v, %v", k, err)
	}
	// A load that fails leaves the records as they are
	before, _ := os.ReadFile(path)
	if _, err := Clean(path, func() (func(string) bool, error) { return nil, errors.New("unreadable") }, true); err == nil {
		t.Error("no error from a failed load")
	}
	if after, _ := os.ReadFile(path); string(after) != string(before) {
		t.Errorf("records changed on a failed load")
	}
}

// TestCleanKeepsTheFileAllAlong checks that records.tsv is there at every
// step: the backup is a link to it, and the new file is renamed over it.
func TestCleanKeepsTheFileAllAlong(t *testing.T) {
	path := filepath.Join(t.TempDir(), "zhist", "records.tsv")
	if err := HideCommand(path, h1, time.Unix(1, 0)); err != nil {
		t.Fatal(err)
	}
	if err := backup(path); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(path); err != nil {
		t.Errorf("records.tsv is gone after the backup: %v", err)
	}
	if bak, _ := os.ReadFile(path + ".bak"); !strings.Contains(string(bak), h1) {
		t.Errorf("backup %q", bak)
	}
	if _, err := os.Stat(path + ".bak.new"); !os.IsNotExist(err) {
		t.Errorf("a half-made backup is left: %v", err)
	}
}

// TestCleanKeepsRecentRecords keeps a record younger than Grace whose
// command is not in $HISTFILE yet: zsh may save it later.
func TestCleanKeepsRecentRecords(t *testing.T) {
	path := filepath.Join(t.TempDir(), "zhist", "records.tsv")
	defer func(f func() time.Time) { now = f }(now)
	at := time.Unix(1_800_000_000, 0)
	now = func() time.Time { return at }
	young := at.Add(-time.Hour).Unix()
	old := at.Add(-2 * Grace).Unix()
	for _, line := range []string{
		fmt.Sprintf("c\t%d\t%s\t/a\t", young, h1),
		fmt.Sprintf("c\t%d\t%s\t/b\t", old, h1),
	} {
		if err := appendLine(path, line, time.Second); err != nil {
			t.Fatal(err)
		}
	}
	k, err := Clean(path, keepIf(func(string) bool { return false }), true)
	if err != nil || k.Runs != 1 || k.Dropped != 1 {
		t.Fatalf("kept %+v, %v", k, err)
	}
	rec, _ := Read(path)
	if len(rec.Runs) != 1 || rec.Runs[0].Dir != "/a" {
		t.Errorf("left %+v", rec.Runs)
	}
}

// TestCleanTwiceKeepsTheBackup runs gc again with nothing to drop: the
// file and its backup stay as they were.
func TestCleanTwiceKeepsTheBackup(t *testing.T) {
	path := filepath.Join(t.TempDir(), "zhist", "records.tsv")
	for _, line := range []string{"c\t1\t" + h1 + "\t/a\t", "c\t2\t" + h2 + "\t/a\t"} {
		if err := appendLine(path, line, time.Second); err != nil {
			t.Fatal(err)
		}
	}
	original, _ := os.ReadFile(path)
	// A wrong HISTFILE drops everything; the backup holds what was there
	if _, err := Clean(path, keepIf(func(string) bool { return false }), true); err != nil {
		t.Fatal(err)
	}
	k, err := Clean(path, keepIf(func(string) bool { return false }), true)
	if err != nil || k.Dropped != 0 {
		t.Fatalf("second run %+v, %v", k, err)
	}
	if bak, _ := os.ReadFile(path + ".bak"); string(bak) != string(original) {
		t.Errorf("the backup is %q, want the records before the first run", bak)
	}
}

// TestCleanFollowsSymlink keeps records.tsv a link to where it points, and
// rewrites the file there.
func TestCleanFollowsSymlink(t *testing.T) {
	root := t.TempDir()
	target := filepath.Join(root, "sync", "records.tsv")
	path := filepath.Join(root, "zhist", "records.tsv")
	for _, d := range []string{filepath.Dir(target), filepath.Dir(path)} {
		if err := os.MkdirAll(d, 0o700); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.WriteFile(target, []byte("v\t1\nc\t1\t"+h1+"\t/a\t\nc\t2\t"+h2+"\t/a\t\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink("../sync/records.tsv", path); err != nil {
		t.Fatal(err)
	}
	if _, err := Clean(path, keepIf(func(h string) bool { return h == h1 }), true); err != nil {
		t.Fatal(err)
	}
	if fi, err := os.Lstat(path); err != nil || fi.Mode()&os.ModeSymlink == 0 {
		t.Errorf("records.tsv is no longer a link: %v, %v", fi.Mode(), err)
	}
	if rec, _ := Read(target); len(rec.Runs) != 1 || rec.Runs[0].Hash != h1 {
		t.Errorf("the target holds %+v", rec.Runs)
	}
	if _, err := os.Stat(target + ".bak"); err != nil {
		t.Errorf("no backup next to the target: %v", err)
	}
}

// TestCleanRefusesToDropMost drops nothing, unless forced, when most of the
// old records would go as gone from $HISTFILE.
func TestCleanRefusesToDropMost(t *testing.T) {
	path := filepath.Join(t.TempDir(), "zhist", "records.tsv")
	lines := []string{"c\t1\t" + h1 + "\t/a\t", "c\t2\t" + h2 + "\t/a\t", "c\t3\t" + h2 + "\t/b\t"}
	for _, line := range lines {
		if err := appendLine(path, line, time.Second); err != nil {
			t.Fatal(err)
		}
	}
	before, _ := os.ReadFile(path)
	// h2 gone: two of three
	if _, err := Clean(path, keepIf(func(h string) bool { return h == h1 }), false); !errors.Is(err, ErrTooMany) {
		t.Fatalf("dropped two of three: %v", err)
	}
	if after, _ := os.ReadFile(path); string(after) != string(before) {
		t.Error("records changed when refused")
	}
	// h1 gone: one of three is fine
	if k, err := Clean(path, keepIf(func(h string) bool { return h == h2 }), false); err != nil || k.Runs != 2 {
		t.Errorf("one of three: %+v, %v", k, err)
	}
	// Forced, it drops them
	if k, err := Clean(path, keepIf(func(string) bool { return false }), true); err != nil || k.Runs != 0 {
		t.Errorf("forced: %+v, %v", k, err)
	}
}
