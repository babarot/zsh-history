// Package zsh is the zsh code that zhist init zsh prints: the zhist shell
// function and what finds the repository the shell is in.
package zsh

import (
	_ "embed"
	"strings"
)

var (
	//go:embed repo.zsh
	repo string
	//go:embed init.zsh
	initCode string
)

// Init is the code for .zshrc to eval. It is run by emulate zsh -c, so that
// the options of the user's shell change neither how it parses nor how the
// functions it defines run.
func Init() string {
	code := strings.Join([]string{repo, initCode}, "\n")
	return "builtin emulate zsh -c '" + strings.ReplaceAll(code, "'", `'\''`) + "'\n"
}
