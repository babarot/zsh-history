package search

import (
	"fmt"
	"maps"
	"slices"
	"strings"

	uv "github.com/charmbracelet/ultraviolet"

	"github.com/babarot/zsh-history/internal/config"
)

// The keys of the search, which controls.keys and controls.vim.keys in the
// config change: each key is looked up for an action first, and the search
// does the action. Vim's grammar (motions, operators, text objects, counts)
// is not among them; it keeps its keys.

// action is what a key does.
type action string

const (
	actAccept         action = "accept"
	actCancel         action = "cancel"
	actUp             action = "up"
	actDown           action = "down"
	actPageUp         action = "page_up"
	actPageDown       action = "page_down"
	actTop            action = "top"
	actBottom         action = "bottom"
	actScope          action = "scope"
	actHide           action = "hide"
	actLeft           action = "left"
	actRight          action = "right"
	actWordLeft       action = "word_left"
	actWordRight      action = "word_right"
	actLineStart      action = "line_start"
	actLineEnd        action = "line_end"
	actDeleteBack     action = "delete_back"
	actDelete         action = "delete"
	actDeleteWordBack action = "delete_word_back"
	actDeleteWord     action = "delete_word"
	actDeleteToStart  action = "delete_to_start"
	actDeleteToEnd    action = "delete_to_end"
)

// listAction reports whether an action acts on the list or the search
// rather than the query: what . does not make again.
func listAction(a action) bool {
	switch a {
	case actAccept, actCancel, actUp, actDown, actPageUp, actPageDown, actTop, actBottom, actScope, actHide:
		return true
	}
	return false
}

// The default keys: of the default mode, which insert takes too
// (controls.keys); of normal and visual (controls.vim.keys.normal); and
// those that leave insert and visual for normal (controls.vim.keys.to_normal).
var (
	defaultKeys = map[action][]string{
		actAccept: {"enter"}, actCancel: {"esc", "ctrl+c"},
		actUp: {"up", "ctrl+p"}, actDown: {"down", "ctrl+n"},
		actPageUp: {"pgup"}, actPageDown: {"pgdown"},
		actScope: {"ctrl+r"}, actHide: {"ctrl+x"},
		actLeft: {"left", "ctrl+b"}, actRight: {"right", "ctrl+f"},
		actWordLeft: {"alt+b"}, actWordRight: {"alt+f"},
		actLineStart: {"home", "ctrl+a"}, actLineEnd: {"end", "ctrl+e"},
		actDeleteBack: {"backspace"}, actDelete: {"delete"},
		actDeleteWordBack: {"ctrl+w"}, actDeleteWord: {"alt+d"},
		actDeleteToStart: {"ctrl+u"}, actDeleteToEnd: {"ctrl+k"},
	}
	defaultNormalKeys = map[action][]string{
		actAccept: {"enter"}, actCancel: {"esc", "ctrl+c"},
		actUp: {"k", "up"}, actDown: {"j", "down"},
		actPageUp: {"ctrl+b", "pgup"}, actPageDown: {"ctrl+f", "pgdown"},
		actTop: {"gg"}, actBottom: {"G"},
		actScope: {"ctrl+r"}, actHide: {"ctrl+x"},
	}
	defaultToNormal = []string{"esc"}
)

// The sections of the keys in the config.
const (
	sectionKeys     = "controls.keys"
	sectionInsert   = "controls.vim.keys.insert"
	sectionNormal   = "controls.vim.keys.normal"
	sectionToNormal = "controls.vim.keys.to_normal"
)

// grammarKeys are vim's grammar in normal and visual, which no action may
// take: counts and motions, operators, edits, and the keys of modes.
var grammarKeys = func() map[string]bool {
	g := map[string]bool{"left": true, "right": true, "home": true, "end": true}
	for _, r := range "0123456789hlwWbBeE^$ftFT;,dcyDCxXsSr~pPu.iaIAvVog" {
		g[string(r)] = true
	}
	return g
}()

// Keymap is the keys of the search, as KeysFrom makes them.
type Keymap = *keymap

// DefaultKeys is the keys without a config.
func DefaultKeys() Keymap { return defaultKeymap() }

