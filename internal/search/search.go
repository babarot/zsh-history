// Package search is the state of the history search the zsh widget shows:
// the query, the candidates it matches and the one selected. It draws
// nothing; after each message from the widget it writes a frame, which
// tells ZLE what to show.
package search

import (
	"image/color"
	"os"
	"slices"
	"strings"
	"time"
	"unicode"

	tea "charm.land/bubbletea/v2"

	"github.com/babarot/zsh-history/internal/history"
)

// maxRows is the most candidates shown at once.
const maxRows = 20

// Model is the search. Update changes it in place, so that the frame for a
// message shows every key the message held.
type Model struct {
	// in gives the candidates of a scope
	in func(history.Scope) []history.Command
	// hide hides a command for good, and hidden is how many are
	hide   func(history.Command) error
	hidden int
	// total is how many of all the title counts, and unrecorded how many
	// commands with no record ui.unrecorded hide leaves out
	total      int
	unrecorded int
	failure    string
	// notice is about the config, shown for the whole search, unlike
	// failure, which the next key clears
	notice string
	// flashUntil is when the three scopes, shown as the scope changed,
	// give way to the name of the one in use
	flashUntil time.Time
	// vs is vim mode's state, km the keys; nil for the defaults
	vs vimState
	km *keymap
	// mouse is whether the mouse is on; ask makes the next frame ask where
	// the cursor is, and anchor is where the command line was found
	mouse  bool
	ask    bool
	anchor anchor
	// asked are the asks whose answers are due, oldest first, each with the
	// query and cursor of the frame that asked, which its answer is about.
	// An answer that comes with none due is a key that reads the same, and
	// dropped
	asked []asked
	// canAskBg is whether the widget can ask the terminal its background,
	// and bg where that stands, for a look with a pair of themes
	canAskBg bool
	bg       bgState
	// pressed is the candidate a press on the selected row was on, which
	// its release accepts; -1 for none
	pressed int
	// look is how it looks, place where the shell is, home the user's home
	// for writing ~, now the time to say ages by
	look  Look
	place history.Where
	// vimLook is how vim mode shows
	vimLook VimLook
	home    string
	now     func() time.Time
	// globalDays divides global into days too, when $HISTFILE has times
	globalDays bool
	// items are the rows of the list for the matches, headings included,
	// and itemOf the row of each match; nil until drawn
	items  []item
	itemOf []int
	// view is the first row of the list shown, its headings counted
	view    int
	all     []history.Command
	scope   history.Scope
	query   []rune
	pos     int
	matches []history.Command
	sel     int
	width   int
	rows    int
	pasting bool
	// stale is set when the query changed since the candidates were
	// matched: a paste is a key per character, and matching once per
	// message instead of per key keeps a long paste in a large history fast
	stale bool

	done   bool
	result string
	// accepted is false for a canceled search
	accepted bool
}

// New is a search starting in scope with query, for a terminal of the given
// size. in gives the candidates of each scope, newest first, as
// history.History.In does; ctrl+r goes through the scopes.
func New(in func(history.Scope) []history.Command, scope history.Scope, query string, columns, lines int) *Model {
	m := &Model{in: in, scope: scope, all: in(scope), query: []rune(query), width: columns, look: DefaultLook, vimLook: DefaultVimLook, now: time.Now, pressed: -1}
	m.home, _ = os.UserHomeDir()
	m.pos = len(m.query)
	m.stale = true
	m.resize(columns, lines)
	m.match()
	return m
}

// resize fits the list to a terminal of columns and lines.
func (m *Model) resize(columns, lines int) {
	m.width = columns
	// The prompt line, the title and the help take three rows, and one is
	// left for a prompt of two lines
	m.rows = maxRows
	if lines > 0 {
		m.rows = min(maxRows, max(1, lines-4))
	}
}

