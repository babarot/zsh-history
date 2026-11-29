// Package histfile reads the commands in a zsh $HISTFILE, as zsh reads them
// back. zhist never writes it.
package histfile

import (
	"bytes"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"slices"
	"strconv"
	"strings"
	"syscall"
	"time"
)

// Command is a command in a HISTFILE and when it started, in Unix seconds,
// from the prefix extended_history writes; 0 without it.
type Command struct {
	Text string
	Time int64
}

// Read is the commands in the HISTFILE at path, newest first, each text once.
func Read(path string) ([]string, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	return Parse(data), nil
}

// ReadTimed is Read with when each command last started.
func ReadTimed(path string) ([]Command, error) {
	return ReadTimedUntil(path, 0)
}

// ReadTimedUntil is ReadTimed as of until, in Unix seconds: the commands
// that started later are left out before each text is taken once, so that
// a text run again since comes with the time of its place before. Those
// with no time are kept, and an until of 0 keeps every command.
func ReadTimedUntil(path string, until int64) ([]Command, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	return parseTimed(data, until), nil
}

// Parse is the commands in the content of a HISTFILE, newest first, each
// text once: where a text is in it more than once, its last place counts.
func Parse(data []byte) []string {
	timed := ParseTimed(data)
	out := make([]string, len(timed))
	for i, c := range timed {
		out[i] = c.Text
	}
	return out
}

// ParseTimed is Parse with when each command last started: the time of its
// last place.
func ParseTimed(data []byte) []Command { return parseTimed(data, 0) }

func parseTimed(data []byte, until int64) []Command {
	all := commands(data)
	seen := make(map[string]bool, len(all))
	out := make([]Command, 0, len(all))
	for _, c := range slices.Backward(all) {
		if until > 0 && c.Time > until {
			continue
		}
		if !seen[c.Text] {
			seen[c.Text] = true
			out = append(out, c)
		}
	}
	return out
}

// commands is every command in data, oldest first. zsh writes a command
// this way:
//
//   - with extended_history, after ": <start>:<elapsed>;" on its first line;
//     without it, a backslash before a colon that starts the command, so
//     that it does not look like the prefix
//   - each newline in it as a backslash at the end of the line
//   - one space added after it when it ends in a backslash and spaces, so
//     that its last line does not end in a backslash
//   - metafied: a byte zsh uses itself (0x83 and up, and NUL) as 0x83 and
//     the byte XOR 0x20
func commands(data []byte) []Command {
	lines := bytes.Split(data, []byte{'\n'})
	ended := len(lines) > 0 && len(lines[len(lines)-1]) == 0
	if ended {
		lines = lines[:len(lines)-1]
	}
	var out []Command
	for i := 0; i < len(lines); i++ {
		first, start := stripExtended(lines[i])
		cmd := append([]byte(nil), first...)
		// A continued line goes on as it is: what looks like the prefix in
		// it is part of the command
		for bytes.HasSuffix(cmd, []byte{'\\'}) && i+1 < len(lines) {
			i++
			cmd = append(cmd[:len(cmd)-1], '\n')
			cmd = append(cmd, lines[i]...)
		}
		// Continued past the end of the file, zsh drops the command; a
		// backslash at the very end, with no newline, it keeps
		if ended && i == len(lines)-1 && bytes.HasSuffix(cmd, []byte{'\\'}) {
			break
		}
		if endsInBackslashAndSpaces(cmd) {
			cmd = cmd[:len(cmd)-1]
		}
		if len(cmd) > 0 {
			out = append(out, Command{Text: string(unmetafy(cmd)), Time: start})
		}
	}
	return out
}

