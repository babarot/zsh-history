package search

import (
	"fmt"
	"maps"
	"slices"
	"strings"

	uv "github.com/charmbracelet/ultraviolet"
)

// The keys of the search, which controls.keys and controls.vim.keys in the config
// change: each key is looked up for an action first, and the search does
// the action. Vim's grammar (motions, operators, text objects, counts) is
// not among them; it keeps its keys.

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
	actNormal         action = "normal"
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

// The default keys, as 40-keys settled them: of the default mode and
// vim's insert (controls.keys), and of vim (controls.vim.keys), where normal leaves
// insert and visual and the rest act in normal and visual.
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
	defaultVimKeys = map[action][]string{
		actNormal: {"esc"},
		actAccept: {"enter"}, actCancel: {"esc", "ctrl+c"},
		actUp: {"k", "up"}, actDown: {"j", "down"},
		actPageUp: {"ctrl+b", "pgup"}, actPageDown: {"ctrl+f", "pgdown"},
		actTop: {"gg"}, actBottom: {"G"},
		actScope: {"ctrl+r"}, actHide: {"ctrl+x"},
	}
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
	// main are the keys of the default mode and insert, vim those of
	// normal and visual, normal those that leave insert and visual
	main, vim map[string]action
	normal    map[string]bool
	// first is the first key of each action, for the help: main's and vim's
	first, vimFirst map[action]string
}

// action is the action of a key in a mode, or "".
func (k *keymap) mainAction(name string) action { return k.main[name] }
func (k *keymap) vimAction(name string) action  { return k.vim[name] }
func (k *keymap) isNormal(name string) bool     { return k.normal[name] }

// KeysFrom is the keys the config's controls.keys and controls.vim.keys give the
// search, over the defaults. On an error, which names the key, it gives
// the defaults, but with hide on no key: one who moved hide elsewhere would
// otherwise find it, hard to undo, on a key they meant for something else.
func KeysFrom(keys, vimKeys map[string][]string) (*keymap, error) {
	km, err := buildKeymap(keys, vimKeys)
	if err == nil {
		return km, nil
	}
	return KeysWithoutHide(), err
}

// KeysWithoutHide is the default keys with hide on no key: the keys of a
// config that has an error, whatever the error.
func KeysWithoutHide() Keymap {
	km := defaultKeymap()
	for _, m := range []map[string]action{km.main, km.vim} {
		for k, a := range m {
			if a == actHide {
				delete(m, k)
			}
		}
	}
	delete(km.first, actHide)
	delete(km.vimFirst, actHide)
	return km
}

// SetKeys sets the keys of the search.
func (m *Model) SetKeys(km *keymap) { m.km = km }

// defaultKeymap is the keys without a config.
func defaultKeymap() *keymap {
	km, _ := buildKeymap(nil, nil)
	return km
}

// buildKeymap makes the keymap from the keys a config writes, over the
// defaults. A key written for an action is taken from the actions whose
// defaults have it and that are not written; the same key written for two
// actions of a mode is an error.
func buildKeymap(written, vimWritten map[string][]string) (*keymap, error) {
	var errs []string
	main, vimKeys := resolve("controls.keys", defaultKeys, written, false, &errs), resolve("controls.vim.keys", defaultVimKeys, vimWritten, true, &errs)
	km := &keymap{main: map[string]action{}, vim: map[string]action{}, normal: map[string]bool{}, first: map[action]string{}, vimFirst: map[action]string{}}
	add := func(into map[string]action, first map[action]string, keys map[action][]string, section string) {
		for _, a := range slices.Sorted(maps.Keys(keys)) {
			if a == actNormal {
				continue
			}
			for i, k := range keys[a] {
				if i == 0 {
					first[a] = k
				}
				if other, ok := into[k]; ok && other != a {
					errs = append(errs, fmt.Sprintf("%s: %q is written for both %s and %s", section, k, other, a))
					continue
				}
				into[k] = a
			}
		}
	}
	add(km.main, km.first, main, "controls.keys")
	add(km.vim, km.vimFirst, vimKeys, "controls.vim.keys")
	for i, k := range vimKeys[actNormal] {
		if i == 0 {
			km.vimFirst[actNormal] = k
		}
		km.normal[k] = true
	}
	if len(errs) > 0 {
		return nil, fmt.Errorf("%s", strings.Join(errs, "; "))
	}
	return km, nil
}

// resolve is the keys of each action of a section: the defaults, those
// written in their place, and the written keys taken from the unwritten
// actions that had them. In controls.vim.keys, normal and the rest never take
// keys from each other: normal wins where both act (2.1 of the design).
func resolve(section string, defaults map[action][]string, written map[string][]string, vim bool, errs *[]string) map[action][]string {
	keys := map[action][]string{}
	for a, ks := range defaults {
		keys[a] = slices.Clone(ks)
	}
	writtenKeys := map[string]action{}
	for _, name := range slices.Sorted(maps.Keys(written)) {
		a := action(name)
		if _, ok := defaults[a]; !ok {
			names := slices.Sorted(maps.Keys(defaults))
			*errs = append(*errs, fmt.Sprintf("%s: unknown action %q (%s)", section, name, joinActions(names)))
			continue
		}
		var ks []string
		for _, k := range written[name] {
			c, err := canonicalKey(k)
			if err == nil {
				err = allowed(c, a, vim)
			}
			if err != nil {
				*errs = append(*errs, fmt.Sprintf("%s.%s: %v", section, name, err))
				continue
			}
			ks = append(ks, c)
			if a != actNormal {
				writtenKeys[c] = a
			}
		}
		keys[a] = ks
	}
	for a, ks := range keys {
		if _, ok := written[string(a)]; ok || a == actNormal {
			continue
		}
		keys[a] = slices.DeleteFunc(ks, func(k string) bool { _, taken := writtenKeys[k]; return taken })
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

// allowed says why a key may not be given to an action, or nil: a key that
// types text takes away from the query where text is typed, and in vim a
// key of its grammar breaks it; a sequence is only gg, for top.
func allowed(key string, a action, vim bool) error {
	if len([]rune(key)) > 1 && !strings.Contains(key, "+") && !isNamedKey(key) {
		if vim && a == actTop && key == "gg" {
			return nil
		}
		return fmt.Errorf("%q: only gg, for top, is a sequence of keys", key)
	}
	types := key == "space" || len([]rune(key)) == 1
	switch {
	case !vim && types:
		return fmt.Errorf("%q types text in the query", key)
	case vim && a == actNormal && types:
		return fmt.Errorf("%q types text in insert", key)
	case vim && grammarKeys[key]:
		return fmt.Errorf("%q is a key of vim's grammar", key)
	}
	return nil
}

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