// SetLook sets how the search looks. A value it does not know keeps the
// default; the bools are taken as they are. LookFrom makes a Look from the
// config, and says what it does not know.
func (m *Model) SetLook(l Look) {
	d := DefaultLook
	if _, ok := themes[l.Syntax]; ok || l.Syntax == "none" {
		d.Syntax = l.Syntax
	}
	if slices.Contains(matches, l.Match) {
		d.Match = l.Match
	}
	if l.Columns != nil {
		d.Columns = nil
		for _, c := range l.Columns {
			if slices.Contains(columns, c) && !slices.Contains(d.Columns, c) {
				d.Columns = append(d.Columns, c)
			}
		}
		if d.Columns == nil {
			d.Columns = []string{}
		}
	}
	if slices.Contains(scopeStyles, l.Scopes) {
		d.Scopes = l.Scopes
	}
	if slices.Contains(unrecorded, l.Unrecorded) {
		d.Unrecorded = l.Unrecorded
	}
	if _, ok := themes[l.Theme]; ok {
		d.Theme = l.Theme
	}
	// A pair only when both are known: else the one theme, nothing asked
	d.Light, d.Dark = "", ""
	_, light := themes[l.Light]
	_, dark := themes[l.Dark]
	if light && dark {
		d.Light, d.Dark = l.Light, l.Dark
	}
	d.DayHeadings, d.CursorRow, d.Failed = l.DayHeadings, l.CursorRow, l.Failed
	m.look, m.items = d, nil
	// Unrecorded decides the candidates
	m.filter()
}

// SetAskBackground says whether the widget can ask the terminal its
// background: a look with a pair of themes asks it, in the first frame.
func (m *Model) SetAskBackground(on bool) { m.canAskBg = on }

// bgState is where asking the terminal its background stands.
type bgState int

const (
	bgNone  bgState = iota // not asked
	bgAsked                // the first frame asked
	bgKnown                // the widget answered
)

// isDark is whether a background is dark: its luma under one half.
func isDark(c color.Color) bool {
	r, g, b, _ := c.RGBA()
	return (0.299*float64(r)+0.587*float64(g)+0.114*float64(b))/0xffff < 0.5
}

// SetGlobalDays divides global into days too, as dir and repo are, for a
// $HISTFILE that says when its commands started.
func (m *Model) SetGlobalDays(on bool) { m.globalDays, m.items = on, nil }

// SetNotice shows a notice in the title for the whole search, as about a
// config that has errors.
func (m *Model) SetNotice(s string) { m.notice = strings.Join(strings.Fields(s), " ") }

// SetPlace says where the shell is, which the title shows for dir and repo.
func (m *Model) SetPlace(where history.Where) { m.place = where }

// OnHide makes ctrl+x hide the selected command with hide, which records it
// and leaves it out of what in gives from then on; hidden is how many are
// hidden already. Without it, ctrl+x does nothing.
func (m *Model) OnHide(hide func(history.Command) error, hidden int) {
	m.hide, m.hidden = hide, hidden
}

// Of is the candidates of commands, the same in every scope: for a search
// over one list.
func Of(commands []history.Command) func(history.Scope) []history.Command {
	return func(history.Scope) []history.Command { return commands }
}

// Done reports whether the search has ended, and with what: the command
// accepted, or false when it was canceled.
func (m *Model) Done() (result string, accepted, done bool) {
	return m.result, m.accepted, m.done
}

// filter marks the candidates for matching again, before they are next
// used.
func (m *Model) filter() { m.stale = true }

// match matches the candidates to the query, when it changed.
func (m *Model) match() {
	if !m.stale {
		return
	}
	m.stale = false
	m.matches = history.Match(m.all, string(m.query))
	m.total, m.unrecorded = len(m.all), 0
	if m.look.Unrecorded == "hide" && m.scope != history.Global {
		// Those with no record go while any run here matches, so that a
		// place with none, as a repository just cloned, still lists them
		if run := history.Recorded(m.matches); len(run) > 0 {
			m.matches = run
			m.total = len(history.Recorded(m.all))
			m.unrecorded = len(m.all) - m.total
		}
	}
	m.sel, m.view = 0, 0
	m.items = nil
}

