package search

import (
	"fmt"
	"runtime"
	"slices"
	"strings"
	"time"
	"unicode"

	"github.com/charmbracelet/x/ansi"
	"golang.org/x/text/unicode/norm"

	"github.com/babarot/zsh-history/internal/history"
)

// style is how a piece of a row looks, as region_highlight writes it.
type style struct {
	fg, bg          string
	bold, underline bool
}

// zle is the style as region_highlight takes it.
func (s style) zle() string {
	var p []string
	if s.fg != "" {
		p = append(p, "fg="+s.fg)
	}
	if s.bg != "" {
		p = append(p, "bg="+s.bg)
	}
	if s.bold {
		p = append(p, "bold")
	}
	if s.underline {
		p = append(p, "underline")
	}
	return strings.Join(p, ",")
}

// Look is what of the search's look can be chosen, as a config file will
// set it. DefaultLook is what it is without one.
type Look struct {
	// Syntax is whose syntax colors the commands take: "" for the theme's,
	// another theme's name, or none for no syntax colors
	Syntax string
	// Match is how the characters a query matches show: background, color
	// (orange and bold) or underline
	Match string
	// Columns is what the right column shows, in its order: place, where
	// the command last ran (left out in dir, where it is here), and time,
	// how long ago
	Columns []string
	// DayHeadings divides dir and repo into days, under a rule each
	DayHeadings bool
	// CursorRow paints the selected row's background, besides its bar
	CursorRow bool
	// Failed writes exit N after a command whose last run in the scope
	// failed
	Failed bool
	// Scopes is how the scope shows and the scope key acts: menu shows the
	// name, the three for a moment at the key, which goes to the next only
	// while they show; name shows the name, and the key goes to the next at
	// once; tabs shows the three always, the one in use set off
	Scopes string
	// Unrecorded is how dir and repo show the commands zhist has no record
	// of: dim, after the others and dimmed, or hide, left out while any
	// command run there matches the query
	Unrecorded string
	// Theme names the palette: one of themes, dark or light
	Theme string
	// Light and Dark are a pair of themes by the terminal's background,
	// both empty for none. With a pair, each search asks the terminal its
	// background (ADR-005), and Theme is the dark one until it answers
	Light, Dark string
}

// DefaultLook is the look without a config.
var DefaultLook = Look{Syntax: "", Match: "background", Columns: []string{"place", "time"}, DayHeadings: true, CursorRow: true, Failed: true, Scopes: "menu", Unrecorded: "dim", Theme: "tokyonight", Light: "tokyonight-day", Dark: "tokyonight"}

// VimLook is how vim mode shows, as the config's controls.vim sets it.
// DefaultVimLook is what it is without one.
type VimLook struct {
	// Style is how the mode is written: text (NORMAL), badge (NORMAL on
	// the mode's color), label (vim: normal) or statusline (-- NORMAL --)
	Style string
	// ShowInsert shows insert too, so that vim mode shows as on from the
	// start; without it insert shows nothing, as the default mode
	ShowInsert bool
	// Place is where the mode shows: title, after the counts; scope,
	// before the place and the scope; help, before the keys
	Place string
	// Color is fixed, the scope's color for every mode, or per_mode
	Color string
	// InsertCursor is the cursor's shape in insert, and NormalCursor in
	// normal and visual: block, bar or underline, or keep, which leaves it
	// as the terminal has it
	InsertCursor, NormalCursor string
}

// DefaultVimLook is vim mode's look without a config.
var DefaultVimLook = VimLook{Style: "label", ShowInsert: true, Place: "help", Color: "per_mode", InsertCursor: "bar", NormalCursor: "block"}

// Theme is the colors of what is around the commands, which a config will
// choose by name.
type Theme struct {
	Title     string // zhist in the title
	Bar       string // the bar of the selected row
	CursorRow string // its background; "" for none
	Desc      string // counts, times, places, commands with no record
	Dim       string // the scopes not in use, and — for no record
	Scope     string // the scope in use
	Rule      string // the rules of the headings
	Arrow     string // ↑ and ↓ of the rows that say how many more
	HelpKey   string
	HelpDesc  string
	Sep       string
	Name      string // a command, without syntax colors
	Failure   string
	// The characters a query matches, by Look.Match
	MatchColor, MatchBg style
	// Visual is what vim's visual selects in the query: the theme's accent
	// behind text in the background's color, so that it is not taken for a
	// match or the row
	Visual style
	// ModeInsert, ModeNormal and ModeVisual are vim mode's mode with
	// indicator.color per_mode: green for typing, the title's color for
	// normal and the scope's for visual, so that a change of mode shows
	ModeInsert, ModeNormal, ModeVisual string
	// Syntax colors each kind of a command's pieces
	Syntax Syntax
}

