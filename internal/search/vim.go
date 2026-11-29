package search

import (
	"slices"
	"strings"
	"unicode"

	tea "charm.land/bubbletea/v2"
)

// Vim mode, as the user settled it: the search opens in insert, where the
// keys are those of the default mode but Esc, which goes to normal. Normal
// moves the list with j and k and edits the query with vim's motions,
// operators and text objects; visual selects a part of the query. Esc in
// normal cancels, as in the default mode. Redo is left out: ctrl+r is the
// scope.

type vimMode int

const (
	modeInsert vimMode = iota
	modeNormal
	modeVisual
	modeVisualLine
)

// vimState is what vim mode keeps between keys.
type vimState struct {
	on   bool
	mode vimMode
	// count is the count typed so far; op the operator waiting for its
	// motion (d, c or y), with the count typed before it
	count, opCount int
	op             rune
	// pending is a key waiting for another: g, f t F T (a character), r
	// (a character), i a (a text object, after an operator or in visual)
	pending string
	// find is the last f t F T and its character, for ; and ,
	find     rune
	findChar rune
	// anchor is where the selection started in visual
	anchor int
	// reg is what d, c and y took, for p and P
	reg []rune
	// undo is the query and cursor before each change, the last last
	undo []snapshot
	// cmd is the keys of the change being made, and last those of the last
	// one made, which . makes again; inserting tells that the change goes
	// on in insert until Esc
	cmd, last []tea.KeyPressMsg
	inserting bool
	replaying bool
	// failed is set when a command could not be done, as an operator on a
	// text object that is not there; . stops making the change there, so
	// that the text it typed does not run as commands
	failed bool
	// countKeys are the digits of a count typed in visual, waiting to be
	// recorded with the key that takes the count
	countKeys []tea.KeyPressMsg
}

// maxCount is the largest count: one so large that a motion would take
// long to go through it is no use on one line.
const maxCount = 9999

// isCountDigit reports whether a key is a digit of a count: 1 to 9, or 0
// after a count began; a 0 alone moves to the start.
func isCountDigit(name string, count int) bool {
	return len(name) == 1 && (name[0] >= '1' && name[0] <= '9' || name[0] == '0' && count > 0)
}

// maxQuery is how long p makes the query at most.
const maxQuery = 10000

// textKeys are the keys that type text, one a character, as . makes a
// paste again: never a key's name, such as enter. What insert would make
// a space is a space.
func textKeys(text string) []tea.KeyPressMsg {
	var keys []tea.KeyPressMsg
	for _, r := range text {
		if unicode.IsControl(r) {
			r = ' '
		}
		keys = append(keys, tea.KeyPressMsg{Code: r, Text: string(r)})
	}
	return keys
}

type snapshot struct {
	query []rune
	pos   int
}

// SetVim turns vim mode on or off, opening in normal or else in insert.
// Opening in insert is a change as one made with i: u takes it back, and .
// makes it again.
func (m *Model) SetVim(on, normal bool) {
	m.vs = vimState{on: on}
	switch {
	case !on:
	case normal:
		m.vs.mode = modeNormal
		m.clampNormal()
	default:
		m.save()
		m.vs.inserting = true
		m.vs.cmd = []tea.KeyPressMsg{{Code: 'i', Text: "i"}}
	}
}

// SetVimLook sets how vim mode shows. A value it does not know keeps the
// default; VimFrom makes a VimLook from the config, and says what it does
// not know.
func (m *Model) SetVimLook(l VimLook) {
	d := DefaultVimLook
	pick := func(value string, valid []string, to *string) {
		if slices.Contains(valid, value) {
			*to = value
		}
	}
	pick(l.Style, indicatorStyles, &d.Style)
	pick(l.Place, indicatorPlaces, &d.Place)
	pick(l.Color, indicatorColors, &d.Color)
	pick(l.InsertCursor, cursorStyles, &d.InsertCursor)
	pick(l.NormalCursor, cursorStyles, &d.NormalCursor)
	d.ShowInsert = l.ShowInsert
	m.vimLook = d
}

// keyName is a key as vim mode names it: the character it types, else its
// name, such as esc or ctrl+r.
func keyName(k tea.KeyPressMsg) string {
	if k.Text != "" && k.Mod&^tea.ModShift == 0 {
		return k.Text
	}
	return k.String()
}

