package pyexpr

import (
	"math"
	"math/rand"
	"os"
	"path/filepath"
	"regexp"
	"runtime"
	"strings"
	"time"
)

func newMatch(re *regexp.Regexp, s string, loc []int) *Match {
	m := &Match{names: re.SubexpNames(), start: len([]rune(s[:loc[0]]))}
	for i := 0; i < len(loc)/2; i++ {
		if loc[2*i] < 0 {
			m.groups = append(m.groups, "")
			m.found = append(m.found, false)
			continue
		}
		m.groups = append(m.groups, s[loc[2*i]:loc[2*i+1]])
		m.found = append(m.found, true)
	}
	return m
}

func reFunc(name string) Callable {
	flagPos := map[string]int{"match": 2, "search": 2, "fullmatch": 2, "findall": 2, "split": 3, "sub": 4}[name]
	return func(args []any, kw map[string]any) (any, error) {
		need := 2
		if name == "sub" {
			need = 3
		}
		if len(args) < need {
			return nil, errorf("TypeError", "%s() missing required arguments", name)
		}
		flags := int64(0)
		if len(args) > flagPos {
			flags, _ = asInt(args[flagPos])
		}
		if f, ok := kw["flags"]; ok {
			flags, _ = asInt(f)
		}
		pattern := Str(args[0])
		switch name {
		case "match":
			pattern = `\A(?:` + pattern + `)`
		case "fullmatch":
			pattern = `\A(?:` + pattern + `)\z`
		}
		re, err := CompileRegexp(pattern, flags)
		if err != nil {
			return nil, err
		}
		switch name {
		case "match", "search", "fullmatch":
			s := Str(args[1])
			loc := re.FindStringSubmatchIndex(s)
			if loc == nil {
				return nil, nil
			}
			return newMatch(re, s, loc), nil
		case "findall":
			s := Str(args[1])
			var out []any
			for _, m := range re.FindAllStringSubmatch(s, -1) {
				switch len(m) {
				case 1:
					out = append(out, m[0])
				case 2:
					out = append(out, m[1])
				default:
					items := make([]any, len(m)-1)
					for i, g := range m[1:] {
						items[i] = g
					}
					out = append(out, &List{Items: items, Tuple: true})
				}
			}
			return &List{Items: out}, nil
		case "split":
			s := Str(args[1])
			max := int64(-1)
			if len(args) > 2 {
				if max, _ = asInt(args[2]); max == 0 {
					max = -1
				} else {
					max++
				}
			}
			return strList(re.Split(s, int(max))), nil
		}
		repl := Str(args[1])
		s := Str(args[2])
		count := int64(0)
		if len(args) > 3 {
			count, _ = asInt(args[3])
		}
		goRepl := regexp.MustCompile(`\\(\d+)|\\g<(\w+)>`).ReplaceAllString(strings.ReplaceAll(repl, "$", "$$"), "$${$1$2}")
		if count <= 0 {
			return re.ReplaceAllString(s, goRepl), nil
		}
		n := int64(0)
		return re.ReplaceAllStringFunc(s, func(m string) string {
			if n >= count {
				return m
			}
			n++
			loc := re.FindStringSubmatchIndex(m)
			return string(re.ExpandString(nil, goRepl, m, loc))
		}), nil
	}
}

var modules map[string]*Module

