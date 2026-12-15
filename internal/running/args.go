package running

import (
	"fmt"
	"math"
	"strconv"
	"strings"
	"time"

	"github.com/samautomateai/gorobot/internal/pyexpr"
	"github.com/samautomateai/gorobot/internal/variables"
)

// ArgSpec describes the arguments a keyword accepts.
type ArgSpec struct {
	Positional []string
	Defaults   map[string]any // for library keywords: Go values; for user keywords: raw strings
	VarArgs    string
	NamedOnly  []string
	KwArgs     string
}

// withoutPositional drops the first n positional arguments (used for
// library keywords whose first arguments are embedded in the name).
func (s ArgSpec) withoutPositional(n int) ArgSpec {
	out := s
	if n > len(s.Positional) {
		n = len(s.Positional)
	}
	out.Positional = s.Positional[n:]
	return out
}

// ParseLibSpec builds a spec from "a, b=1, *args, c=2, **kw" style text.
func ParseLibSpec(spec string) ArgSpec {
	s := ArgSpec{Defaults: map[string]any{}}
	if strings.TrimSpace(spec) == "" {
		return s
	}
	afterStar := false
	for _, part := range strings.Split(spec, ",") {
		part = strings.TrimSpace(part)
		switch {
		case strings.HasPrefix(part, "**"):
			s.KwArgs = part[2:]
		case strings.HasPrefix(part, "*"):
			s.VarArgs = part[1:]
			afterStar = true
		default:
			name, def, hasDef := strings.Cut(part, "=")
			if hasDef {
				s.Defaults[name] = libDefault(def)
			}
			if afterStar {
				s.NamedOnly = append(s.NamedOnly, name)
			} else {
				s.Positional = append(s.Positional, name)
			}
		}
	}
	return s
}

func libDefault(def string) any {
	switch def {
	case "None":
		return nil
	case "True":
		return true
	case "False":
		return false
	}
	if len(def) >= 2 && (def[0] == '\'' && def[len(def)-1] == '\'' || def[0] == '"' && def[len(def)-1] == '"') {
		return def[1 : len(def)-1]
	}
	if n, err := strconv.ParseInt(def, 10, 64); err == nil {
		return n
	}
	return def
}

// UserSpec builds a spec from user keyword [Arguments].
func UserSpec(args []string) (ArgSpec, error) {
	s := ArgSpec{Defaults: map[string]any{}}
	afterVar := false
	for _, a := range args {
		name, def, hasDef := strings.Cut(a, "=")
		name = strings.TrimSpace(name)
		if a == "@{}" {
			afterVar = true
			continue
		}
		if !variables.IsVariable(name) {
			return s, dataErrorf("Invalid argument syntax '%s'.", a)
		}
		base := name[2 : len(name)-1]
		switch name[0] {
		case '$':
			if hasDef {
				s.Defaults[base] = def
			} else if !afterVar && len(s.Defaults) > 0 && len(s.Positional) > 0 {
				if _, prevDef := s.Defaults[s.Positional[len(s.Positional)-1]]; prevDef {
					return s, dataErrorf("Non-default argument after default arguments.")
				}
			}
			if afterVar {
				s.NamedOnly = append(s.NamedOnly, base)
			} else {
				s.Positional = append(s.Positional, base)
			}
		case '@':
			if afterVar || s.KwArgs != "" {
				return s, dataErrorf("Cannot have multiple varargs.")
			}
			s.VarArgs = base
			afterVar = true
		case '&':
			s.KwArgs = base
		default:
			return s, dataErrorf("Invalid argument syntax '%s'.", a)
		}
	}
	return s, nil
}

func plural(n int, word string) string {
	if n == 1 {
		return fmt.Sprintf("%d %s", n, word)
	}
	return fmt.Sprintf("%d %ss", n, word)
}

func (s ArgSpec) countError(name string, got int) error {
	min := 0
	for _, p := range s.Positional {
		if _, ok := s.Defaults[p]; !ok {
			min++
		}
	}
	max := len(s.Positional)
	var expected string
	switch {
	case s.VarArgs != "":
		expected = "at least " + plural(min, "argument")
	case min == max:
		expected = plural(min, "argument")
	default:
		expected = fmt.Sprintf("%d to %d arguments", min, max)
	}
	return &ExecError{Message: fmt.Sprintf("Keyword '%s' expected %s, got %d.", name, expected, got)}
}

// argItem is one call argument after list/dict expansion.
type argItem struct {
	name  string
	named bool
	value any
	raw   string // unresolved text, used to resolve lazily
	lazy  bool
}

