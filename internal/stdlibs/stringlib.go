package stdlibs

import (
	"fmt"
	"math/rand"
	"strings"
	"unicode"

	"github.com/samautomateai/gorobot/internal/pyexpr"
	"github.com/samautomateai/gorobot/internal/running"
)

func init() {
	running.RegisterLibrary("String", func(r *running.Runner, args []any) (*running.Library, error) {
		return running.NewLibrary("String", true, stringKeywords()), nil
	})
}

func strArg(a *running.Bound, name string) (string, error) {
	v := a.Get(name)
	s, ok := v.(string)
	if !ok {
		return "", fail("TypeError: Expected argument to be a string, got %s.", typeName(v))
	}
	return s, nil
}

func maxSplit(a *running.Bound) int {
	n, err := toIndex(a.Get("max_split"))
	if err != nil {
		return -1
	}
	return int(n)
}

func lines(s string) []string {
	if s == "" {
		return nil
	}
	s = strings.ReplaceAll(s, "\r\n", "\n")
	return strings.Split(strings.TrimSuffix(s, "\n"), "\n")
}

func pyTitle(s string) string {
	var b strings.Builder
	prev := false
	for _, r := range s {
		if unicode.IsLetter(r) {
			if prev {
				b.WriteRune(unicode.ToLower(r))
			} else {
				b.WriteRune(unicode.ToUpper(r))
			}
			prev = true
		} else {
			b.WriteRune(r)
			prev = false
		}
	}
	return b.String()
}

func linesMatching(a *running.Bound, match func(string) (bool, error)) (any, error) {
	s, err := strArg(a, "string")
	if err != nil {
		return nil, err
	}
	var out []string
	all := lines(s)
	for _, l := range all {
		ok, err := match(l)
		if err != nil {
			return nil, err
		}
		if ok {
			out = append(out, l)
		}
	}
	return strings.Join(out, "\n"), nil
}

