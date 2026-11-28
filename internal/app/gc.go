package app

import (
	"errors"
	"fmt"
	"io"
	"os"
	"strings"
	"time"

	"github.com/spf13/cobra"

	"github.com/babarot/zsh-history/internal/hash"
	"github.com/babarot/zsh-history/internal/histfile"
	"github.com/babarot/zsh-history/internal/records"
)

func newGCCommand(stdout io.Writer) *cobra.Command {
	var force bool
	cmd := &cobra.Command{
		Use:   "gc",
		Short: "drop the records of commands no longer in $HISTFILE",
		Long: `Drop the records of where commands ran that are no longer in $HISTFILE,
keep only the newest run of each command in each place, and drop lines
that are not records. Hidden commands stay hidden. The file before is
kept as records.tsv.bak.

Records younger than a day stay whatever $HISTFILE says, since zsh may save
a command later. When $HISTFILE cannot be read or is empty, nothing is
dropped: with the wrong HISTFILE, every record would look orphaned. Nor is
anything dropped when most of the older records would go, unless --force.`,
		Args: cobra.NoArgs,
		RunE: func(*cobra.Command, []string) error {
			path := os.Getenv(EnvHistfile)
			if path == "" {
				return failed{errors.New(EnvHistfile + " is not set: run zhist through the shell function eval \"$(zhist init zsh)\" defines")}
			}
			recPath, err := records.Path()
			if err != nil {
				return failed{err}
			}
			if _, err := os.Stat(recPath); errors.Is(err, os.ErrNotExist) {
				_, err := fmt.Fprintln(stdout, "no records yet")
				return err
			}
			// $HISTFILE is read under the records' lock, so that a command
			// a shell saves and records meanwhile is not taken for gone. It
			// must be quiet first, which is waited for before the lock, so
			// that shells waiting on the lock do not give up their records
			load := func() (func(string) bool, error) {
				commands, err := histfile.ReadWhole(path)
				if err != nil {
					return nil, err
				}
				if len(commands) == 0 {
					return nil, fmt.Errorf("nothing cleaned: %s has no commands", path)
				}
				keep := make(map[string]bool, len(commands))
				for _, c := range commands {
					keep[hash.Sum(c)] = true
				}
				return func(h string) bool { return keep[h] }, nil
			}
			var k records.Kept
			deadline := time.Now().Add(5 * time.Second)
			for {
				if err = histfile.WaitQuiet(path, deadline); err != nil {
					break
				}
				k, err = records.Clean(recPath, load, force)
				if !errors.Is(err, histfile.ErrBusy) || time.Now().After(deadline) {
					break
				}
				// A shell holds zsh's lock on $HISTFILE: wait with no lock
				time.Sleep(50 * time.Millisecond)
			}
			if errors.Is(err, records.ErrTooMany) {
				return failed{fmt.Errorf("nothing cleaned: %w; if $HISTFILE is right, run zhist gc --force", err)}
			}
			if err != nil && !strings.HasPrefix(err.Error(), "nothing cleaned") {
				err = fmt.Errorf("nothing cleaned: %w", err)
			}
			if err != nil {
				return failed{err}
			}
			if _, err := fmt.Fprintf(stdout, "kept %d runs and %d hidden; dropped %d records and %d lines that were not records\n", k.Runs, k.Hides, k.Dropped, k.Bad); err != nil {
				return err
			}
			if k.Backup != "" {
				_, err = fmt.Fprintf(stdout, "the records before are in %s\n", k.Backup)
			}
			return err
		},
	}
	cmd.Flags().BoolVar(&force, "force", false, "drop records even when most of the older ones would go")
	return cmd
}
