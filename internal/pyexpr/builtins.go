package pyexpr

import (
	"math"
	"regexp"
	"strconv"
	"strings"
	"unicode"
)

func fixedArgs(name string, args []any, min, max int) error {
	if len(args) < min || len(args) > max {
		if min == max {
			return errorf("TypeError", "%s() takes exactly %d argument(s) (%d given)", name, min, len(args))
		}
		return errorf("TypeError", "%s() takes from %d to %d arguments (%d given)", name, min, max, len(args))
	}
	return nil
}

func fn1(name string, f func(any) (any, error)) Callable {
	return func(args []any, _ map[string]any) (any, error) {
		if err := fixedArgs(name, args, 1, 1); err != nil {
			return nil, err
		}
		return f(args[0])
	}
}

var builtins map[string]any

func init() {
	builtins = map[string]any{
		"__import__": fn1("__import__", func(v any) (any, error) {
			name, ok := v.(string)
			if !ok {
				return nil, errorf("TypeError", "__import__() argument 1 must be str, not %s", TypeName(v))
			}
			if m, ok := StdModule(name); ok {
				return m, nil
			}
			return nil, errorf("ModuleNotFoundError", "No module named '%s'", name)
		}),
		"len": fn1("len", func(v any) (any, error) {
			n, err := Len(v)
			return int64(n), err
		}),
		"str": Callable(func(args []any, _ map[string]any) (any, error) {
			if len(args) == 0 {
				return "", nil
			}
			return Str(args[0]), nil
		}),
		"repr": fn1("repr", func(v any) (any, error) { return Repr(v), nil }),
		"int": Callable(func(args []any, kw map[string]any) (any, error) {
			if len(args) == 0 {
				return int64(0), nil
			}
			base := int64(10)
			if len(args) > 1 {
				base, _ = asInt(args[1])
			}
			if b, ok := kw["base"]; ok {
				base, _ = asInt(b)
			}
			return ToInt(args[0], int(base))
		}),
		"float": Callable(func(args []any, _ map[string]any) (any, error) {
			if len(args) == 0 {
				return 0.0, nil
			}
			return ToFloat(args[0])
		}),
		"bool": Callable(func(args []any, _ map[string]any) (any, error) {
			return len(args) > 0 && Truthy(args[0]), nil
		}),
		"list":  Callable(func(args []any, _ map[string]any) (any, error) { return seqFrom(args, false) }),
		"bytes": Callable(func(args []any, _ map[string]any) (any, error) { return bytesFrom(args) }),
		"tuple": Callable(func(args []any, _ map[string]any) (any, error) { return seqFrom(args, true) }),
		"set": Callable(func(args []any, _ map[string]any) (any, error) {
			l, err := seqFrom(args, false)
			if err != nil {
				return nil, err
			}
			for _, it := range l.(*List).Items {
				if err := checkHashable(it); err != nil {
					return nil, err
				}
			}
			return NewSet(false, l.(*List).Items...), nil
		}),
		"frozenset": Callable(func(args []any, _ map[string]any) (any, error) {
			l, err := seqFrom(args, false)
			if err != nil {
				return nil, err
			}
			for _, it := range l.(*List).Items {
				if err := checkHashable(it); err != nil {
					return nil, err
				}
			}
			return NewSet(true, l.(*List).Items...), nil
		}),
		"dict": Callable(func(args []any, kw map[string]any) (any, error) {
			d := NewDict()
			if len(args) > 0 {
				if err := dictUpdate(d, args[0]); err != nil {
					return nil, err
				}
			}
			for _, k := range sortedKeys(kw) {
				d.Set(k, kw[k])
			}
			return d, nil
		}),
		"abs": fn1("abs", func(v any) (any, error) {
			switch x := v.(type) {
			case int64:
				if x < 0 {
					return -x, nil
				}
				return x, nil
			case float64:
				return math.Abs(x), nil
			case bool:
				return boolInt(x), nil
			}
			return nil, errorf("TypeError", "bad operand type for abs(): '%s'", TypeName(v))
		}),
		"min": Callable(func(args []any, kw map[string]any) (any, error) { return minMax(args, kw, -1) }),
		"max": Callable(func(args []any, kw map[string]any) (any, error) { return minMax(args, kw, 1) }),
		"sum": Callable(func(args []any, _ map[string]any) (any, error) {
			if err := fixedArgs("sum", args, 1, 2); err != nil {
				return nil, err
			}
			items, err := Iterate(args[0])
			if err != nil {
				return nil, err
			}
			var total any = int64(0)
			if len(args) == 2 {
				total = args[1]
			}
			for _, it := range items {
				if total, err = BinaryOp("+", total, it); err != nil {
					return nil, err
				}
			}
			return total, nil
		}),
		"sorted": Callable(func(args []any, kw map[string]any) (any, error) {
			if err := fixedArgs("sorted", args, 1, 1); err != nil {
				return nil, err
			}
			items, err := Iterate(args[0])
			if err != nil {
				return nil, err
			}
			return sortList(append([]any{}, items...), kw)
		}),
		"reversed": fn1("reversed", func(v any) (any, error) {
			items, err := Iterate(v)
			if err != nil {
				return nil, err
			}
			out := make([]any, len(items))
			for i, it := range items {
				out[len(items)-1-i] = it
			}
			return &List{Items: out}, nil
		}),
		"range": Callable(func(args []any, _ map[string]any) (any, error) {
			if err := fixedArgs("range", args, 1, 3); err != nil {
				return nil, err
			}
			var nums []int64
			for _, a := range args {
				n, ok := asInt(a)
				if !ok {
					return nil, errorf("TypeError", "'%s' object cannot be interpreted as an integer", TypeName(a))
				}
				nums = append(nums, n)
			}
			start, stop, step := int64(0), nums[0], int64(1)
			if len(nums) > 1 {
				start, stop = nums[0], nums[1]
			}
			if len(nums) > 2 {
				step = nums[2]
			}
			if step == 0 {
				return nil, errorf("ValueError", "range() arg 3 must not be zero")
			}
			var out []any
			for i := start; (step > 0 && i < stop) || (step < 0 && i > stop); i += step {
				out = append(out, i)
			}
			return &List{Items: out}, nil
		}),
		"enumerate": Callable(func(args []any, kw map[string]any) (any, error) {
			if err := fixedArgs("enumerate", args, 1, 2); err != nil {
				return nil, err
			}
			items, err := Iterate(args[0])
			if err != nil {
				return nil, err
			}
			start := int64(0)
			if len(args) == 2 {
				start, _ = asInt(args[1])
			}
			if s, ok := kw["start"]; ok {
				start, _ = asInt(s)
			}
			out := make([]any, len(items))
			for i, it := range items {
				out[i] = &List{Items: []any{start + int64(i), it}, Tuple: true}
			}
			return &List{Items: out}, nil
		}),
		"zip": Callable(func(args []any, _ map[string]any) (any, error) {
			var seqs [][]any
			n := -1
			for _, a := range args {
				items, err := Iterate(a)
				if err != nil {
					return nil, err
				}
				seqs = append(seqs, items)
				if n < 0 || len(items) < n {
					n = len(items)
				}
			}
			var out []any
			for i := 0; i < n; i++ {
				row := make([]any, len(seqs))
				for j := range seqs {
					row[j] = seqs[j][i]
				}
				out = append(out, &List{Items: row, Tuple: true})
			}
			return &List{Items: out}, nil
		}),
		"any": fn1("any", func(v any) (any, error) {
			items, err := Iterate(v)
			for _, it := range items {
				if Truthy(it) {
					return true, nil
				}
			}
			return false, err
		}),
		"all": fn1("all", func(v any) (any, error) {
			items, err := Iterate(v)
			for _, it := range items {
				if !Truthy(it) {
					return false, nil
				}
			}
			return err == nil, err
		}),
		"round": Callable(func(args []any, _ map[string]any) (any, error) {
			if err := fixedArgs("round", args, 1, 2); err != nil {
				return nil, err
			}
			if _, _, ok := numeric(args[0]); !ok {
				return nil, errorf("TypeError", "type %s doesn't define __round__ method", TypeName(args[0]))
			}
			f, _ := ToFloat(args[0])
			if len(args) == 1 || args[1] == nil {
				return int64(math.RoundToEven(f.(float64))), nil
			}
			nd, _ := asInt(args[1])
			var r float64
			if nd >= 0 {
				r, _ = strconv.ParseFloat(strconv.FormatFloat(f.(float64), 'f', int(nd), 64), 64)
			} else {
				p := math.Pow(10, float64(-nd))
				r = math.RoundToEven(f.(float64)/p) * p
			}
			if _, isInt := args[0].(int64); isInt {
				return int64(r), nil
			}
			return r, nil
		}),
		"isinstance": Callable(func(args []any, _ map[string]any) (any, error) {
			if err := fixedArgs("isinstance", args, 2, 2); err != nil {
				return nil, err
			}
			types := []any{args[1]}
			if l, ok := args[1].(*List); ok {
				types = l.Items
			}
			for _, t := range types {
				if tt, ok := t.(*Type); ok && (tt.Name == TypeName(args[0]) || tt.Name == "int" && TypeName(args[0]) == "bool") {
					return true, nil
				}
			}
			return false, nil
		}),
		"type": fn1("type", func(v any) (any, error) { return TypeOf(v), nil }),
		"chr": fn1("chr", func(v any) (any, error) {
			n, ok := asInt(v)
			if !ok {
				return nil, errorf("TypeError", "an integer is required")
			}
			return string(rune(n)), nil
		}),
		"ord": fn1("ord", func(v any) (any, error) {
			s, ok := v.(string)
			if !ok || len([]rune(s)) != 1 {
				return nil, errorf("TypeError", "ord() expected a character")
			}
			return int64([]rune(s)[0]), nil
		}),
		"hex": fn1("hex", func(v any) (any, error) {
			n, _ := asInt(v)
			if n < 0 {
				return "-0x" + strconv.FormatInt(-n, 16), nil
			}
			return "0x" + strconv.FormatInt(n, 16), nil
		}),
		"format": Callable(func(args []any, _ map[string]any) (any, error) {
			if err := fixedArgs("format", args, 1, 2); err != nil {
				return nil, err
			}
			spec := ""
			if len(args) == 2 {
				spec = Str(args[1])
			}
			return FormatSpec(args[0], spec)
		}),
	}
	for name, f := range extraBuiltins() {
		builtins[name] = f
	}
	for _, name := range []string{"int", "float", "str", "bool", "list", "tuple", "dict", "set", "frozenset", "bytes"} {
		t := &Type{Name: name, ctor: builtins[name].(Callable)}
		builtinTypes[name] = t
		builtins[name] = t
	}
	builtins["True"], builtins["False"], builtins["None"] = true, false, nil
}