// themes are the themes by name, each after a well-known palette, its
// syntax colors included.
var themes = map[string]Theme{
	// https://github.com/folke/tokyonight.nvim, night
	"tokyonight": {
		Title: "#7AA2F7", Bar: "#7AA2F7", CursorRow: "#283457",
		Desc: "#737AA2", Dim: "#3B4261", Scope: "#BB9AF7", Rule: "#3B4261", Arrow: "#7DCFFF",
		HelpKey: "#737AA2", HelpDesc: "#545C7E", Sep: "#3B4261", Name: "#C0CAF5", Failure: "#F7768E",
		MatchColor: style{fg: "#FF9E64", bold: true}, MatchBg: style{fg: "#E0AF68", bg: "#3D3424", bold: true},
		Visual:     style{fg: "#1A1B26", bg: "#7AA2F7"},
		ModeInsert: "#9ECE6A", ModeNormal: "#7AA2F7", ModeVisual: "#BB9AF7",
		Syntax: Syntax{kCommand: "#7DCFFF", kArg: "#C0CAF5", kFlag: "#E0AF68", kString: "#9ECE6A", kVar: "#BB9AF7", kOp: "#89DDFF", kPath: "#C0CAF5", kNumber: "#FF9E64", kPlain: "#A9B1D6"},
	},
	// https://catppuccin.com/palette, mocha
	"catppuccin": {
		Title: "#CBA6F7", Bar: "#CBA6F7", CursorRow: "#313244",
		Desc: "#7F849C", Dim: "#45475A", Scope: "#89B4FA", Rule: "#45475A", Arrow: "#F5C2E7",
		HelpKey: "#7F849C", HelpDesc: "#585B70", Sep: "#45475A", Name: "#CDD6F4", Failure: "#F38BA8",
		MatchColor: style{fg: "#FAB387", bold: true}, MatchBg: style{fg: "#F9E2AF", bg: "#4A4548", bold: true},
		Visual:     style{fg: "#1E1E2E", bg: "#CBA6F7"},
		ModeInsert: "#A6E3A1", ModeNormal: "#CBA6F7", ModeVisual: "#89B4FA",
		Syntax: Syntax{kCommand: "#89B4FA", kArg: "#CDD6F4", kFlag: "#F9E2AF", kString: "#A6E3A1", kVar: "#EBA0AC", kOp: "#94E2D5", kPath: "#B4BEFE", kNumber: "#FAB387", kPlain: "#BAC2DE"},
	},
	// https://draculatheme.com/contribute
	"dracula": {
		Title: "#BD93F9", Bar: "#FF79C6", CursorRow: "#44475A",
		Desc: "#6272A4", Dim: "#44475A", Scope: "#8BE9FD", Rule: "#44475A", Arrow: "#FF79C6",
		HelpKey: "#6272A4", HelpDesc: "#4D5577", Sep: "#44475A", Name: "#F8F8F2", Failure: "#FF5555",
		MatchColor: style{fg: "#FFB86C", bold: true}, MatchBg: style{fg: "#F1FA8C", bg: "#505447", bold: true},
		Visual:     style{fg: "#282A36", bg: "#BD93F9"},
		ModeInsert: "#50FA7B", ModeNormal: "#BD93F9", ModeVisual: "#8BE9FD",
		Syntax: Syntax{kCommand: "#50FA7B", kArg: "#F8F8F2", kFlag: "#8BE9FD", kString: "#F1FA8C", kVar: "#BD93F9", kOp: "#FF79C6", kPath: "#F8F8F2", kNumber: "#FFB86C", kPlain: "#F8F8F2"},
	},
	// https://www.nordtheme.com/docs/colors-and-palettes
	"nord": {
		Title: "#88C0D0", Bar: "#88C0D0", CursorRow: "#3B4252",
		Desc: "#7B88A1", Dim: "#4C566A", Scope: "#B48EAD", Rule: "#434C5E", Arrow: "#8FBCBB",
		HelpKey: "#7B88A1", HelpDesc: "#4C566A", Sep: "#434C5E", Name: "#ECEFF4", Failure: "#BF616A",
		MatchColor: style{fg: "#D08770", bold: true}, MatchBg: style{fg: "#EBCB8B", bg: "#54524F", bold: true},
		Visual:     style{fg: "#2E3440", bg: "#88C0D0"},
		ModeInsert: "#A3BE8C", ModeNormal: "#88C0D0", ModeVisual: "#B48EAD",
		Syntax: Syntax{kCommand: "#88C0D0", kArg: "#D8DEE9", kFlag: "#8FBCBB", kString: "#A3BE8C", kVar: "#EBCB8B", kOp: "#81A1C1", kPath: "#E5E9F0", kNumber: "#B48EAD", kPlain: "#D8DEE9"},
	},
	// https://github.com/morhetz/gruvbox, dark
	"gruvbox": {
		Title: "#FE8019", Bar: "#FABD2F", CursorRow: "#3C3836",
		Desc: "#928374", Dim: "#504945", Scope: "#83A598", Rule: "#504945", Arrow: "#8EC07C",
		HelpKey: "#928374", HelpDesc: "#665C54", Sep: "#504945", Name: "#EBDBB2", Failure: "#FB4934",
		MatchColor: style{fg: "#FE8019", bold: true}, MatchBg: style{fg: "#FABD2F", bg: "#524629", bold: true},
		Visual:     style{fg: "#282828", bg: "#83A598"},
		ModeInsert: "#B8BB26", ModeNormal: "#FE8019", ModeVisual: "#83A598",
		Syntax: Syntax{kCommand: "#8EC07C", kArg: "#EBDBB2", kFlag: "#FE8019", kString: "#B8BB26", kVar: "#83A598", kOp: "#FB4934", kPath: "#D5C4A1", kNumber: "#D3869B", kPlain: "#EBDBB2"},
	},

	// The light themes take the same roles from the light palettes. A match
	// shows as a marker would: the text in the theme's dark text color on a
	// pale yellow, since the palettes' yellows are dark enough to read on
	// white and too dark to put text on.

	// https://github.com/folke/tokyonight.nvim, day
	"tokyonight-day": {
		Title: "#2E7DE9", Bar: "#2E7DE9", CursorRow: "#C4C8DA",
		Desc: "#68709A", Dim: "#A1A6C5", Scope: "#9854F1", Rule: "#A1A6C5", Arrow: "#007197",
		HelpKey: "#68709A", HelpDesc: "#8990B3", Sep: "#A1A6C5", Name: "#3760BF", Failure: "#F52A65",
		MatchColor: style{fg: "#B15C00", bold: true}, MatchBg: style{fg: "#3760BF", bg: "#E1D0BB", bold: true},
		Visual:     style{fg: "#E1E2E7", bg: "#2E7DE9"},
		ModeInsert: "#587539", ModeNormal: "#2E7DE9", ModeVisual: "#9854F1",
		Syntax: Syntax{kCommand: "#007197", kArg: "#3760BF", kFlag: "#8C6C3E", kString: "#587539", kVar: "#9854F1", kOp: "#006A83", kPath: "#3760BF", kNumber: "#B15C00", kPlain: "#6172B0"},
	},
	// https://catppuccin.com/palette, latte
	"catppuccin-latte": {
		Title: "#8839EF", Bar: "#8839EF", CursorRow: "#CCD0DA",
		Desc: "#8C8FA1", Dim: "#ACB0BE", Scope: "#1E66F5", Rule: "#ACB0BE", Arrow: "#EA76CB",
		HelpKey: "#8C8FA1", HelpDesc: "#9CA0B0", Sep: "#ACB0BE", Name: "#4C4F69", Failure: "#D20F39",
		MatchColor: style{fg: "#FE640B", bold: true}, MatchBg: style{fg: "#4C4F69", bg: "#EBD8BF", bold: true},
		Visual:     style{fg: "#EFF1F5", bg: "#8839EF"},
		ModeInsert: "#40A02B", ModeNormal: "#8839EF", ModeVisual: "#1E66F5",
		Syntax: Syntax{kCommand: "#1E66F5", kArg: "#4C4F69", kFlag: "#DF8E1D", kString: "#40A02B", kVar: "#E64553", kOp: "#179299", kPath: "#7287FD", kNumber: "#FE640B", kPlain: "#5C5F77"},
	},
	// https://github.com/dracula/dracula-theme, Alucard
	"alucard": {
		Title: "#644AC9", Bar: "#A3144D", CursorRow: "#CFCFDE",
		Desc: "#6C664B", Dim: "#BDB8A3", Scope: "#036A96", Rule: "#BDB8A3", Arrow: "#A3144D",
		HelpKey: "#6C664B", HelpDesc: "#AEA993", Sep: "#BDB8A3", Name: "#1F1F1F", Failure: "#CB3A2A",
		MatchColor: style{fg: "#A34D14", bold: true}, MatchBg: style{fg: "#1F1F1F", bg: "#E0D8B6", bold: true},
		Visual:     style{fg: "#FFFBEB", bg: "#644AC9"},
		ModeInsert: "#14710A", ModeNormal: "#644AC9", ModeVisual: "#036A96",
		Syntax: Syntax{kCommand: "#14710A", kArg: "#1F1F1F", kFlag: "#036A96", kString: "#846E15", kVar: "#644AC9", kOp: "#A3144D", kPath: "#1F1F1F", kNumber: "#A34D14", kPlain: "#1F1F1F"},
	},
	// https://github.com/morhetz/gruvbox, light
	"gruvbox-light": {
		Title: "#AF3A03", Bar: "#B57614", CursorRow: "#EBDBB2",
		Desc: "#928374", Dim: "#BDAE93", Scope: "#076678", Rule: "#BDAE93", Arrow: "#427B58",
		HelpKey: "#928374", HelpDesc: "#A89984", Sep: "#BDAE93", Name: "#3C3836", Failure: "#9D0006",
		MatchColor: style{fg: "#AF3A03", bold: true}, MatchBg: style{fg: "#3C3836", bg: "#EAD29A", bold: true},
		Visual:     style{fg: "#FBF1C7", bg: "#076678"},
		ModeInsert: "#79740E", ModeNormal: "#AF3A03", ModeVisual: "#076678",
		Syntax: Syntax{kCommand: "#427B58", kArg: "#3C3836", kFlag: "#AF3A03", kString: "#79740E", kVar: "#076678", kOp: "#9D0006", kPath: "#504945", kNumber: "#8F3F71", kPlain: "#3C3836"},
	},
}

