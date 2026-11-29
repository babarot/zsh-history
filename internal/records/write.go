package records

import (
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"syscall"
	"time"
)

// The zsh hook takes a shared lock on records.lock to append, and gc an
// exclusive one to rewrite, so that no record appended meanwhile is lost.
// zsh's zsystem flock is an fcntl(2) lock, despite its name, so this is one
// too: flock(2) locks do not exclude fcntl ones on Linux.

// ErrLocked is returned when the lock is not to be had in time.
var ErrLocked = errors.New("the records are locked by another zhist")

// lock is a lock on the records' lock file, held until Unlock. It keeps the
// one fd it locked through open: closing any fd of the file in this process
// would release an fcntl lock.
type lock struct{ f *os.File }

// lockFile locks the lock file next to the records at path, shared or
// exclusive, waiting at most wait.
func lockFile(path string, exclusive bool, wait time.Duration) (*lock, error) {
	dir := filepath.Dir(path)
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return nil, err
	}
	f, err := os.OpenFile(filepath.Join(dir, "records.lock"), os.O_RDWR|os.O_CREATE, 0o600)
	if err != nil {
		return nil, err
	}
	typ := int16(syscall.F_RDLCK)
	if exclusive {
		typ = syscall.F_WRLCK
	}
	lk := syscall.Flock_t{Type: typ, Whence: io.SeekStart}
	deadline := time.Now().Add(wait)
	for {
		err := syscall.FcntlFlock(f.Fd(), syscall.F_SETLK, &lk)
		if err == nil {
			return &lock{f}, nil
		}
		if !errors.Is(err, syscall.EAGAIN) && !errors.Is(err, syscall.EACCES) && !errors.Is(err, syscall.EINTR) {
			f.Close()
			return nil, err
		}
		if time.Now().After(deadline) {
			f.Close()
			return nil, ErrLocked
		}
		time.Sleep(10 * time.Millisecond)
	}
}

func (l *lock) Unlock() error {
	lk := syscall.Flock_t{Type: syscall.F_UNLCK, Whence: io.SeekStart}
	err := syscall.FcntlFlock(l.f.Fd(), syscall.F_SETLK, &lk)
	return errors.Join(err, l.f.Close())
}

// hideWait is how long hiding waits for the lock. The widget gives up on a
// frame after 2 seconds, so the search must say it failed well before.
var hideWait = 500 * time.Millisecond

// HideCommand appends that the command with hash h is hidden, at time t,
// under the shared lock, as the zsh hook appends. It returns ErrLocked when
// gc holds the lock for longer than a moment.
func HideCommand(path, h string, t time.Time) error {
	if !isHash(h) {
		return fmt.Errorf("not a hash: %q", h)
	}
	return appendLine(path, "h\t"+strconv.FormatInt(t.Unix(), 10)+"\t"+h, hideWait)
}

func appendLine(path, line string, wait time.Duration) (err error) {
	l, err := lockFile(path, false, wait)
	if err != nil {
		return err
	}
	defer func() { err = errors.Join(err, l.Unlock()) }()
	_, err = os.Stat(path)
	fresh := errors.Is(err, fs.ErrNotExist)
	f, err := os.OpenFile(path, os.O_WRONLY|os.O_APPEND|os.O_CREATE, 0o600)
	if err != nil {
		return err
	}
	if fresh {
		line = "v\t" + strconv.Itoa(Version) + "\n" + line
	}
	_, err = f.WriteString(line + "\n")
	return errors.Join(err, f.Close())
}

// gcWait is how long gc waits for the exclusive lock: shells hold the
// shared one only for an append.
var gcWait = 3 * time.Second

// Grace is how long a record is kept whatever $HISTFILE says. A shell
// records a command from its memory, and zsh may save the command to
// $HISTFILE later: when the file is locked at the prompt it puts the save
// off to a later command, and without incremental saving to the shell's
// exit. A day covers both.
const Grace = 24 * time.Hour

// now is the time, for tests.
var now = time.Now

// ErrTooMany is returned when Clean would drop most of the old records as
// gone from $HISTFILE: more likely a $HISTFILE read wrong, or the wrong one,
// than a history cut down that much.
var ErrTooMany = errors.New("it would drop most of the records older than a day")

// Kept is what Clean left: the c and h lines kept, the records dropped and
// the lines that were not records, and where the file before is kept, or
// nothing when nothing was rewritten.
type Kept struct {
	Runs, Hides, Dropped, Bad int
	Backup                    string
}

