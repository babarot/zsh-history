package app

import (
	"fmt"
	"io"

	"github.com/spf13/cobra"

	"github.com/babarot/zsh-history/internal/zsh"
)

func newInitCommand(stdout io.Writer) *cobra.Command {
	var o zsh.Options
	cmd := &cobra.Command{
		Use:   "init zsh",
		Short: "print the code for .zshrc: eval \"$(zhist init zsh)\"",
		Long: `Print the code for .zshrc: eval "$(zhist init zsh)"

It defines the shell function zhist, which passes $HISTFILE and the
repository the shell is in to the zhist command, a hook that records where
each command zsh saves was run, and the search widget zhist-search, bound
to ^R unless told otherwise.`,
		ValidArgs: []string{"zsh"},
		Args: func(_ *cobra.Command, args []string) error {
			if len(args) != 1 || args[0] != "zsh" {
				return fmt.Errorf("init takes the shell, and only zsh is supported")
			}
			return nil
		},
		RunE: func(*cobra.Command, []string) error {
			_, err := io.WriteString(stdout, zsh.Init(o))
			return err
		},
	}
	cmd.Flags().BoolVar(&o.NoRecord, "no-record", false, "leave out the hook that records where each command was run")
	cmd.Flags().StringVar(&o.Key, "bind", zsh.DefaultKey, "the key for the search, as bindkey takes it")
	cmd.Flags().BoolVar(&o.NoBind, "no-bind", false, "bind no key; bind the widget zhist-search yourself")
	return cmd
}