var builtinTypes = map[string]*Type{}

// Type is a Python type object: callable when it is a builtin constructor,
// with __name__, and equal to itself so that type(x) == list works.
type Type struct {
	Name string
	ctor Callable
}

// TypeOf is the builtin type(): builtin types are singletons.
func TypeOf(v any) *Type {
	name := TypeName(v)
	if t, ok := builtinTypes[name]; ok {
		return t
	}
	return &Type{Name: name}
}

// GetAttr implements Object.
func (t *Type) GetAttr(name string) (any, error) {
	switch name {
	case "__name__", "__qualname__":
		return t.Name, nil
	}
	return nil, errorf("AttributeError", "type object '%s' has no attribute '%s'", t.Name, name)
}

// Call implements Object.
func (t *Type) Call(args []any, kwargs map[string]any) (any, error) {
	if t.ctor == nil {
		return nil, errorf("TypeError", "cannot create '%s' instances", t.Name)
	}
	return t.ctor(args, kwargs)
}

// TypeName implements Object.
func (t *Type) TypeName() string { return "type" }

// String is the Python repr of a type.
func (t *Type) String() string { return "<class '" + t.Name + "'>" }

func sortedKeys(m map[string]any) []string {
	keys := make([]string, 0, len(m))
	for k := range m {
		keys = append(keys, k)
	}
	items := make([]any, len(keys))
	for i, k := range keys {
		items[i] = k
	}
	_ = SortValues(items)
	for i := range items {
		keys[i] = items[i].(string)
	}
	return keys
}

func seqFrom(args []any, tuple bool) (any, error) {
	if len(args) == 0 {
		return &List{Tuple: tuple}, nil
	}
	items, err := Iterate(args[0])
	if err != nil {
		return nil, err
	}
	return &List{Items: append([]any{}, items...), Tuple: tuple}, nil
}