// seg is a piece of a row in one style.
type seg struct {
	text string
	st   style
}

func fg(c string) style { return style{fg: c} }

// layout is the rows under the command line: the title, the candidates,
// some under the heading of their day, blank rows up to the height, so that
// the help stays where it is, and the help.
func (m *Model) layout() [][]seg {
	width := m.width
	if width <= 0 {
		width = 80
	}
	// Two columns short, so that ZLE never wraps a row: ▎, ─ and … are
	// ambiguous, two columns wide in some terminals
	w := width - 2
	rows := [][]seg{m.title(w)}
	for _, it := range m.window() {
		if it.more != 0 {
			rows = append(rows, m.more(it.more < 0, it.count, it.days))
			continue
		}
		if it.heading != "" {
			rows = append(rows, m.heading(it.heading, it.count, w))
			continue
		}
		rows = append(rows, m.candidate(it.index, w))
	}
	for len(rows) < 1+m.rows {
		rows = append(rows, nil)
	}
	rows = append(rows, m.help(w))
	for i := range rows {
		rows[i] = clip(rows[i], w)
	}
	return rows
}

func (m *Model) title(w int) []seg {
	left, right := m.titleLeft(), m.titleRightIn(w)
	var notes []seg
	if m.notice != "" {
		notes = append(notes, seg{"  " + m.notice, fg(m.th().Failure)})
	}
	if m.failure != "" {
		notes = append(notes, seg{"  " + m.failure, fg(m.th().Failure)})
	}
	// The notes take what the scope leaves, so that it stays in view
	if room := w - width(left) - width(right) - 2; len(notes) > 0 && room > 4 {
		left = append(left, clip(notes, room)...)
	}
	return spread(left, right, w)
}

