// Package records reads the file where zhist keeps where each command was
// run and which commands are hidden. The zsh hook appends to it; it holds the
// hash of a command, never its text.
//
// It is tab-separated, a record a line:
//
//	v	1
//	c	<time>	<hash>	<cwd>	<repo>	<status>
//	h	<time>	<hash>
//
// v is the version of the format, on the first line. c is a command run in
// cwd, inside repo when that is not empty, that exited with status. h is a
// command hidden from the search. Times are Unix seconds. Backslashes, tabs
// and newlines in cwd and repo are written as \\, \t and \n.
//
// Columns are only ever added at the end of a kind of line, so that a zhist
// of any version reads what another wrote (docs/adr/001):
//
//   - A column after the first ones of its kind (time and hash; for c also
//     cwd and repo) may be missing or empty, which means not known. A c line
//     without status was written before zhist recorded it.
//   - Columns after those this zhist knows are kept as they are, and written
//     back by gc.
//   - The version goes up only for a change these cannot take: a column
//     whose meaning changes, or a new kind of line.
package records

import (
	"bufio"
	"bytes"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"strconv"
	"strings"
)

// Version is the version of the format this package reads.
const Version = 1

// Run is a command run in a place.
type Run struct {
	Time int64
	Hash string
	Dir  string
	// Repo is the repository Dir is in, named as section "repo" of the
	// hook says, or empty outside one
	Repo string
	// Status is the exit status of the command, 0 to 255, when HasStatus.
	// Records written before zhist recorded it have none
	Status    int
	HasStatus bool
	// Extra is the columns after status, which a newer zhist wrote
	Extra []string
}

// Hide is a command hidden from the search.
type Hide struct {
	Time int64
	Hash string
	// Extra is the columns after hash, which a newer zhist wrote
	Extra []string
}

// Records are what the file holds, oldest first.
type Records struct {
	Runs  []Run
	Hides []Hide
	// Skipped is the number of lines that were not a record
	Skipped int
}

// Path is where the records are: zhist/records.tsv under XDG_DATA_HOME, or
// under ~/.local/share when that is not set or not an absolute path.
func Path() (string, error) {
	dir := os.Getenv("XDG_DATA_HOME")
	if !filepath.IsAbs(dir) {
		home, err := os.UserHomeDir()
		if err != nil {
			return "", err
		}
		dir = filepath.Join(home, ".local", "share")
	}
	return filepath.Join(dir, "zhist", "records.tsv"), nil
}

// Read reads the records at path. A missing file holds none.
func Read(path string) (Records, error) {
	f, err := os.Open(path)
	if errors.Is(err, fs.ErrNotExist) {
		return Records{}, nil
	}
	if err != nil {
		return Records{}, err
	}
	defer f.Close()
	return Parse(f)
}

// Parse reads records. A line that is not one is skipped and counted, and so
// is a last line without its newline, which a shell may be writing still. It
// fails only on a version it does not know, or when r does.
func Parse(r io.Reader) (Records, error) {
	var rec Records
	br := bufio.NewReader(r)
	for first := true; ; first = false {
		line, err := br.ReadBytes('\n')
		if err == io.EOF {
			if len(line) > 0 {
				rec.Skipped++
			}
			return rec, nil
		}
		if err != nil {
			return Records{}, err
		}
		fields := strings.Split(string(bytes.TrimSuffix(line, []byte{'\n'})), "\t")
		if first && fields[0] == "v" {
			if len(fields) != 2 || fields[1] != strconv.Itoa(Version) {
				return Records{}, fmt.Errorf("the records are in format %q, which this zhist does not read", strings.Join(fields[1:], "\t"))
			}
			continue
		}
		if !rec.add(fields) {
			rec.Skipped++
		}
	}
}