func dictUpdate(d *Dict, src any) error {
	if other, ok := src.(*Dict); ok {
		for _, k := range other.keys {
			v, _ := other.Get(k)
			d.Set(k, v)
		}
		return nil
	}
	items, err := Iterate(src)
	if err != nil {
		return err
	}
	for _, it := range items {
		pair, err := Iterate(it)
		if err != nil || len(pair) != 2 {
			return errorf("ValueError", "dictionary update sequence element has wrong length")
		}
		d.Set(pair[0], pair[1])
	}
	return nil
}

func minMax(args []any, kw map[string]any, dir int) (any, error) {
	items := args
	if len(args) == 1 {
		var err error
		if items, err = Iterate(args[0]); err != nil {
			return nil, err
		}
	}
	if len(items) == 0 {
		if d, ok := kw["default"]; ok {
			return d, nil
		}
		return nil, errorf("ValueError", "arg is an empty sequence")
	}
	key := kw["key"]
	best := items[0]
	bestKey, err := applyKey(key, best)
	if err != nil {
		return nil, err
	}
	for _, it := range items[1:] {
		k, err := applyKey(key, it)
		if err != nil {
			return nil, err
		}
		c, err := Compare(k, bestKey)
		if err != nil {
			return nil, err
		}
		if c*dir > 0 {
			best, bestKey = it, k
		}
	}
	return best, nil
}

func applyKey(key, v any) (any, error) {
	if key == nil {
		return v, nil
	}
	return Call(key, []any{v}, nil)
}

func sortList(items []any, kw map[string]any) (any, error) {
	key := kw["key"]
	keys := make([]any, len(items))
	for i, it := range items {
		k, err := applyKey(key, it)
		if err != nil {
			return nil, err
		}
		keys[i] = &List{Items: []any{k, int64(i)}, Tuple: true}
	}
	if err := SortValues(keys); err != nil {
		return nil, err
	}
	out := make([]any, len(items))
	for i, k := range keys {
		idx := k.(*List).Items[1].(int64)
		out[i] = items[idx]
	}
	if Truthy(kw["reverse"]) {
		for i, j := 0, len(out)-1; i < j; i, j = i+1, j-1 {
			out[i], out[j] = out[j], out[i]
		}
	}
	return &List{Items: out}, nil
}

// Len implements len().
func Len(v any) (int, error) {
	switch x := v.(type) {
	case string:
		return len([]rune(x)), nil
	case []byte:
		return len(x), nil
	case *List:
		return len(x.Items), nil
	case *Dict:
		return x.Len(), nil
	case Sized:
		return x.PyLen()
	}
	return 0, errorf("TypeError", "object of type '%s' has no len()", TypeName(v))
}

// Sized objects (foreign objects) support len().
type Sized interface {
	PyLen() (int, error)
}

// ToInt mirrors Python int(value, base).
func ToInt(v any, base int) (any, error) {
	switch x := v.(type) {
	case bool:
		return boolInt(x), nil
	case int64:
		return x, nil
	case float64:
		if math.IsInf(x, 0) || math.IsNaN(x) {
			return nil, errorf("OverflowError", "cannot convert float infinity to integer")
		}
		return int64(x), nil
	case string:
		s := strings.ReplaceAll(strings.TrimSpace(x), "_", "")
		if base == 0 || base == 16 || base == 8 || base == 2 {
			low := strings.ToLower(strings.TrimLeft(s, "+-"))
			if strings.HasPrefix(low, "0x") || strings.HasPrefix(low, "0o") || strings.HasPrefix(low, "0b") {
				if base == 0 {
					base = map[byte]int{'x': 16, 'o': 8, 'b': 2}[low[1]]
				}
				sign := ""
				if strings.HasPrefix(s, "-") {
					sign = "-"
				}
				s = sign + low[2:]
			}
		}
		if base == 0 {
			base = 10
		}
		n, err := strconv.ParseInt(s, base, 64)
		if err != nil {
			return nil, errorf("ValueError", "invalid literal for int() with base %d: %s", base, Repr(x))
		}
		return n, nil
	}
	return nil, errorf("TypeError", "int() argument must be a string, a bytes-like object or a real number, not '%s'", TypeName(v))
}

// ToFloat mirrors Python float(value).
func ToFloat(v any) (any, error) {
	switch x := v.(type) {
	case bool:
		return float64(boolInt(x)), nil
	case int64:
		return float64(x), nil
	case float64:
		return x, nil
	case string:
		s := strings.ToLower(strings.ReplaceAll(strings.TrimSpace(x), "_", ""))
		switch strings.TrimLeft(s, "+-") {
		case "inf", "infinity":
			if strings.HasPrefix(s, "-") {
				return math.Inf(-1), nil
			}
			return math.Inf(1), nil
		case "nan":
			return math.NaN(), nil
		}
		f, err := strconv.ParseFloat(s, 64)
		if err != nil {
			return nil, errorf("ValueError", "could not convert string to float: %s", Repr(x))
		}
		return f, nil
	}
	return nil, errorf("TypeError", "float() argument must be a string or a real number, not '%s'", TypeName(v))
}

func percentFormat(format string, arg any) (any, error) {
	var args []any
	if l, ok := arg.(*List); ok && l.Tuple {
		args = l.Items
	} else {
		args = []any{arg}
	}
	var b strings.Builder
	n := 0
	for i := 0; i < len(format); i++ {
		if format[i] != '%' {
			b.WriteByte(format[i])
			continue
		}
		j := i + 1
		for j < len(format) && strings.ContainsRune("-+ 0#.123456789", rune(format[j])) {
			j++
		}
		if j >= len(format) {
			return nil, errorf("ValueError", "incomplete format")
		}
		verb := format[j]
		if verb == '%' {
			b.WriteByte('%')
			i = j
			continue
		}
		if n >= len(args) {
			return nil, errorf("TypeError", "not enough arguments for format string")
		}
		flags := format[i+1 : j]
		if strings.Contains(flags, "-") {
			flags = "<" + strings.ReplaceAll(flags, "-", "")
		}
		a := args[n]
		n++
		switch verb {
		case 's', 'r':
			text := Str(a)
			if verb == 'r' {
				text = Repr(a)
			}
			s, err := FormatSpec(text, flags)
			if err != nil {
				return nil, err
			}
			b.WriteString(s)
		case 'd', 'i':
			if _, _, ok := numeric(a); !ok {
				return nil, errorf("TypeError", "%%%c format: a real number is required, not %s", verb, TypeName(a))
			}
			iv, _ := ToInt(a, 10)
			s, err := FormatSpec(iv, flags+"d")
			if err != nil {
				return nil, err
			}
			b.WriteString(s)
		case 'f', 'e', 'g', 'x', 'X', 'o':
			s, err := FormatSpec(a, flags+string(verb))
			if err != nil {
				return nil, err
			}
			b.WriteString(s)
		default:
			return nil, errorf("ValueError", "unsupported format character '%c'", verb)
		}
		i = j
	}
	if n < len(args) {
		return nil, errorf("TypeError", "not all arguments converted during string formatting")
	}
	return b.String(), nil
}