// Update applies a key or a paste.
func (m *Model) Update(msg tea.Msg) {
	if m.done {
		return
	}
	switch msg := msg.(type) {
	case tea.PasteStartMsg:
		m.pasting = true
		if m.vs.on {
			m.pasteStart()
		}
	case tea.PasteEndMsg:
		m.pasting = false
		if m.vs.on && m.vs.mode != modeInsert {
			m.clampNormal()
		}
	case tea.PasteMsg:
		if m.vs.on {
			m.paste(msg.Content)
		} else {
			m.insert(msg.Content)
		}
	case tea.KeyPressMsg:
		// What is pasted goes into the query in any mode
		switch {
		case m.vs.on && m.pasting:
			m.pastedKey(msg)
		case m.vs.on:
			m.vimKey(msg)
		default:
			m.key(msg)
		}
	case BackgroundMsg:
		if m.bg == bgAsked {
			m.bg = bgKnown
			if msg.Color != nil && !isDark(msg.Color) {
				m.look.Theme = m.look.Light
			} else {
				m.look.Theme = m.look.Dark
			}
		}
	case TickMsg:
		// Time passed: the frame for it shows what the time changed
	case SizeMsg:
		m.resize(msg.Columns, msg.Lines)
		m.ask = m.mouse
	case CursorMsg:
		if len(m.asked) > 0 {
			a := m.asked[0]
			m.asked = m.asked[1:]
			m.cursorAt(msg.X, msg.Y, a)
		}
	case tea.MouseClickMsg, tea.MouseReleaseMsg, tea.MouseWheelMsg:
		m.mouseEvent(msg)
	}
}

func (m *Model) key(k tea.KeyPressMsg) {
	if m.pasting {
		// Pasted lines go into the query, which is one line
		switch k.String() {
		case "enter", "ctrl+j", "tab":
			m.insert(" ")
		default:
			m.insert(k.Text)
		}
		return
	}
	if a := m.typingAction(k.String()); a != "" {
		m.do(a)
		return
	}
	m.insert(k.Text)
}

// typingAction is the action of a key where the query is typed: in
// insert when vim mode is on, else in the default mode.
func (m *Model) typingAction(name string) action {
	if m.vs.on {
		return m.keys().insertAction(name)
	}
	return m.keys().mainAction(name)
}

// typingFirst is the first key of each action where the query is typed,
// for the help.
func (m *Model) typingFirst() map[action]string {
	if m.vs.on {
		return m.keys().insertFirst
	}
	return m.keys().first
}

// keys is the keymap of the search: the config's, or the defaults.
func (m *Model) keys() *keymap {
	if m.km == nil {
		m.km = defaultKeymap()
	}
	return m.km
}

