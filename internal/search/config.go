package search

import (
	"fmt"
	"maps"
	"slices"
	"strings"

	"github.com/babarot/zsh-history/internal/config"
)

// The values the config may give.
var (
	matches     = []string{"background", "color", "underline"}
	columns     = []string{"place", "time"}
	scopeStyles = []string{"flash", "name", "tabs"}
)

// vimStarts are the modes vim mode may open in.
var vimStarts = []string{"insert", "normal"}

// VimFrom is vim mode as the config's controls.vim gives it: whether it is on,
// and whether it opens in normal rather than insert. An unknown start is
// an error, which names the key; the rest is still given.
func VimFrom(v config.Vim) (on, normal bool, err error) {
	on = v.Enabled != nil && *v.Enabled
	switch v.Start {
	case "", "insert":
	case "normal":
		normal = true
	default:
		err = fmt.Errorf("controls.vim.start: unknown value %q (%s)", v.Start, strings.Join(vimStarts, ", "))
	}
	return on, normal, err
}

// Themes are the names of the themes, sorted.
func Themes() []string { return slices.Sorted(maps.Keys(themes)) }

// LookFrom is the look the config's ui gives: DefaultLook, with what it
// sets. A value it does not know is an error, which names the key; the
// rest of the look is still made, so that the search can open with it.
func LookFrom(ui config.UI) (Look, error) {
	l := DefaultLook
	var errs []string
	bad := func(key, value string, valid []string) {
		errs = append(errs, fmt.Sprintf("ui.%s: unknown value %q (%s)", key, value, strings.Join(valid, ", ")))
	}
	if ui.Theme != "" {
		if _, ok := themes[ui.Theme]; ok {
			l.Theme = ui.Theme
		} else {
			bad("theme", ui.Theme, Themes())
		}
	}
	if ui.Syntax != "" {
		if _, ok := themes[ui.Syntax]; ok || ui.Syntax == "none" {
			l.Syntax = ui.Syntax
		} else {
			bad("syntax", ui.Syntax, append(Themes(), "none"))
		}
	}
	if ui.Match != "" {
		if slices.Contains(matches, ui.Match) {
			l.Match = ui.Match
		} else {
			bad("match", ui.Match, matches)
		}
	}
	if ui.Columns != nil {
		l.Columns = []string{}
		for _, c := range *ui.Columns {
			switch {
			case !slices.Contains(columns, c):
				bad("columns", c, columns)
			case slices.Contains(l.Columns, c):
				errs = append(errs, fmt.Sprintf("ui.columns: %q twice", c))
			default:
				l.Columns = append(l.Columns, c)
			}
		}
	}
	if ui.DayHeadings != nil {
		l.DayHeadings = *ui.DayHeadings
	}
	if ui.CursorRow != nil {
		l.CursorRow = *ui.CursorRow
	}
	if ui.Scopes != "" {
		if slices.Contains(scopeStyles, ui.Scopes) {
			l.Scopes = ui.Scopes
		} else {
			bad("scopes", ui.Scopes, scopeStyles)
		}
	}
	if len(errs) > 0 {
		return l, fmt.Errorf("%s", strings.Join(errs, "; "))
	}
	return l, nil
}
