package running

import (
	"fmt"
	"math"
	"strconv"
	"strings"
	"time"

	"github.com/samautomateai/gorobot/internal/pyexpr"
)

// ArgSpec describes the arguments a keyword accepts.
type ArgSpec struct {
	// Name and Type are used in error messages ("Keyword 'X' ..."); Type
	// defaults to "Keyword".
	Name string
	Type string
	// PositionalOnly is how many leading Positional arguments are
	// positional-only; Embedded how many are embedded in the keyword name.
	PositionalOnly int
	Embedded       int
	Positional     []string
	Defaults       map[string]any // for library keywords: Go values; for user keywords: raw strings
	VarArgs        string
	NamedOnly      []string
	KwArgs         string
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

func plural(n int, word string) string {
	if n == 1 {
		return fmt.Sprintf("%d %s", n, word)
	}
	return fmt.Sprintf("%d %ss", n, word)
}

// argItem is one call argument after list/dict expansion.
type argItem struct {
	name  string
	named bool
	value any
	raw   string // unresolved text, used to resolve lazily
	lazy  bool
}

// Bound holds arguments bound to a spec.
type Bound struct {
	Values  map[string]any
	VarArgs []any
	KwArgs  *pyexpr.Dict
	given   map[string]bool
	// Positional and Named are the validated arguments as given, before
	// mapping (used by dynamic libraries that accept kwargs).
	Positional []any
	Named      [][2]any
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

// compactTimestr is robot.utils.secs_to_timestr(compact=True).
func compactTimestr(d time.Duration) string {
	ms := int64(math.Round(float64(d) / float64(time.Millisecond)))
	neg := ms < 0
	if neg {
		ms = -ms
	}
	parts := []struct {
		n    int64
		unit string
	}{
		{ms / 86400000, "d"}, {ms / 3600000 % 24, "h"}, {ms / 60000 % 60, "min"}, {ms / 1000 % 60, "s"}, {ms % 1000, "ms"},
	}
	var out []string
	for _, p := range parts {
		if p.n > 0 {
			out = append(out, fmt.Sprintf("%d%s", p.n, p.unit))
		}
	}
	if len(out) == 0 {
		return "0s"
	}
	s := strings.Join(out, " ")
	if neg {
		return "- " + s
	}
	return s
}
