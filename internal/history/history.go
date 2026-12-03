// Package history puts the commands in $HISTFILE together with the records
// of where they were run, narrows them to a scope and to a query, and orders
// them.
package history

import (
	"cmp"
	"fmt"
	"slices"
	"strings"
	"unicode"

	"github.com/babarot/zsh-history/internal/hash"
	"github.com/babarot/zsh-history/internal/records"
)

// Scope is which commands a search offers.
type Scope int

const (
	// Global is every command in $HISTFILE.
	Global Scope = iota
	// Dir is the commands run in a directory.
	Dir
	// Repo is the commands run anywhere in a repository.
	Repo
)

// Scopes are the scopes in the order ctrl+r goes through them.
var Scopes = []Scope{Global, Dir, Repo}

func (s Scope) String() string {
	switch s {
	case Global:
		return "global"
	case Dir:
		return "dir"
	case Repo:
		return "repo"
	}
	return fmt.Sprintf("Scope(%d)", int(s))
}

// ParseScope is the scope named s.
func ParseScope(s string) (Scope, error) {
	for _, scope := range Scopes {
		if scope.String() == s {
			return scope, nil
		}
	}
	return 0, fmt.Errorf("unknown scope %q: use global, dir or repo", s)
}

// Where is the place a scope is about.
type Where struct {
	Dir string
	// Repo is empty outside a repository, where no command is run in it
	Repo string
}

// Command is a command to offer.
type Command struct {
	Text string
	Hash string
	// InScope is whether it was run in the place of the scope, or for
	// Global whether it was run anywhere zhist knows of
	InScope bool
	// Last is when it was last run in the place of the scope, or anywhere
	// for Global, in Unix seconds; 0 when it has no such record
	Last int64
	// Where is the directory it was run in then
	Where string
	// Status is the exit status of that run, when HasStatus: not for a run
	// recorded before zhist recorded it, nor for one $HISTFILE has after
	// the last record
	Status    int
	HasStatus bool
	// lower is Text in lower case, made once rather than on each key
	lower string
}

// History is the commands of $HISTFILE with their records.
type History struct {
	commands []entry
	hidden   int
	// timed is whether $HISTFILE says when any command started
	timed bool
}

type entry struct {
	text  string
	lower string
	hash  string
	runs  []records.Run
	// saved is when it last started by $HISTFILE, 0 when it does not say
	saved int64
}

// Saved is a command of $HISTFILE and when it last started there, in Unix
// seconds; 0 when $HISTFILE does not say, without extended_history.
type Saved struct {
	Text string
	Time int64
}

// New puts the commands, newest first and each text once, as histfile.Read
// returns them, together with the records. Hidden commands are left out.
func New(commands []string, rec records.Records) *History {
	saved := make([]Saved, len(commands))
	for i, c := range commands {
		saved[i] = Saved{Text: c}
	}
	return NewTimed(saved, rec)
}

// NewTimed is New with when each command last started by $HISTFILE.
func NewTimed(commands []Saved, rec records.Records) *History {
	runs := make(map[string][]records.Run)
	for _, r := range rec.Runs {
		runs[r.Hash] = append(runs[r.Hash], r)
	}
	hidden := make(map[string]bool, len(rec.Hides))
	for _, h := range rec.Hides {
		hidden[h.Hash] = true
	}
	h := &History{commands: make([]entry, 0, len(commands))}
	for _, sv := range commands {
		text := sv.Text
		if sv.Time != 0 {
			h.timed = true
		}
		sum := hash.Sum(text)
		if hidden[sum] {
			h.hidden++
			continue
		}
		h.commands = append(h.commands, entry{text: text, lower: strings.ToLower(text), hash: sum, runs: runs[sum], saved: sv.Time})
	}
	return h
}

// Timed reports whether $HISTFILE says when its commands started, as it
// does with extended_history.
func (h *History) Timed() bool { return h.timed }

// Hidden is the number of commands of $HISTFILE that are hidden.
func (h *History) Hidden() int { return h.hidden }

// Hide leaves the command with hash sum out from now on. It records
// nothing; the caller appends the record.
func (h *History) Hide(sum string) {
	h.commands = slices.DeleteFunc(h.commands, func(e entry) bool {
		if e.hash == sum {
			h.hidden++
			return true
		}
		return false
	})
}

// In is the commands of scope at where. Global is every command, the one
// started last first, by $HISTFILE or the records, whichever is later; when
// $HISTFILE does not say when, in its order. Dir and Repo are the commands run there, the one run
// there last first, and after them the commands with no record at all, in
// the order of $HISTFILE. A command run only elsewhere is left out.
func (h *History) In(scope Scope, where Where) []Command {
	var in, unknown []Command
	for _, e := range h.commands {
		c := Command{Text: e.text, Hash: e.hash, lower: e.lower}
		for _, r := range e.runs {
			if scope == Global || scope == Dir && r.Dir == where.Dir || scope == Repo && where.Repo != "" && r.Repo == where.Repo {
				c.InScope = true
				if r.Time >= c.Last {
					c.Last, c.Where = r.Time, r.Dir
					c.Status, c.HasStatus = r.Status, r.HasStatus
				}
			}
		}
		if scope == Global && e.saved > c.Last {
			// Run since where it was last recorded, somewhere not recorded:
			// that place would be wrong. A record is made a little after
			// $HISTFILE has the command, so a minute is allowed
			if e.saved > c.Last+60 {
				c.Where = ""
				c.Status, c.HasStatus = 0, false
			}
			c.Last = e.saved
		}
		switch {
		case c.InScope || scope == Global:
			in = append(in, c)
		case len(e.runs) == 0:
			unknown = append(unknown, c)
		}
	}
	if scope != Global || h.timed {
		// Stable, so that commands run at the same second keep the order of
		// $HISTFILE
		slices.SortStableFunc(in, func(a, b Command) int { return cmp.Compare(b.Last, a.Last) })
	}
	return append(in, unknown...)
}

// Recorded is the commands of dir or repo that were run there, without
// those zhist has no record of, in their order.
func Recorded(commands []Command) []Command {
	return slices.DeleteFunc(slices.Clone(commands), func(c Command) bool { return !c.InScope })
}

// Match is the commands that hold every word of query, in their order. A
// query with no upper case letter matches either case.
func Match(commands []Command, query string) []Command {
	words := strings.Fields(query)
	if len(words) == 0 {
		return commands
	}
	fold := !strings.ContainsFunc(query, unicode.IsUpper)
	if fold {
		for i, w := range words {
			words[i] = strings.ToLower(w)
		}
	}
	var out []Command
	for _, c := range commands {
		text := c.Text
		if fold {
			text = c.lower
			if text == "" {
				text = strings.ToLower(c.Text)
			}
		}
		if !slices.ContainsFunc(words, func(w string) bool { return !strings.Contains(text, w) }) {
			out = append(out, c)
		}
	}
	return out
}
