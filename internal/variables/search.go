// Package variables implements Robot Framework variable syntax, scoping and
// replacement natively.
package variables

import (
	"strings"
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
func Search(s string, start int) (Match, bool) {
	for i := start; i+1 < len(s); i++ {
		c := s[i]
		if (c != '$' && c != '@' && c != '&' && c != '%') || s[i+1] != '{' || escaped(s, i) {
			continue
		}
		end := matchBrace(s, i+1)
		if end < 0 {
			continue
		}
		m := Match{Identifier: c, Base: s[i+2 : end], Start: i}
		pos := end + 1
		if c != '%' {
			for pos < len(s) && s[pos] == '[' {
				close := matchBracket(s, pos)
				if close < 0 {
					break
				}
				m.Items = append(m.Items, s[pos+1:close])
				pos = close + 1
			}
		}
		m.End = pos
		return m, true
	}
	return Match{}, false
}

func matchBrace(s string, open int) int {
	depth := 0
	for i := open; i < len(s); i++ {
		switch s[i] {
		case '{':
			if !escaped(s, i) {
				depth++
			}
		case '}':
			if !escaped(s, i) {
				depth--
				if depth == 0 {
					return i
				}
			}
		}
	}
	return -1
}

func matchBracket(s string, open int) int {
	depth := 0
	for i := open; i < len(s); i++ {
		switch s[i] {
		case '[':
			if !escaped(s, i) {
				depth++
			}
		case ']':
			if !escaped(s, i) {
				depth--
				if depth == 0 {
					return i
				}
			}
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
		if r == ' ' || r == '_' || r == '\t' {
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
