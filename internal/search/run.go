package search

import (
	"bufio"
	"bytes"
	"encoding/hex"
	"image/color"
	"io"
	"strconv"
	"strings"

	tea "charm.land/bubbletea/v2"
	uv "github.com/charmbracelet/ultraviolet"
)

// A message from the widget is one line, "<n> <hex>": its number, counting
// from 1, and the bytes of the keys it read, in hex; or "<n> size <columns>
// <lines>" when the terminal changed size, or "<n> tick" when the time a
// frame asked to be told of passed without a key. Each gets one frame, "s <n>" to
// "e", written once Update has seen all its keys.

// seqMsg comes after the keys of message n.
type seqMsg int

// TickMsg is time passing, from the widget: a frame asked for one with t,
// and no key came by then.
type TickMsg struct{}

// SizeMsg is the size of the terminal, from the widget. Not
// tea.WindowSizeMsg, which bubbletea sends of its own, without a terminal.
type SizeMsg struct{ Columns, Lines int }

// BackgroundMsg is the terminal's background, from the widget, which asked
// it as the first frame asked; Color is nil when the terminal did not say.
type BackgroundMsg struct{ Color color.Color }

// backgroundMsg reads the widget's bg message: the terminal's answer to
// OSC 11, hex as keys are, or nothing.
func backgroundMsg(answer string) BackgroundMsg {
	b, err := hex.DecodeString(strings.TrimSpace(answer))
	if err != nil || len(b) == 0 {
		return BackgroundMsg{}
	}
	var dec uv.EventDecoder
	if _, ev := dec.Decode(b); ev != nil {
		if bg, ok := ev.(uv.BackgroundColorEvent); ok && bg.Color != nil {
			return BackgroundMsg{Color: bg.Color}
		}
	}
	return BackgroundMsg{}
}

// endMsg is the end of the widget's messages.
type endMsg struct{}

// program runs the model in bubbletea, which neither reads a terminal nor
// draws: the keys come through Send, the frames go to out.
type program struct {
	m   *Model
	out io.Writer
	err error
	// ended is set once the last frame is written: a message that comes
	// before tea.Quit takes effect gets no frame of its own
	ended bool
}

func (p *program) Init() tea.Cmd { return nil }

func (p *program) View() tea.View { return tea.NewView("") }

func (p *program) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	switch msg := msg.(type) {
	case seqMsg:
		if p.ended {
			return p, nil
		}
		// What the frame shows changes only here and in m.Update, never in a
		// Cmd, whose result could come after this message
		if err := p.m.WriteFrame(p.out, int(msg)); err != nil {
			p.err = err
			p.ended = true
			return p, tea.Quit
		}
		if _, _, done := p.m.Done(); done {
			p.ended = true
			return p, tea.Quit
		}
	case endMsg:
		return p, tea.Quit
	default:
		p.m.Update(msg)
	}
	return p, nil
}

// Run writes the first frame, numbered 0, and then a frame for each message
// in, until the search ends or in does.
func Run(in io.Reader, out io.Writer, m *Model) error {
	if err := m.WriteFrame(out, 0); err != nil {
		return err
	}
	if _, _, done := m.Done(); done {
		return nil
	}
	p := &program{m: m, out: out}
	tp := tea.NewProgram(p,
		tea.WithInput(nil),
		tea.WithOutput(io.Discard),
		tea.WithoutRenderer(),
		tea.WithoutSignalHandler(),
	)
	go func() {
		readMessages(in, tp.Send)
		tp.Send(endMsg{})
	}()
	if _, err := tp.Run(); err != nil {
		return err
	}
	return p.err
}

