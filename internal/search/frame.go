package search

import (
	"bufio"
	"fmt"
	"io"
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
