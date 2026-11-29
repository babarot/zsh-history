package search

import (
	"fmt"
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"

	"github.com/babarot/zsh-history/internal/history"
)

// mouseModel is a model with the mouse on, whose command line is at screen
// row 10 after a prompt of 2 columns.
func mouseModel(t *testing.T, n int, look Look) *Model {
	t.Helper()
	var list []history.Command
	for i := range n {
		list = append(list, history.Command{Text: fmt.Sprintf("cmd %02d", i)})
	}
	m := New(Of(list), history.Global, "", 80, 12)
	m.SetLook(look)
	m.SetMouse(true)
	_ = m.WriteFrame(&strings.Builder{}, 0) // asks
	m.Update(CursorMsg{X: 2, Y: 10})
	return m
}

func click(m *Model, x, y int) { m.Update(tea.MouseClickMsg{X: x, Y: y, Button: tea.MouseLeft}) }

func TestMouseRows(t *testing.T) {
	m := mouseModel(t, 30, Look{Columns: []string{}})
	// Row 11 is the title, 12 the first candidate
	click(m, 5, 14)
	if m.sel != 2 {
		t.Fatalf("sel %d", m.sel)
	}
	// A click on the selected row accepts it, when let go
	click(m, 5, 14)
	if _, _, done := m.Done(); done {
		t.Fatal("accepted on the press")
	}
	m.Update(tea.MouseReleaseMsg{X: 5, Y: 14, Button: tea.MouseLeft})
	if r, ok, done := m.Done(); !done || !ok || r != "cmd 02" {
		t.Errorf("accept: %q %v %v", r, ok, done)
	}
}

func TestMouseWheelAndMore(t *testing.T) {
	m := mouseModel(t, 30, Look{Columns: []string{}})
	for range 3 {
		m.Update(tea.MouseWheelMsg{X: 5, Y: 13, Button: tea.MouseWheelDown})
	}
	m.Update(tea.MouseWheelMsg{X: 5, Y: 13, Button: tea.MouseWheelUp})
	if m.sel != 2 {
		t.Fatalf("wheel: sel %d", m.sel)
	}
	// 12 lines leave 8 rows for the list; the last says how many more
	rows := m.layout()
	if !strings.Contains(plain(rows[8]), "↓ ") {
		t.Fatalf("row 8 %q", plain(rows[8]))
	}
	click(m, 5, 11+8)
	if m.sel != 2+m.rows {
		t.Errorf("page down: sel %d", m.sel)
	}
}

func TestMouseTitle(t *testing.T) {
	m := mouseModel(t, 5, Look{Columns: []string{}, Scopes: "name"})
	// "scope: global" ends at column 78
	click(m, 75, 11)
	if m.scope != history.Dir {
		t.Errorf("name: scope %v", m.scope)
	}
	click(m, 10, 11) // not on it
	if m.scope != history.Dir {
		t.Errorf("off the scope: %v", m.scope)
	}
	// With flash a click shows the three first, then picks the one clicked
	fl := mouseModel(t, 5, Look{Columns: []string{}, Scopes: "flash"})
	click(fl, 75, 11)
	title := plain(fl.layout()[0])
	if fl.scope != history.Global || !strings.Contains(title, "│") {
		t.Fatalf("flash: scope %v title %q", fl.scope, title)
	}
	click(fl, len([]rune(title[:strings.Index(title, "repo")]))+1, 11)
	if fl.scope != history.Repo {
		t.Errorf("flash pick: scope %v", fl.scope)
	}
	tabs := mouseModel(t, 5, Look{Columns: []string{}, Scopes: "tabs"})
	title = plain(tabs.layout()[0])
	click(tabs, len([]rune(title[:strings.Index(title, "repo")]))+1, 11)
	if tabs.scope != history.Repo {
		t.Errorf("tabs: scope %v in %q", tabs.scope, title)
	}
}

func TestMouseOffOrUnknown(t *testing.T) {
	m := mouseModel(t, 5, Look{})
	m.SetMouse(false)
	click(m, 5, 13)
	m.Update(tea.MouseWheelMsg{Button: tea.MouseWheelDown})
	if m.sel != 0 {
		t.Errorf("mouse off: sel %d", m.sel)
	}
	// Before the terminal said where the cursor is, a click does nothing,
	// but the wheel, which needs no place, does
	n := New(Of(commands), history.Global, "", 80, 30)
	n.SetMouse(true)
	click(n, 5, 2)
	n.Update(tea.MouseWheelMsg{Button: tea.MouseWheelDown})
	if n.sel != 1 {
		t.Errorf("unknown place: sel %d", n.sel)
	}
}

func TestMouseAnchor(t *testing.T) {
	m := mouseModel(t, 5, Look{})
	m.Update(tea.KeyPressMsg{Code: 'x', Text: "x"})
	if m.titleRow() != 11 {
		t.Errorf("title row %d", m.titleRow())
	}
	// A query that wraps pushes the rows down
	m.Update(tea.PasteMsg{Content: strings.Repeat("y", 80)})
	if m.titleRow() != 12 {
		t.Errorf("wrapped: title row %d", m.titleRow())
	}
	// Learned where the query had wrapped before the cursor
	w := New(Of(commands), history.Global, strings.Repeat("z", 100), 80, 30)
	w.SetMouse(true)
	_ = w.WriteFrame(&strings.Builder{}, 0) // asks
	w.Update(CursorMsg{X: 22, Y: 20})       // 2 + 100 = 102: row 1, column 22
	if w.anchor.row != 19 || w.anchor.col0 != 2 {
		t.Errorf("anchor %+v", w.anchor)
	}
}

