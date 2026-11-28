package search

import (
	"fmt"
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
	// Syntax names the colors of the commands: tokyonight, pastel or none
	Syntax string
	// Match is how the characters a query matches show: background, color
	// (orange and bold) or underline
	Match string
	// Meta is what the right column shows in dir and repo, and in global for
	// a command with a record: none, time, or place (the directory and the
	// time)
	Meta string
	// DayHeadings divides dir and repo into days, under a rule each
	DayHeadings bool
	// CursorRow paints the selected row's background, besides its bar
	CursorRow bool
	// Scopes shows only the name of the scope (name), or the three with the
	// one in use set off (tabs)
	Scopes string
}

// DefaultLook is the look without a config.
var DefaultLook = Look{Syntax: "tokyonight", Match: "background", Meta: "place", DayHeadings: true, CursorRow: true, Scopes: "name"}

// The colors, after gomi's list.
var (
	lkName      = "#E4E4E4" // a command, without syntax colors
	lkCursor    = "#AD58B4" // zhist in the title, and the bar of the selected row
	lkCursorRow = "#2E2E2E" // the background of the selected row
	lkHeading   = "#BBBBBB" // the day over the commands run on it
	lkDesc      = "#777777" // counts, times, places, commands with no record
	lkDim       = "#4D4D4D" // the scopes not in use, and — for no record
	lkPrompt    = "#7AA2F7" // the scope in use
	lkRule      = "#3C3C3C" // the rules of the headings
	lkHelpKey   = "#626262"
	lkHelpDesc  = "#4A4A4A"
	lkSep       = "#3C3C3C"
	lkFailure   = "#FF5F5F"
	// The characters a query matches
	lkMatchColor = style{fg: "#F39C12", bold: true}
	lkMatchBg    = style{fg: "#FFE7A8", bg: "#5A4A1A"}
)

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
		if it.heading != "" {
			rows = append(rows, heading(it.heading, it.count, w))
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
	left := []seg{{" ", style{}}, {"zhist", style{fg: lkCursor, bold: true}}, {fmt.Sprintf("  %d of %d", len(m.matches), len(m.all)), fg(lkDesc)}}
	if m.hidden > 0 {
		left = append(left, seg{fmt.Sprintf(" ⋅ %d hidden", m.hidden), fg(lkDesc)})
	}
	if m.failure != "" {
		left = append(left, seg{"  " + m.failure, fg(lkFailure)})
	}
	var right []seg
	switch m.scope {
	case history.Dir:
		right = append(right, seg{shortPath(m.display(m.place.Dir), 28) + "  ", fg(lkDesc)})
	case history.Repo:
		r := m.place.Repo
		if r == "" {
			r = "no repository"
		}
		right = append(right, seg{shortPath(r, 28) + "  ", fg(lkDesc)})
	}
	if m.look.Scopes == "tabs" {
		for i, s := range history.Scopes {
			if i > 0 {
				right = append(right, seg{"  ", style{}})
			}
			st := fg(lkDim)
			if s == m.scope {
				st = style{fg: lkPrompt, bold: true}
			}
			right = append(right, seg{s.String(), st})
		}
	} else {
		right = append(right, seg{"scope: ", fg(lkDesc)}, seg{m.scope.String(), style{fg: lkPrompt, bold: true}})
	}
	return spread(left, right, w)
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

func heading(day string, n int, w int) []seg {
	count := fmt.Sprintf("%d command", n)
	if n != 1 {
		count += "s"
	}
	head := []seg{{"── ", fg(lkRule)}, {day, style{fg: lkHeading, bold: true}}, {" ", style{}}}
	fill := max(1, w-width(head)-cells(count)-4)
	return append(head, seg{strings.Repeat("─", fill), fg(lkRule)}, seg{" " + count + " ", fg(lkDesc)}, seg{"──", fg(lkRule)})
}

// item is a row of the list: a candidate, by its index in matches, or the
// heading of a day and how many candidates are under it.
type item struct {
	index   int
	heading string
	count   int
}

// window is the rows of the list that are shown, the selected one among
// them, as many as fit.
func (m *Model) window() []item {
	if m.items == nil {
		m.makeItems()
	}
	items := m.items
	if len(items) == 0 {
		return nil
	}
	sel := m.itemOf[min(m.sel, len(m.itemOf)-1)]
	// Keep the selected row in view, with its heading when it comes first
	top := min(m.view, len(items)-1)
	if sel < top {
		top = sel
		if top > 0 && items[top-1].heading != "" {
			top--
		}
	}
	if sel >= top+m.rows {
		top = sel - m.rows + 1
	}
	m.view = max(0, top)
	return items[m.view:min(len(items), m.view+m.rows)]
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
		bg = lkCursorRow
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
	lead := []seg{{bar, on(fg(lkCursor))}, {"  ", on(style{})}}
	// The right column takes what the command leaves: the place shrinks to
	// a third of the row and goes first when the command would get fewer
	// than minBody columns, then the time
	const minBody = 20
	fits := func(right []seg) bool {
		return len(right) == 0 || w-width(lead)-width(right)-3 >= minBody
	}
	var right []seg
	if m.look.Meta != "none" {
		switch {
		case c.Last != 0:
			t := seg{fmt.Sprintf("%3s", ago(m.now().Unix()-c.Last)), on(fg(lkDesc))}
			if m.look.Meta == "place" && m.scope != history.Dir && c.Where != "" {
				p := shortPath(m.display(c.Where), min(26, w/3))
				right = []seg{{p, on(fg(lkDesc))}, {"  ", on(style{})}, t}
			}
			if right == nil || !fits(right) {
				right = []seg{t}
			}
		case m.scope != history.Global:
			right = []seg{{"—", on(fg(lkDim))}}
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
	body := clip(m.command(c.Text, dimmed, on), room)
	row := append(lead, body...)
	row = append(row, seg{strings.Repeat(" ", max(1, w-width(row)-width(right)-1)), on(style{})})
	return append(append(row, right...), seg{" ", on(style{})})
}

// command is a command as a row shows it: in its syntax colors, or dimmed
// when zhist has no record of it, with the characters the query matches set
// off.
func (m *Model) command(text string, dimmed bool, on func(style) style) []seg {
	syntax := syntaxes[m.look.Syntax]
	mark := marks([]rune(printable(text)), matchWords(string(m.query)))
	var out []seg
	i := 0
	for _, t := range tokens(printable(text)) {
		for _, r := range t.text {
			st := fg(lkName)
			if c, ok := syntax[t.kind]; ok {
				st = fg(c)
			}
			if dimmed {
				st = fg(lkDesc)
			}
			if i < len(mark) && mark[i] {
				switch m.look.Match {
				case "color":
					st = lkMatchColor
				case "underline":
					st.underline = true
				default:
					st = lkMatchBg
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
	keys := [][2]string{{"↑/↓", "select"}, {"enter", "accept"}, {"tab", "scope"}}
	if m.hide != nil {
		keys = append(keys, [2]string{"^d", "hide"})
	}
	keys = append(keys, [2]string{"esc", "cancel"})
	left := []seg{{"  ", style{}}}
	for i, kv := range keys {
		if i > 0 {
			left = append(left, seg{" • ", fg(lkSep)})
		}
		left = append(left, seg{kv[0], fg(lkHelpKey)}, seg{" " + kv[1], fg(lkHelpDesc)})
	}
	pos := "0/0"
	if len(m.matches) > 0 {
		pos = fmt.Sprintf("%d/%d", m.sel+1, len(m.matches))
	}
	return spread(left, []seg{{pos, fg(lkDesc)}}, w)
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