// vimKey handles a key in vim mode.
func (m *Model) vimKey(k tea.KeyPressMsg) {
	v := &m.vs
	km := m.keys()
	// In insert only the keys that edit the query, and the one that ends
	// the change, are made again by .: not the scope, hiding, or moving in
	// the list, whichever keys those are on
	if v.inserting && !v.replaying && (km.isToNormal(k.String()) || !listAction(km.insertAction(k.String()))) {
		v.cmd = append(v.cmd, k)
	}
	switch v.mode {
	case modeInsert:
		if km.isToNormal(k.String()) {
			m.toNormal()
			return
		}
		m.key(k)
	case modeNormal:
		if !v.inserting && !v.replaying {
			v.cmd = append(v.cmd, k)
		}
		m.normalKey(k)
	default:
		// A change made in visual is made again by its keys from the v:
		// not those that act on the list, j and k among them there
		// (a j or k a key waits for, as after f, is its argument). The
		// digits of a count wait for the key that takes it, and go with
		// it: recorded with it, or left out with it, so that they never
		// join the next count. A 0 that moves, or a digit f finds, is a key
		if name := keyName(k); !v.inserting && !v.replaying {
			switch {
			case v.pending == "" && isCountDigit(name, v.count):
				v.countKeys = append(v.countKeys, k)
			case v.pending != "" || km.isToNormal(k.String()) || !listAction(km.normalAction(k.String())):
				v.cmd = append(append(v.cmd, v.countKeys...), k)
				v.countKeys = nil
			default:
				v.countKeys = nil
			}
		}
		m.visualKey(k)
	}
}

// pasteStart starts a paste that comes as keys: outside insert it is a
// change of its own, which u takes back, and what waited for a key is
// dropped.
func (m *Model) pasteStart() {
	v := &m.vs
	if v.mode == modeInsert {
		return
	}
	v.count, v.op, v.pending = 0, 0, ""
	if v.mode != modeNormal {
		v.mode = modeNormal
	}
	if !v.replaying {
		v.cmd, v.countKeys = nil, nil
	}
	m.save()
}

// pastedKey puts a key of a paste into the query. In insert it is part of
// the change: a newline or tab as the space it becomes, so that . does not
// take it for Enter.
func (m *Model) pastedKey(k tea.KeyPressMsg) {
	v := &m.vs
	if v.mode == modeInsert && v.inserting && !v.replaying {
		switch k.String() {
		case "enter", "ctrl+j", "tab":
			v.cmd = append(v.cmd, textKeys(" ")...)
		default:
			v.cmd = append(v.cmd, textKeys(k.Text)...)
		}
	}
	m.key(k)
}

// paste puts pasted text into the query in vim mode. In insert it is part
// of the change, as if typed; elsewhere it is a change of its own, which u
// takes back, and what was waiting for a key is dropped.
func (m *Model) paste(text string) {
	v := &m.vs
	if v.mode == modeInsert {
		if v.inserting && !v.replaying {
			v.cmd = append(v.cmd, textKeys(text)...)
		}
		m.insert(text)
		return
	}
	v.count, v.op, v.pending = 0, 0, ""
	if !v.replaying {
		v.cmd, v.countKeys = nil, nil
	}
	m.save()
	m.insert(text)
	if v.mode != modeNormal {
		v.mode = modeNormal
	}
	m.clampNormal()
}

// toNormal leaves insert or visual for normal. The cursor goes back onto
// the character before it, as in vim, and a change made in insert is done.
func (m *Model) toNormal() {
	v := &m.vs
	if v.mode == modeInsert {
		m.pos = max(0, m.pos-1)
		if v.inserting {
			v.inserting = false
			if !v.replaying {
				v.last = v.cmd
			}
			v.cmd = nil
		}
	}
	v.mode = modeNormal
	v.count, v.op, v.pending = 0, 0, ""
	m.clampNormal()
}

// clampNormal keeps the cursor on a character, as normal has it.
func (m *Model) clampNormal() {
	m.pos = max(0, min(m.pos, len(m.query)-1))
}

// save keeps the query and cursor before a change, for u.
func (m *Model) save() {
	m.vs.undo = append(m.vs.undo, snapshot{slices.Clone(m.query), m.pos})
}

// changed ends a change made in normal: its keys are what . makes again.
func (m *Model) changed() {
	v := &m.vs
	if !v.replaying {
		v.last = v.cmd
	}
	v.cmd = nil
	m.filter()
}

