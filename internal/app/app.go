// Package app puts zhist together: the commands and their flags, and what
// each command is given to run with.
package app

import (
	"errors"
	"fmt"
	"io"

	"github.com/spf13/cobra"

	"github.com/babarot/zsh-history/internal/version"
)

// failed is what a command returns when it could not do its work, as opposed
// to being called wrongly.
type failed struct{ error }

func (f failed) Unwrap() error { return f.error }

// exitCode is what a command returns once it has said why it failed, so
// that Run exits with it and prints nothing more.
type exitCode int

func (c exitCode) Error() string { return fmt.Sprintf("exit status %d", int(c)) }

func exitWith(code int) error { return exitCode(code) }

// Run runs zhist with args (without the program name) and returns the exit
// code: 1 when a command failed, 2 when it was called wrongly.
func Run(args []string, stdin io.Reader, stdout, stderr io.Writer) int {
	root := newRootCommand(stdin, stdout, stderr)
	root.SetArgs(args)
	cmd, err := root.ExecuteC()
	if err == nil {
		return 0
	}
	if code, ok := errors.AsType[exitCode](err); ok {
		return int(code)
	}
	fmt.Fprintf(stderr, "zhist: %v\n", err)
	if _, ok := errors.AsType[failed](err); ok {
		return 1
	}
	fmt.Fprint(stderr, cmd.UsageString())
	return 2
}

// newRootCommand is zhist with its commands, reading stdin and writing to
// stdout and stderr.
func newRootCommand(stdin io.Reader, stdout, stderr io.Writer) *cobra.Command {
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

	root.AddCommand(newVersionCommand(stdout), newInitCommand(stdout), newListCommand(stdout), newGCCommand(stdout), newDoctorCommand(stdout), newSearchCommand(stdin, stdout))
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
