package search

import (
	"bufio"
	"fmt"
	"io"
	"slices"
	"strings"

	"github.com/babarot/zsh-history/internal/records"
)

// WriteFrame writes what ZLE should show after message n: one record a
// line, tab-separated, from "s <n>" to "e". Values are escaped as in the
// records, so that a query or result with a tab or newline stays on one line.
//
//	s <n>                    the message this answers
//	q <query>                BUFFER
//	c <n>                    CURSOR, in characters
//	p <row>                  a row of POSTDISPLAY, after a newline
//	h <start> <end> <style>  a region_highlight entry, from the start of
//	                         BUFFER, in characters
//	m                        the mouse is on: the widget turns it on in
//	                         the terminal, and off when the search ends
//	a                        once drawn, ask the terminal where the cursor
//	                         is, and send the answer as keys
//	t <ms>                   if no key comes within ms, send a tick: what
//	                         the frame shows changes with time then
//	k <n>                    the cursor's shape for vim mode's mode, as
//	                         DECSCUSR's parameter: 2 block, 4 underline,
//	                         6 bar; without it the terminal's own
//	r <command>              accepted: the last frame
//	x                        canceled: the last frame
func (m *Model) WriteFrame(w io.Writer, n int) error {
	m.match()
	b := bufio.NewWriter(w)
	fmt.Fprintf(b, "s\t%d\n", n)
	switch {
	case m.done && m.accepted:
		fmt.Fprintf(b, "r\t%s\n", records.Escape(m.result))
	case m.done:
		fmt.Fprint(b, "x\n")
	default:
		m.writeScreen(b)
	}
	fmt.Fprint(b, "e\n")
	return b.Flush()
}

func (m *Model) writeScreen(b *bufio.Writer) {
	fmt.Fprintf(b, "q\t%s\nc\t%d\n", records.Escape(string(m.query)), m.pos)
	// A pair of themes: the widget asks the terminal its background before
	// it draws this frame or reads a key (ADR-005)
	if m.look.Light != "" && m.canAskBg && m.bg == bgNone {
		fmt.Fprint(b, "b\n")
		m.bg = bgAsked
	}
	if n := m.cursorShape(); n != 0 {
		fmt.Fprintf(b, "k\t%d\n", n)
	}
	if left := m.flashUntil.Sub(m.now()); left > 0 && m.look.Scopes == "menu" {
		fmt.Fprintf(b, "t\t%d\n", left.Milliseconds()+1)
	}
	if m.mouse {
		fmt.Fprint(b, "m\n")
		// The command line took more or fewer lines: the screen may have
		// scrolled, so where it is is asked again
		if m.anchor.known && m.lines() != m.anchor.lines {
			m.ask, m.anchor.lines = true, m.lines()
		}
		if m.ask {
			fmt.Fprint(b, "a\n")
			m.ask = false
			m.asked = append(m.asked, asked{query: slices.Clone(m.query), pos: m.pos})
		}
	}
	// What visual selects, on BUFFER
	if m.vs.on && (m.vs.mode == modeVisual || m.vs.mode == modeVisualLine) {
		if s, e := m.selection(); s < e {
			fmt.Fprintf(b, "h\t%d\t%d\t%s\n", s, e, m.th().Visual.zle())
		}
	}
	// POSTDISPLAY follows BUFFER, and each row a newline
	pos := len(m.query)
	for _, row := range m.layout() {
		pos++
		var text strings.Builder
		for _, s := range row {
			n := len([]rune(s.text))
			if st := s.st.zle(); st != "" && n > 0 {
				fmt.Fprintf(b, "h\t%d\t%d\t%s\n", pos, pos+n, st)
			}
			text.WriteString(s.text)
			pos += n
		}
		fmt.Fprintf(b, "p\t%s\n", records.Escape(text.String()))
	}
}

// cursorShape is the cursor's shape for vim mode's mode, as DECSCUSR's
// parameter, steady rather than blinking; 0 for the terminal's own, without
// vim mode or with keep.
func (m *Model) cursorShape() int {
	if !m.vs.on {
		return 0
	}
	shape := m.vimLook.NormalCursor
	if m.vs.mode == modeInsert {
		shape = m.vimLook.InsertCursor
	}
	switch shape {
	case "block":
		return 2
	case "underline":
		return 4
	case "bar":
		return 6
	}
	return 0
}