// do does an action. The keys, the mouse and vim's normal all come here,
// so that what an action does never depends on which key it is on.
func (m *Model) do(a action) {
	if listAction(a) {
		// Actions on the candidates see them matched to the query
		m.match()
	}
	switch a {
	case actCancel:
		m.done = true
	case actAccept:
		m.done, m.accepted = true, true
		m.result = string(m.query)
		if len(m.matches) > 0 {
			m.result = m.matches[m.sel].Text
		}
	case actHide:
		// The record is written here, not in a Cmd, so that the frame for
		// this key shows the command gone
		if m.hide == nil || len(m.matches) == 0 {
			break
		}
		sel := m.sel
		if err := m.hide(m.matches[sel]); err != nil {
			m.failure = "not hidden: " + err.Error()
			break
		}
		m.failure = ""
		m.hidden++
		m.all = m.in(m.scope)
		m.stale = true
		m.match()
		m.sel = min(sel, max(0, len(m.matches)-1))
	case actScope:
		m.scopeKey()
	case actUp:
		m.sel = max(0, m.sel-1)
	case actDown:
		m.sel = max(0, min(len(m.matches)-1, m.sel+1))
	case actPageUp:
		m.sel = max(0, m.sel-m.rows)
	case actPageDown:
		m.sel = max(0, min(len(m.matches)-1, m.sel+m.rows))
	case actTop:
		m.sel = 0
	case actBottom:
		m.sel = max(0, len(m.matches)-1)
	case actLeft:
		m.pos = max(0, m.pos-1)
	case actRight:
		m.pos = min(len(m.query), m.pos+1)
	case actWordLeft:
		m.pos = wordStart(m.query, m.pos)
	case actWordRight:
		m.pos = wordEnd(m.query, m.pos)
	case actDeleteWord:
		m.query = slices.Delete(m.query, m.pos, wordEnd(m.query, m.pos))
		m.filter()
	case actLineStart:
		m.pos = 0
	case actLineEnd:
		m.pos = len(m.query)
	case actDeleteBack:
		if m.pos > 0 {
			m.query = slices.Delete(m.query, m.pos-1, m.pos)
			m.pos--
			m.filter()
		}
	case actDelete:
		if m.pos < len(m.query) {
			m.query = slices.Delete(m.query, m.pos, m.pos+1)
			m.filter()
		}
	case actDeleteToStart:
		m.query = slices.Delete(m.query, 0, m.pos)
		m.pos = 0
		m.filter()
	case actDeleteToEnd:
		m.query = m.query[:m.pos]
		m.filter()
	case actDeleteWordBack:
		i := m.pos
		for i > 0 && unicode.IsSpace(m.query[i-1]) {
			i--
		}
		for i > 0 && !unicode.IsSpace(m.query[i-1]) {
			i--
		}
		m.query = slices.Delete(m.query, i, m.pos)
		m.pos = i
		m.filter()
	}
}

// setScope makes the candidates those of scope, matched to the query.
func (m *Model) setScope(scope history.Scope) {
	m.scope = scope
	m.all = m.in(scope)
	m.filter()
}

// nextScope goes to the next scope: global, dir, repo, and round.
func (m *Model) nextScope() {
	m.setScope(history.Scopes[(slices.Index(history.Scopes, m.scope)+1)%len(history.Scopes)])
}

// scopeKey is the key that opened the search, pressed again, as in atuin.
// With scopes: menu, the first press shows the three scopes for a moment
// and changes nothing; pressed while they show, it goes to the next. With
// name or tabs it goes to the next at once.
func (m *Model) scopeKey() {
	if m.look.Scopes == "menu" {
		if m.showScopes() {
			m.nextScope()
		}
		m.flashScopes()
		return
	}
	m.nextScope()
}

// flashScopes shows the three scopes for a moment, as the scope changed.
func (m *Model) flashScopes() { m.flashUntil = m.now().Add(scopeFlash) }

// isWordRune is what readline's words are made of: letters and digits.
func isWordRune(r rune) bool { return unicode.IsLetter(r) || unicode.IsDigit(r) }

// wordStart is where the word before pos starts, as readline's alt+b goes.
func wordStart(q []rune, pos int) int {
	for pos > 0 && !isWordRune(q[pos-1]) {
		pos--
	}
	for pos > 0 && isWordRune(q[pos-1]) {
		pos--
	}
	return pos
}

// wordEnd is where the word at or after pos ends, as readline's alt+f goes.
func wordEnd(q []rune, pos int) int {
	for pos < len(q) && !isWordRune(q[pos]) {
		pos++
	}
	for pos < len(q) && isWordRune(q[pos]) {
		pos++
	}
	return pos
}

// insert puts text into the query at the cursor. Control characters, which
// ZLE would show as two cells, become spaces.
func (m *Model) insert(text string) {
	if text == "" {
		return
	}
	r := []rune(strings.Map(func(r rune) rune {
		if unicode.IsControl(r) {
			return ' '
		}
		return r
	}, text))
	m.query = slices.Insert(m.query, m.pos, r...)
	m.pos += len(r)
	m.filter()
}