// idle ends a command that changed nothing. In visual the keys stay: a
// change made from there is made again by them, from the v.
func (m *Model) idle() {
	if !m.vs.inserting && m.vs.mode == modeNormal {
		m.vs.cmd = nil
	}
}

// toInsert enters insert, the change going on until Esc.
func (m *Model) toInsert(pos int) {
	v := &m.vs
	m.pos = max(0, min(pos, len(m.query)))
	v.mode = modeInsert
	v.inserting = true
	v.count, v.op, v.pending = 0, 0, ""
}

// take is the count typed, or one.
func (v *vimState) take() int {
	n := max(1, v.count)
	if v.op != 0 {
		n *= max(1, v.opCount)
	}
	v.count = 0
	return min(n, maxCount)
}

func (m *Model) normalKey(k tea.KeyPressMsg) {
	v := &m.vs
	name := keyName(k)
	if v.pending != "" {
		m.pendingKey(name)
		return
	}
	if len(name) == 1 && (name[0] >= '1' && name[0] <= '9' || name[0] == '0' && v.count > 0) {
		v.count = min(maxCount, v.count*10+int(name[0]-'0'))
		return
	}
	// The keys of the list and the search come before vim's grammar
	if a := m.keys().normalAction(k.String()); a != "" {
		if a == actCancel && (v.op != 0 || v.count != 0) {
			// As in vim: what waits is dropped first
			v.op, v.count = 0, 0
			m.idle()
			return
		}
		m.listDo(a)
		return
	}
	if v.op != 0 {
		m.operatorKey(name)
		return
	}
	n := v.take()
	switch name {
	case "g", "f", "t", "F", "T", "r":
		v.pending = name
		v.count = n
		if n == 1 {
			v.count = 0
		}
		return
	case "d", "c", "y":
		v.op, v.opCount = rune(name[0]), n
		return
	case "i":
		m.save()
		m.toInsert(m.pos)
	case "a":
		m.save()
		m.toInsert(m.pos + 1)
	case "I":
		m.save()
		m.toInsert(firstNonBlank(m.query))
	case "A":
		m.save()
		m.toInsert(len(m.query))
	case "v", "V":
		// The keys stay, so that a change made in visual starts from the v
		v.mode = modeVisual
		if name == "V" {
			v.mode = modeVisualLine
		}
		v.anchor = m.pos
		v.countKeys = nil
	case "x", "X", "s", "D", "C":
		if len(m.query) == 0 {
			// On nothing, s and C still go to insert, as in vim
			if name == "s" || name == "C" {
				m.save()
				m.toInsert(0)
				return
			}
			m.idle()
			return
		}
		motion := map[string]string{"x": "l", "X": "h", "s": "l", "D": "$", "C": "$"}[name]
		op := map[string]rune{"x": 'd', "X": 'd', "s": 'c', "D": 'd', "C": 'c'}[name]
		v.op, v.opCount, v.count = op, 1, n
		if name == "D" || name == "C" {
			v.count = 1
		}
		m.operatorKey(motion)
	case "S":
		v.op, v.opCount = 'c', 1
		m.operatorKey("c")
	case "p", "P":
		if len(v.reg) == 0 {
			m.idle()
			return
		}
		m.save()
		at := min(m.pos, len(m.query))
		if name == "p" && len(m.query) > 0 {
			at = min(at+1, len(m.query))
		}
		text := slices.Repeat(v.reg, max(1, min(n, (maxQuery-len(m.query))/len(v.reg))))
		m.query = slices.Insert(m.query, at, text...)
		m.pos = at + len(text) - 1
		m.changed()
	case "~":
		if len(m.query) == 0 {
			m.idle()
			return
		}
		m.save()
		for range n {
			if m.pos >= len(m.query) {
				break
			}
			m.query[m.pos] = toggleCase(m.query[m.pos])
			m.pos++
		}
		m.clampNormal()
		m.changed()
	case "u":
		m.idle()
		if len(v.undo) == 0 {
			return
		}
		s := v.undo[len(v.undo)-1]
		v.undo = v.undo[:len(v.undo)-1]
		m.query, m.pos = s.query, s.pos
		m.clampNormal()
		m.filter()
	case ".":
		m.idle()
		// Within its own replay it is text that failed to be typed: making
		// the change again from there would never end
		if v.replaying {
			v.failed = true
			return
		}
		last := v.last
		v.replaying, v.failed = true, false
		for _, key := range last {
			m.vimKey(key)
			if v.failed {
				// What it would type is not typed, nor a selection left:
				// back to normal
				if v.mode != modeNormal {
					m.toNormal()
				}
				break
			}
		}
		// A change ends in normal, or in insert for one that types on
		if v.mode == modeVisual || v.mode == modeVisualLine {
			m.toNormal()
		}
		v.replaying = false
	default:
		if to, _, ok := m.motion(name, n); ok {
			m.pos = to
			m.clampNormal()
		}
		m.idle()
	}
}

