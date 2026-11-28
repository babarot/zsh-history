package search

import (
	"fmt"
	"strings"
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

// The look of the bubbles list: a title badge, a bar on the selected row,
// underlined matches and a help line.
var (
	lkBadge   = style{fg: "#FFFDF5", bg: "#7D56F4", bold: true}
	lkCount   = style{fg: "#777777"}
	lkBar     = style{fg: "#EE6FF8"}
	lkSel     = style{fg: "#EE6FF8"}
	lkItem    = style{fg: "#DDDDDD"}
	lkMatch   = style{fg: "#FF5F87", underline: true}
	lkSelHit  = style{fg: "#FF5F87", underline: true, bold: true}
	lkUnknown = style{fg: "#8A8A8A"}
	lkHelpKey = style{fg: "#909090"}
	lkHelpDsc = style{fg: "#5C5C5C"}
	lkFailure = style{fg: "#FF5F5F"}
)

// seg is a piece of a row in one style.
type seg struct {
	text string
	st   style
}

// layout is the rows under the command line.
func (m *Model) layout() [][]seg {
	var rows [][]seg
	count := fmt.Sprintf("  %d/%d", min(m.sel+1, len(m.matches)), len(m.matches))
	if m.hidden > 0 {
		count += fmt.Sprintf(" · %d hidden", m.hidden)
	}
	title := []seg{
		{" ", style{}},
		{" History ", lkBadge},
		{count + " · " + m.scope.String(), lkCount},
	}
	if m.failure != "" {
		title = append(title, seg{"  " + m.failure, lkFailure})
	}
	rows = append(rows, title)
	words := matchWords(string(m.query))
	for i := m.top; i < min(len(m.matches), m.top+m.rows); i++ {
		c := m.matches[i]
		base, hit := lkItem, lkMatch
		// In dir and repo, a command zhist has no record of comes after
		// those run there, and looks so
		if m.scope != history.Global && !c.InScope {
			base = lkUnknown
		}
		row := []seg{{"   ", style{}}}
		if i == m.sel {
			row[0] = seg{" │ ", lkBar}
			base, hit = lkSel, lkSelHit
		}
		line := []rune(printable(c.Text))
		mark := marks(line, words)
		for a := 0; a < len(line); {
			b := a
			for b < len(line) && mark[b] == mark[a] {
				b++
			}
			st := base
			if mark[a] {
				st = hit
			}
			row = append(row, seg{string(line[a:b]), st})
			a = b
		}
		rows = append(rows, row)
	}
	help := []seg{{" ", style{}}}
	keys := [][2]string{{"↑/↓", "navigate"}, {"enter", "accept"}, {"tab", "scope"}}
	if m.hide != nil {
		keys = append(keys, [2]string{"ctrl+d", "hide"})
	}
	keys = append(keys, [2]string{"esc", "cancel"})
	for i, kv := range keys {
		if i > 0 {
			help = append(help, seg{" • ", lkHelpDsc})
		}
		help = append(help, seg{kv[0], lkHelpKey}, seg{" " + kv[1], lkHelpDsc})
	}
	rows = append(rows, help)
	width := m.width
	if width <= 0 {
		width = 80
	}
	for i := range rows {
		// Two columns short, so that ZLE never wraps a row: │ and … are
		// ambiguous, two columns wide in some terminals
		rows[i] = clip(rows[i], width-2)
	}
	return rows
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