func stringKeywords() []*running.LibKeyword {
	return []*running.LibKeyword{
		k("Convert To Lower Case", "string", "Converts string to lower case.", func(r *running.Runner, a *running.Bound) (any, error) {
			return strings.ToLower(a.Str("string")), nil
		}),
		k("Convert To Upper Case", "string", "Converts string to upper case.", func(r *running.Runner, a *running.Bound) (any, error) {
			return strings.ToUpper(a.Str("string")), nil
		}),
		k("Convert To Title Case", "string, exclude=None", "Converts string to title case.", func(r *running.Runner, a *running.Bound) (any, error) {
			words := strings.Split(a.Str("string"), " ")
			for i, w := range words {
				if w != "" {
					r := []rune(w)
					r[0] = unicode.ToUpper(r[0])
					words[i] = string(r)
				}
			}
			return strings.Join(words, " "), nil
		}),
		k("Encode String To Bytes", "string, encoding, errors=strict", "Encodes the given string to bytes using the given encoding.", func(r *running.Runner, a *running.Bound) (any, error) {
			return []byte(a.Str("string")), nil
		}),
		k("Decode Bytes To String", "bytes, encoding, errors=strict", "Decodes the given bytes to a string using the given encoding.", func(r *running.Runner, a *running.Bound) (any, error) {
			if b, ok := a.Get("bytes").([]byte); ok {
				return string(b), nil
			}
			return nil, fail("Cannot decode strings.")
		}),
		k("Format String", "template, *positional, **named", "Formats a template using the given positional and named arguments.", func(r *running.Runner, a *running.Bound) (any, error) {
			kw := map[string]any{}
			if a.KwArgs != nil {
				for _, key := range a.KwArgs.Keys() {
					v, _ := a.KwArgs.Get(key)
					kw[pyexpr.Str(key)] = v
				}
			}
			m, _ := pyexpr.GetAttr(a.Str("template"), "format")
			return pyexpr.Call(m, a.VarArgs, kw)
		}),
		k("Get Line Count", "string", "Returns and logs the number of lines in the given string.", func(r *running.Runner, a *running.Bound) (any, error) {
			n := len(lines(a.Str("string")))
			r.Log("INFO", fmt.Sprintf("%d lines.", n), false)
			return int64(n), nil
		}),
		k("Split To Lines", "string, start=0, end=None", "Splits the given string to lines.", func(r *running.Runner, a *running.Bound) (any, error) {
			ls := lines(a.Str("string"))
			items := make([]any, len(ls))
			for i, l := range ls {
				items[i] = l
			}
			var lo, hi any
			if s := a.Get("start"); s != nil && pyexpr.Str(s) != "" {
				lo, _ = toIndex(s)
			}
			if e := a.Get("end"); e != nil && pyexpr.Str(e) != "" {
				hi, _ = toIndex(e)
			}
			return pyexpr.Slice(pyexpr.NewList(items...), lo, hi, nil)
		}),
		k("Get Line", "string, line_number", "Returns the specified line from the given string.", func(r *running.Runner, a *running.Bound) (any, error) {
			ls := lines(a.Str("string"))
			items := make([]any, len(ls))
			for i, l := range ls {
				items[i] = l
			}
			n, err := toIndex(a.Get("line_number"))
			if err != nil {
				return nil, err
			}
			v, err := pyexpr.Index(pyexpr.NewList(items...), n)
			if err != nil {
				return nil, fail("IndexError: list index out of range")
			}
			return v, nil
		}),
		k("Get Lines Containing String", "string, pattern, case_insensitive=False", "Returns lines of the given string that contain the pattern.", func(r *running.Runner, a *running.Bound) (any, error) {
			p := a.Str("pattern")
			ci := running.IsTruthy(a.Get("case_insensitive"))
			return linesMatching(a, func(l string) (bool, error) {
				if ci {
					return strings.Contains(strings.ToLower(l), strings.ToLower(p)), nil
				}
				return strings.Contains(l, p), nil
			})
		}),
		k("Get Lines Matching Pattern", "string, pattern, case_insensitive=False", "Returns lines of the given string that match the pattern.", func(r *running.Runner, a *running.Bound) (any, error) {
			p := a.Str("pattern")
			ci := running.IsTruthy(a.Get("case_insensitive"))
			return linesMatching(a, func(l string) (bool, error) {
				if ci {
					return running.GlobMatch(strings.ToLower(p), strings.ToLower(l)), nil
				}
				return running.GlobMatch(p, l), nil
			})
		}),
		k("Get Lines Matching Regexp", "string, pattern, partial_match=False, flags=None", "Returns lines of the given string that match the regexp pattern.", func(r *running.Runner, a *running.Bound) (any, error) {
			p := a.Str("pattern")
			if !running.IsTruthy(a.Get("partial_match")) {
				p = `\A(?:` + p + `)\z`
			}
			re, err := pyexpr.CompileRegexp(p, 0)
			if err != nil {
				return nil, fail("%v", err)
			}
			return linesMatching(a, func(l string) (bool, error) { return re.MatchString(l), nil })
		}),
		k("Get Regexp Matches", "string, pattern, *groups, flags=None", "Returns a list of all non-overlapping matches in the given string.", func(r *running.Runner, a *running.Bound) (any, error) {
			re, err := pyexpr.CompileRegexp(a.Str("pattern"), 0)
			if err != nil {
				return nil, fail("%v", err)
			}
			var out []any
			names := re.SubexpNames()
			for _, m := range re.FindAllStringSubmatch(a.Str("string"), -1) {
				if len(a.VarArgs) == 0 {
					out = append(out, m[0])
					continue
				}
				var vals []any
				for _, g := range a.VarArgs {
					idx := -1
					if n, err := toIndex(g); err == nil {
						idx = int(n)
					} else {
						for i, nm := range names {
							if nm == pyexpr.Str(g) {
								idx = i
							}
						}
					}
					if idx < 0 || idx >= len(m) {
						return nil, fail("IndexError: no such group")
					}
					vals = append(vals, m[idx])
				}
				if len(vals) == 1 {
					out = append(out, vals[0])
				} else {
					out = append(out, &pyexpr.List{Items: vals, Tuple: true})
				}
			}
			return pyexpr.NewList(out...), nil
		}),
		k("Replace String", "string, search_for, replace_with, count=-1", "Replaces search_for in the given string with replace_with.", func(r *running.Runner, a *running.Bound) (any, error) {
			n, err := toIndex(a.Get("count"))
			if err != nil {
				return nil, err
			}
			return strings.Replace(a.Str("string"), a.Str("search_for"), a.Str("replace_with"), int(n)), nil
		}),
		k("Replace String Using Regexp", "string, pattern, replace_with, count=-1, flags=None", "Replaces pattern in the given string with replace_with.", func(r *running.Runner, a *running.Bound) (any, error) {
			n, err := toIndex(a.Get("count"))
			if err != nil {
				return nil, err
			}
			if n < 0 {
				n = 0
			}
			sub, _ := pyexpr.StdModule("re")
			return pyexpr.Call(sub.Attrs["sub"], []any{a.Str("pattern"), a.Str("replace_with"), a.Str("string"), n}, nil)
		}),
		k("Remove String", "string, *removables", "Removes all removables from the given string.", func(r *running.Runner, a *running.Bound) (any, error) {
			s := a.Str("string")
			for _, rm := range a.VarArgs {
				s = strings.ReplaceAll(s, pyexpr.Str(rm), "")
			}
			return s, nil
		}),
		k("Remove String Using Regexp", "string, *patterns, flags=None", "Removes patterns from the given string.", func(r *running.Runner, a *running.Bound) (any, error) {
			s := a.Str("string")
			for _, p := range a.VarArgs {
				re, err := pyexpr.CompileRegexp(pyexpr.Str(p), 0)
				if err != nil {
					return nil, fail("%v", err)
				}
				s = re.ReplaceAllString(s, "")
			}
			return s, nil
		}),
		k("Split String", "string, separator=None, max_split=-1", "Splits the string using separator as a delimiter string.", func(r *running.Runner, a *running.Bound) (any, error) {
			m, _ := pyexpr.GetAttr(a.Str("string"), "split")
			sep := a.Get("separator")
			if s, ok := sep.(string); ok && s == "" {
				sep = nil
			}
			return pyexpr.Call(m, []any{sep, int64(maxSplit(a))}, nil)
		}),
		k("Split String From Right", "string, separator=None, max_split=-1", "Splits the string starting from right.", func(r *running.Runner, a *running.Bound) (any, error) {
			m, _ := pyexpr.GetAttr(a.Str("string"), "rsplit")
			sep := a.Get("separator")
			if s, ok := sep.(string); ok && s == "" {
				sep = nil
			}
			return pyexpr.Call(m, []any{sep, int64(maxSplit(a))}, nil)
		}),
		k("Split String To Characters", "string", "Splits the given string to characters.", func(r *running.Runner, a *running.Bound) (any, error) {
			items, _ := pyexpr.Iterate(a.Str("string"))
			return pyexpr.NewList(items...), nil
		}),
		k("Fetch From Left", "string, marker", "Returns contents of the string before the first occurrence of marker.", func(r *running.Runner, a *running.Bound) (any, error) {
			before, _, _ := strings.Cut(a.Str("string"), a.Str("marker"))
			return before, nil
		}),
		k("Fetch From Right", "string, marker", "Returns contents of the string after the last occurrence of marker.", func(r *running.Runner, a *running.Bound) (any, error) {
			s, m := a.Str("string"), a.Str("marker")
			if i := strings.LastIndex(s, m); i >= 0 {
				return s[i+len(m):], nil
			}
			return s, nil
		}),
		k("Generate Random String", "length=8, chars=[LETTERS][NUMBERS]", "Generates a string with a desired length from the given chars.", func(r *running.Runner, a *running.Bound) (any, error) {
			n, err := toIndex(a.Get("length"))
			if err != nil {
				return nil, err
			}
			chars := a.Str("chars")
			for marker, set := range map[string]string{"[LOWER]": "abcdefghijklmnopqrstuvwxyz", "[UPPER]": "ABCDEFGHIJKLMNOPQRSTUVWXYZ",
				"[LETTERS]": "abcdefghijklmnopqrstuvwxyzABCDEFGHIJKLMNOPQRSTUVWXYZ", "[NUMBERS]": "0123456789"} {
				chars = strings.ReplaceAll(chars, marker, set)
			}
			rs := []rune(chars)
			if len(rs) == 0 {
				return "", nil
			}
			out := make([]rune, n)
			for i := range out {
				out[i] = rs[rand.Intn(len(rs))]
			}
			return string(out), nil
		}),
		k("Get Substring", "string, start, end=None", "Returns a substring from start index to end index.", func(r *running.Runner, a *running.Bound) (any, error) {
			lo, err := toIndex(a.Get("start"))
			if err != nil {
				return nil, err
			}
			var hi any
			if e := a.Get("end"); e != nil && pyexpr.Str(e) != "" {
				n, err := toIndex(e)
				if err != nil {
					return nil, err
				}
				hi = n
			}
			return pyexpr.Slice(a.Str("string"), lo, hi, nil)
		}),
		k("Strip String", "string, mode=both, characters=None", "Remove leading and/or trailing whitespaces from the given string.", func(r *running.Runner, a *running.Bound) (any, error) {
			s := a.Str("string")
			cut := " \t\n\r\v\f"
			if c, ok := a.Get("characters").(string); ok {
				cut = c
			}
			switch strings.ToLower(a.Str("mode")) {
			case "left":
				return strings.TrimLeft(s, cut), nil
			case "right":
				return strings.TrimRight(s, cut), nil
			case "none":
				return s, nil
			case "both":
				return strings.Trim(s, cut), nil
			}
			return nil, fail("Invalid mode '%s'.", a.Str("mode"))
		}),
		k("Should Be String", "item, msg=None", "Fails if the given item is not a string.", func(r *running.Runner, a *running.Bound) (any, error) {
			if _, ok := a.Get("item").(string); !ok {
				return nil, defaultMsg(a.Get("msg"), fmt.Sprintf("'%s' is %s, not a string.", pyexpr.Str(a.Get("item")), typeName(a.Get("item"))))
			}
			return nil, nil
		}),
		k("Should Not Be String", "item, msg=None", "Fails if the given item is a string.", func(r *running.Runner, a *running.Bound) (any, error) {
			if _, ok := a.Get("item").(string); ok {
				return nil, defaultMsg(a.Get("msg"), fmt.Sprintf("'%s' is a string.", pyexpr.Str(a.Get("item"))))
			}
			return nil, nil
		}),
		k("Should Be Unicode String", "item, msg=None", "Fails if the given item is not a Unicode string.", func(r *running.Runner, a *running.Bound) (any, error) {
			if _, ok := a.Get("item").(string); !ok {
				return nil, defaultMsg(a.Get("msg"), fmt.Sprintf("'%s' is not a Unicode string.", pyexpr.Str(a.Get("item"))))
			}
			return nil, nil
		}),
		k("Should Be Byte String", "item, msg=None", "Fails if the given item is not a byte string.", func(r *running.Runner, a *running.Bound) (any, error) {
			if _, ok := a.Get("item").([]byte); !ok {
				return nil, defaultMsg(a.Get("msg"), fmt.Sprintf("'%s' is not a byte string.", pyexpr.Str(a.Get("item"))))
			}
			return nil, nil
		}),
		k("Should Be Lower Case", "string, msg=None", "Fails if the given string is not in lower case.", func(r *running.Runner, a *running.Bound) (any, error) {
			s := a.Str("string")
			if s != strings.ToLower(s) || s == strings.ToUpper(s) {
				return nil, defaultMsg(a.Get("msg"), fmt.Sprintf("'%s' is not lower case.", s))
			}
			return nil, nil
		}),
		k("Should Be Upper Case", "string, msg=None", "Fails if the given string is not in upper case.", func(r *running.Runner, a *running.Bound) (any, error) {
			s := a.Str("string")
			if s != strings.ToUpper(s) || s == strings.ToLower(s) {
				return nil, defaultMsg(a.Get("msg"), fmt.Sprintf("'%s' is not upper case.", s))
			}
			return nil, nil
		}),
		k("Should Be Title Case", "string, msg=None, exclude=None", "Fails if given string is not title.", func(r *running.Runner, a *running.Bound) (any, error) {
			s := a.Str("string")
			words := strings.Split(s, " ")
			for _, w := range words {
				rs := []rune(w)
				if len(rs) > 0 && unicode.IsLetter(rs[0]) && !unicode.IsUpper(rs[0]) {
					return nil, defaultMsg(a.Get("msg"), fmt.Sprintf("'%s' is not title case.", s))
				}
			}
			return nil, nil
		}),
	}
}