// Clean rewrites the records at path under the exclusive lock, keeping
// the c lines whose command is still in $HISTFILE or that are younger than
// Grace, and of those the newest for each command and place; every h line
// stays, once per command. Lines that are not records go. The file before
// is kept as records.tsv.bak; when nothing goes, nothing is rewritten.
// Unless forced, it drops nothing when most of the records older than
// Grace would go as gone from $HISTFILE, and returns ErrTooMany.
//
// load says which commands are in $HISTFILE. It runs under the lock, so
// that a command saved and recorded meanwhile is in what it reads.
func Clean(path string, load func() (keep func(hash string) bool, err error), force bool) (Kept, error) {
	l, err := lockFile(path, true, gcWait)
	if err != nil {
		return Kept{}, err
	}
	defer func() { _ = l.Unlock() }()
	keep, err := load()
	if err != nil {
		return Kept{}, err
	}
	rec, err := Read(path)
	if err != nil {
		return Kept{}, err
	}
	type place struct{ hash, dir, repo string }
	newest := map[place]int{}
	recent := now().Add(-Grace).Unix()
	old, gone := 0, 0
	for i, r := range rec.Runs {
		if r.Time < recent {
			old++
			if !keep(r.Hash) {
				gone++
				continue
			}
		}
		p := place{r.Hash, r.Dir, r.Repo}
		if j, ok := newest[p]; !ok || r.Time >= rec.Runs[j].Time {
			newest[p] = i
		}
	}
	if !force && gone*2 > old {
		return Kept{}, fmt.Errorf("%w (%d of %d)", ErrTooMany, gone, old)
	}
	k := Kept{Bad: rec.Skipped}
	var b strings.Builder
	b.WriteString("v\t" + strconv.Itoa(Version) + "\n")
	for i, r := range rec.Runs {
		if j, ok := newest[place{r.Hash, r.Dir, r.Repo}]; !ok || j != i {
			continue
		}
		k.Runs++
		fmt.Fprintf(&b, "c\t%d\t%s\t%s\t%s\n", r.Time, r.Hash, Escape(r.Dir), Escape(r.Repo))
	}
	seen := map[string]bool{}
	for _, h := range rec.Hides {
		if seen[h.Hash] {
			continue
		}
		seen[h.Hash] = true
		k.Hides++
		fmt.Fprintf(&b, "h\t%d\t%s\n", h.Time, h.Hash)
	}
	k.Dropped = len(rec.Runs) - k.Runs + len(rec.Hides) - k.Hides
	// With nothing to drop the file stays, and so does its backup, which a
	// gc run after a bad one would otherwise replace with the bad result
	if k.Dropped == 0 && k.Bad == 0 {
		return k, nil
	}
	k.Backup, err = replace(path, b.String())
	if err != nil {
		return Kept{}, err
	}
	return k, nil
}

// replace writes content to path through a temporary file, keeping what
// was there as path.bak. path is there all along: the backup is a second
// link to it, and the new content is renamed over it. A symlink is
// followed, and the file it points to rewritten.
func replace(path, content string) (string, error) {
	// A records.tsv linked elsewhere is rewritten where it is, not replaced
	// by a file of its own
	if real, err := filepath.EvalSymlinks(path); err == nil {
		path = real
	}
	dir := filepath.Dir(path)
	tmp, err := os.CreateTemp(dir, ".records-*.tsv")
	if err != nil {
		return "", err
	}
	defer os.Remove(tmp.Name())
	if err := tmp.Chmod(0o600); err != nil {
		tmp.Close()
		return "", err
	}
	if _, err := tmp.WriteString(content); err != nil {
		tmp.Close()
		return "", err
	}
	if err := tmp.Sync(); err != nil {
		tmp.Close()
		return "", err
	}
	if err := tmp.Close(); err != nil {
		return "", err
	}
	if err := backup(path); err != nil {
		return "", err
	}
	return path + ".bak", os.Rename(tmp.Name(), path)
}

// backup makes path.bak the file at path, replacing the backup before only
// once the new one is whole.
func backup(path string) error {
	next := path + ".bak.new"
	os.Remove(next)
	if err := os.Link(path, next); err != nil {
		if errors.Is(err, fs.ErrNotExist) {
			return nil
		}
		// A file system without hard links: a copy
		data, rerr := os.ReadFile(path)
		if rerr != nil {
			return rerr
		}
		if err := os.WriteFile(next, data, 0o600); err != nil {
			return err
		}
	}
	return os.Rename(next, path+".bak")
}