// titleLeft is the title's start: zhist and the counts.
func (m *Model) titleLeft() []seg {
	left := []seg{{" ", style{}}, {"zhist", style{fg: m.th().Title, bold: true}}, {fmt.Sprintf("  %d of %d", len(m.matches), m.total), fg(m.th().Desc)}}
	if m.unrecorded > 0 {
		left = append(left, seg{fmt.Sprintf(" ⋅ %d no record", m.unrecorded), fg(m.th().Desc)})
	}
	if m.hidden > 0 {
		left = append(left, seg{fmt.Sprintf(" ⋅ %d hidden", m.hidden), fg(m.th().Desc)})
	}
	if ind := m.indicator("title"); ind != nil {
		left = append(append(left, seg{"  ", style{}}), ind...)
	}
	return left
}

// titleRightIn is the title's end in a row of w columns: the three scopes,
// when they show, keep their room, and the place goes first. Vim mode's
// mode, when it shows there, stays before them.
func (m *Model) titleRightIn(w int) []seg {
	pre := m.titlePrefix()
	right := slices.Concat(pre, m.titleRight())
	fits := func(r []seg) bool { return width(m.titleLeft())+2+width(r) <= w }
	if !m.showScopes() || fits(right) {
		return right
	}
	// The place goes first, then the scope: label, the three staying
	if right = slices.Concat(pre, m.scopesOnly()); fits(right) {
		return right
	}
	return slices.Concat(pre, m.scopesOnly()[1:])
}

// titlePrefix is what goes before the place and the scope at the title's
// end: vim mode's mode, with indicator.place scope.
func (m *Model) titlePrefix() []seg {
	ind := m.indicator("scope")
	if ind == nil {
		return nil
	}
	return append(ind, seg{"  ", style{}})
}

// titleRight is the title's end: the place, and the scope.
func (m *Model) titleRight() []seg {
	return append(m.titlePlace(), m.scopesOnly()...)
}

// titlePlace is the place of dir or repo, before the scope.
func (m *Model) titlePlace() []seg {
	var right []seg
	switch m.scope {
	case history.Dir:
		right = append(right, seg{shortPath(m.display(m.place.Dir), 28) + "  ", fg(m.th().Desc)})
	case history.Repo:
		r := m.place.Repo
		if r == "" {
			r = "no repository"
		}
		right = append(right, seg{shortPath(r, 28) + "  ", fg(m.th().Desc)})
	}
	return right
}

// scopesOnly is the scope: the three, or the name of the one in use.
func (m *Model) scopesOnly() []seg {
	right := []seg{{"scope: ", fg(m.th().Desc)}}
	if m.showScopes() {
		// The three after the label, as scope: global grows into them, the
		// one in use on the selected row's background
		for i, s := range history.Scopes {
			if i > 0 {
				right = append(right, seg{"│", fg(m.th().Rule)})
			}
			st := fg(m.th().Dim)
			if s == m.scope {
				st = style{fg: m.th().Scope, bg: m.th().CursorRow, bold: true}
			}
			right = append(right, seg{" " + s.String() + " ", st})
		}
	} else {
		right = append(right, seg{m.scope.String(), style{fg: m.th().Scope, bold: true}})
	}
	return right
}

// th is the theme of the look.
func (m *Model) th() Theme {
	if t, ok := themes[m.look.Theme]; ok {
		return t
	}
	return themes[DefaultLook.Theme]
}

// syntax is the syntax colors of the look: none for none.
func (m *Model) syntax() Syntax {
	switch m.look.Syntax {
	case "":
		return m.th().Syntax
	case "none":
		return nil
	}
	if t, ok := themes[m.look.Syntax]; ok {
		return t.Syntax
	}
	return m.th().Syntax
}

// spread puts right at the end of a row of w columns that starts with left.
func spread(left, right []seg, w int) []seg {
	gap := w - width(left) - width(right)
	if gap < 2 {
		return clip(append(left, append([]seg{{"  ", style{}}}, right...)...), w)
	}
	return append(append(left, seg{strings.Repeat(" ", gap), style{}}), right...)
}