var specRe = regexp.MustCompile(`^(?:(.)?([<>^=]))?([+\- ])?(#)?(0)?(\d+)?([,_])?(?:\.(\d+))?([bcdeEfFgGnosxX%])?$`)

// FormatSpec implements the Python format-specification mini-language subset.
func FormatSpec(v any, spec string) (string, error) {
	m := specRe.FindStringSubmatch(spec)
	if m == nil {
		return "", errorf("ValueError", "Invalid format specifier '%s'", spec)
	}
	fill, align, sign, zero, width, group, prec, typ := m[1], m[2], m[3], m[5], m[6], m[7], m[8], m[9]
	var body string
	switch typ {
	case "", "s":
		if typ == "" {
			if f, ok := v.(float64); ok && prec != "" {
				p, _ := strconv.Atoi(prec)
				body = strconv.FormatFloat(f, 'g', p, 64)
				break
			}
			if _, isStr := v.(string); !isStr && align == "" {
				if _, _, num := numeric(v); num {
					align = ">"
				}
			}
		}
		body = Str(v)
		if prec != "" && typ == "s" {
			p, _ := strconv.Atoi(prec)
			if r := []rune(body); len(r) > p {
				body = string(r[:p])
			}
		}
	case "d", "n":
		n, ok := asInt(v)
		if !ok {
			return "", errorf("ValueError", "Unknown format code 'd' for object of type '%s'", TypeName(v))
		}
		body = strconv.FormatInt(n, 10)
	case "x", "X", "o", "b":
		n, _ := asInt(v)
		base := map[string]int{"x": 16, "X": 16, "o": 8, "b": 2}[typ]
		body = strconv.FormatInt(n, base)
		if typ == "X" {
			body = strings.ToUpper(body)
		}
		if m[4] != "" {
			body = "0" + strings.ToLower(typ) + body
		}
	case "c":
		n, _ := asInt(v)
		body = string(rune(n))
	default:
		fv, err := ToFloat(v)
		if err != nil {
			return "", err
		}
		f := fv.(float64)
		p := 6
		if prec != "" {
			p, _ = strconv.Atoi(prec)
		}
		switch typ {
		case "%":
			body = strconv.FormatFloat(f*100, 'f', p, 64) + "%"
		case "e", "E":
			body = strconv.FormatFloat(f, 'e', p, 64)
			if typ == "E" {
				body = strings.ToUpper(body)
			}
		case "g", "G":
			body = strconv.FormatFloat(f, 'g', p, 64)
		default:
			body = strconv.FormatFloat(f, 'f', p, 64)
		}
	}
	if group != "" {
		neg := strings.HasPrefix(body, "-")
		intPart, frac, _ := strings.Cut(strings.TrimPrefix(body, "-"), ".")
		var parts []string
		for len(intPart) > 3 {
			parts = append([]string{intPart[len(intPart)-3:]}, parts...)
			intPart = intPart[:len(intPart)-3]
		}
		parts = append([]string{intPart}, parts...)
		body = strings.Join(parts, group)
		if frac != "" {
			body += "." + frac
		}
		if neg {
			body = "-" + body
		}
	}
	if sign == "+" && !strings.HasPrefix(body, "-") {
		if _, _, num := numeric(v); num {
			body = "+" + body
		}
	} else if sign == " " && !strings.HasPrefix(body, "-") {
		body = " " + body
	}
	w, _ := strconv.Atoi(width)
	if zero != "" && fill == "" && align == "" {
		fill, align = "0", "="
	}
	if align == "" && typ != "" && typ != "s" && typ != "c" {
		align = ">"
	}
	if fill == "" {
		fill = " "
	}
	pad := w - len([]rune(body))
	if pad <= 0 {
		return body, nil
	}
	padding := strings.Repeat(fill, pad)
	switch align {
	case ">":
		return padding + body, nil
	case "^":
		left := strings.Repeat(fill, pad/2)
		return left + body + strings.Repeat(fill, pad-pad/2), nil
	case "=":
		if strings.HasPrefix(body, "-") || strings.HasPrefix(body, "+") {
			return body[:1] + padding + body[1:], nil
		}
		return padding + body, nil
	}
	return body + padding, nil
}

func method(name string, f func(args []any, kw map[string]any) (any, error)) Callable {
	_ = name
	return f
}

// GetAttr resolves value.name for supported value types.
func GetAttr(v any, name string) (any, error) {
	if o, ok := v.(Object); ok {
		return o.GetAttr(name)
	}
	switch x := v.(type) {
	case *Module:
		if a, ok := x.Attrs[name]; ok {
			return a, nil
		}
		return nil, errorf("AttributeError", "module '%s' has no attribute '%s'", x.Name, name)
	case string:
		if m := stringMethod(x, name); m != nil {
			return m, nil
		}
	case *List:
		if m := listMethod(x, name); m != nil {
			return m, nil
		}
	case *Dict:
		if m := dictMethod(x, name); m != nil {
			return m, nil
		}
		if val, ok := x.Get(name); ok && x.Dot {
			return val, nil
		}
	case *Match:
		if m := x.method(name); m != nil {
			return m, nil
		}
	case float64:
		if name == "is_integer" {
			return method(name, func([]any, map[string]any) (any, error) { return x == math.Trunc(x), nil }), nil
		}
		if name == "real" {
			return x, nil
		}
	case int64:
		if name == "real" {
			return x, nil
		}
	}
	switch name {
	case "__len__":
		if _, err := Len(v); err == nil {
			return method(name, func([]any, map[string]any) (any, error) {
				n, err := Len(v)
				return int64(n), err
			}), nil
		}
	case "__str__":
		return method(name, func([]any, map[string]any) (any, error) { return Str(v), nil }), nil
	case "__repr__":
		return method(name, func([]any, map[string]any) (any, error) { return Repr(v), nil }), nil
	}
	return nil, errorf("AttributeError", "'%s' object has no attribute '%s'", TypeName(v), name)
}

