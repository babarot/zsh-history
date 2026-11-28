// Package records reads the file where zhist keeps where each command was
// run and which commands are hidden. The zsh hook appends to it; it holds the
// hash of a command, never its text.
//
// It is tab-separated, a record a line:
//
//	v	1
//	c	<time>	<hash>	<cwd>	<repo>
//	h	<time>	<hash>
//
// v is the version of the format, on the first line. c is a command run in
// cwd, inside repo when that is not empty. h is a command hidden from the
// search. Times are Unix seconds. Backslashes, tabs and newlines in cwd and
// repo are written as \\, \t and \n.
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
}

// Hide is a command hidden from the search.
type Hide struct {
	Time int64
	Hash string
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
	switch {
	case fields[0] == "c" && len(fields) == 5:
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
		rec.Runs = append(rec.Runs, Run{Time: t, Hash: fields[2], Dir: dir, Repo: repo})
		return true
	case fields[0] == "h" && len(fields) == 3:
		t, ok := parseTime(fields[1])
		if !ok || !isHash(fields[2]) {
			return false
		}
		rec.Hides = append(rec.Hides, Hide{Time: t, Hash: fields[2]})
		return true
	}
	return false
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
