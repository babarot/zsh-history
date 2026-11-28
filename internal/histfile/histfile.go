// Package histfile reads the commands in a zsh $HISTFILE, as zsh reads them
// back. zhist never writes it.
package histfile

import (
	"bytes"
	"os"
	"slices"
)

// Read is the commands in the HISTFILE at path, newest first, each text once.
func Read(path string) ([]string, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	return Parse(data), nil
}

// Parse is the commands in the content of a HISTFILE, newest first, each
// text once: where a text is in it more than once, its last place counts.
func Parse(data []byte) []string {
	all := commands(data)
	seen := make(map[string]bool, len(all))
	out := make([]string, 0, len(all))
	for _, c := range slices.Backward(all) {
		if !seen[c] {
			seen[c] = true
			out = append(out, c)
		}
	}
	return out
}

// commands is every command in data, oldest first. zsh writes a command
// this way:
//
//   - with extended_history, after ": <start>:<elapsed>;" on its first line;
//     without it, a backslash before a colon that starts the command, so
//     that it does not look like the prefix
//   - each newline in it as a backslash at the end of the line
//   - one space added after it when it ends in a backslash and spaces, so
//     that its last line does not end in a backslash
//   - metafied: a byte zsh uses itself (0x83 and up, and NUL) as 0x83 and
//     the byte XOR 0x20
func commands(data []byte) []string {
	lines := bytes.Split(data, []byte{'\n'})
	ended := len(lines) > 0 && len(lines[len(lines)-1]) == 0
	if ended {
		lines = lines[:len(lines)-1]
	}
	var out []string
	for i := 0; i < len(lines); i++ {
		cmd := append([]byte(nil), stripExtended(lines[i])...)
		// A continued line goes on as it is: what looks like the prefix in
		// it is part of the command
		for bytes.HasSuffix(cmd, []byte{'\\'}) && i+1 < len(lines) {
			i++
			cmd = append(cmd[:len(cmd)-1], '\n')
			cmd = append(cmd, lines[i]...)
		}
		// Continued past the end of the file, zsh drops the command; a
		// backslash at the very end, with no newline, it keeps
		if ended && i == len(lines)-1 && bytes.HasSuffix(cmd, []byte{'\\'}) {
			break
		}
		if endsInBackslashAndSpaces(cmd) {
			cmd = cmd[:len(cmd)-1]
		}
		if len(cmd) > 0 {
			out = append(out, string(unmetafy(cmd)))
		}
	}
	return out
}

// stripExtended is line without the ": <start>:<elapsed>;" of
// extended_history, or without the backslash before a colon that starts it
// when it has none.
func stripExtended(line []byte) []byte {
	if rest, ok := bytes.CutPrefix(line, []byte(`\:`)); ok {
		return append([]byte{':'}, rest...)
	}
	rest, ok := bytes.CutPrefix(line, []byte(": "))
	if !ok {
		return line
	}
	for _, sep := range []byte{':', ';'} {
		// The elapsed time is negative when the clock went back
		if sep == ';' && len(rest) > 0 && rest[0] == '-' {
			rest = rest[1:]
		}
		n := 0
		for n < len(rest) && rest[n] >= '0' && rest[n] <= '9' {
			n++
		}
		if n == 0 || n == len(rest) || rest[n] != sep {
			return line
		}
		rest = rest[n+1:]
	}
	return rest
}

// endsInBackslashAndSpaces reports whether cmd ends in a backslash and one
// or more spaces, the last of which zsh added.
func endsInBackslashAndSpaces(cmd []byte) bool {
	trimmed := bytes.TrimRight(cmd, " ")
	return len(trimmed) < len(cmd) && bytes.HasSuffix(trimmed, []byte{'\\'})
}

const meta = 0x83

func unmetafy(b []byte) []byte {
	if bytes.IndexByte(b, meta) < 0 {
		return b
	}
	out := make([]byte, 0, len(b))
	for i := 0; i < len(b); i++ {
		if b[i] == meta && i+1 < len(b) {
			i++
			out = append(out, b[i]^0x20)
			continue
		}
		out = append(out, b[i])
	}
	return out
}