// add adds the record in fields, and reports whether they were one.
func (rec *Records) add(fields []string) bool {
	switch fields[0] {
	case "c":
		fields, ok := columns(fields, 5)
		if !ok {
			return false
		}
		t, ok := parseTime(fields[1])
		if !ok || !isHash(fields[2]) {
			return false
		}
		dir, ok := Unescape(fields[3])
		if !ok || !filepath.IsAbs(dir) {
			return false
		}
		repo, ok := Unescape(fields[4])
		if !ok {
			return false
		}
		r := Run{Time: t, Hash: fields[2], Dir: dir, Repo: repo}
		if len(fields) > 5 && fields[5] != "" {
			if r.Status, ok = parseStatus(fields[5]); !ok {
				return false
			}
			r.HasStatus = true
		}
		if len(fields) > 6 {
			r.Extra = fields[6:]
		}
		rec.Runs = append(rec.Runs, r)
		return true
	case "h":
		fields, ok := columns(fields, 3)
		if !ok {
			return false
		}
		t, ok := parseTime(fields[1])
		if !ok || !isHash(fields[2]) {
			return false
		}
		h := Hide{Time: t, Hash: fields[2]}
		if len(fields) > 3 {
			h.Extra = fields[3:]
		}
		rec.Hides = append(rec.Hides, h)
		return true
	}
	return false
}

// columns checks that fields has the n a kind of line starts with, and
// drops the empty ones at its end after those: an empty column is one not
// known, as a missing one is.
func columns(fields []string, n int) ([]string, bool) {
	if len(fields) < n {
		return nil, false
	}
	for len(fields) > n && fields[len(fields)-1] == "" {
		fields = fields[:len(fields)-1]
	}
	return fields, true
}

// parseStatus reads an exit status: 0 to 255, in decimal digits only.
func parseStatus(s string) (int, bool) {
	if s == "" || len(s) > 3 {
		return 0, false
	}
	n := 0
	for i := 0; i < len(s); i++ {
		if s[i] < '0' || s[i] > '9' {
			return 0, false
		}
		n = n*10 + int(s[i]-'0')
	}
	return n, n <= 255
}

func parseTime(s string) (int64, bool) {
	t, err := strconv.ParseInt(s, 10, 64)
	return t, err == nil && t >= 0
}

// isHash reports whether s is a hash as hash.Sum makes: 16 lowercase hex
// digits.
func isHash(s string) bool {
	if len(s) != 16 {
		return false
	}
	for i := 0; i < len(s); i++ {
		if c := s[i]; (c < '0' || c > '9') && (c < 'a' || c > 'f') {
			return false
		}
	}
	return true
}

var escaper = strings.NewReplacer(`\`, `\\`, "\t", `\t`, "\n", `\n`)

// line is the c line of r: without status and what follows when nothing
// does, so that a record from before status is written back as it was.
func (r Run) line() string {
	cols := []string{"c", strconv.FormatInt(r.Time, 10), r.Hash, Escape(r.Dir), Escape(r.Repo)}
	if r.HasStatus {
		cols = append(cols, strconv.Itoa(r.Status))
	} else if len(r.Extra) > 0 {
		cols = append(cols, "")
	}
	return strings.Join(append(cols, r.Extra...), "\t")
}

// line is the h line of h.
func (h Hide) line() string {
	return strings.Join(append([]string{"h", strconv.FormatInt(h.Time, 10), h.Hash}, h.Extra...), "\t")
}

// Escape writes the backslashes, tabs and newlines in s as \\, \t and \n.
func Escape(s string) string { return escaper.Replace(s) }

// Unescape undoes Escape, and reports false for a backslash not followed by
// one of \, t and n.
func Unescape(s string) (string, bool) {
	if !strings.Contains(s, `\`) {
		return s, true
	}
	var b strings.Builder
	for i := 0; i < len(s); i++ {
		if s[i] != '\\' {
			b.WriteByte(s[i])
			continue
		}
		if i++; i == len(s) {
			return "", false
		}
		switch s[i] {
		case '\\':
			b.WriteByte('\\')
		case 't':
			b.WriteByte('\t')
		case 'n':
			b.WriteByte('\n')
		default:
			return "", false
		}
	}
	return b.String(), true
}