func width(row []seg) int {
	n := 0
	for _, s := range row {
		n += cells(s.text)
	}
	return n
}

func (m *Model) heading(day string, n int, w int) []seg {
	count := fmt.Sprintf("%d command", n)
	if n != 1 {
		count += "s"
	}
	// The day and the count in the rule's color, so that the heading reads
	// as one line and stays behind the commands
	head := []seg{{"── ", fg(m.th().Rule)}, {day, style{fg: m.th().Rule, bold: true}}, {" ", style{}}}
	fill := max(1, w-width(head)-cells(count)-4)
	return append(head, seg{strings.Repeat("─", fill), fg(m.th().Rule)}, seg{" " + count + " ", fg(m.th().Rule)}, seg{"──", fg(m.th().Rule)})
}

// item is a row of the list: a candidate, by its index in matches, or the
// heading of a day and how many candidates are under it.
type item struct {
	index   int
	heading string
	count   int
	// more is -1 for the row that says how many are above, 1 below
	more int
	days int
}

// window is the rows of the list that are shown, the selected one among
// them, as many as fit.
func (m *Model) window() []item {
	if m.items == nil {
		m.makeItems()
	}
	items := m.items
	n := len(items)
	if n == 0 {
		return nil
	}
	sel := m.itemOf[min(m.sel, len(m.itemOf)-1)]
	// When the list does not fit, a row above says how many are above, and
	// a row below how many are below; those rows take from the list. The
	// selected row stays in view, with its heading when it comes first
	top := min(m.view, n-1)
	avail := m.rows
	// Below three rows they would leave too little of the list, or none
	moreRows := m.rows >= 3
	for range 4 {
		avail = m.rows
		if moreRows && n > m.rows {
			if top > 0 {
				avail--
			}
			if top+avail < n {
				avail--
			}
		}
		avail = max(1, avail)
		if sel < top {
			top = sel
			if top > 0 && items[top-1].heading != "" {
				top--
			}
		}
		if sel >= top+avail {
			top = sel - avail + 1
		}
		// No blank rows at the end while there is more above
		top = max(0, min(top, n-avail))
	}
	m.view = top
	shown := slices.Clone(items[top:min(n, top+avail)])
	if moreRows && top > 0 {
		shown = append([]item{{index: -1, more: -1, count: m.countIn(items[:top])}}, shown...)
	}
	if end := top + avail; moreRows && end < n {
		days := m.daysIn(items[end:])
		if items[end].index >= 0 && top+avail > 0 {
			// The day of the last row shown goes on below
			days++
		}
		shown = append(shown, item{index: -1, more: 1, count: m.countIn(items[end:]), days: days})
	}
	return shown
}

// countIn is how many candidates there are in items, headings aside.
func (m *Model) countIn(items []item) (n int) {
	for _, it := range items {
		if it.index >= 0 {
			n++
		}
	}
	return n
}

// daysIn is how many day headings there are in items.
func (m *Model) daysIn(items []item) (n int) {
	for _, it := range items {
		if it.heading != "" {
			n++
		}
	}
	return n
}

// more is the row that says how many candidates are above (up) or below the
// list, and over how many days below.
func (m *Model) more(up bool, count, days int) []seg {
	arrow, a := "↓", actPageDown
	if up {
		arrow, a = "↑", actPageUp
	}
	row := []seg{{"   ", style{}}, {arrow, fg(m.th().Arrow)}, {fmt.Sprintf(" %d more", count), fg(m.th().Desc)}}
	if days > 1 {
		row = append(row, seg{fmt.Sprintf(" over %d days", days), fg(m.th().Desc)})
	}
	// The key that pages there, in the mode the search is in; none when no
	// key is on it
	first := m.typingFirst()
	if m.vs.on && m.vs.mode != modeInsert {
		first = m.keys().normalFirst
	}
	if key, ok := first[a]; ok {
		if key == "pgdown" {
			key = "pgdn"
		}
		row = append(row, seg{"  " + helpName(key), fg(m.th().HelpKey)})
	}
	return row
}

// makeItems makes the rows of the list, the headings among them, once for
// the candidates rather than on each key: in global that is every command.
func (m *Model) makeItems() {
	m.items = make([]item, 0, len(m.matches))
	m.itemOf = make([]int, len(m.matches))
	if !m.look.DayHeadings || m.scope == history.Global && !m.globalDays {
		for i := range m.matches {
			m.itemOf[i] = len(m.items)
			m.items = append(m.items, item{index: i})
		}
		return
	}
	days := make([]string, len(m.matches))
	count := map[string]int{}
	for i, c := range m.matches {
		days[i] = m.day(c)
		count[days[i]]++
	}
	for i := range m.matches {
		if i == 0 || days[i] != days[i-1] {
			m.items = append(m.items, item{index: -1, heading: days[i], count: count[days[i]]})
		}
		m.itemOf[i] = len(m.items)
		m.items = append(m.items, item{index: i})
	}
}

