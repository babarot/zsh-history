package search

import "unicode"

// The motions and text objects of vim mode, on the query: one line of
// runes. Each takes the cursor and gives where it goes, or a range, and
// whether it could; they hold no state.

// class is what vim's words are made of: blanks, keyword characters
// (letters, digits and _), and the other characters. With big, as W, B
// and E take them, every character that is not blank is one class.
func class(r rune, big bool) int {
	switch {
	case unicode.IsSpace(r):
		return 0
	case big, r == '_' || unicode.IsLetter(r) || unicode.IsDigit(r):
		return 1
	}
	return 2
}

// nextWord is where the next word starts, as w goes: past the rest of this
// word and the blanks after it. At the end of the line it is the end.
func nextWord(q []rune, p int, big bool) int {
	n := len(q)
	if p >= n {
		return n
	}
	if c := class(q[p], big); c != 0 {
		for p < n && class(q[p], big) == c {
			p++
		}
	}
	for p < n && class(q[p], big) == 0 {
		p++
	}
	return p
}

// wordEndAfter is the last character of the word after p, as e goes.
func wordEndAfter(q []rune, p int, big bool) int {
	n := len(q)
	p++
	for p < n && class(q[p], big) == 0 {
		p++
	}
	if p >= n {
		return max(0, n-1)
	}
	c := class(q[p], big)
	for p+1 < n && class(q[p+1], big) == c {
		p++
	}
	return p
}

// prevWord is where the word before p starts, as b goes.
func prevWord(q []rune, p int, big bool) int {
	if p <= 0 {
		return 0
	}
	p = min(p, len(q)) - 1
	for p > 0 && class(q[p], big) == 0 {
		p--
	}
	c := class(q[p], big)
	for p > 0 && class(q[p-1], big) == c {
		p--
	}
	return p
}

// firstNonBlank is where the first character that is not blank is, as ^
// goes; the end of a blank line.
func firstNonBlank(q []rune) int {
	for i, r := range q {
		if !unicode.IsSpace(r) {
			return i
		}
	}
	return len(q)
}

// find is where f, t, F and T with c go from p, and whether c is there.
func find(q []rune, p int, kind, c rune) (int, bool) {
	switch kind {
	case 'f', 't':
		for i := p + 1; i < len(q); i++ {
			if q[i] == c {
				if kind == 't' {
					i--
				}
				return i, i != p || kind == 'f'
			}
		}
	case 'F', 'T':
		for i := min(p, len(q)) - 1; i >= 0; i-- {
			if q[i] == c {
				if kind == 'T' {
					i++
				}
				return i, i != p || kind == 'F'
			}
		}
	}
	return p, false
}

// textObject is the range, end excluded, of the text object obj ("w", "W",
// a quote or a bracket) at p, inner or around it, and whether there is one.
func textObject(q []rune, p int, around bool, obj rune) (int, int, bool) {
	if len(q) == 0 {
		return 0, 0, false
	}
	p = min(p, len(q)-1)
	switch obj {
	case 'w', 'W':
		return wordObject(q, p, around, obj == 'W')
	case '"', '\'', '`':
		return quoteObject(q, p, around, obj)
	}
	for _, pair := range [][2]rune{{'(', ')'}, {'[', ']'}, {'{', '}'}} {
		if obj == pair[0] || obj == pair[1] || obj == 'b' && pair[0] == '(' || obj == 'B' && pair[0] == '{' {
			return bracketObject(q, p, around, pair[0], pair[1])
		}
	}
	return 0, 0, false
}

func wordObject(q []rune, p int, around, big bool) (int, int, bool) {
	c := class(q[p], big)
	s, e := p, p+1
	for s > 0 && class(q[s-1], big) == c {
		s--
	}
	for e < len(q) && class(q[e], big) == c {
		e++
	}
	if around && c != 0 {
		// The blanks after it, or when there are none, those before
		t := e
		for t < len(q) && class(q[t], big) == 0 {
			t++
		}
		if t > e {
			e = t
		} else {
			for s > 0 && class(q[s-1], big) == 0 {
				s--
			}
		}
	}
	return s, e, true
}

func quoteObject(q []rune, p int, around bool, mark rune) (int, int, bool) {
	var at []int
	for i, r := range q {
		if r == mark {
			at = append(at, i)
		}
	}
	// The pairs are the quotes in order, two by two: the one p is in, or
	// else the next one after it
	for i := 0; i+1 < len(at); i += 2 {
		o, c := at[i], at[i+1]
		if c < p {
			continue
		}
		if !around {
			return o + 1, c, true
		}
		e := c + 1
		for e < len(q) && unicode.IsSpace(q[e]) {
			e++
		}
		return o, e, true
	}
	return 0, 0, false
}

func bracketObject(q []rune, p int, around bool, open, close rune) (int, int, bool) {
	o := -1
	for i, depth := p, 0; i >= 0; i-- {
		switch {
		case q[i] == close && i != p:
			depth++
		case q[i] == open:
			if depth == 0 {
				o = i
			} else {
				depth--
			}
		}
		if o >= 0 {
			break
		}
	}
	if o < 0 {
		return 0, 0, false
	}
	for i, depth := o+1, 0; i < len(q); i++ {
		switch q[i] {
		case open:
			depth++
		case close:
			if depth > 0 {
				depth--
				continue
			}
			if around {
				return o, i + 1, true
			}
			return o + 1, i, true
		}
	}
	return 0, 0, false
}