// readMessages sends the keys of each message, as bubbletea would from a
// terminal, and then its number. A line that is not a message is skipped.
func readMessages(in io.Reader, send func(tea.Msg)) {
	sc := bufio.NewScanner(in)
	sc.Buffer(make([]byte, 64*1024), 16*1024*1024)
	var dec uv.EventDecoder
	// The start of an escape sequence a message ended in, which the widget
	// sent before its rest came, goes before the next message
	var pending []byte
	// Within a paste, a lone ESC at the end may be the start of its end,
	// \e[201~, whose rest the next message brings
	inPaste := false
	for sc.Scan() {
		num, data, _ := strings.Cut(sc.Text(), " ")
		n, err := strconv.Atoi(num)
		if err != nil {
			continue
		}
		if data == "tick" {
			send(TickMsg{})
			send(seqMsg(n))
			continue
		}
		if answer, ok := strings.CutPrefix(data, "bg"); ok {
			send(backgroundMsg(answer))
			send(seqMsg(n))
			continue
		}
		if size, ok := strings.CutPrefix(data, "size "); ok {
			if c, l, ok := strings.Cut(size, " "); ok {
				columns, err1 := strconv.Atoi(c)
				lines, err2 := strconv.Atoi(l)
				if err1 == nil && err2 == nil {
					send(SizeMsg{Columns: columns, Lines: lines})
				}
			}
			send(seqMsg(n))
			continue
		}
		b, err := hex.DecodeString(data)
		if err != nil {
			// Still a frame, so that the widget does not wait for one
			send(seqMsg(n))
			continue
		}
		buf := append(pending, b...)
		pending = nil
		if i := unfinished(buf); i >= 0 {
			buf, pending = buf[:i], append([]byte(nil), buf[i:]...)
		}
		for len(buf) > 0 {
			if inPaste && len(buf) == 1 && buf[0] == 0x1b {
				pending = append(buf[:0:0], buf...)
				break
			}
			k, ev := dec.Decode(buf)
			if k <= 0 {
				break
			}
			switch ev.(type) {
			case uv.PasteStartEvent:
				inPaste = true
			case uv.PasteEndEvent:
				inPaste = false
			}
			if msg := translate(ev); msg != nil {
				send(msg)
			}
			buf = buf[k:]
		}
		send(seqMsg(n))
	}
}

// unfinished is where an escape sequence that buf ends in starts, when it
// is a CSI or SS3 without its final byte, or -1. A lone ESC is the escape
// key, finished; within a paste, where no key is, the loop that decodes
// keeps it.
func unfinished(buf []byte) int {
	i := bytes.LastIndexByte(buf, 0x1b)
	if i < 0 || i == len(buf)-1 {
		return -1
	}
	switch rest := buf[i+1:]; rest[0] {
	case 'O':
		if len(rest) == 1 {
			return i
		}
	case '[':
		// Parameters and intermediates are 0x20 to 0x3f; a final byte ends it
		for _, c := range rest[1:] {
			if c < 0x20 || c > 0x3f {
				return -1
			}
		}
		return i
	}
	return -1
}

// translate is the message bubbletea gives for an input event, for the ones
// the search takes.
func translate(ev uv.Event) tea.Msg {
	switch ev := ev.(type) {
	case uv.KeyPressEvent:
		return tea.KeyPressMsg(ev)
	case uv.PasteEvent:
		return tea.PasteMsg(ev)
	case uv.PasteStartEvent:
		return tea.PasteStartMsg(ev)
	case uv.PasteEndEvent:
		return tea.PasteEndMsg(ev)
	case uv.MouseClickEvent:
		return tea.MouseClickMsg(ev)
	case uv.MouseWheelEvent:
		return tea.MouseWheelMsg(ev)
	case uv.MouseReleaseEvent:
		return tea.MouseReleaseMsg(ev)
	case uv.CursorPositionEvent:
		return CursorMsg{X: ev.X, Y: ev.Y}
	case uv.MultiEvent:
		// On the first row, an answer about the cursor reads the same as a
		// modified F3, and comes as both; the search has no use for F3
		for _, e := range ev {
			if c, ok := e.(uv.CursorPositionEvent); ok {
				return CursorMsg{X: c.X, Y: c.Y}
			}
		}
	}
	return nil
}
