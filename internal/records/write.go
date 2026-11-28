package records

import (
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"strconv"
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