// day is the heading a command goes under: the day it was last run here.
func (m *Model) day(c history.Command) string {
	if c.Last == 0 {
		if m.scope == history.Global {
			return "No date"
		}
		return "No record"
	}
	now := m.now()
	t := time.Unix(c.Last, 0).In(now.Location())
	y1, m1, d1 := now.Date()
	y2, m2, d2 := t.Date()
	days := int(time.Date(y1, m1, d1, 0, 0, 0, 0, time.UTC).Sub(time.Date(y2, m2, d2, 0, 0, 0, 0, time.UTC)).Hours() / 24)
	switch {
	case days <= 0:
		return "Today"
	case days == 1:
		return "Yesterday"
	case days < 7:
		return t.Weekday().String()
	case y1 == y2:
		return t.Format("Mon, Jan 2")
	}
	return t.Format("Jan 2, 2006")
}

func (m *Model) candidate(i, w int) []seg {
	c := m.matches[i]
	selected := i == m.sel
	bg := ""
	if selected && m.look.CursorRow {
		bg = m.th().CursorRow
	}
	on := func(st style) style {
		if st.bg == "" {
			st.bg = bg
		}
		return st
	}
	bar := " "
	if selected {
		bar = "▎"
	}
	lead := []seg{{bar, on(fg(m.th().Bar))}, {"  ", on(style{})}}
	var exit []seg
	if m.look.Failed && failed(c) {
		exit = []seg{{fmt.Sprintf("  exit %d", c.Status), on(fg(m.th().Failure))}}
	}
	// The right column takes what the command leaves: the place shrinks to
	// a third of the row and goes first when the command would get fewer
	// than minBody columns, then the time. On a failed row the command
	// needs room for exit N after it too, so that the place goes before
	// exit N does; a command shorter than minBody needs only its own width
	const minBody = 20
	need := minBody
	if exit != nil {
		need = min(cells(printable(c.Text)), minBody) + width(exit)
	}
	fits := func(right []seg) bool {
		return len(right) == 0 || w-width(lead)-width(right)-3 >= need
	}
	var right []seg
	if len(m.look.Columns) > 0 {
		switch {
		case c.Last != 0:
			var place, when []seg
			for _, col := range m.look.Columns {
				if len(right) > 0 {
					right = append(right, seg{"  ", on(style{})})
				}
				switch col {
				case "place":
					if m.scope == history.Dir || c.Where == "" {
						if len(right) > 0 {
							right = right[:len(right)-1]
						}
						continue
					}
					place = []seg{{shortPath(m.display(c.Where), min(26, w/3)), on(fg(m.th().Desc))}}
					right = append(right, place...)
				case "time":
					when = []seg{{fmt.Sprintf("%3s", ago(m.now().Unix()-c.Last)), on(fg(m.th().Desc))}}
					right = append(right, when...)
				}
			}
			if !fits(right) {
				right = when
			}
		case m.scope != history.Global:
			right = []seg{{"—", on(fg(m.th().Dim))}}
		}
		if !fits(right) {
			right = nil
		}
	}
	room := w - width(lead) - width(right) - 1
	if len(right) > 0 {
		room -= 2
	}
	dimmed := m.scope != history.Global && !c.InScope
	// exit N stays whole; the command takes what is left
	body := clip(m.command(c.Text, dimmed, on), max(1, room-width(exit)))
	row := append(append(lead, body...), exit...)
	row = append(row, seg{strings.Repeat(" ", max(1, w-width(row)-width(right)-1)), on(style{})})
	return append(append(row, right...), seg{" ", on(style{})})
}

// command is a command as a row shows it: in its syntax colors, or dimmed
// when zhist has no record of it, with the characters the query matches set
// off.
func (m *Model) command(text string, dimmed bool, on func(style) style) []seg {
	syntax := m.syntax()
	mark := marks([]rune(printable(text)), matchWords(string(m.query)))
	var out []seg
	i := 0
	for _, t := range tokens(printable(text)) {
		for _, r := range t.text {
			st := fg(m.th().Name)
			if c, ok := syntax[t.kind]; ok {
				st = fg(c)
			}
			if dimmed {
				st = fg(m.th().Desc)
			}
			if i < len(mark) && mark[i] {
				switch m.look.Match {
				case "color":
					st = m.th().MatchColor
				case "underline":
					st.underline = true
				default:
					st = m.th().MatchBg
				}
			}
			st = on(st)
			if n := len(out); n > 0 && out[n-1].st == st {
				out[n-1].text += string(r)
			} else {
				out = append(out, seg{string(r), st})
			}
			i++
		}
	}
	return out
}

func (m *Model) help(w int) []seg {
	keys := m.helpKeysFor()
	pos := "0/0"
	if len(m.matches) > 0 {
		pos = fmt.Sprintf("%d/%d", m.sel+1, len(m.matches))
	}
	right := []seg{{pos, fg(m.th().Desc)}}
	// Vim mode's mode, with indicator.place help, goes before the keys
	row := func(keys [][2]string) []seg {
		if ind := m.indicator("help"); ind != nil {
			return slices.Concat([]seg{{"  ", style{}}}, ind, m.helpKeys(keys))
		}
		return m.helpKeys(keys)
	}
	// On a narrow screen the keys go from the end, so that the position stays
	for len(keys) > 1 {
		if width(row(keys))+2+width(right) <= w {
			break
		}
		keys = keys[:len(keys)-1]
	}
	return spread(row(keys), right, w)
}