func TestMouseFrames(t *testing.T) {
	m := New(Of(commands), history.Global, "", 80, 30)
	m.SetMouse(true)
	var b strings.Builder
	_ = m.WriteFrame(&b, 0)
	if !strings.Contains(b.String(), "\nm\n") || !strings.Contains(b.String(), "\na\n") {
		t.Fatalf("first frame %q", b.String())
	}
	m.Update(CursorMsg{X: 2, Y: 5})
	if !m.anchor.known {
		t.Fatal("answer not taken")
	}
	b.Reset()
	_ = m.WriteFrame(&b, 1)
	if !strings.Contains(b.String(), "\nm\n") || strings.Contains(b.String(), "\na\n") {
		t.Errorf("second frame asks again: %q", b.String())
	}
	// A resize asks again
	m.Update(SizeMsg{Columns: 60, Lines: 20})
	b.Reset()
	_ = m.WriteFrame(&b, 2)
	if !strings.Contains(b.String(), "\na\n") {
		t.Errorf("after resize: %q", b.String())
	}
	// Without the mouse, neither
	n := New(Of(commands), history.Global, "", 80, 30)
	b.Reset()
	_ = n.WriteFrame(&b, 0)
	if strings.Contains(b.String(), "\nm\n") || strings.Contains(b.String(), "\na\n") {
		t.Errorf("no mouse: %q", b.String())
	}
}

func TestDecodeMouse(t *testing.T) {
	var got []string
	readMessages(strings.NewReader(fmt.Sprintf("1 %x\n2 %x\n3 %x\n", "\x1b[<0;6;13M", "\x1b[<65;6;13M", "\x1b[11;3R")), func(m tea.Msg) {
		switch m := m.(type) {
		case tea.MouseClickMsg:
			got = append(got, fmt.Sprintf("click %d,%d", m.X, m.Y))
		case tea.MouseWheelMsg:
			got = append(got, fmt.Sprintf("wheel %v", m.Button == tea.MouseWheelDown))
		case CursorMsg:
			got = append(got, fmt.Sprintf("cursor %d,%d", m.X, m.Y))
		}
	})
	if strings.Join(got, "|") != "click 5,12|wheel true|cursor 2,10" {
		t.Errorf("%q", got)
	}
}

func TestMouseAnswerIsAboutTheAsk(t *testing.T) {
	m := New(Of(commands), history.Global, "", 80, 30)
	m.SetMouse(true)
	var b strings.Builder
	_ = m.WriteFrame(&b, 0) // asks with an empty query
	// 81 characters typed before the answer: the line wrapped meanwhile
	m.Update(tea.PasteMsg{Content: strings.Repeat("y", 81)})
	m.Update(CursorMsg{X: 2, Y: 10})
	if m.anchor.row != 10 || m.anchor.col0 != 2 {
		t.Fatalf("anchor %+v", m.anchor)
	}
	if m.titleRow() != 12 {
		t.Errorf("title row %d", m.titleRow())
	}
	// The next frame asks again, since the screen may have scrolled
	b.Reset()
	_ = m.WriteFrame(&b, 1)
	if !strings.Contains(b.String(), "\na\n") {
		t.Errorf("no ask: %q", b.String())
	}
}

func TestCursorOnlyWhenDue(t *testing.T) {
	m := New(Of(commands), history.Global, "", 80, 30)
	m.SetMouse(true)
	// Not asked yet: a key that reads like an answer is dropped
	m.Update(CursorMsg{X: 4, Y: 0})
	if m.anchor.known {
		t.Fatal("taken without asking")
	}
	_ = m.WriteFrame(&strings.Builder{}, 0)
	m.Update(CursorMsg{X: 2, Y: 7})
	m.Update(CursorMsg{X: 4, Y: 0}) // a second one, not due
	if m.anchor.row != 7 {
		t.Errorf("anchor %+v", m.anchor)
	}
}

func TestAnswerOnFirstRow(t *testing.T) {
	// On row 1 the answer reads as a modified F3 too; it is the answer
	var got []tea.Msg
	readMessages(strings.NewReader(fmt.Sprintf("1 %x\n", "\x1b[1;3R")), func(m tea.Msg) { got = append(got, m) })
	if len(got) != 2 || got[0] != (CursorMsg{X: 2, Y: 0}) {
		t.Errorf("%v", got)
	}
}

func TestTwoAsksInFlight(t *testing.T) {
	m := New(Of(commands), history.Global, "", 80, 30)
	m.SetMouse(true)
	_ = m.WriteFrame(&strings.Builder{}, 0) // ask 1
	m.Update(SizeMsg{Columns: 60, Lines: 30})
	_ = m.WriteFrame(&strings.Builder{}, 1) // ask 2, before answer 1
	m.Update(CursorMsg{X: 2, Y: 20})        // answer 1, stale
	m.Update(CursorMsg{X: 2, Y: 15})        // answer 2
	if m.anchor.row != 15 {
		t.Errorf("anchor %+v", m.anchor)
	}
	m.Update(CursorMsg{X: 2, Y: 3}) // none due
	if m.anchor.row != 15 {
		t.Errorf("taken when none due: %+v", m.anchor)
	}
}