func strArg(args []any, i int, def string) string {
	if i < len(args) && args[i] != nil {
		return Str(args[i])
	}
	return def
}

func stringMethod(s, name string) Callable {
	simple := map[string]func() any{
		"lower":      func() any { return strings.ToLower(s) },
		"upper":      func() any { return strings.ToUpper(s) },
		"title":      func() any { return pyTitle(s) },
		"capitalize": func() any { return capitalize(s) },
		"swapcase": func() any {
			return strings.Map(func(r rune) rune {
				if unicode.IsUpper(r) {
					return unicode.ToLower(r)
				}
				return unicode.ToUpper(r)
			}, s)
		},
		"casefold": func() any { return strings.ToLower(s) },
		"isdigit": func() any {
			return s != "" && strings.IndexFunc(s, func(r rune) bool { return !unicode.IsDigit(r) }) < 0
		},
		"isnumeric": func() any {
			return s != "" && strings.IndexFunc(s, func(r rune) bool { return !unicode.IsNumber(r) }) < 0
		},
		"isdecimal": func() any {
			return s != "" && strings.IndexFunc(s, func(r rune) bool { return !unicode.IsDigit(r) }) < 0
		},
		"isalpha": func() any {
			return s != "" && strings.IndexFunc(s, func(r rune) bool { return !unicode.IsLetter(r) }) < 0
		},
		"isalnum": func() any {
			return s != "" && strings.IndexFunc(s, func(r rune) bool { return !unicode.IsLetter(r) && !unicode.IsNumber(r) }) < 0
		},
		"isspace":    func() any { return s != "" && strings.TrimSpace(s) == "" },
		"islower":    func() any { return strings.ToLower(s) == s && strings.ToUpper(s) != s },
		"isupper":    func() any { return strings.ToUpper(s) == s && strings.ToLower(s) != s },
		"splitlines": func() any { return strList(splitLines(s)) },
		"encode":     func() any { return []byte(s) },
	}
	if f, ok := simple[name]; ok {
		return func(args []any, _ map[string]any) (any, error) { return f(), nil }
	}
	switch name {
	case "strip", "lstrip", "rstrip":
		return func(args []any, _ map[string]any) (any, error) {
			cut := strArg(args, 0, "")
			trim := map[string]func(string, string) string{"strip": strings.Trim, "lstrip": strings.TrimLeft, "rstrip": strings.TrimRight}[name]
			if cut == "" && (len(args) == 0 || args[0] == nil) {
				return trim(s, " \t\n\r\v\f"), nil
			}
			return trim(s, cut), nil
		}
	case "split", "rsplit":
		return func(args []any, kw map[string]any) (any, error) {
			sep := strArg(args, 0, "")
			if v, ok := kw["sep"]; ok && v != nil {
				sep = Str(v)
			}
			max := int64(-1)
			if len(args) > 1 {
				max, _ = asInt(args[1])
			}
			if v, ok := kw["maxsplit"]; ok {
				max, _ = asInt(v)
			}
			if sep == "" {
				fields := strings.Fields(s)
				if max >= 0 && int64(len(fields)) > max+1 {
					if name == "rsplit" {
						return strList(rsplitWhitespace(s, int(max))), nil
					}
					fields = splitWhitespaceN(s, int(max))
				}
				return strList(fields), nil
			}
			if name == "rsplit" && max >= 0 {
				parts := strings.Split(s, sep)
				if int64(len(parts)) > max+1 {
					head := strings.Join(parts[:len(parts)-int(max)], sep)
					return strList(append([]string{head}, parts[len(parts)-int(max):]...)), nil
				}
				return strList(parts), nil
			}
			return strList(strings.SplitN(s, sep, int(max+1)-boolToInt(max < 0))), nil
		}
	case "join":
		return func(args []any, _ map[string]any) (any, error) {
			if err := fixedArgs("join", args, 1, 1); err != nil {
				return nil, err
			}
			items, err := Iterate(args[0])
			if err != nil {
				return nil, err
			}
			parts := make([]string, len(items))
			for i, it := range items {
				str, ok := it.(string)
				if !ok {
					return nil, errorf("TypeError", "sequence item %d: expected str instance, %s found", i, TypeName(it))
				}
				parts[i] = str
			}
			return strings.Join(parts, s), nil
		}
	case "replace":
		return func(args []any, _ map[string]any) (any, error) {
			if err := fixedArgs("replace", args, 2, 3); err != nil {
				return nil, err
			}
			n := int64(-1)
			if len(args) == 3 {
				n, _ = asInt(args[2])
			}
			return strings.Replace(s, Str(args[0]), Str(args[1]), int(n)), nil
		}
	case "startswith", "endswith":
		return func(args []any, _ map[string]any) (any, error) {
			if err := fixedArgs(name, args, 1, 1); err != nil {
				return nil, err
			}
			candidates := []any{args[0]}
			if l, ok := args[0].(*List); ok {
				candidates = l.Items
			}
			for _, c := range candidates {
				if name == "startswith" && strings.HasPrefix(s, Str(c)) || name == "endswith" && strings.HasSuffix(s, Str(c)) {
					return true, nil
				}
			}
			return false, nil
		}
	case "find", "index", "rfind", "rindex", "count":
		return func(args []any, _ map[string]any) (any, error) {
			if err := fixedArgs(name, args, 1, 1); err != nil {
				return nil, err
			}
			sub := Str(args[0])
			var i int
			switch name {
			case "count":
				if sub == "" {
					return int64(len([]rune(s)) + 1), nil
				}
				return int64(strings.Count(s, sub)), nil
			case "find", "index":
				i = strings.Index(s, sub)
			default:
				i = strings.LastIndex(s, sub)
			}
			if i < 0 {
				if strings.HasSuffix(name, "index") {
					return nil, errorf("ValueError", "substring not found")
				}
				return int64(-1), nil
			}
			return int64(len([]rune(s[:i]))), nil
		}
	case "zfill", "center", "ljust", "rjust":
		return func(args []any, _ map[string]any) (any, error) {
			if err := fixedArgs(name, args, 1, 2); err != nil {
				return nil, err
			}
			w, _ := asInt(args[0])
			fill := strArg(args, 1, " ")
			spec := map[string]string{"center": "^", "ljust": "<", "rjust": ">"}[name]
			if name == "zfill" {
				n := int(w) - len([]rune(s))
				if n <= 0 {
					return s, nil
				}
				if strings.HasPrefix(s, "-") || strings.HasPrefix(s, "+") {
					return s[:1] + strings.Repeat("0", n) + s[1:], nil
				}
				return strings.Repeat("0", n) + s, nil
			}
			return FormatSpec(s, fill+spec+strconv.FormatInt(w, 10))
		}
	case "format":
		return func(args []any, kw map[string]any) (any, error) { return strFormat(s, args, kw) }
	case "partition":
		return func(args []any, _ map[string]any) (any, error) {
			sep := strArg(args, 0, "")
			a, b, found := strings.Cut(s, sep)
			if !found {
				return &List{Items: []any{s, "", ""}, Tuple: true}, nil
			}
			return &List{Items: []any{a, sep, b}, Tuple: true}, nil
		}
	case "removeprefix":
		return func(args []any, _ map[string]any) (any, error) {
			return strings.TrimPrefix(s, strArg(args, 0, "")), nil
		}
	case "removesuffix":
		return func(args []any, _ map[string]any) (any, error) {
			return strings.TrimSuffix(s, strArg(args, 0, "")), nil
		}
	}
	return nil
}

