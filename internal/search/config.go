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
	scopeStyles = []string{"menu", "name", "tabs"}
	unrecorded  = []string{"dim", "hide"}
)

// The values vim mode's config may give.
var (
	vimStarts       = []string{"insert", "normal"}
	indicatorStyles = []string{"text", "badge", "label", "statusline"}
	indicatorPlaces = []string{"title", "scope", "help"}
	indicatorColors = []string{"fixed", "per_mode"}
	cursorStyles    = []string{"keep", "block", "bar", "underline"}
)

// VimFrom is vim mode as the config's controls.vim gives it: whether it is on,
// whether it opens in normal rather than insert, and how it shows. A value
// it does not know is an error, which names the key; the rest is still
// given, with the default for what is wrong.
func VimFrom(v config.Vim) (on, normal bool, look VimLook, err error) {
	on = v.Enabled != nil && *v.Enabled
	look = DefaultVimLook
	var errs []string
	// set takes value for to when it is one of valid
	set := func(key, value string, valid []string, to *string) {
		switch {
		case value == "":
		case slices.Contains(valid, value):
			*to = value
		default:
			errs = append(errs, fmt.Sprintf("controls.vim.%s: unknown value %q (%s)", key, value, strings.Join(valid, ", ")))
		}
	}
	start := ""
	set("start", v.Start, vimStarts, &start)
	normal = start == "normal"
	i := v.Indicator
	set("indicator.style", i.Style, indicatorStyles, &look.Style)
	if i.ShowInsert != nil {
		look.ShowInsert = *i.ShowInsert
	}
	set("indicator.place", i.Place, indicatorPlaces, &look.Place)
	set("indicator.color", i.Color, indicatorColors, &look.Color)
	set("cursor_style.insert", v.CursorStyle.Insert, cursorStyles, &look.InsertCursor)
	set("cursor_style.normal", v.CursorStyle.Normal, cursorStyles, &look.NormalCursor)
	if len(errs) > 0 {
		err = fmt.Errorf("%s", strings.Join(errs, "; "))
	}
	return on, normal, look, err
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
	theme := func(key, name string, to *string) {
		if _, ok := themes[name]; ok {
			*to = name
		} else {
			bad(key, name, Themes())
		}
	}
	switch t := ui.Theme; {
	case t.Name != "":
		// One theme, whatever the background: nothing is asked. A name it
		// does not know keeps the default pair
		if _, ok := themes[t.Name]; ok {
			l.Light, l.Dark = "", ""
		}
		theme("theme", t.Name, &l.Theme)
	case t.Light != "":
		theme("theme.light", t.Light, &l.Light)
		theme("theme.dark", t.Dark, &l.Dark)
		// Until the terminal says, and when it does not
		l.Theme = l.Dark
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
	if ui.Failed != nil {
		l.Failed = *ui.Failed
	}
	if ui.Scopes != "" {
		if slices.Contains(scopeStyles, ui.Scopes) {
			l.Scopes = ui.Scopes
		} else {
			bad("scopes", ui.Scopes, scopeStyles)
		}
	}
	if ui.Unrecorded != "" {
		if slices.Contains(unrecorded, ui.Unrecorded) {
			l.Unrecorded = ui.Unrecorded
		} else {
			bad("unrecorded", ui.Unrecorded, unrecorded)
		}
	}
	if len(errs) > 0 {
		return l, fmt.Errorf("%s", strings.Join(errs, "; "))
	}
	return l, nil
}
