package app

import (
	"fmt"
	"io"

	"github.com/spf13/cobra"

	"github.com/babarot/zsh-history/internal/zsh"
)

func newInitCommand(stdout io.Writer) *cobra.Command {
	return &cobra.Command{
		Use:   "init zsh",
		Short: "print the code for .zshrc: eval \"$(zhist init zsh)\"",
		Long: `Print the code for .zshrc: eval "$(zhist init zsh)"

It defines the shell function zhist, which passes $HISTFILE and the
repository the shell is in to the zhist command.`,
		ValidArgs: []string{"zsh"},
		Args: func(_ *cobra.Command, args []string) error {
			if len(args) != 1 || args[0] != "zsh" {
				return fmt.Errorf("init takes the shell, and only zsh is supported")
			}
			return nil
		},
		RunE: func(*cobra.Command, []string) error {
			_, err := io.WriteString(stdout, zsh.Init())
			return err
		},
	}
}