func boolToInt(b bool) int {
	if b {
		return 1
	}
	return 0
}

func splitWhitespaceN(s string, max int) []string {
	var out []string
	rest := strings.TrimLeft(s, " \t\n\r\v\f")
	for len(out) < max && rest != "" {
		i := strings.IndexAny(rest, " \t\n\r\v\f")
		if i < 0 {
			break
		}
		out = append(out, rest[:i])
		rest = strings.TrimLeft(rest[i:], " \t\n\r\v\f")
	}
	if rest != "" {
		out = append(out, rest)
	}
	return out
}

func rsplitWhitespace(s string, max int) []string {
	fields := strings.Fields(s)
	if len(fields) <= max+1 {
		return fields
	}
	tail := fields[len(fields)-max:]
	rest := strings.TrimRight(s, " \t\n\r\v\f")
	for range tail {
		rest = strings.TrimRight(rest[:strings.LastIndexAny(rest, " \t\n\r\v\f")+1], " \t\n\r\v\f")
	}
	return append([]string{strings.TrimLeft(rest, " \t\n\r\v\f")}, tail...)
}

func splitLines(s string) []string {
	s = strings.ReplaceAll(s, "\r\n", "\n")
	s = strings.ReplaceAll(s, "\r", "\n")
	if s == "" {
		return nil
	}
	return strings.Split(strings.TrimSuffix(s, "\n"), "\n")
}

