package app

import (
	"errors"
	"io"
	"os"
	"os/signal"
	"slices"
	"strings"
	"time"

	"github.com/spf13/cobra"

	"github.com/babarot/zsh-history/internal/history"
	"github.com/babarot/zsh-history/internal/records"
	"github.com/babarot/zsh-history/internal/search"
)

type searchOptions struct {
	zle     bool
	query   string
	columns int
	lines   int
	until   int64
}

// newSearchCommand is the search the zsh widget runs. It is not for people:
// it reads the widget's messages on stdin and writes frames for ZLE on
// stdout, so it is left out of the help.
func newSearchCommand(stdin io.Reader, stdout io.Writer) *cobra.Command {
	var o searchOptions
	cmd := &cobra.Command{
		Use:    "search",
		Short:  "the search the zsh widget runs",
		Hidden: true,
		Args:   cobra.NoArgs,
		RunE: func(*cobra.Command, []string) error {
			if !o.zle {
				return errors.New("search runs only for the zsh widget, with --zle")
			}
			// ^C at the widget reaches the whole process group as SIGINT;
			// the widget ends the search, so this neither dies nor prints
			signal.Ignore(os.Interrupt)
			where, err := listOptions{repo: os.Getenv(EnvRepo)}.where()
			if err != nil {
				return failed{err}
			}
			h, err := load(o.until, os.Getenv(EnvPending))
			if err != nil {
				return failed{err}
			}
			in := func(scope history.Scope) []history.Command { return h.In(scope, where) }
			// A config with errors still opens the search, with the default
			// look where it is wrong, so that a typo never takes ^R away
			u, err := loadUI()
			m := search.New(in, startScope(u.start, where), o.query, o.columns, o.lines)
			m.SetPlace(where)
			m.SetGlobalDays(h.Timed())
			m.SetLook(u.look)
			m.SetAskBackground(slices.Contains(strings.Fields(os.Getenv(EnvAsks)), "background"))
			m.SetMouse(u.mouse)
			m.SetVim(u.vim, u.normal)
			m.SetVimLook(u.vimLook)
			m.SetKeys(u.keys)
			if err != nil {
				m.SetNotice(shortConfigError(err))
			}
			recPath, err := records.Path()
			if err != nil {
				return failed{err}
			}
			m.OnHide(func(c history.Command) error {
				if err := records.HideCommand(recPath, c.Hash, time.Now()); err != nil {
					return err
				}
				h.Hide(c.Hash)
				return nil
			}, h.Hidden())
			if err := search.Run(stdin, stdout, m); err != nil {
				return failed{err}
			}
			return nil
		},
	}
	flags := cmd.Flags()
	flags.BoolVar(&o.zle, "zle", false, "talk to the zsh widget")
	flags.StringVar(&o.query, "query", "", "the query to start with")
	flags.IntVar(&o.columns, "columns", 80, "the width of the terminal")
	flags.IntVar(&o.lines, "lines", 24, "the height of the terminal")
	flags.Int64Var(&o.until, "until", 0, "leave out what started after this Unix time, when the shell last took in $HISTFILE; 0 for none")
	return cmd
}