// stripExtended is line without the ": <start>:<elapsed>;" of
// extended_history, and start; or without the backslash before a colon that
// starts it when it has none, and 0.
func stripExtended(line []byte) ([]byte, int64) {
	if rest, ok := bytes.CutPrefix(line, []byte(`\:`)); ok {
		return append([]byte{':'}, rest...), 0
	}
	rest, ok := bytes.CutPrefix(line, []byte(": "))
	if !ok {
		return line, 0
	}
	var start int64
	for _, sep := range []byte{':', ';'} {
		// The elapsed time is negative when the clock went back
		if sep == ';' && len(rest) > 0 && rest[0] == '-' {
			rest = rest[1:]
		}
		n := 0
		for n < len(rest) && rest[n] >= '0' && rest[n] <= '9' {
			n++
		}
		if n == 0 || n == len(rest) || rest[n] != sep {
			return line, 0
		}
		if sep == ':' {
			start, _ = strconv.ParseInt(string(rest[:n]), 10, 64)
		}
		rest = rest[n+1:]
	}
	return rest, start
}

// endsInBackslashAndSpaces reports whether cmd ends in a backslash and one
// or more spaces, the last of which zsh added.
func endsInBackslashAndSpaces(cmd []byte) bool {
	trimmed := bytes.TrimRight(cmd, " ")
	return len(trimmed) < len(cmd) && bytes.HasSuffix(trimmed, []byte{'\\'})
}

const meta = 0x83

func unmetafy(b []byte) []byte {
	if bytes.IndexByte(b, meta) < 0 {
		return b
	}
	out := make([]byte, 0, len(b))
	for i := 0; i < len(b); i++ {
		if b[i] == meta && i+1 < len(b) {
			i++
			out = append(out, b[i]^0x20)
			continue
		}
		out = append(out, b[i])
	}
	return out
}

// settleWait is how long ReadSettled waits for a shell writing $HISTFILE.
var settleWait = 3 * time.Second

// afterRead, for tests, runs between reading the file and checking it.
var afterRead func()

// ErrBusy is returned when a shell keeps writing $HISTFILE.
var ErrBusy = errors.New("a shell is writing it")

// quiet is how long $HISTFILE must have gone unwritten for ReadSettled to
// take it as whole.
var quiet = 500 * time.Millisecond

// ReadSettled reads the HISTFILE at path as Read does, but only a whole
// file, waiting up to settleWait: it waits for the file to be quiet, then
// reads it once under zsh's locks with ReadWhole, and starts over when that
// read is not whole.
func ReadSettled(path string) ([]string, error) {
	deadline := time.Now().Add(settleWait)
	for {
		if err := WaitQuiet(path, deadline); err != nil {
			return nil, err
		}
		commands, err := ReadWhole(path)
		if !errors.Is(err, ErrBusy) {
			return commands, err
		}
		if time.Now().After(deadline) {
			return nil, err
		}
		time.Sleep(20 * time.Millisecond)
	}
}

// WaitQuiet waits, taking no lock, until the HISTFILE at path has gone
// unwritten for a moment, or deadline passes. A caller that holds a lock
// shells wait for, as gc does, waits here first, so that the shells do not
// wait as long.
func WaitQuiet(path string, deadline time.Time) error {
	for {
		fi, err := os.Stat(path)
		if err != nil {
			return err
		}
		if time.Since(fi.ModTime()) >= quiet {
			return nil
		}
		if time.Now().After(deadline) {
			return fmt.Errorf("%s: %w", path, ErrBusy)
		}
		time.Sleep(min(quiet-time.Since(fi.ModTime()), 100*time.Millisecond) + time.Millisecond)
	}
}

// ReadWhole reads the HISTFILE at path once, holding the locks zsh takes to
// write it, and returns ErrBusy unless the file is whole. Without
// hist_save_by_copy zsh truncates the file and writes it again in place,
// and a caller that drops what is not in the file, as gc does, must not
// read it halfway. zsh locks the file to write it, by making path.LOCK, or
// with hist_fcntl_lock instead with an fcntl lock; ReadWhole takes both,
// briefly, so that a shell that writes meanwhile waits. The locks are not
// enough: shells with the two ways remove each other's lock file, and with
// hist_fcntl_lock zsh drops its own lock before it rewrites. So the file is
// whole only when it ends in a newline, had not been written for a moment,
// and did not change while it was read. It does not wait for a shell that
// holds zsh's locks: it returns ErrBusy at once.
func ReadWhole(path string) ([]string, error) {
	// zsh's locks are tried once, not waited for: a caller holding a lock
	// of its own, as gc does, waits and tries again after letting go of it
	commands, whole, err := readLocked(path, time.Now())
	if err != nil {
		return nil, err
	}
	if !whole {
		return nil, fmt.Errorf("%s: %w", path, ErrBusy)
	}
	return commands, nil
}

