package search

import "strings"

// kind is what a piece of a command is, for its color.
type kind int

const (
	kPlain   kind = iota
	kCommand      // the word a command starts with
	kArg          // a word after the command, such as a subcommand
	kFlag         // -x, --name
	kString       // '...', "..."
	kVar          // $NAME, ${NAME}
	kOp           // | && ; > ( and the words of for, if and the like
	kPath         // a word with a / or starting with ~ or .
	kNumber
)

// Syntax colors each kind, by its hex color; plain text has none of its own.
type Syntax map[kind]string

// The syntax palettes, by the name a config gives.
var syntaxes = map[string]Syntax{
	"tokyonight": {kCommand: "#7DCFFF", kArg: "#C0CAF5", kFlag: "#E0AF68", kString: "#9ECE6A", kVar: "#BB9AF7", kOp: "#89DDFF", kPath: "#C0CAF5", kNumber: "#FF9E64", kPlain: "#A9B1D6"},
	"pastel":     {kCommand: "#7AA2F7", kArg: "#C0CAF5", kFlag: "#BB9AF7", kString: "#BBE896", kVar: "#FFC999", kOp: "#D94F70", kPath: "#E4E4E4", kNumber: "#FFFDD0", kPlain: "#C8CCD4"},
	"none":       {},
}

// token is a piece of a command and its kind.
type token struct {
	text string
	kind kind
}

// shell keywords that start a command after them, and those that do not
var (
	startsCommand = map[string]bool{"do": true, "then": true, "else": true, "elif": true, "if": true, "while": true, "until": true, "!": true, "time": true}
	keyword       = map[string]bool{"done": true, "fi": true, "in": true, "esac": true, "for": true, "case": true}
)

// tokens splits a command, as printable shows it, into its pieces. It is a
// highlighter, not a parser: it only has to color what a shell user reads.
func tokens(text string) []token {
	s := []rune(text)
	var out []token
	push := func(t string, k kind) {
		if t != "" {
			out = append(out, token{t, k})
		}
	}
	cmdNext := true
	afterCommand := false
	for i := 0; i < len(s); {
		c := s[i]
		switch {
		case c == ' ' || c == '⏎':
			j := i
			for j < len(s) && (s[j] == ' ' || s[j] == '⏎') {
				if s[j] == '⏎' {
					cmdNext = true
				}
				j++
			}
			push(string(s[i:j]), kPlain)
			i = j
		case c == '\'' || c == '"':
			j := i + 1
			for j < len(s) && s[j] != c {
				if c == '"' && s[j] == '\\' {
					j++
				}
				j++
			}
			j = min(j+1, len(s))
			push(string(s[i:j]), kString)
			i, cmdNext = j, false
		case c == '$':
			if i+1 < len(s) && s[i+1] == '(' {
				push("$(", kOp)
				i, cmdNext = i+2, true
				continue
			}
			j := i + 1
			switch {
			case j < len(s) && s[j] == '{':
				for j < len(s) && s[j] != '}' {
					j++
				}
				j = min(j+1, len(s))
			case j < len(s) && strings.ContainsRune("?!#@*$-0123456789", s[j]):
				j++
			default:
				for j < len(s) && isWord(s[j]) {
					j++
				}
			}
			push(string(s[i:j]), kVar)
			i = j
		case strings.ContainsRune("|&;<>()", c):
			j := i
			for j < len(s) && strings.ContainsRune("|&;<>()", s[j]) {
				j++
			}
			op := string(s[i:j])
			push(op, kOp)
			// After a redirection comes its target; after the others, a command
			cmdNext = !strings.ContainsAny(op, "<>") || strings.Contains(op, "|")
			i = j
		default:
			j := i
			for j < len(s) && !strings.ContainsRune(" ⏎'\"$|&;<>()", s[j]) {
				j++
			}
			w := string(s[i:j])
			k := kPlain
			switch {
			case cmdNext && startsCommand[w]:
				k = kOp
			case keyword[w]:
				k = kOp
				cmdNext = false
			case cmdNext && !strings.Contains(w, "="):
				k, cmdNext, afterCommand = kCommand, false, true
				i = j
				push(w, k)
				continue
			case strings.HasPrefix(w, "-"):
				k = kFlag
			case isNumber(w):
				k = kNumber
			case strings.Contains(w, "/") || strings.HasPrefix(w, "~") || strings.HasPrefix(w, "."):
				k = kPath
			case afterCommand:
				k = kArg
			}
			if k != kOp {
				afterCommand = false
			}
			push(w, k)
			i = j
		}
	}
	return out
}

func isWord(r rune) bool {
	return r == '_' || r >= 'a' && r <= 'z' || r >= 'A' && r <= 'Z' || r >= '0' && r <= '9'
}

func isNumber(w string) bool {
	if w == "" {
		return false
	}
	for _, r := range w {
		if (r < '0' || r > '9') && r != '.' && r != ':' {
			return false
		}
	}
	return w[0] >= '0' && w[0] <= '9'
}