// keymap is the keys of each mode, looked up for their action.
type keymap struct {
	// main are the keys of the default mode, insert those of insert,
	// normal those of normal and visual, and toNormal those that leave
	// insert and visual
	main, insert, normal map[string]action
	toNormal             map[string]bool
	// The first key of each action, and of toNormal, for the help
	first, insertFirst, normalFirst map[action]string
	toNormalFirst                   string
}

// The action of a key in a mode, or "".
func (k *keymap) mainAction(name string) action   { return k.main[name] }
func (k *keymap) insertAction(name string) action { return k.insert[name] }
func (k *keymap) normalAction(name string) action { return k.normal[name] }
func (k *keymap) isToNormal(name string) bool     { return k.toNormal[name] }

// KeysFrom is the keys the config's controls.keys and controls.vim.keys
// give the search, over the defaults. On an error, which names the key, it
// gives the defaults, but with hide on no key: one who moved hide
// elsewhere would otherwise find it, hard to undo, on a key they meant for
// something else.
func KeysFrom(keys map[string][]string, vim config.VimKeys) (*keymap, error) {
	km, err := buildKeymap(keys, vim)
	if err == nil {
		return km, nil
	}
	return KeysWithoutHide(), err
}

// KeysWithoutHide is the default keys with hide on no key: the keys of a
// config that has an error, whatever the error.
func KeysWithoutHide() Keymap {
	km := defaultKeymap()
	for _, m := range []map[string]action{km.main, km.insert, km.normal} {
		for k, a := range m {
			if a == actHide {
				delete(m, k)
			}
		}
	}
	for _, first := range []map[action]string{km.first, km.insertFirst, km.normalFirst} {
		delete(first, actHide)
	}
	return km
}

// SetKeys sets the keys of the search.
func (m *Model) SetKeys(km *keymap) { m.km = km }

// defaultKeymap is the keys without a config.
func defaultKeymap() *keymap {
	km, _ := buildKeymap(nil, config.VimKeys{})
	return km
}

// layer is the keys a section of the config writes, by action. Where
// layers write the same action, the last one's keys are taken; report
// tells whether a key's errors are told for this layer, which they are
// once, for the section the key is written in.
type layer struct {
	section string
	written map[string][]string
	report  bool
}

// buildKeymap makes the keymap from the keys a config writes, over the
// defaults. Insert's keys are those controls.keys would give with insert's
// actions written there. A key written for an action is taken from the
// actions whose defaults have it and that are not written; the same key
// written for two actions of a mode is an error.
func buildKeymap(written map[string][]string, vim config.VimKeys) (*keymap, error) {
	var errs []string
	errs = append(errs, strayKeys(vim.Stray)...)
	km := &keymap{
		main: map[string]action{}, insert: map[string]action{}, normal: map[string]action{}, toNormal: map[string]bool{},
		first: map[action]string{}, insertFirst: map[action]string{}, normalFirst: map[action]string{},
	}
	main := []layer{{sectionKeys, written, true}}
	insert := []layer{{sectionKeys, written, false}, {sectionInsert, vim.Insert, true}}
	normal := []layer{{sectionNormal, vim.Normal, true}}
	for _, mode := range []struct {
		into   map[string]action
		first  map[action]string
		layers []layer
		check  keyCheck
		dflt   map[action][]string
	}{
		{km.main, km.first, main, checkTyping, defaultKeys},
		{km.insert, km.insertFirst, insert, checkTyping, defaultKeys},
		{km.normal, km.normalFirst, normal, checkGrammar, defaultNormalKeys},
	} {
		keys, from := resolve(mode.dflt, mode.layers, mode.check, &errs)
		// A key on two actions is told for the section it is written in,
		// and in insert only when insert writes one of them: one that
		// controls.keys writes twice is told there
		report := func(a action) bool {
			s, ok := from[a]
			return ok && slices.ContainsFunc(mode.layers, func(l layer) bool { return l.section == s && l.report })
		}
		for _, a := range slices.Sorted(maps.Keys(keys)) {
			for i, k := range keys[a] {
				if i == 0 {
					mode.first[a] = k
				}
				if other, ok := mode.into[k]; ok && other != a {
					if report(other) || report(a) {
						errs = append(errs, fmt.Sprintf("%q is written for both %s.%s and %s.%s", k, from[other], other, from[a], a))
					}
					continue
				}
				mode.into[k] = a
			}
		}
	}
	toNormal := defaultToNormal
	if vim.ToNormal != nil {
		toNormal = checked(sectionToNormal, *vim.ToNormal, checkToNormal, &errs)
	}
	for i, k := range toNormal {
		if i == 0 {
			km.toNormalFirst = k
		}
		km.toNormal[k] = true
	}
	if len(errs) > 0 {
		return nil, fmt.Errorf("%s", strings.Join(errs, "; "))
	}
	return km, nil
}

