// Package variables implements Robot Framework variable syntax, scoping and
// replacement natively.
package variables

import (
	"strings"
	"unicode"
)

// Match describes one variable occurrence inside a string.
type Match struct {
	Identifier byte   // $, @, & or %
	Base       string // text between the braces (may contain nested variables)
	Items      []string
	Start, End int // byte offsets of the whole match (End exclusive)
}

// Name returns the decorated variable name without item access.
func (m Match) Name() string { return string(m.Identifier) + "{" + m.Base + "}" }

// Full returns the full matched text.
func (m Match) Full() string {
	s := m.Name()
	for _, it := range m.Items {
		s += "[" + it + "]"
	}
	return s
}

func escaped(s string, i int) bool {
	n := 0
	for j := i - 1; j >= 0 && s[j] == '\\'; j-- {
		n++
	}
	return n%2 == 1
}

// Search returns the first variable match at or after start, or ok=false.
// Like search_variable(..., ignore_errors=True), an unclosed variable ends
// the search without a match.
func Search(s string, start int) (Match, bool) {
	m, ok, _ := SearchStrict(s, start)
	return m, ok
}

// UnclosedError is the VariableError raised for unclosed variable syntax.
type UnclosedError struct {
	Incomplete string
	Item       bool
}

func (e *UnclosedError) Error() string {
	if e.Item {
		return "Variable item '" + e.Incomplete + "' was not closed properly."
	}
	return "Variable '" + e.Incomplete + "' was not closed properly."
}

// SearchStrict is robot.variables.search._search_variable: it returns an
// *UnclosedError when the first variable found is not closed properly.
func SearchStrict(s string, start int) (Match, bool, error) {
	vs := findVariableStart(s, start)
	if vs < 0 {
		return Match{}, false, nil
	}
	m := Match{Identifier: s[vs], Start: vs}
	left, right := byte('{'), byte('}')
	open := 1
	esc := false
	itemStart := vs
	for i := vs + 2; i < len(s); i++ {
		c := s[i]
		switch {
		case c == right && !esc:
			open--
			if open != 0 {
				continue
			}
			var next byte
			if i+1 < len(s) {
				next = s[i+1]
			}
			if left == '{' {
				m.Base = s[vs+2 : i]
				if next != '[' || (m.Identifier != '$' && m.Identifier != '@' && m.Identifier != '&') {
					m.End = i + 1
					return m, true, nil
				}
				left, right = '[', ']'
			} else {
				m.Items = append(m.Items, s[itemStart+1:i])
				if next != '[' {
					m.End = i + 1
					return m, true, nil
				}
			}
			// The '[' opening the next item is consumed here.
			i++
			itemStart = i
			open = 1
			esc = false
		case c == left && !esc:
			open++
		default:
			esc = c == '\\' && !esc
		}
	}
	return Match{}, false, &UnclosedError{Incomplete: s[vs:], Item: left == '['}
}

// SearchIdentifiers is search_variable(s, identifiers=...): only variables
// with the given identifiers are found, others are ordinary text.
func SearchIdentifiers(s string, start int, identifiers string) (Match, bool, error) {
	for {
		vs := findVariableStart(s, start)
		if vs < 0 {
			return Match{}, false, nil
		}
		if strings.IndexByte(identifiers, s[vs]) >= 0 {
			return SearchStrict(s, vs)
		}
		start = vs + 1
	}
}

func findVariableStart(s string, from int) int {
	for i := from; i+1 < len(s); i++ {
		c := s[i]
		if (c == '$' || c == '@' || c == '&' || c == '%') && s[i+1] == '{' && !escaped(s, i) {
			return i
		}
	}
	return -1
}

// IsVariable reports whether s is exactly one variable (any identifier).
func IsVariable(s string) bool {
	m, ok := Search(s, 0)
	return ok && m.Start == 0 && m.End == len(s)
}

// IsScalarAssign reports whether s is a valid assignment target such as ${x}, ${x}= or @{x} =.
func IsAssign(s string, allowItems bool) bool {
	s = strings.TrimSpace(strings.TrimSuffix(strings.TrimSpace(s), "="))
	m, ok := Search(s, 0)
	if !ok || m.Start != 0 || m.End != len(s) || m.Identifier == '%' {
		return false
	}
	return allowItems || len(m.Items) == 0
}

// Normalize lower-cases and removes spaces and underscores.
func Normalize(name string) string {
	var b strings.Builder
	for _, r := range strings.ToLower(name) {
		// normalize(name, ignore='_'): all (Unicode) whitespace is removed.
		if r == ' ' || r == '_' || r == '\t' || unicode.IsSpace(r) || r >= 0x1c && r <= 0x1f {
			continue
		}
		b.WriteRune(r)
	}
	return b.String()
}

// Unescape removes Robot Framework escapes from a literal string.
func Unescape(s string) string {
	if !strings.Contains(s, "\\") {
		return s
	}
	var b strings.Builder
	for i := 0; i < len(s); i++ {
		c := s[i]
		if c != '\\' {
			b.WriteByte(c)
			continue
		}
		if i+1 >= len(s) {
			break
		}
		n := s[i+1]
		switch n {
		case 'n':
			b.WriteByte('\n')
		case 't':
			b.WriteByte('\t')
		case 'r':
			b.WriteByte('\r')
		case 'x', 'u', 'U':
			width := map[byte]int{'x': 2, 'u': 4, 'U': 8}[n]
			if r, ok := hexRune(s[i+2:], width); ok {
				b.WriteRune(r)
				i += 1 + width
				continue
			}
			b.WriteByte(n)
		default:
			b.WriteByte(n)
		}
		i++
	}
	return b.String()
}

func hexRune(s string, width int) (rune, bool) {
	if len(s) < width {
		return 0, false
	}
	var r rune
	for i := 0; i < width; i++ {
		c := s[i]
		var d byte
		switch {
		case c >= '0' && c <= '9':
			d = c - '0'
		case c >= 'a' && c <= 'f':
			d = c - 'a' + 10
		case c >= 'A' && c <= 'F':
			d = c - 'A' + 10
		default:
			return 0, false
		}
		r = r*16 + rune(d)
	}
	return r, true
}