func init() {
	environ := func() *Dict {
		d := NewDict()
		for _, kv := range os.Environ() {
			k, v, _ := strings.Cut(kv, "=")
			d.Set(k, v)
		}
		return d
	}
	pathFn := func(f func(string) any) Callable {
		return fn1("path", func(v any) (any, error) { return f(Str(v)), nil })
	}
	modules = map[string]*Module{
		"datetime": datetimeModule(),
		"re": {Name: "re", Attrs: map[string]any{
			"match": reFunc("match"), "search": reFunc("search"), "fullmatch": reFunc("fullmatch"),
			"findall": reFunc("findall"), "split": reFunc("split"), "sub": reFunc("sub"),
			"escape":     fn1("escape", func(v any) (any, error) { return regexp.QuoteMeta(Str(v)), nil }),
			"IGNORECASE": int64(2), "I": int64(2), "MULTILINE": int64(8), "M": int64(8), "DOTALL": int64(16), "S": int64(16),
		}},
		"math": {Name: "math", Attrs: map[string]any{
			"pi": math.Pi, "e": math.E, "inf": math.Inf(1), "nan": math.NaN(),
			"floor": fn1("floor", func(v any) (any, error) { return mathInt(v, math.Floor) }),
			"ceil":  fn1("ceil", func(v any) (any, error) { return mathInt(v, math.Ceil) }),
			"trunc": fn1("trunc", func(v any) (any, error) { return mathInt(v, math.Trunc) }),
			"sqrt":  fn1("sqrt", func(v any) (any, error) { return mathFloat(v, math.Sqrt) }),
			"log10": fn1("log10", func(v any) (any, error) { return mathFloat(v, math.Log10) }),
			"fabs":  fn1("fabs", func(v any) (any, error) { return mathFloat(v, math.Abs) }),
			"isnan": fn1("isnan", func(v any) (any, error) {
				f, err := ToFloat(v)
				return err == nil && math.IsNaN(f.(float64)), err
			}),
		}},
		"os": {Name: "os", Attrs: map[string]any{
			"environ": environ(), "sep": string(filepath.Separator), "linesep": linesep(), "name": osName(),
			"getcwd": Callable(func([]any, map[string]any) (any, error) {
				wd, err := os.Getwd()
				return wd, err
			}),
			"getenv": Callable(func(args []any, _ map[string]any) (any, error) {
				if err := fixedArgs("getenv", args, 1, 2); err != nil {
					return nil, err
				}
				if v, ok := os.LookupEnv(Str(args[0])); ok {
					return v, nil
				}
				if len(args) == 2 {
					return args[1], nil
				}
				return nil, nil
			}),
			"path": &Module{Name: "os.path", Attrs: map[string]any{
				"join": Callable(func(args []any, _ map[string]any) (any, error) {
					parts := make([]string, len(args))
					for i, a := range args {
						parts[i] = Str(a)
					}
					return filepath.Join(parts...), nil
				}),
				"exists":   pathFn(func(p string) any { _, err := os.Stat(p); return err == nil }),
				"isfile":   pathFn(func(p string) any { st, err := os.Stat(p); return err == nil && !st.IsDir() }),
				"isdir":    pathFn(func(p string) any { st, err := os.Stat(p); return err == nil && st.IsDir() }),
				"basename": pathFn(func(p string) any { return filepath.Base(p) }),
				"dirname":  pathFn(func(p string) any { return filepath.Dir(p) }),
				"abspath":  pathFn(func(p string) any { a, _ := filepath.Abs(p); return a }),
				"normpath": pathFn(func(p string) any { return filepath.Clean(p) }),
				"sep":      string(filepath.Separator),
			}},
		}},
		"sys": {Name: "sys", Attrs: map[string]any{
			"platform":     sysPlatform(),
			"maxsize":      int64(math.MaxInt64),
			"version_info": &List{Items: []any{int64(3), int64(12), int64(0), "final", int64(0)}, Tuple: true},
		}},
		"string": {Name: "string", Attrs: map[string]any{
			"ascii_lowercase": "abcdefghijklmnopqrstuvwxyz", "ascii_uppercase": "ABCDEFGHIJKLMNOPQRSTUVWXYZ",
			"ascii_letters": "abcdefghijklmnopqrstuvwxyzABCDEFGHIJKLMNOPQRSTUVWXYZ", "digits": "0123456789",
			"hexdigits": "0123456789abcdefABCDEF", "punctuation": "!\"#$%&'()*+,-./:;<=>?@[\\]^_`{|}~",
			"whitespace": " \t\n\r\x0b\x0c",
		}},
		"time": {Name: "time", Attrs: map[string]any{
			"time": Callable(func([]any, map[string]any) (any, error) {
				return float64(time.Now().UnixNano()) / 1e9, nil
			}),
			"sleep": fn1("sleep", func(v any) (any, error) {
				secs, err := ToFloat(v)
				if err != nil {
					return nil, errorf("TypeError", "'%s' object cannot be interpreted as an integer", TypeName(v))
				}
				time.Sleep(time.Duration(secs.(float64) * float64(time.Second)))
				return nil, nil
			}),
		}},
		"random": {Name: "random", Attrs: map[string]any{
			"random": Callable(func([]any, map[string]any) (any, error) { return rand.Float64(), nil }),
			"randint": Callable(func(args []any, _ map[string]any) (any, error) {
				if err := fixedArgs("randint", args, 2, 2); err != nil {
					return nil, err
				}
				a, _ := asInt(args[0])
				b, _ := asInt(args[1])
				if b < a {
					return nil, errorf("ValueError", "empty range for randrange()")
				}
				span := uint64(b-a) + 1 // wraps to 0 for the full int64 range
				if span == 0 {
					return int64(rand.Uint64()), nil
				}
				return a + int64(rand.Uint64()%span), nil
			}),
			"choice": fn1("choice", func(v any) (any, error) {
				items, err := Iterate(v)
				if err != nil {
					return nil, err
				}
				if len(items) == 0 {
					return nil, errorf("IndexError", "Cannot choose from an empty sequence")
				}
				return items[rand.Intn(len(items))], nil
			}),
		}},
	}
}

func linesep() string {
	if runtime.GOOS == "windows" {
		return "\r\n"
	}
	return "\n"
}

func osName() string {
	if runtime.GOOS == "windows" {
		return "nt"
	}
	return "posix"
}

func mathInt(v any, f func(float64) float64) (any, error) {
	if i, ok := asInt(v); ok {
		return i, nil
	}
	x, err := ToFloat(v)
	if err != nil {
		return nil, err
	}
	return int64(f(x.(float64))), nil
}

func mathFloat(v any, f func(float64) float64) (any, error) {
	x, err := ToFloat(v)
	if err != nil {
		return nil, err
	}
	r := f(x.(float64))
	if math.IsNaN(r) && !math.IsNaN(x.(float64)) {
		return nil, errorf("ValueError", "math domain error")
	}
	return r, nil
}

func stdModule(name string) *Module { return modules[name] }

// StdModule returns a standard module available to expressions, if supported.
func StdModule(name string) (*Module, bool) {
	m, ok := modules[name]
	return m, ok
}

func sysPlatform() string {
	switch runtime.GOOS {
	case "windows":
		return "win32"
	case "darwin", "linux":
		return runtime.GOOS
	}
	return runtime.GOOS
}