func strList(items []string) *List {
	out := make([]any, len(items))
	for i, s := range items {
		out[i] = s
	}
	return &List{Items: out}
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

func capitalize(s string) string {
	r := []rune(strings.ToLower(s))
	if len(r) > 0 {
		r[0] = unicode.ToUpper(r[0])
	}
	return string(r)
}

func strFormat(s string, args []any, kw map[string]any) (any, error) {
	var b strings.Builder
	auto := 0
	for i := 0; i < len(s); i++ {
		c := s[i]
		if (c == '{' || c == '}') && i+1 < len(s) && s[i+1] == c {
			b.WriteByte(c)
			i++
			continue
		}
		if c != '{' {
			b.WriteByte(c)
			continue
		}
		j := strings.IndexByte(s[i:], '}')
		if j < 0 {
			return nil, errorf("ValueError", "Single '{' encountered in format string")
		}
		field := s[i+1 : i+j]
		spec := ""
		if k := strings.IndexByte(field, ':'); k >= 0 {
			field, spec = field[:k], field[k+1:]
		}
		var v any
		if field == "" {
			if auto >= len(args) {
				return nil, errorf("IndexError", "Replacement index %d out of range for positional args tuple", auto)
			}
			v = args[auto]
			auto++
		} else if n, err := strconv.Atoi(field); err == nil {
			if n >= len(args) {
				return nil, errorf("IndexError", "Replacement index %d out of range for positional args tuple", n)
			}
			v = args[n]
		} else {
			var ok bool
			if v, ok = kw[field]; !ok {
				return nil, errorf("KeyError", "%s", Repr(field))
			}
		}
		out, err := FormatSpec(v, spec)
		if err != nil {
			return nil, err
		}
		b.WriteString(out)
		i += j
	}
	return b.String(), nil
}

func listMethod(l *List, name string) Callable {
	switch name {
	case "index", "count":
		return func(args []any, _ map[string]any) (any, error) {
			if err := fixedArgs(name, args, 1, 1); err != nil {
				return nil, err
			}
			n := int64(0)
			for i, it := range l.Items {
				if Equal(it, args[0]) {
					if name == "index" {
						return int64(i), nil
					}
					n++
				}
			}
			if name == "index" {
				return nil, errorf("ValueError", "%s is not in list", Repr(args[0]))
			}
			return n, nil
		}
	}
	if l.Tuple {
		return nil
	}
	switch name {
	case "append":
		return func(args []any, _ map[string]any) (any, error) {
			if err := fixedArgs(name, args, 1, 1); err != nil {
				return nil, err
			}
			l.Items = append(l.Items, args[0])
			return nil, nil
		}
	case "extend":
		return func(args []any, _ map[string]any) (any, error) {
			if err := fixedArgs(name, args, 1, 1); err != nil {
				return nil, err
			}
			items, err := Iterate(args[0])
			l.Items = append(l.Items, items...)
			return nil, err
		}
	case "pop":
		return func(args []any, _ map[string]any) (any, error) {
			if len(l.Items) == 0 {
				return nil, errorf("IndexError", "pop from empty list")
			}
			i := int64(len(l.Items) - 1)
			if len(args) > 0 {
				i, _ = asInt(args[0])
			}
			j, ok := normIndex(i, len(l.Items))
			if !ok {
				return nil, errorf("IndexError", "pop index out of range")
			}
			v := l.Items[j]
			l.Items = append(l.Items[:j], l.Items[j+1:]...)
			return v, nil
		}
	case "copy":
		return func([]any, map[string]any) (any, error) { return &List{Items: append([]any{}, l.Items...)}, nil }
	case "sort":
		return func(_ []any, kw map[string]any) (any, error) {
			sorted, err := sortList(l.Items, kw)
			if err == nil {
				l.Items = sorted.(*List).Items
			}
			return nil, err
		}
	case "reverse":
		return func([]any, map[string]any) (any, error) {
			for i, j := 0, len(l.Items)-1; i < j; i, j = i+1, j-1 {
				l.Items[i], l.Items[j] = l.Items[j], l.Items[i]
			}
			return nil, nil
		}
	case "insert":
		return func(args []any, _ map[string]any) (any, error) {
			if err := fixedArgs(name, args, 2, 2); err != nil {
				return nil, err
			}
			i, _ := asInt(args[0])
			if i < 0 {
				i += int64(len(l.Items))
			}
			if i < 0 {
				i = 0
			}
			if i > int64(len(l.Items)) {
				i = int64(len(l.Items))
			}
			l.Items = append(l.Items[:i], append([]any{args[1]}, l.Items[i:]...)...)
			return nil, nil
		}
	case "remove":
		return func(args []any, _ map[string]any) (any, error) {
			for i, it := range l.Items {
				if len(args) == 1 && Equal(it, args[0]) {
					l.Items = append(l.Items[:i], l.Items[i+1:]...)
					return nil, nil
				}
			}
			return nil, errorf("ValueError", "list.remove(x): x not in list")
		}
	case "clear":
		return func([]any, map[string]any) (any, error) { l.Items = nil; return nil, nil }
	}
	return nil
}

func dictMethod(d *Dict, name string) Callable {
	switch name {
	case "keys":
		return func([]any, map[string]any) (any, error) { return &List{Items: d.Keys()}, nil }
	case "values":
		return func([]any, map[string]any) (any, error) {
			out := make([]any, 0, d.Len())
			for _, k := range d.keys {
				v, _ := d.Get(k)
				out = append(out, v)
			}
			return &List{Items: out}, nil
		}
	case "items":
		return func([]any, map[string]any) (any, error) {
			out := make([]any, 0, d.Len())
			for _, k := range d.keys {
				v, _ := d.Get(k)
				out = append(out, &List{Items: []any{k, v}, Tuple: true})
			}
			return &List{Items: out}, nil
		}
	case "get":
		return func(args []any, _ map[string]any) (any, error) {
			if err := fixedArgs("get", args, 1, 2); err != nil {
				return nil, err
			}
			if v, ok := d.Get(args[0]); ok {
				return v, nil
			}
			if len(args) == 2 {
				return args[1], nil
			}
			return nil, nil
		}
	case "pop":
		return func(args []any, _ map[string]any) (any, error) {
			if err := fixedArgs("pop", args, 1, 2); err != nil {
				return nil, err
			}
			if v, ok := d.Get(args[0]); ok {
				d.Delete(args[0])
				return v, nil
			}
			if len(args) == 2 {
				return args[1], nil
			}
			return nil, errorf("KeyError", "%s", Repr(args[0]))
		}
	case "copy":
		return func([]any, map[string]any) (any, error) { return d.Copy(), nil }
	case "fromkeys":
		return func(args []any, _ map[string]any) (any, error) {
			if err := fixedArgs("fromkeys", args, 1, 2); err != nil {
				return nil, err
			}
			keys, err := Iterate(args[0])
			if err != nil {
				return nil, err
			}
			var value any
			if len(args) == 2 {
				value = args[1]
			}
			out := NewDict()
			out.Dot = d.Dot
			for _, k := range keys {
				out.Set(k, value)
			}
			return out, nil
		}
	case "update":
		return func(args []any, kw map[string]any) (any, error) {
			if len(args) > 0 {
				if err := dictUpdate(d, args[0]); err != nil {
					return nil, err
				}
			}
			for _, k := range sortedKeys(kw) {
				d.Set(k, kw[k])
			}
			return nil, nil
		}
	case "setdefault":
		return func(args []any, _ map[string]any) (any, error) {
			if err := fixedArgs("setdefault", args, 1, 2); err != nil {
				return nil, err
			}
			if v, ok := d.Get(args[0]); ok {
				return v, nil
			}
			var def any
			if len(args) == 2 {
				def = args[1]
			}
			d.Set(args[0], def)
			return def, nil
		}
	}
	return nil
}

// Match is a regular-expression match result.
type Match struct {
	groups []string
	found  []bool
	names  []string
	start  int
}

func (m *Match) method(name string) Callable {
	group := func(i any) (any, error) {
		idx := -1
		if s, ok := i.(string); ok {
			for j, n := range m.names {
				if n == s && s != "" {
					idx = j
				}
			}
		} else if n, ok := asInt(i); ok {
			idx = int(n)
		}
		if idx < 0 || idx >= len(m.groups) {
			return nil, errorf("IndexError", "no such group")
		}
		if !m.found[idx] {
			return nil, nil
		}
		return m.groups[idx], nil
	}
	switch name {
	case "group":
		return func(args []any, _ map[string]any) (any, error) {
			if len(args) == 0 {
				return group(int64(0))
			}
			if len(args) == 1 {
				return group(args[0])
			}
			var out []any
			for _, a := range args {
				v, err := group(a)
				if err != nil {
					return nil, err
				}
				out = append(out, v)
			}
			return &List{Items: out, Tuple: true}, nil
		}
	case "groups":
		return func([]any, map[string]any) (any, error) {
			var out []any
			for i := 1; i < len(m.groups); i++ {
				v, _ := group(int64(i))
				out = append(out, v)
			}
			return &List{Items: out, Tuple: true}, nil
		}
	case "groupdict":
		return func([]any, map[string]any) (any, error) {
			d := NewDict()
			for i, n := range m.names {
				if n != "" {
					v, _ := group(int64(i))
					d.Set(n, v)
				}
			}
			return d, nil
		}
	case "start":
		return func([]any, map[string]any) (any, error) { return int64(m.start), nil }
	}
	return nil
}

// CompileRegexp translates a Python pattern to Go's RE2 syntax.
func CompileRegexp(pattern string, flags int64) (*regexp.Regexp, error) {
	prefix := ""
	if flags&2 != 0 {
		prefix += "i"
	}
	if flags&8 != 0 {
		prefix += "m"
	}
	if flags&16 != 0 {
		prefix += "s"
	}
	p := strings.ReplaceAll(pattern, "(?P<", "(?P<")
	p = strings.ReplaceAll(p, `\Z`, `\z`)
	if prefix != "" {
		p = "(?" + prefix + ")" + p
	}
	re, err := regexp.Compile(p)
	if err != nil {
		return nil, errorf("re.error", "%v", err)
	}
	return re, nil
}

// bytesFrom implements bytes() and bytearray() (both produce bytes values).
func bytesFrom(args []any) (any, error) {
	if len(args) == 0 {
		return []byte{}, nil
	}
	switch x := args[0].(type) {
	case []byte:
		return append([]byte{}, x...), nil
	case int64:
		if x < 0 {
			return nil, errorf("ValueError", "negative count")
		}
		return make([]byte, x), nil
	case string:
		if len(args) < 2 {
			return nil, errorf("TypeError", "string argument without an encoding")
		}
		switch strings.ToLower(strings.ReplaceAll(Str(args[1]), "-", "")) {
		case "latin1", "iso88591":
			out := make([]byte, 0, len(x))
			for _, r := range x {
				if r > 255 {
					return nil, errorf("UnicodeEncodeError", "'latin-1' codec can't encode character")
				}
				out = append(out, byte(r))
			}
			return out, nil
		case "ascii":
			for _, r := range x {
				if r > 127 {
					return nil, errorf("UnicodeEncodeError", "'ascii' codec can't encode character")
				}
			}
		}
		return []byte(x), nil
	}
	items, err := Iterate(args[0])
	if err != nil {
		return nil, errorf("TypeError", "cannot convert '%s' object to bytes", TypeName(args[0]))
	}
	out := make([]byte, 0, len(items))
	for _, it := range items {
		n, ok := asInt(it)
		if !ok {
			return nil, errorf("TypeError", "'%s' object cannot be interpreted as an integer", TypeName(it))
		}
		if n < 0 || n > 255 {
			return nil, errorf("ValueError", "bytes must be in range(0, 256)")
		}
		out = append(out, byte(n))
	}
	return out, nil
}

// extraBuiltins are further Python built-in functions.
func extraBuiltins() map[string]any {
	return map[string]any{
		"filter": Callable(func(args []any, _ map[string]any) (any, error) {
			if err := fixedArgs("filter", args, 2, 2); err != nil {
				return nil, err
			}
			items, err := Iterate(args[1])
			if err != nil {
				return nil, err
			}
			var out []any
			for _, it := range items {
				keep := Truthy(it)
				if args[0] != nil {
					v, err := Call(args[0], []any{it}, nil)
					if err != nil {
						return nil, err
					}
					keep = Truthy(v)
				}
				if keep {
					out = append(out, it)
				}
			}
			return &Generator{items: out, kind: "filter"}, nil
		}),
		"map": Callable(func(args []any, _ map[string]any) (any, error) {
			if len(args) < 2 {
				return nil, errorf("TypeError", "map() must have at least two arguments.")
			}
			var seqs [][]any
			n := -1
			for _, a := range args[1:] {
				items, err := Iterate(a)
				if err != nil {
					return nil, err
				}
				seqs = append(seqs, items)
				if n < 0 || len(items) < n {
					n = len(items)
				}
			}
			out := make([]any, n)
			for i := 0; i < n; i++ {
				call := make([]any, len(seqs))
				for j, sq := range seqs {
					call[j] = sq[i]
				}
				v, err := Call(args[0], call, nil)
				if err != nil {
					return nil, err
				}
				out[i] = v
			}
			return &Generator{items: out, kind: "map"}, nil
		}),
		"getattr": Callable(func(args []any, _ map[string]any) (any, error) {
			if err := fixedArgs("getattr", args, 2, 3); err != nil {
				return nil, err
			}
			name, ok := args[1].(string)
			if !ok {
				return nil, errorf("TypeError", "attribute name must be string, not '%s'", TypeName(args[1]))
			}
			v, err := GetAttr(args[0], name)
			if err != nil && len(args) == 3 {
				if pe, ok := err.(*Error); ok && pe.Type == "AttributeError" {
					return args[2], nil
				}
			}
			return v, err
		}),
		"hasattr": Callable(func(args []any, _ map[string]any) (any, error) {
			if err := fixedArgs("hasattr", args, 2, 2); err != nil {
				return nil, err
			}
			name, ok := args[1].(string)
			if !ok {
				return nil, errorf("TypeError", "attribute name must be string, not '%s'", TypeName(args[1]))
			}
			_, err := GetAttr(args[0], name)
			if err != nil {
				if pe, ok := err.(*Error); ok && pe.Type == "AttributeError" {
					return false, nil
				}
				return nil, err
			}
			return true, nil
		}),
		"callable": fn1("callable", func(v any) (any, error) {
			switch v.(type) {
			case Callable, *Type:
				return true, nil
			case Object:
				return true, nil
			}
			return false, nil
		}),
		"divmod": Callable(func(args []any, _ map[string]any) (any, error) {
			if err := fixedArgs("divmod", args, 2, 2); err != nil {
				return nil, err
			}
			q, err := BinaryOp("//", args[0], args[1])
			if err != nil {
				return nil, err
			}
			m, err := BinaryOp("%", args[0], args[1])
			if err != nil {
				return nil, err
			}
			return &List{Items: []any{q, m}, Tuple: true}, nil
		}),
		"pow": Callable(func(args []any, _ map[string]any) (any, error) {
			if err := fixedArgs("pow", args, 2, 3); err != nil {
				return nil, err
			}
			v, err := BinaryOp("**", args[0], args[1])
			if err != nil || len(args) == 2 {
				return v, err
			}
			return BinaryOp("%", v, args[2])
		}),
		"slice": Callable(func(args []any, _ map[string]any) (any, error) {
			if err := fixedArgs("slice", args, 1, 3); err != nil {
				return nil, err
			}
			if len(args) == 1 {
				return &SliceValue{Hi: args[0]}, nil
			}
			sl := &SliceValue{Lo: args[0], Hi: args[1]}
			if len(args) == 3 {
				sl.Step = args[2]
			}
			return sl, nil
		}),
		"bin": fn1("bin", func(v any) (any, error) { return intPrefix(v, 2, "0b") }),
		"oct": fn1("oct", func(v any) (any, error) { return intPrefix(v, 8, "0o") }),
	}
}

func intPrefix(v any, base int, prefix string) (any, error) {
	n, ok := asInt(v)
	if _, isFloat := v.(float64); !ok || isFloat {
		return nil, errorf("TypeError", "'%s' object cannot be interpreted as an integer", TypeName(v))
	}
	if n < 0 {
		return "-" + prefix + strconv.FormatInt(-n, base), nil
	}
	return prefix + strconv.FormatInt(n, base), nil
}