func (s ArgSpec) accepts(name string) bool {
	if s.KwArgs != "" {
		return true
	}
	return s.argName(name) != ""
}

// argName maps a call-site argument name to the declared (possibly typed) name.
func (s ArgSpec) argName(name string) string {
	for _, list := range [][]string{s.Positional, s.NamedOnly} {
		for _, p := range list {
			if base, _ := splitTyped(p); base == name || p == name {
				return p
			}
		}
	}
	return ""
}

// splitNamed detects name=value in a string argument.
func splitNamed(s string) (string, string, bool) {
	for i := 0; i < len(s); i++ {
		if s[i] == '\\' {
			i++
			continue
		}
		if s[i] == '=' {
			name := s[:i]
			if name == "" || strings.ContainsAny(name, "${}@&%") && variables.IsVariable(name) {
				return "", "", false
			}
			return name, s[i+1:], true
		}
	}
	return "", "", false
}

// Bound holds arguments bound to a spec.
type Bound struct {
	Values  map[string]any
	VarArgs []any
	KwArgs  *pyexpr.Dict
	given   map[string]bool
}

// Get returns a bound value.
func (b *Bound) Get(name string) any { return b.Values[name] }

// Given reports whether an argument was passed explicitly.
func (b *Bound) Given(name string) bool { return b.given[name] }

// Str returns a bound argument as string.
func (b *Bound) Str(name string) string {
	v := b.Values[name]
	if v == nil {
		return ""
	}
	return pyexpr.Str(v)
}

// OptStr returns nil-preserving string.
func (b *Bound) OptStr(name string) (string, bool) {
	v := b.Values[name]
	if v == nil {
		return "", false
	}
	return pyexpr.Str(v), true
}

// Bool converts an argument using Robot Framework truthiness rules.
func (b *Bound) Bool(name string) bool { return IsTruthy(b.Values[name]) }

// IsTruthy implements Robot Framework's is_truthy.
func IsTruthy(v any) bool {
	if s, ok := v.(string); ok {
		switch strings.ToUpper(strings.TrimSpace(s)) {
		case "FALSE", "NO", "OFF", "0", "NONE", "":
			return false
		}
		return true
	}
	return pyexpr.Truthy(v)
}

func bind(name string, s ArgSpec, items []argItem) (*Bound, error) {
	b := &Bound{Values: map[string]any{}, given: map[string]bool{}}
	var positional []any
	seenNamed := false
	named := map[string]any{}
	var namedOrder []string
	for _, it := range items {
		if it.named {
			if declared := s.argName(it.name); declared != "" {
				it.name = declared
			}
			if _, dup := named[it.name]; dup {
				return nil, &ExecError{Message: fmt.Sprintf("Keyword '%s' got multiple values for argument '%s'.", name, it.name)}
			}
			named[it.name] = it.value
			namedOrder = append(namedOrder, it.name)
			seenNamed = true
			continue
		}
		if seenNamed {
			return nil, &ExecError{Message: fmt.Sprintf("Keyword '%s' got positional argument after named arguments.", name)}
		}
		positional = append(positional, it.value)
	}
	if len(positional) > len(s.Positional) && s.VarArgs == "" {
		return nil, s.countError(name, len(positional)+len(namedPositional(s, named)))
	}
	for i, p := range s.Positional {
		if i < len(positional) {
			if _, dup := named[p]; dup {
				return nil, &ExecError{Message: fmt.Sprintf("Keyword '%s' got multiple values for argument '%s'.", name, p)}
			}
			b.Values[p] = positional[i]
			b.given[p] = true
		}
	}
	if len(positional) > len(s.Positional) {
		b.VarArgs = positional[len(s.Positional):]
	}
	if s.KwArgs != "" {
		b.KwArgs = pyexpr.NewDict()
	}
	for _, n := range namedOrder {
		v := named[n]
		if contains(s.Positional, n) || contains(s.NamedOnly, n) {
			b.Values[n] = v
			b.given[n] = true
			continue
		}
		if b.KwArgs == nil {
			return nil, &ExecError{Message: fmt.Sprintf("Keyword '%s' got unexpected named argument '%s'.", name, n)}
		}
		b.KwArgs.Set(n, v)
	}
	for _, p := range s.Positional {
		if _, ok := b.Values[p]; ok {
			continue
		}
		if _, ok := s.Defaults[p]; ok {
			continue
		}
		if len(named) == 0 {
			return nil, s.countError(name, len(positional))
		}
		return nil, &ExecError{Message: fmt.Sprintf("Keyword '%s' missing value for argument '%s'.", name, p)}
	}
	for _, p := range s.NamedOnly {
		if _, ok := b.Values[p]; ok {
			continue
		}
		if _, ok := s.Defaults[p]; !ok {
			return nil, &ExecError{Message: fmt.Sprintf("Keyword '%s' missing named-only argument '%s'.", name, p)}
		}
	}
	return b, nil
}

