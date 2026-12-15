package pyexpr

import (
	_ "embed"
	"encoding/json"
	"fmt"
	"sort"
	"strconv"
	"strings"
	"sync"
	"unicode"
	"unicode/utf8"
)

// unicodedata.json is generated from the reference Python's unicodedata by
// compatibility/generate_unicodedata.py; CI checks it for drift.
//
//go:embed unicodedata.json
var unicodeDataJSON []byte

type unicodeData struct {
	Version       string            `json:"unidata_version"`
	Decomposition map[string][]rune `json:"decomposition"`
	Combining     map[string]uint8  `json:"combining"`
	Composition   map[string]rune   `json:"composition"`
	CaseFold      map[string]string `json:"casefold"`
	fold          map[rune]string
	decomp        map[rune][]rune
	ccc           map[rune]uint8
	comp          map[[2]rune]rune
}

var (
	udOnce sync.Once
	ud     unicodeData
)

func loadUnicodeData() {
	if err := json.Unmarshal(unicodeDataJSON, &ud); err != nil {
		panic(err)
	}
	ud.decomp = make(map[rune][]rune, len(ud.Decomposition))
	for k, v := range ud.Decomposition {
		n, _ := strconv.Atoi(k)
		ud.decomp[rune(n)] = v
	}
	ud.ccc = make(map[rune]uint8, len(ud.Combining))
	for k, v := range ud.Combining {
		n, _ := strconv.Atoi(k)
		ud.ccc[rune(n)] = v
	}
	ud.fold = make(map[rune]string, len(ud.CaseFold))
	for k, v := range ud.CaseFold {
		n, _ := strconv.Atoi(k)
		ud.fold[rune(n)] = v
	}
	ud.comp = make(map[[2]rune]rune, len(ud.Composition))
	for k, v := range ud.Composition {
		a, b, _ := strings.Cut(k, ",")
		x, _ := strconv.Atoi(a)
		y, _ := strconv.Atoi(b)
		ud.comp[[2]rune{rune(x), rune(y)}] = v
	}
}

const (
	hangulSBase  = 0xAC00
	hangulLBase  = 0x1100
	hangulVBase  = 0x1161
	hangulTBase  = 0x11A7
	hangulLCount = 19
	hangulVCount = 21
	hangulTCount = 28
	hangulNCount = hangulVCount * hangulTCount
	hangulSCount = hangulLCount * hangulNCount
)

func decompose(r rune, out []rune) []rune {
	if s := r - hangulSBase; s >= 0 && s < hangulSCount {
		out = append(out, hangulLBase+s/hangulNCount, hangulVBase+(s%hangulNCount)/hangulTCount)
		if t := s % hangulTCount; t != 0 {
			out = append(out, hangulTBase+t)
		}
		return out
	}
	if d, ok := ud.decomp[r]; ok {
		for _, c := range d {
			out = decompose(c, out)
		}
		return out
	}
	return append(out, r)
}

func compose(a, b rune) (rune, bool) {
	if l := a - hangulLBase; l >= 0 && l < hangulLCount {
		if v := b - hangulVBase; v >= 0 && v < hangulVCount {
			return hangulSBase + (l*hangulVCount+v)*hangulTCount, true
		}
	}
	if s := a - hangulSBase; s >= 0 && s < hangulSCount && s%hangulTCount == 0 {
		if t := b - hangulTBase; t > 0 && t < hangulTCount {
			return a + t, true
		}
	}
	c, ok := ud.comp[[2]rune{a, b}]
	return c, ok
}

// NFC returns s in Unicode Normalization Form C, like
// unicodedata.normalize("NFC", s).
func NFC(s string) string {
	ascii := true
	for i := 0; i < len(s); i++ {
		if s[i] >= utf8.RuneSelf {
			ascii = false
			break
		}
	}
	if ascii {
		return s
	}
	udOnce.Do(loadUnicodeData)
	var d []rune
	for _, r := range s {
		d = decompose(r, d)
	}
	// Canonical ordering of combining marks.
	for i := 0; i < len(d); {
		if ud.ccc[d[i]] == 0 {
			i++
			continue
		}
		j := i
		for j < len(d) && ud.ccc[d[j]] != 0 {
			j++
		}
		seg := d[i:j]
		sort.SliceStable(seg, func(a, b int) bool { return ud.ccc[seg[a]] < ud.ccc[seg[b]] })
		i = j
	}
	// Canonical composition.
	out := make([]rune, 0, len(d))
	starter := -1
	var lastCCC uint8
	for _, r := range d {
		c := ud.ccc[r]
		if starter >= 0 {
			blocked := len(out)-1 != starter && (lastCCC == 0 || lastCCC >= c)
			if !blocked {
				if comp, ok := compose(out[starter], r); ok {
					out[starter] = comp
					continue
				}
			}
		}
		if c == 0 {
			starter = len(out)
		}
		lastCCC = c
		out = append(out, r)
	}
	return string(out)
}

// CaseFold returns s case folded like Python's str.casefold().
func CaseFold(s string) string {
	udOnce.Do(loadUnicodeData)
	var b strings.Builder
	b.Grow(len(s))
	for _, r := range s {
		if f, ok := ud.fold[r]; ok {
			b.WriteString(f)
		} else {
			b.WriteRune(unicode.ToLower(r))
		}
	}
	return b.String()
}

// ASCII returns Python's ascii(v): repr with non-ASCII characters escaped.
func ASCII(v any) string {
	var b strings.Builder
	for _, r := range Repr(v) {
		switch {
		case r < 0x80:
			b.WriteRune(r)
		case r <= 0xff:
			fmt.Fprintf(&b, "\\x%02x", r)
		case r <= 0xffff:
			fmt.Fprintf(&b, "\\u%04x", r)
		default:
			fmt.Fprintf(&b, "\\U%08x", r)
		}
	}
	return b.String()
}