// scopeFlash is how long the three scopes show after the scope changed,
// before the title shows the name of the one in use alone again.
const scopeFlash = 2 * time.Second

// showScopes reports whether the title shows the three scopes: always with
// scopes: tabs, else for a moment after the scope changed.
func (m *Model) showScopes() bool {
	return m.look.Scopes == "tabs" || m.look.Scopes == "menu" && m.now().Before(m.flashUntil)
}

// modeName is vim mode's mode, as the indicator names it; none without
// vim mode, and in insert unless indicator.show_insert, where the keys are
// those of the default mode.
func (m *Model) modeName() string {
	if !m.vs.on {
		return ""
	}
	switch m.vs.mode {
	case modeNormal:
		return "NORMAL"
	case modeVisual:
		return "VISUAL"
	case modeVisualLine:
		return "VISUAL LINE"
	}
	if m.vimLook.ShowInsert {
		return "INSERT"
	}
	return ""
}

// modeColor is the color of vim mode's mode: the scope's with
// indicator.color fixed, else the mode's own.
func (m *Model) modeColor() string {
	t := m.th()
	if m.vimLook.Color == "fixed" {
		return t.Scope
	}
	switch m.vs.mode {
	case modeInsert:
		return t.ModeInsert
	case modeNormal:
		return t.ModeNormal
	}
	return t.ModeVisual
}

// indicator is vim mode's mode as it shows at place, in the style of
// indicator.style; none when it shows elsewhere, or not now.
func (m *Model) indicator(place string) []seg {
	name := m.modeName()
	if name == "" || m.vimLook.Place != place {
		return nil
	}
	st := style{fg: m.modeColor(), bold: true}
	switch m.vimLook.Style {
	case "badge":
		// On the mode's color, the text in the color the theme writes on
		// its accent
		return []seg{{" " + name + " ", style{fg: m.th().Visual.fg, bg: st.fg, bold: true}}}
	case "label":
		return []seg{{"vim: ", fg(m.th().Desc)}, {strings.ToLower(name), st}}
	case "statusline":
		return []seg{{"-- " + name + " --", st}}
	}
	return []seg{{name, st}}
}

// helpKeysFor is the keys the help shows, most needed first, for the mode.
func (m *Model) helpKeysFor() [][2]string {
	km := m.keys()
	var keys [][2]string
	// add puts an action's first key in the help, when it has one
	add := func(first map[action]string, a action, what string) {
		if k, ok := first[a]; ok {
			keys = append(keys, [2]string{helpName(k), what})
		}
	}
	// pair puts up and down as one entry: ↑/↓, or down first, as vim
	// writes j/k
	pair := func(first map[action]string, downFirst bool) {
		up, okUp := first[actUp]
		down, okDown := first[actDown]
		switch {
		case okUp && okDown && downFirst:
			keys = append(keys, [2]string{helpName(down) + "/" + helpName(up), "select"})
		case okUp && okDown:
			keys = append(keys, [2]string{helpName(up) + "/" + helpName(down), "select"})
		case okUp:
			keys = append(keys, [2]string{helpName(up), "up"})
		case okDown:
			keys = append(keys, [2]string{helpName(down), "down"})
		}
	}
	hide := func(first map[action]string) {
		if m.hide != nil {
			add(first, actHide, "hide")
		}
	}
	toNormal := func() {
		if k := km.toNormalFirst; k != "" {
			keys = append(keys, [2]string{helpName(k), "normal"})
		}
	}
	switch {
	case m.vs.on && m.vs.mode == modeNormal:
		pair(km.normalFirst, true)
		add(km.normalFirst, actAccept, "accept")
		keys = append(keys, [2]string{"i", "insert"})
		add(km.normalFirst, actScope, "scope")
		hide(km.normalFirst)
		add(km.normalFirst, actCancel, "cancel")
		return keys
	case m.vs.on && m.vs.mode != modeInsert:
		keys = [][2]string{{"d", "delete"}, {"c", "change"}, {"y", "yank"}}
		toNormal()
		return keys
	}
	first := m.typingFirst()
	pair(first, false)
	add(first, actAccept, "accept")
	add(first, actScope, "scope")
	hide(first)
	if m.vs.on {
		toNormal()
		return keys
	}
	add(first, actCancel, "cancel")
	return keys
}

// helpName is a key as the help writes it: ^x for ctrl+x, arrows for up
// and down.
func helpName(k string) string {
	switch {
	case k == "up":
		return "↑"
	case k == "down":
		return "↓"
	case strings.HasPrefix(k, "ctrl+"):
		return "^" + strings.TrimPrefix(k, "ctrl+")
	}
	return k
}

func (m *Model) helpKeys(keys [][2]string) []seg {
	left := []seg{{"  ", style{}}}
	for i, kv := range keys {
		if i > 0 {
			left = append(left, seg{" • ", fg(m.th().Sep)})
		}
		left = append(left, seg{kv[0], fg(m.th().HelpKey)}, seg{" " + kv[1], fg(m.th().HelpDesc)})
	}
	return left
}

// ago is how long ago, in a few columns: 5m, 3h, 12d, 2y.
func ago(seconds int64) string {
	switch {
	case seconds < 3600:
		return fmt.Sprintf("%dm", max(1, seconds/60))
	case seconds < 86400:
		return fmt.Sprintf("%dh", seconds/3600)
	case seconds < 365*86400:
		return fmt.Sprintf("%dd", seconds/86400)
	}
	return fmt.Sprintf("%dy", seconds/(365*86400))
}