func namedPositional(s ArgSpec, named map[string]any) []string {
	var out []string
	for _, p := range s.Positional {
		if _, ok := named[p]; ok {
			out = append(out, p)
		}
	}
	return out
}

func contains(items []string, s string) bool {
	for _, it := range items {
		if it == s {
			return true
		}
	}
	return false
}

// ParseTime converts a Robot Framework time string into a duration.
func ParseTime(s string) (time.Duration, error) {
	orig := s
	s = strings.ToLower(strings.TrimSpace(s))
	if s == "" {
		return 0, dataErrorf("Invalid time string '%s'.", orig)
	}
	if f, err := strconv.ParseFloat(s, 64); err == nil {
		return time.Duration(f * float64(time.Second)), nil
	}
	if strings.Contains(s, ":") {
		sign := 1.0
		if strings.HasPrefix(s, "-") {
			sign, s = -1, s[1:]
		}
		parts := strings.Split(s, ":")
		total := 0.0
		for _, p := range parts {
			f, err := strconv.ParseFloat(p, 64)
			if err != nil {
				return 0, dataErrorf("Invalid time string '%s'.", orig)
			}
			total = total*60 + f
		}
		return time.Duration(sign * total * float64(time.Second)), nil
	}
	sign := 1.0
	if strings.HasPrefix(s, "-") {
		sign, s = -1, strings.TrimSpace(s[1:])
	}
	units := []struct {
		names []string
		secs  float64
	}{
		{[]string{"days", "day", "d"}, 86400},
		{[]string{"hours", "hour", "h"}, 3600},
		{[]string{"minutes", "minute", "mins", "min", "m"}, 60},
		{[]string{"seconds", "second", "secs", "sec", "s"}, 1},
		{[]string{"milliseconds", "millisecond", "millis", "ms"}, 0.001},
		{[]string{"microseconds", "microsecond", "us", "μs"}, 0.000001},
		{[]string{"nanoseconds", "nanosecond", "ns"}, 0.000000001},
	}
	total := 0.0
	rest := strings.ReplaceAll(s, " ", "")
	for rest != "" {
		i := 0
		for i < len(rest) && (rest[i] >= '0' && rest[i] <= '9' || rest[i] == '.') {
			i++
		}
		if i == 0 {
			return 0, dataErrorf("Invalid time string '%s'.", orig)
		}
		num, err := strconv.ParseFloat(rest[:i], 64)
		if err != nil {
			return 0, dataErrorf("Invalid time string '%s'.", orig)
		}
		rest = rest[i:]
		matched := false
		for _, u := range units {
			for _, n := range u.names {
				if strings.HasPrefix(rest, n) && (len(rest) == len(n) || rest[len(n)] >= '0' && rest[len(n)] <= '9' || rest[len(n)] == '.') {
					total += num * u.secs
					rest = rest[len(n):]
					matched = true
					break
				}
			}
			if matched {
				break
			}
		}
		if !matched {
			return 0, dataErrorf("Invalid time string '%s'.", orig)
		}
	}
	return time.Duration(sign * total * float64(time.Second)), nil
}

// SecsToTimestr mirrors robot.utils.secs_to_timestr (verbose form).
func SecsToTimestr(d time.Duration) string {
	ms := int64(math.Round(float64(d) / float64(time.Millisecond)))
	neg := ms < 0
	if neg {
		ms = -ms
	}
	parts := []struct {
		n    int64
		word string
	}{
		{ms / 86400000, "day"}, {ms / 3600000 % 24, "hour"}, {ms / 60000 % 60, "minute"}, {ms / 1000 % 60, "second"}, {ms % 1000, "millisecond"},
	}
	var out []string
	for _, p := range parts {
		if p.n > 0 {
			out = append(out, plural(int(p.n), p.word))
		}
	}
	if len(out) == 0 {
		return "0 seconds"
	}
	s := strings.Join(out, " ")
	if neg {
		return "- " + s
	}
	return s
}