// listDo does an action on the list or the search from normal or visual:
// up and down as many times as the count, the rest once.
func (m *Model) listDo(a action) {
	v := &m.vs
	n := 1
	if a == actUp || a == actDown {
		n = v.take()
	}
	v.op, v.count = 0, 0
	m.idle()
	for range n {
		m.do(a)
	}
}

// pendingKey takes the key a g, f t F T, r or text object waits for.
func (m *Model) pendingKey(name string) {
	v := &m.vs
	p := v.pending
	v.pending = ""
	// A key that types a character is the argument f, t or r waits for,
	// even when it is a cancel key too
	if name == "esc" || m.keys().normalAction(name) == actCancel && len([]rune(name)) != 1 {
		v.op, v.count = 0, 0
		m.idle()
		return
	}
	switch {
	case p == "g":
		if name == "g" && m.keys().normalAction("gg") == actTop {
			m.match()
			m.sel = 0
		}
		v.op, v.count = 0, 0
		m.idle()
	case p == "r":
		r := []rune(name)
		n := max(1, v.count)
		v.count = 0
		if len(r) != 1 || m.pos+n > len(m.query) {
			v.failed = true
			m.idle()
			return
		}
		m.save()
		for i := range n {
			m.query[m.pos+i] = r[0]
		}
		m.pos += n - 1
		m.changed()
	case strings.Contains("ftFT", p):
		r := []rune(name)
		if len(r) != 1 {
			v.failed = v.op != 0
			v.op, v.count = 0, 0
			m.idle()
			return
		}
		v.find, v.findChar = rune(p[0]), r[0]
		m.motionDone(";")
	case p == "i" || p == "a":
		r := []rune(name)
		s, e, ok := 0, 0, len(r) == 1
		if ok {
			s, e, ok = textObject(m.query, m.pos, p == "a", r[0])
		}
		if !ok {
			v.failed = true
			v.op = 0
			m.idle()
			return
		}
		if v.mode != modeNormal {
			v.anchor, m.pos = s, max(s, e-1)
			return
		}
		m.apply(s, e)
	}
}

// operatorKey takes the key after d, c or y: the same again for the whole
// line, a text object, or a motion.
func (m *Model) operatorKey(name string) {
	v := &m.vs
	switch {
	case name == string(v.op):
		v.count = 0
		m.apply(0, len(m.query))
	case name == "i" || name == "a":
		v.pending = name
	case strings.Contains("ftFT", name) && len(name) == 1:
		v.pending = name
	default:
		m.motionDone(name)
	}
}

// motionDone moves by the motion name, or applies the operator waiting to
// what it covers.
func (m *Model) motionDone(name string) {
	v := &m.vs
	n := v.take()
	to, inclusive, ok := m.motion(name, n)
	// cw on a word changes to the end of it, then of the words after for
	// a count, as vim does: at its last character, only that one
	if big := name == "W"; v.op == 'c' && (name == "w" || big) && m.pos < len(m.query) && !unicode.IsSpace(m.query[m.pos]) {
		to = m.pos
		for to+1 < len(m.query) && class(m.query[to+1], big) == class(m.query[to], big) {
			to++
		}
		for range n - 1 {
			to = wordEndAfter(m.query, to, big)
		}
		inclusive, ok = true, true
	}
	if !ok {
		v.failed = true
		v.op = 0
		m.idle()
		return
	}
	if v.op == 0 {
		m.pos = to
		if v.mode == modeNormal {
			m.clampNormal()
		} else {
			m.pos = max(0, min(m.pos, len(m.query)-1))
		}
		m.idle()
		return
	}
	s, e := m.pos, to
	if s > e {
		s, e = e, s
	}
	if inclusive {
		e++
	}
	m.apply(s, min(e, len(m.query)))
}