// display is a directory as a user writes it: ~ for the home.
func (m *Model) display(dir string) string {
	if m.home != "" && (dir == m.home || strings.HasPrefix(dir, m.home+"/")) {
		return "~" + strings.TrimPrefix(dir, m.home)
	}
	return dir
}

// shortPath is p in w columns at most, its end kept: …/acme/rocket.
func shortPath(p string, w int) string {
	// As commands are: ZLE would draw a combining mark of a name in NFD,
	// as macOS makes, as <3099>, wider than counted
	p = printable(p)
	if cells(p) <= w {
		return p
	}
	parts := strings.Split(p, "/")
	tail := parts[len(parts)-1]
	for i := len(parts) - 2; i >= 0; i-- {
		t := parts[i] + "/" + tail
		if cells("…/"+t) > w {
			break
		}
		tail = t
	}
	if cells("…/"+tail) <= w {
		return "…/" + tail
	}
	r := []rune(tail)
	for len(r) > 0 && cells("…"+string(r)) > w {
		r = r[1:]
	}
	return "…" + string(r)
}

// matchWords are the words of the query as Match folds them.
func matchWords(query string) (words []string) {
	fold := !strings.ContainsFunc(query, unicode.IsUpper)
	for w := range strings.FieldsSeq(query) {
		if fold {
			w = strings.ToLower(w)
		}
		words = append(words, w)
	}
	return words
}

// marks tells which runes of line belong to a word.
func marks(line []rune, words []string) []bool {
	mark := make([]bool, len(line))
	if len(words) == 0 {
		return mark
	}
	fold := true
	for _, w := range words {
		if strings.ContainsFunc(w, unicode.IsUpper) {
			fold = false
		}
	}
	text := line
	if fold {
		// Lower case per rune, so that positions stay the same
		text = make([]rune, len(line))
		for i, r := range line {
			text[i] = unicode.ToLower(r)
		}
	}
	for _, w := range words {
		wr := []rune(w)
		for i := 0; i+len(wr) <= len(text); i++ {
			if string(text[i:i+len(wr)]) == w {
				for j := i; j < i+len(wr); j++ {
					mark[j] = true
				}
			}
		}
	}
	return mark
}

// printable is s on one row of a width ZLE and the terminal agree on. A
// newline shows as ⏎, a tab as a space, and another control character, or
// one that cannot be shown, as ?. It is composed first (NFC), so that a
// decomposed が from a macOS file name is one character, and then what
// ZLE would show as <3099> or <200d>, or count wider than the terminal
// draws, is left out: combining marks, format characters such as the zero
// width joiner, variation selectors and skin tone modifiers. The widget
// also turns what the system's zsh cannot print into ?. Spaces, the full
// width one among them, stay.
func printable(s string) string {
	return strings.Map(func(r rune) rune {
		switch {
		case r == '\n':
			return '⏎'
		case r == '\t':
			return ' '
		case unicode.In(r, unicode.Cf, unicode.Mn, unicode.Me), r >= 0x1f3fb && r <= 0x1f3ff:
			return -1
		case unicode.IsControl(r) || !unicode.IsPrint(r) && !unicode.Is(unicode.Zs, r):
			return '?'
		case r >= 0x1f000 && r <= 0x1faff && cells(string(r)) == 1:
			// An emoji drawn as text, one column, which zsh counts two
			return '?'
		}
		return r
	}, norm.NFC.String(s))
}

// cells is the columns of s as ZLE counts them: each character on its own,
// not as clusters a terminal may join.
func cells(s string) int {
	n := 0
	for _, r := range s {
		n += ansi.StringWidth(string(r))
	}
	return n
}

// clip cuts a row to width columns, ending it with … when cut.
func clip(row []seg, width int) []seg {
	total := 0
	for _, s := range row {
		total += cells(s.text)
	}
	if total <= width {
		return row
	}
	room := width - 1
	var out []seg
	for _, s := range row {
		var b strings.Builder
		for _, r := range s.text {
			w := cells(string(r))
			if w > room {
				return append(out, seg{b.String() + "…", s.st})
			}
			b.WriteRune(r)
			room -= w
		}
		out = append(out, s)
	}
	return out
}

// stopped is the exit status of a command stopped with ^Z: 128 and
// SIGTSTP, which is 20 on Linux and 18 on macOS. It is written out here
// rather than taken from syscall, which only the packages that need the
// system may import; a test checks it against syscall.
var stopped = func() int {
	if runtime.GOOS == "linux" {
		return 128 + 20
	}
	return 128 + 18
}()

// interrupted is the exit status of a command stopped with ^C: 128 and
// SIGINT, 2 on every system zhist is built for.
const interrupted = 128 + 2

// failed reports whether the last run of c in the scope failed: it exited
// with a status other than 0, and was not stopped with ^C or ^Z, which end
// a server or put an editor aside as often as not. A run whose status is
// not known did not fail.
func failed(c history.Command) bool {
	return c.HasStatus && c.Status != 0 && c.Status != interrupted && c.Status != stopped
}