// readLocked reads path under zsh's locks, and reports whether what it read
// is whole: neither the file nor the lock file changed meanwhile.
func readLocked(path string, deadline time.Time) ([]string, bool, error) {
	lockPath := path + ".LOCK"
	mark, unlock, err := lockLikeZsh(lockPath, deadline)
	if err != nil {
		return nil, false, err
	}
	defer unlock()
	f, err := os.Open(path)
	if err != nil {
		return nil, false, err
	}
	defer f.Close()
	lk := syscall.Flock_t{Type: syscall.F_RDLCK, Whence: io.SeekStart}
	for {
		err := syscall.FcntlFlock(f.Fd(), syscall.F_SETLK, &lk)
		if err == nil {
			break
		}
		if !errors.Is(err, syscall.EAGAIN) && !errors.Is(err, syscall.EACCES) && !errors.Is(err, syscall.EINTR) {
			return nil, false, err
		}
		if time.Now().After(deadline) {
			return nil, false, fmt.Errorf("%s: %w", path, ErrBusy)
		}
		time.Sleep(20 * time.Millisecond)
	}
	before, err := f.Stat()
	if err != nil {
		return nil, false, err
	}
	data, err := io.ReadAll(f)
	if err != nil {
		return nil, false, err
	}
	if afterRead != nil {
		afterRead()
	}
	after, err := os.Stat(path)
	if err != nil {
		return nil, false, err
	}
	still, _ := os.ReadFile(lockPath)
	whole := os.SameFile(before, after) && before.Size() == after.Size() &&
		before.ModTime().Equal(after.ModTime()) && int64(len(data)) == after.Size() &&
		string(still) == mark &&
		time.Since(after.ModTime()) >= quiet &&
		(len(data) == 0 || data[len(data)-1] == '\n')
	// Closing f releases the fcntl lock
	return Parse(data), whole, nil
}

// lockLikeZsh makes the lock file zsh makes to write its history, as zsh
// makes it: a file of this process's id, created only when none is there.
// A lock file older than 10 seconds zsh takes as stale, and so does this.
// It returns what it wrote, to tell later whether the file is still its own.
func lockLikeZsh(lockPath string, deadline time.Time) (string, func(), error) {
	host, _ := os.Hostname()
	mark := fmt.Sprintf("%d %s %d\n", os.Getpid(), host, time.Now().UnixNano())
	for {
		f, err := os.OpenFile(lockPath, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o644)
		if err == nil {
			_, werr := f.WriteString(mark)
			if err := errors.Join(werr, f.Close()); err != nil {
				os.Remove(lockPath)
				return "", nil, err
			}
			unlock := func() {
				// Only its own: another shell may have taken over meanwhile
				if b, _ := os.ReadFile(lockPath); string(b) == mark {
					os.Remove(lockPath)
				}
			}
			return mark, unlock, nil
		}
		if !errors.Is(err, fs.ErrExist) {
			return "", nil, err
		}
		if fi, err := os.Lstat(lockPath); err == nil && time.Since(fi.ModTime()) > 10*time.Second {
			if err := os.Remove(lockPath); err != nil && !errors.Is(err, fs.ErrNotExist) {
				return "", nil, fmt.Errorf("a stale lock file is in the way: %w", err)
			}
			continue
		}
		if time.Now().After(deadline) {
			return "", nil, fmt.Errorf("%s: %w (%s is there)", strings.TrimSuffix(lockPath, ".LOCK"), ErrBusy, lockPath)
		}
		time.Sleep(20 * time.Millisecond)
	}
}
