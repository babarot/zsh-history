package search

import (
	"strings"

	tea "charm.land/bubbletea/v2"

	"github.com/babarot/zsh-history/internal/history"
)

// The mouse, as gomi takes it, and a click to accept: a click selects a
// row, a click on the selected row accepts it when the button is let go
// (so that its release, which the terminal sends after, is not left for
// ZLE as text), the wheel moves the
// selection, a click on the scope in the title changes it, and a click on
// a row that says how many more pages there.
//
// Where the rows are on the screen is learned from the terminal: zhist asks
// the widget, in a frame, to ask the terminal where the cursor is (CPR,
// which every terminal answers; DECXCPR, whose answer never reads as a key,
// tmux and libghostty do not) once the frame is drawn, when ZLE has put the
// cursor back on the command line.
// Asked after drawing, the answer holds after the screen scrolled to fit
// the rows. It is asked again when what it rests on changes: the size, and
// how many lines the command line takes.

// CursorMsg is where the terminal says the cursor is, from 0.
type CursorMsg struct{ X, Y int }

// anchor is where the command line starts on the screen, and how many lines
// after its first it took when that was learned.
type anchor struct {
	known bool
	row   int // the screen row of the command line's first line
	col0  int // the column the query starts at: the prompt's width
	lines int
}

// asked is the command line of a frame that asked where the cursor is.
type asked struct {
	query []rune
	pos   int
}

// SetMouse turns the mouse on or off for the search.
func (m *Model) SetMouse(on bool) {
	m.mouse = on
	m.ask = on
}

// lines is how many lines after its first the command line takes now.
func (m *Model) lines() int { return m.linesOf(m.query) }

// linesOf is how many lines after its first the command line takes with
// query.
func (m *Model) linesOf(query []rune) int {
	w := max(1, m.width)
	return (m.anchor.col0 + cells(string(query))) / w
}

// titleRow is the screen row of the title, the first row under the
// command line.
func (m *Model) titleRow() int { return m.anchor.row + m.lines() + 1 }

// cursorAt learns where the command line is from where the cursor is. The
// answer is about the frame that asked, a, whose query and cursor it is
// read with: keys typed meanwhile may have changed them. Answers come in
// the order of the asks, so the last one taken is the latest. When they made the
// command line take more or fewer lines, the next frame asks again.
func (m *Model) cursorAt(x, y int, a asked) {
	w := max(1, m.width)
	query, pos := a.query, min(a.pos, len(a.query))
	before := cells(string(query[:pos]))
	// The query may have wrapped before the cursor; the prompt is narrower
	// than the terminal, so its width is what is left
	col0 := ((x-before)%w + w) % w
	m.anchor = anchor{known: true, row: y - (col0+before)/w, col0: col0}
	m.anchor.lines = m.linesOf(query)
}

// mouseEvent handles a click or a turn of the wheel.
func (m *Model) mouseEvent(msg tea.Msg) {
	if !m.mouse {
		return
	}
	m.match()
	pressed := m.pressed
	m.pressed = -1
	switch msg := msg.(type) {
	case tea.MouseReleaseMsg:
		if pressed >= 0 && pressed == m.sel {
			m.do(actAccept)
		}
	case tea.MouseWheelMsg:
		switch msg.Button {
		case tea.MouseWheelUp:
			m.do(actUp)
		case tea.MouseWheelDown:
			m.do(actDown)
		}
	case tea.MouseClickMsg:
		if msg.Button != tea.MouseLeft || !m.anchor.known {
			return
		}
		r := msg.Y - m.titleRow()
		switch {
		case r == 0:
			m.clickTitle(msg.X)
		case r >= 1 && r <= m.rows:
			items := m.window()
			if r-1 >= len(items) {
				return
			}
			switch it := items[r-1]; {
			case it.more < 0:
				m.do(actPageUp)
			case it.more > 0:
				m.do(actPageDown)
			case it.heading != "":
			case it.index == m.sel:
				m.pressed = it.index
			default:
				m.sel = it.index
			}
		}
	}
}

// clickTitle changes the scope when column x of the title is on it: to the
// next one, or with the three shown, to the one clicked.
func (m *Model) clickTitle(x int) {
	w := max(1, m.width) - 2
	// The mode before the scope, when it shows there, is not the scope
	right := m.titleRightIn(w)[len(m.titlePrefix()):]
	start := w - width(right)
	if x < start || x >= w || width(m.titleLeft())+2 > start {
		return // cut off, or not on it
	}
	if !m.showScopes() {
		// As the key: with menu the three show first; with name, the next
		m.scopeKey()
		return
	}
	at := start
	for _, s := range right {
		n := cells(s.text)
		if x >= at && x < at+n {
			for _, sc := range history.Scopes {
				if strings.TrimSpace(s.text) == sc.String() && sc != m.scope {
					m.setScope(sc)
					if m.look.Scopes == "menu" {
						m.flashScopes()
					}
				}
			}
			return
		}
		at += n
	}
}