// motion is where the motion name goes n times, and whether the operator
// on it takes the character it lands on.
func (m *Model) motion(name string, n int) (int, bool, bool) {
	q, p := m.query, m.pos
	switch name {
	case "h", "left":
		return max(0, p-n), false, p > 0
	case "l", "right":
		return min(len(q), p+n), false, p < len(q)
	case "0", "home":
		return 0, false, true
	case "^":
		return firstNonBlank(q), false, true
	case "$", "end":
		return max(0, len(q)-1), true, len(q) > 0
	case "w", "W":
		for range n {
			p = nextWord(q, p, name == "W")
		}
		return p, false, true
	case "b", "B":
		for range n {
			p = prevWord(q, p, name == "B")
		}
		return p, false, true
	case "e", "E":
		for range n {
			p = wordEndAfter(q, p, name == "E")
		}
		return p, true, len(q) > 0
	case ";", ",":
		kind := m.vs.find
		if kind == 0 {
			return p, false, false
		}
		if name == "," {
			kind = map[rune]rune{'f': 'F', 'F': 'f', 't': 'T', 'T': 't'}[kind]
		}
		for range n {
			to, ok := find(q, p, kind, m.vs.findChar)
			if !ok {
				return m.pos, false, false
			}
			p = to
		}
		return p, kind == 'f' || kind == 't', true
	}
	return p, false, false
}

// apply does the waiting operator to the query from s to e, end excluded.
func (m *Model) apply(s, e int) {
	v := &m.vs
	op := v.op
	v.op, v.count = 0, 0
	if s >= e && op != 'c' {
		m.idle()
		return
	}
	v.reg = slices.Clone(m.query[s:e])
	switch op {
	case 'y':
		m.pos = s
		if v.mode == modeNormal {
			m.clampNormal()
		}
		m.idle()
		return
	case 'd':
		m.save()
		m.query = slices.Delete(m.query, s, e)
		m.pos = s
		m.clampNormal()
		m.changed()
	case 'c':
		m.save()
		m.query = slices.Delete(m.query, s, e)
		m.filter()
		m.toInsert(s)
	}
}

func (m *Model) visualKey(k tea.KeyPressMsg) {
	v := &m.vs
	name := keyName(k)
	if v.pending != "" {
		m.pendingKey(name)
		return
	}
	if len(name) == 1 && (name[0] >= '1' && name[0] <= '9' || name[0] == '0' && v.count > 0) {
		v.count = min(maxCount, v.count*10+int(name[0]-'0'))
		return
	}
	s, e := m.selection()
	if m.keys().isToNormal(k.String()) {
		m.toNormal()
		m.idle()
		return
	}
	if a := m.keys().normalAction(k.String()); a != "" {
		m.listDo(a)
		return
	}
	switch name {
	case "v", "V":
		mode := modeVisual
		if name == "V" {
			mode = modeVisualLine
		}
		if v.mode == mode {
			m.toNormal()
			m.idle()
		} else {
			v.mode = mode
		}
	case "o":
		v.anchor, m.pos = m.pos, v.anchor
	case "d", "x", "c", "s", "y":
		op := map[string]rune{"d": 'd', "x": 'd', "c": 'c', "s": 'c', "y": 'y'}[name]
		v.mode = modeNormal
		v.op = op
		m.apply(s, e)
		if op != 'c' {
			m.clampNormal()
		}
	case "~":
		m.save()
		for i := s; i < e; i++ {
			m.query[i] = toggleCase(m.query[i])
		}
		v.mode = modeNormal
		m.pos = s
		m.clampNormal()
		m.changed()
	case "i", "a", "f", "t", "F", "T":
		v.pending = name
	default:
		m.motionDone(name)
	}
}

// selection is the part of the query visual selects, end excluded.
func (m *Model) selection() (int, int) {
	if len(m.query) == 0 {
		return 0, 0
	}
	if m.vs.mode == modeVisualLine {
		return 0, len(m.query)
	}
	s, e := m.vs.anchor, m.pos
	if s > e {
		s, e = e, s
	}
	return max(0, s), min(len(m.query), e+1)
}

func toggleCase(r rune) rune {
	if unicode.IsUpper(r) {
		return unicode.ToLower(r)
	}
	return unicode.ToUpper(r)
}