// strayKeys are the errors of the names under controls.vim.keys that are
// none of its own: the keys of v0.2.0, which were written right under it,
// are told where they go now.
func strayKeys(stray []string) []string {
	var errs []string
	for _, name := range stray {
		_, isAction := defaultNormalKeys[action(name)]
		switch {
		case name == "normal":
			errs = append(errs, "controls.vim.keys.normal: the keys that leave insert for normal are now controls.vim.keys.to_normal; normal is a map of the actions of normal and visual")
		case isAction:
			errs = append(errs, fmt.Sprintf("controls.vim.keys.%s: the actions of normal and visual are now under controls.vim.keys.normal", name))
		default:
			errs = append(errs, fmt.Sprintf("controls.vim.keys: unknown key %q (to_normal, insert, normal)", name))
		}
	}
	return errs
}

// resolve is the keys of each action of a mode: the defaults, those its
// layers write in their place, and the written keys taken from the
// unwritten actions that had them. from is the section that wrote each
// written action.
func resolve(defaults map[action][]string, layers []layer, check keyCheck, errs *[]string) (keys map[action][]string, from map[action]string) {
	keys = map[action][]string{}
	for a, ks := range defaults {
		keys[a] = slices.Clone(ks)
	}
	from = map[action]string{}
	written := map[action][]string{}
	for _, l := range layers {
		var lerrs []string
		for _, name := range slices.Sorted(maps.Keys(l.written)) {
			a := action(name)
			if _, ok := defaults[a]; !ok {
				names := slices.Sorted(maps.Keys(defaults))
				lerrs = append(lerrs, fmt.Sprintf("%s: unknown action %q (%s)", l.section, name, joinActions(names)))
				continue
			}
			written[a] = checked(l.section+"."+name, l.written[name], func(k string) error { return check(k, a) }, &lerrs)
			from[a] = l.section
		}
		if l.report {
			*errs = append(*errs, lerrs...)
		}
	}
	taken := map[string]bool{}
	for a, ks := range written {
		keys[a] = ks
		for _, k := range ks {
			taken[k] = true
		}
	}
	for a, ks := range keys {
		if _, ok := written[a]; !ok {
			keys[a] = slices.DeleteFunc(ks, func(k string) bool { return taken[k] })
		}
	}
	return keys, from
}

// checked is the keys written at a place that are keys a terminal sends
// and that check allows, in the names they arrive as; the rest are errors.
func checked(place string, written []string, check func(string) error, errs *[]string) []string {
	var keys []string
	for _, k := range written {
		c, err := canonicalKey(k)
		if err == nil {
			err = check(c)
		}
		if err != nil {
			*errs = append(*errs, fmt.Sprintf("%s: %v", place, err))
			continue
		}
		keys = append(keys, c)
	}
	return keys
}

func joinActions(as []action) string {
	s := make([]string, len(as))
	for i, a := range as {
		s[i] = string(a)
	}
	return strings.Join(s, ", ")
}

// keyCheck says why a key may not be given to an action of a mode, or nil.
type keyCheck func(key string, a action) error

// checkTyping is the check of the default mode and insert: a key that
// types text would take away from the query.
func checkTyping(key string, a action) error {
	if err := sequence(key, a, false); err != nil {
		return err
	}
	if types(key) {
		return fmt.Errorf("%q types text in the query", key)
	}
	return nil
}

// checkGrammar is the check of normal and visual: a key of vim's grammar
// would break it.
func checkGrammar(key string, a action) error {
	if err := sequence(key, a, true); err != nil {
		return err
	}
	if grammarKeys[key] {
		return fmt.Errorf("%q is a key of vim's grammar", key)
	}
	return nil
}

