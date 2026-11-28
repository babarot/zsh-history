// Package app puts zhist together: the commands and their flags, and what
// each command is given to run with.
package app

import (
	"fmt"
	"io"

	"github.com/spf13/cobra"

	"github.com/babarot/zsh-history/internal/version"
)

// Run runs zhist with args (without the program name) and returns the exit
// code: 2 when it was called wrongly.
func Run(args []string, stdout, stderr io.Writer) int {
	root := newRootCommand(stdout, stderr)
	root.SetArgs(args)
	cmd, err := root.ExecuteC()
	if err == nil {
		return 0
	}
	fmt.Fprintf(stderr, "zhist: %v\n", err)
	fmt.Fprint(stderr, cmd.UsageString())
	return 2
}

// newRootCommand is zhist with its commands, writing to stdout and stderr.
func newRootCommand(stdout, stderr io.Writer) *cobra.Command {
	root := &cobra.Command{
		Use:           "zhist",
		Short:         "search your zsh history in place, by directory and by repository",
		SilenceErrors: true,
		SilenceUsage:  true,
		Version:       version.String(),
		Args:          cobra.NoArgs,
		// Without a command, the help; with a word that is none, an error
		RunE: func(cmd *cobra.Command, _ []string) error { return cmd.Help() },
	}
	root.SetOut(stdout)
	root.SetErr(stderr)
	// The same line as zhist version prints
	root.SetVersionTemplate("{{.Version}}\n")
	root.Flags().BoolP("version", "v", false, "print the version and revision")

	root.AddCommand(newVersionCommand(stdout))
	return root
}

func newVersionCommand(stdout io.Writer) *cobra.Command {
	return &cobra.Command{
		Use:   "version",
		Short: "print the version and revision",
		Args:  cobra.NoArgs,
		RunE: func(*cobra.Command, []string) error {
			_, err := fmt.Fprintln(stdout, version.String())
			return err
		},
	}
}
