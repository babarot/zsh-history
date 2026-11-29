// Package zsh is the zsh code that zhist init zsh prints: the zhist shell
// function, what finds the repository the shell is in, the hook that
// records where each command was run, and the search widget.
package zsh

import (
	_ "embed"
	"strings"

	"github.com/babarot/zsh-history/internal/hash"
)

var (
	//go:embed repo.zsh
	repo string
	//go:embed init.zsh
	initCode string
	//go:embed record.zsh
	record string
	//go:embed widget.zsh
	widget string
)

// DefaultKey is the key the search is bound to.
const DefaultKey = "^R"

// Options are what zhist init zsh changes or leaves out.
type Options struct {
	// NoRecord leaves out the record hook
	NoRecord bool
	// Key is the key bound to the search in the emacs, viins and vicmd
	// keymaps, as bindkey takes it; DefaultKey when empty
	Key string
	// NoBind binds no key, for the user to bind the widget zhist-search
	NoBind bool
}

// Init is the code for .zshrc to eval. It is run by emulate zsh -c, so that
// the options of the user's shell change neither how it parses nor how the
// functions it defines run, and without aliases, which would otherwise be
// expanded as it is parsed.
func Init(o Options) string {
	parts := []string{repo, initCode}
	if !o.NoRecord {
		parts = append(parts, hash.Zsh, record)
	}
	parts = append(parts, widget)
	if !o.NoBind {
		key := o.Key
		if key == "" {
			key = DefaultKey
		}
		k := quote(key)
		parts = append(parts, "bindkey -M emacs "+k+" zhist-search\nbindkey -M viins "+k+" zhist-search\nbindkey -M vicmd "+k+" zhist-search\n")
	}
	code := strings.Join(parts, "\n")
	return "builtin emulate zsh -o no_aliases -c " + quote(code) + "\n"
}

// quote is s in single quotes for zsh.
func quote(s string) string {
	return "'" + strings.ReplaceAll(s, "'", `'\''`) + "'"
}