// checkToNormal is the check of the keys that leave insert and visual:
// pressed in insert, one may not type text, nor in visual be a key of
// vim's grammar.
func checkToNormal(key string) error {
	if err := sequence(key, "", false); err != nil {
		return err
	}
	switch {
	case types(key):
		return fmt.Errorf("%q types text in insert", key)
	case grammarKeys[key]:
		return fmt.Errorf("%q is a key of vim's grammar", key)
	}
	return nil
}

// sequence says why a sequence of keys may not be given, or nil: a
// sequence is only gg, for top in normal.
func sequence(key string, a action, normal bool) error {
	if len([]rune(key)) > 1 && !strings.Contains(key, "+") && !isNamedKey(key) {
		if normal && a == actTop && key == "gg" {
			return nil
		}
		return fmt.Errorf("%q: only gg, for top, is a sequence of keys", key)
	}
	return nil
}

// types reports whether a key types text.
func types(key string) bool { return key == "space" || len([]rune(key)) == 1 }

// namedKeys are the keys that have a name and arrive as bytes a terminal
// sends, with those bytes.
var namedKeys = map[string]string{
	"enter": "\r", "esc": "\x1b", "tab": "\t", "shift+tab": "\x1b[Z", "backspace": "\x7f", "space": " ",
	"delete": "\x1b[3~", "insert": "\x1b[2~", "up": "\x1b[A", "down": "\x1b[B", "right": "\x1b[C", "left": "\x1b[D",
	"home": "\x1b[H", "end": "\x1b[F", "pgup": "\x1b[5~", "pgdown": "\x1b[6~",
	"f1": "\x1bOP", "f2": "\x1bOQ", "f3": "\x1bOR", "f4": "\x1bOS", "f5": "\x1b[15~", "f6": "\x1b[17~",
	"f7": "\x1b[18~", "f8": "\x1b[19~", "f9": "\x1b[20~", "f10": "\x1b[21~", "f11": "\x1b[23~", "f12": "\x1b[24~",
}

func isNamedKey(k string) bool { _, ok := namedKeys[k]; return ok }

// canonicalKey is the name a key arrives as, or an error for one that
// cannot arrive: the bytes a terminal sends for it, read back as the
// search reads them. ctrl+m comes back as enter, ctrl+i as tab.
func canonicalKey(name string) (string, error) {
	if name == "gg" {
		return name, nil
	}
	b, ok := keyBytes(name)
	if !ok {
		// A sequence of keys, which allowed judges
		if r := []rune(name); len(r) > 1 && !strings.ContainsAny(name, "+ ") {
			return name, nil
		}
		return "", fmt.Errorf("%q is not a key a terminal sends", name)
	}
	var dec uv.EventDecoder
	n, ev := dec.Decode(b)
	k, isKey := ev.(uv.KeyPressEvent)
	if n != len(b) || !isKey {
		return "", fmt.Errorf("%q is not a key a terminal sends", name)
	}
	return k.String(), nil
}

// keyBytes is what a terminal sends for a key name, in the legacy encoding
// the widget passes on. alt+[ and alt+O are left out: the widget takes
// them for the start of a longer sequence.
func keyBytes(name string) ([]byte, bool) {
	if b, ok := namedKeys[name]; ok {
		return []byte(b), true
	}
	switch {
	case strings.HasPrefix(name, "ctrl+") && len(name) == len("ctrl+")+1:
		c := name[len(name)-1]
		switch {
		case c >= 'a' && c <= 'z':
			return []byte{c - 'a' + 1}, true
		case c == '[':
			return []byte{0x1b}, true
		case c == '\\', c == ']', c == '^', c == '_':
			return []byte{c - '@'}, true
		}
	case name == "ctrl+space":
		return []byte{0}, true
	case strings.HasPrefix(name, "alt+"):
		rest := name[len("alt+"):]
		if rest == "[" || rest == "O" {
			return nil, false
		}
		if b, ok := keyBytes(rest); ok && !strings.HasPrefix(rest, "alt+") && (len([]rune(rest)) == 1 || rest == "backspace" || rest == "enter") {
			return append([]byte{0x1b}, b...), true
		}
	case len([]rune(name)) == 1 && name > " " && name != "\x7f":
		return []byte(name), true
	}
	return nil, false
}
