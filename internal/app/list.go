package app

import (
	"bufio"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"

	"github.com/spf13/cobra"

	"github.com/babarot/zsh-history/internal/histfile"
	"github.com/babarot/zsh-history/internal/history"
	"github.com/babarot/zsh-history/internal/records"
)

// The environment the shell function that zhist init zsh defines passes:
// $HISTFILE, which zsh does not export, and the repository the hook found
// for the current directory.
const (
	EnvHistfile = "ZHIST_HISTFILE"
	EnvRepo     = "ZHIST_REPO"
	// EnvPending is the c line of the command the shell ran last, which
	// the record hook appends only once the next command shows zsh saved
	// it. Only the search widget passes it
	EnvPending = "ZHIST_PENDING"
	// EnvAsks is what the widget can ask the terminal for the search, by
	// name: background, for a pair of themes (ADR-005). A widget older than
	// the search passes none, and the search asks for none
	EnvAsks = "ZHIST_ASKS"
)

type listOptions struct {
	scope  string
	dir    string
	repo   string
	query  string
	format string
	// unrecorded is dim or hide, as the config's ui.unrecorded
	unrecorded string
}

func newListCommand(stdout io.Writer) *cobra.Command {
	var o listOptions
	cmd := &cobra.Command{
		Use:   "list",
		Short: "print the history, narrowed to a scope and a query, newest first",
		Long: `Print the commands in $HISTFILE, narrowed to a scope and a query, newest first.

In the scopes dir and repo, the commands run there come first, the one run
there last first, and after them the commands zhist has no record of.
--unrecorded hide leaves those out, as ui.unrecorded hide does in the
search: while any command run there matches the query.

text prints a command a line, with backslashes, tabs and newlines in it as \\,
\t and \n. tsv prints, tab-separated, 1 when the command was run in the scope
or 0, when it was last run there in Unix seconds or 0, its hash, and the
command written as in text.`,
		Args: cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			if !cmd.Flags().Changed("repo") {
				o.repo = os.Getenv(EnvRepo)
			}
			return o.run(stdout)
		},
	}
	flags := cmd.Flags()
	flags.StringVar(&o.scope, "scope", "global", "global, dir or repo")
	flags.StringVar(&o.dir, "dir", "", "the directory of the scope dir (default the current directory)")
	flags.StringVar(&o.repo, "repo", "", "the repository of the scope repo, as the records name it (default $"+EnvRepo+")")
	flags.StringVar(&o.query, "query", "", "words each command must hold; upper case only matches upper case")
	flags.StringVar(&o.format, "format", "text", "text or tsv")
	flags.StringVar(&o.unrecorded, "unrecorded", "dim", "in dir and repo, the commands with no record: dim lists them after the others, hide leaves them out")
	return cmd
}

func (o listOptions) run(stdout io.Writer) error {
	scope, err := history.ParseScope(o.scope)
	if err != nil {
		return err
	}
	if o.format != "text" && o.format != "tsv" {
		return fmt.Errorf("unknown format %q: use text or tsv", o.format)
	}
	if o.unrecorded != "dim" && o.unrecorded != "hide" {
		return fmt.Errorf("unknown value %q for --unrecorded: use dim or hide", o.unrecorded)
	}
	where, err := o.where()
	if err != nil {
		return failed{err}
	}
	h, err := load(0, "")
	if err != nil {
		return failed{err}
	}
	w := bufio.NewWriter(stdout)
	commands := history.Match(h.In(scope, where), o.query)
	if run := history.Recorded(commands); o.unrecorded == "hide" && scope != history.Global && len(run) > 0 {
		commands = run
	}
	for _, c := range commands {
		if o.format == "tsv" {
			in := "0"
			if c.InScope {
				in = "1"
			}
			fmt.Fprintf(w, "%s\t%s\t%s\t", in, strconv.FormatInt(c.Last, 10), c.Hash)
		}
		fmt.Fprintln(w, records.Escape(c.Text))
	}
	return w.Flush()
}

func (o listOptions) where() (history.Where, error) {
	dir := o.dir
	if dir == "" {
		wd, err := os.Getwd()
		if err != nil {
			return history.Where{}, err
		}
		dir = wd
	}
	dir, err := filepath.Abs(dir)
	if err != nil {
		return history.Where{}, err
	}
	return history.Where{Dir: dir, Repo: o.repo}, nil
}

// load reads $HISTFILE, as the shell function passes it, and the records,
// as of until in Unix seconds when it is not 0: the commands that started
// later and their records are left out. pending is a c line of a run the
// records do not hold yet, which is added to them whatever until is, or
// empty.
func load(until int64, pending string) (*history.History, error) {
	path := os.Getenv(EnvHistfile)
	if path == "" {
		return nil, errors.New(EnvHistfile + " is not set: run zhist through the shell function eval \"$(zhist init zsh)\" defines")
	}
	commands, err := histfile.ReadTimedUntil(path, until)
	if err != nil {
		return nil, err
	}
	recPath, err := records.Path()
	if err != nil {
		return nil, err
	}
	rec, err := records.Read(recPath)
	if err != nil {
		return nil, err
	}
	if until > 0 {
		rec.Runs = slices.DeleteFunc(rec.Runs, func(r records.Run) bool { return r.Time > until })
	}
	// After until, which the shell's own last command is never left out by.
	// Only a run is taken; a line that is not one is ignored, as the file's
	// are
	if pending != "" {
		if p, err := records.Parse(strings.NewReader(pending + "\n")); err == nil {
			rec.Runs = append(rec.Runs, p.Runs...)
		}
	}
	saved := make([]history.Saved, len(commands))
	for i, c := range commands {
		saved[i] = history.Saved{Text: c.Text, Time: c.Time}
	}
	return history.NewTimed(saved, rec), nil
}
