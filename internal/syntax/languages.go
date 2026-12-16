package syntax

import (
	_ "embed"
	"encoding/json"
	"fmt"
	"sort"
	"strings"
	"sync"
	"unicode"
)

// languages.json is generated from Robot Framework's robot.conf.languages by
// compatibility/generate_languages.py. CI regenerates it with the pinned
// reference and fails on drift.
//
//go:embed languages.json
var languagesJSON []byte

// LanguageDef is one built-in Robot Framework language definition.
type LanguageDef struct {
	Code         string            `json:"code"`
	Name         string            `json:"name"`
	Headers      map[string]string `json:"headers"`
	Settings     map[string]string `json:"settings"`
	BDD          []string          `json:"bdd"`
	True         []string          `json:"true"`
	False        []string          `json:"false"`
	Deprecations map[string]string `json:"deprecations"`
}

var builtinLanguages = func() []LanguageDef {
	var defs []LanguageDef
	if err := json.Unmarshal(languagesJSON, &defs); err != nil {
		panic(err)
	}
	return defs
}()

// BuiltinLanguages returns the built-in language definitions.
func BuiltinLanguages() []LanguageDef { return builtinLanguages }

// FindLanguage returns the built-in language matching a code or name. Matching
// is case and space insensitive and hyphens are ignored, like Language.from_name.
func FindLanguage(name string) (LanguageDef, bool) {
	n := normLang(name)
	for _, d := range builtinLanguages {
		if n == normLang(d.Code) || n == normLang(d.Name) {
			return d, true
		}
	}
	return LanguageDef{}, false
}

func normLang(s string) string {
	s = strings.ReplaceAll(s, "-", "")
	return strings.ToLower(strings.Join(strings.Fields(s), ""))
}

// Languages unifies translations of the active languages. English is always
// active. It is safe for concurrent use.
type Languages struct {
	mu       sync.RWMutex
	codes    []string
	headers  map[string]string
	settings map[string]string
	bdd      map[string]bool
	trues    map[string]bool
	falses   map[string]bool
}

// NewLanguages returns English plus the given languages.
func NewLanguages(names ...string) (*Languages, error) {
	l := &Languages{}
	l.reset()
	for _, n := range names {
		if err := l.Add(n); err != nil {
			return nil, err
		}
	}
	return l, nil
}

func (l *Languages) reset() {
	l.codes = nil
	l.headers = map[string]string{}
	l.settings = map[string]string{}
	l.bdd = map[string]bool{}
	l.trues = map[string]bool{"True": true, "1": true}
	l.falses = map[string]bool{"False": true, "0": true, "None": true, "": true}
	en, _ := FindLanguage("en")
	l.add(en)
}

// Reset restores the English-only configuration plus the given languages.
func (l *Languages) Reset(names ...string) error {
	l.mu.Lock()
	l.reset()
	l.mu.Unlock()
	for _, n := range names {
		if err := l.Add(n); err != nil {
			return err
		}
	}
	return nil
}

// Add activates a language by code or name.
func (l *Languages) Add(name string) error {
	d, ok := FindLanguage(name)
	if !ok {
		//lint:ignore ST1005 Robot Framework message
		return fmt.Errorf("No language with name '%s' found.", name)
	}
	l.mu.Lock()
	defer l.mu.Unlock()
	l.add(d)
	return nil
}

func (l *Languages) add(d LanguageDef) {
	for _, c := range l.codes {
		if c == d.Code {
			return
		}
	}
	l.codes = append(l.codes, d.Code)
	for k, v := range d.Headers {
		l.headers[PyTitle(k)] = v
	}
	for k, v := range d.Settings {
		l.settings[PyTitle(k)] = v
	}
	for _, p := range d.BDD {
		l.bdd[PyTitle(p)] = true
	}
	for _, s := range d.True {
		l.trues[PyTitle(s)] = true
	}
	for _, s := range d.False {
		l.falses[PyTitle(s)] = true
	}
	for old, repl := range d.Deprecations {
		if v, ok := d.Headers[repl]; ok {
			l.headers[PyTitle(old)] = PyTitle(v)
		} else if v, ok := d.Settings[repl]; ok {
			l.settings[PyTitle(old)] = PyTitle(v)
		}
	}
}

// Codes returns the active language codes in activation order.
func (l *Languages) Codes() []string {
	l.mu.RLock()
	defer l.mu.RUnlock()
	return append([]string(nil), l.codes...)
}

// Header returns the English section header for a header marker such as
// "*** Asetukset ***", or "" when the marker is not a known header.
func (l *Languages) Header(marker string) string {
	l.mu.RLock()
	defer l.mu.RUnlock()
	return l.headers[PyTitle(strings.Trim(strings.Join(strings.Fields(marker), " "), "* "))]
}

// Setting returns the English name for a possibly translated setting name, or
// the normalized name itself when it is not translated.
func (l *Languages) Setting(name string) string {
	n := PyTitle(strings.Join(strings.Fields(name), " "))
	l.mu.RLock()
	defer l.mu.RUnlock()
	if v, ok := l.settings[n]; ok {
		return v
	}
	return name
}

// BDDPrefixes returns active BDD prefixes, longest first.
func (l *Languages) BDDPrefixes() []string {
	l.mu.RLock()
	out := make([]string, 0, len(l.bdd))
	for p := range l.bdd {
		out = append(out, p)
	}
	l.mu.RUnlock()
	sort.Slice(out, func(i, j int) bool {
		if len(out[i]) != len(out[j]) {
			return len(out[i]) > len(out[j])
		}
		return out[i] < out[j]
	})
	return out
}

// IsTrue reports whether s is a localized true string (Python title-cased).
func (l *Languages) IsTrue(s string) bool {
	l.mu.RLock()
	defer l.mu.RUnlock()
	return l.trues[PyTitle(s)]
}

// IsFalse reports whether s is a localized false string (Python title-cased).
func (l *Languages) IsFalse(s string) bool {
	l.mu.RLock()
	defer l.mu.RUnlock()
	return l.falses[PyTitle(s)]
}

// BooleanStrings returns the active localized true and false strings, sorted.
func (l *Languages) BooleanStrings() (trues, falses []string) {
	l.mu.RLock()
	defer l.mu.RUnlock()
	for s := range l.trues {
		trues = append(trues, s)
	}
	for s := range l.falses {
		falses = append(falses, s)
	}
	sort.Strings(trues)
	sort.Strings(falses)
	return trues, falses
}

// PyTitle mimics Python's str.title().
func PyTitle(s string) string {
	var b strings.Builder
	prevCased := false
	for _, r := range s {
		if prevCased {
			b.WriteRune(unicode.ToLower(r))
		} else {
			b.WriteRune(unicode.ToTitle(r))
		}
		prevCased = unicode.IsUpper(r) || unicode.IsLower(r) || unicode.IsTitle(r)
	}
	return b.String()
}

// Active is the process-wide language configuration, mirroring Robot
// Framework where command line and per-file languages share one instance.
var Active, _ = NewLanguages()
