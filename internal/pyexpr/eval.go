package pyexpr

import (
	"bytes"
	"fmt"
	"math"
	"strings"
)

// Callable is a native function exposed to expressions.
type Callable func(args []any, kwargs map[string]any) (any, error)

// Object is implemented by foreign objects (for example Python objects held
// by a keyword provider) that resolve attributes and calls themselves.
type Object interface {
	GetAttr(name string) (any, error)
	Call(args []any, kwargs map[string]any) (any, error)
	TypeName() string
}

// ListLike is implemented by foreign objects that may be list-like in the
// robot.utils.is_list_like sense; AsList returns their items.
type ListLike interface {
	AsList() (items []any, listLike bool, err error)
}

// DictLike is implemented by foreign objects that may be mappings.
type DictLike interface {
	AsDict() (d *Dict, dictLike bool, err error)
}

// Identified objects are equal when their identities are (Python's
// default object equality).
type Identified interface {
	Identity() string
}

// Module is a namespace of attributes (for example re, os, math).
type Module struct {
	Name  string
	Attrs map[string]any
}

// Env supplies Robot Framework variables ($name syntax) and extra names.
type Env struct {
	// Variable resolves $name references to variable values.
	Variable func(name string) (any, bool)
	// Names are additional bare names (evaluated before modules and builtins).
	Names map[string]any
	// Modules are importable modules in addition to the standard set.
	Modules map[string]*Module
	// Import imports other modules (for example through a Python process).
	// It returns nil without an error when the module does not exist.
	Import func(name string) (any, error)
	// Fallback evaluates an expression the native evaluator could not
	// (for example one using Python features it does not implement) with
	// the given $name variables and names. It reports ok=false when no
	// fallback is available.
	Fallback func(src string, variables, names map[string]any) (v any, ok bool, err error)
}

// Program is a compiled expression.
type Program struct {
	root node
	src  string
}

// Evaluate compiles and evaluates an expression.
func Evaluate(src string, env *Env) (any, error) {
	p, err := Parse(src)
	if err != nil {
		return nil, err
	}
	return p.Eval(env)
}

// Eval evaluates a compiled program.
func (p *Program) Eval(env *Env) (any, error) {
	if env == nil {
		env = &Env{}
	}
	s := &scope{env: env, locals: map[string]any{}}
	return s.eval(p.root)
}

type scope struct {
	env    *Env
	locals map[string]any
	parent *scope
	// lambda marks a lambda body, where Robot Framework's $var variables
	// (local names of the evaluation namespace) are not visible.
	lambda bool
}

func (s *scope) lookup(name string) (any, error) {
	for sc := s; sc != nil; sc = sc.parent {
		if v, ok := sc.locals[name]; ok {
			return v, nil
		}
	}
	if v, ok := s.env.Names[name]; ok {
		return v, nil
	}
	if m, ok := s.env.Modules[name]; ok {
		return m, nil
	}
	if b, ok := builtins[name]; ok {
		return b, nil
	}
	if m := stdModule(name); m != nil {
		return m, nil
	}
	if s.env.Import != nil {
		v, err := s.env.Import(name)
		if err != nil {
			return nil, err
		}
		if v != nil {
			return v, nil
		}
	}
	return nil, errorf("NameError", "name '%s' is not defined", name)
}

func (s *scope) eval(n node) (any, error) {
	switch x := n.(type) {
	case *litNode:
		return x.v, nil
	case *nameNode:
		return s.lookup(x.name)
	case *varNode:
		for sc := s; sc != nil; sc = sc.parent {
			if sc.lambda {
				return nil, &Error{Type: "NameError", Message: fmt.Sprintf("Robot Framework variable '$%s' is used in a scope where it cannot be seen.", x.name), Plain: true}
			}
		}
		if s.env.Variable != nil {
			if v, ok := s.env.Variable(x.name); ok {
				return v, nil
			}
		}
		return nil, &VariableNotFound{Name: x.name}
	case *fstrNode:
		var b strings.Builder
		for _, part := range x.parts {
			v, err := s.eval(part)
			if err != nil {
				return nil, err
			}
			b.WriteString(Str(v))
		}
		return b.String(), nil
	case *unaryNode:
		v, err := s.eval(x.x)
		if err != nil {
			return nil, err
		}
		return unaryOp(x.op, v)
	case *boolNode:
		l, err := s.eval(x.l)
		if err != nil {
			return nil, err
		}
		if (x.op == "and") != Truthy(l) {
			return l, nil
		}
		return s.eval(x.r)
	case *binNode:
		l, err := s.eval(x.l)
		if err != nil {
			return nil, err
		}
		r, err := s.eval(x.r)
		if err != nil {
			return nil, err
		}
		return BinaryOp(x.op, l, r)
	case *cmpNode:
		left, err := s.eval(x.terms[0])
		if err != nil {
			return nil, err
		}
		for i, op := range x.ops {
			right, err := s.eval(x.terms[i+1])
			if err != nil {
				return nil, err
			}
			ok, err := compareOp(op, left, right)
			if err != nil || !ok {
				return false, err
			}
			left = right
		}
		return true, nil
	case *condNode:
		c, err := s.eval(x.cond)
		if err != nil {
			return nil, err
		}
		if Truthy(c) {
			return s.eval(x.a)
		}
		return s.eval(x.b)
	case *listNode:
		items := make([]any, 0, len(x.items))
		for _, it := range x.items {
			v, err := s.eval(it)
			if err != nil {
				return nil, err
			}
			items = append(items, v)
		}
		return &List{Items: items, Tuple: x.tuple}, nil
	case *setNode:
		items := make([]any, 0, len(x.items))
		for _, it := range x.items {
			v, err := s.eval(it)
			if err != nil {
				return nil, err
			}
			if err := checkHashable(v); err != nil {
				return nil, err
			}
			items = appendUnique(items, v)
		}
		return &List{Items: items, Set: true}, nil
	case *dictNode:
		d := NewDict()
		for i := range x.keys {
			k, err := s.eval(x.keys[i])
			if err != nil {
				return nil, err
			}
			v, err := s.eval(x.vals[i])
			if err != nil {
				return nil, err
			}
			if err := checkHashable(k); err != nil {
				return nil, err
			}
			d.Set(k, v)
		}
		return d, nil
	case *compNode:
		return s.comprehension(x)
	case *lambdaNode:
		parent := s
		return Callable(func(args []any, _ map[string]any) (any, error) {
			if len(args) != len(x.params) {
				return nil, errorf("TypeError", "<lambda>() takes %d positional arguments but %d were given", len(x.params), len(args))
			}
			child := &scope{env: parent.env, locals: map[string]any{}, parent: parent, lambda: true}
			for i, p := range x.params {
				child.locals[p] = args[i]
			}
			return child.eval(x.body)
		}), nil
	case *attrNode:
		v, err := s.eval(x.x)
		if err != nil {
			return nil, err
		}
		a, err := GetAttr(v, x.name)
		if m, isModule := v.(*Module); err != nil && isModule && s.env.Import != nil {
			// Native modules implement a subset: fall back to the real module.
			parts := strings.Split(m.Name, ".")
			if real, ierr := s.env.Import(parts[0]); ierr == nil && real != nil {
				for _, p := range parts[1:] {
					if real, ierr = GetAttr(real, p); ierr != nil {
						return a, err
					}
				}
				return GetAttr(real, x.name)
			}
		}
		return a, err
	case *indexNode:
		v, err := s.eval(x.x)
		if err != nil {
			return nil, err
		}
		if sl, ok := x.idx.(*sliceNode); ok {
			var bounds [3]any
			for i, part := range []node{sl.lo, sl.hi, sl.step} {
				if part != nil {
					if bounds[i], err = s.eval(part); err != nil {
						return nil, err
					}
				}
			}
			return Slice(v, bounds[0], bounds[1], bounds[2])
		}
		idx, err := s.eval(x.idx)
		if err != nil {
			return nil, err
		}
		return Index(v, idx)
	case *callNode:
		fn, err := s.eval(x.fn)
		if err != nil {
			return nil, err
		}
		args := make([]any, 0, len(x.args))
		for _, a := range x.args {
			v, err := s.eval(a)
			if err != nil {
				return nil, err
			}
			args = append(args, v)
		}
		if x.star != nil {
			v, err := s.eval(x.star)
			if err != nil {
				return nil, err
			}
			items, err := Iterate(v)
			if err != nil {
				return nil, err
			}
			args = append(args, items...)
		}
		var kwargs map[string]any
		if len(x.kwargs) > 0 {
			kwargs = map[string]any{}
			for _, kw := range x.kwargs {
				v, err := s.eval(kw.v)
				if err != nil {
					return nil, err
				}
				kwargs[kw.name] = v
			}
		}
		return Call(fn, args, kwargs)
	}
	return nil, errorf("SyntaxError", "unsupported expression")
}

func (s *scope) comprehension(c *compNode) (any, error) {
	iterable, err := s.eval(c.iter)
	if err != nil {
		return nil, err
	}
	items, err := Iterate(iterable)
	if err != nil {
		return nil, err
	}
	child := &scope{env: s.env, locals: map[string]any{}, parent: s}
	var out []any
	dict := NewDict()
	for _, it := range items {
		if len(c.targets) == 1 {
			child.locals[c.targets[0]] = it
		} else {
			parts, err := Iterate(it)
			if err != nil {
				return nil, err
			}
			if len(parts) != len(c.targets) {
				return nil, errorf("ValueError", "too many values to unpack (expected %d)", len(c.targets))
			}
			for i, t := range c.targets {
				child.locals[t] = parts[i]
			}
		}
		if c.cond != nil {
			ok, err := child.eval(c.cond)
			if err != nil {
				return nil, err
			}
			if !Truthy(ok) {
				continue
			}
		}
		v, err := child.eval(c.elt)
		if err != nil {
			return nil, err
		}
		if c.kind == "dict" {
			val, err := child.eval(c.val)
			if err != nil {
				return nil, err
			}
			dict.Set(v, val)
			continue
		}
		if c.kind == "set" {
			if err := checkHashable(v); err != nil {
				return nil, err
			}
			out = appendUnique(out, v)
			continue
		}
		out = append(out, v)
	}
	if c.kind == "dict" {
		return dict, nil
	}
	if c.kind == "gen" {
		return &Generator{items: out}, nil
	}
	return &List{Items: out, Set: c.kind == "set"}, nil
}

// Generator is a generator expression: its items can be iterated once.
type Generator struct {
	items []any
	pos   int
	// kind is "filter" or "map" for those iterators, empty for generators.
	kind string
}

func (g *Generator) next() []any {
	rest := g.items[g.pos:]
	g.pos = len(g.items)
	return rest
}

// bigIntError reports integers outside the int64 range, which the native
// evaluator does not support (Python integers are unbounded).
func bigIntError() error {
	return errorf("OverflowError", "integer value outside the supported 64-bit range")
}

func mulInt(a, b int64) (any, error) {
	if a == 0 || b == 0 {
		return int64(0), nil
	}
	res := a * b
	if res/b != a || (a == -1 && b == math.MinInt64) || (b == -1 && a == math.MinInt64) {
		return nil, bigIntError()
	}
	return res, nil
}

// setOp implements the set operators |, &, - and ^.
func setOp(op string, a, b *List) (any, bool) {
	var out []any
	switch op {
	case "|":
		out = append(append(out, a.Items...), b.Items...)
	case "&":
		for _, it := range a.Items {
			if containsValue(b.Items, it) {
				out = append(out, it)
			}
		}
	case "-":
		for _, it := range a.Items {
			if !containsValue(b.Items, it) {
				out = append(out, it)
			}
		}
	case "^":
		for _, it := range a.Items {
			if !containsValue(b.Items, it) {
				out = append(out, it)
			}
		}
		for _, it := range b.Items {
			if !containsValue(a.Items, it) {
				out = append(out, it)
			}
		}
	default:
		return nil, false
	}
	return NewSet(a.Frozen, out...), true
}

func appendUnique(items []any, v any) []any {
	for _, it := range items {
		if Equal(it, v) {
			return items
		}
	}
	return append(items, v)
}

func unaryOp(op string, v any) (any, error) {
	switch op {
	case "not":
		return !Truthy(v), nil
	case "-":
		switch x := v.(type) {
		case *Timedelta:
			return &Timedelta{-x.Micros}, nil
		case bool:
			if x {
				return int64(-1), nil
			}
			return int64(0), nil
		case int64:
			return -x, nil
		case float64:
			return -x, nil
		}
	case "+":
		switch x := v.(type) {
		case int64, float64, *Timedelta:
			return x, nil
		case bool:
			return boolInt(x), nil
		}
	case "~":
		if i, ok := asInt(v); ok {
			return ^i, nil
		}
	}
	return nil, errorf("TypeError", "bad operand type for unary %s: '%s'", op, TypeName(v))
}

func boolInt(b bool) int64 {
	if b {
		return 1
	}
	return 0
}

// BinaryOp applies a Python binary operator.
func BinaryOp(op string, l, r any) (any, error) {
	if v, ok, err := datetimeBinary(op, l, r); ok {
		return v, err
	}
	if lb, ok := l.([]byte); ok {
		if rb, ok2 := r.([]byte); ok2 && op == "+" {
			return append(append([]byte{}, lb...), rb...), nil
		}
	}
	li, lInt := asInt(l)
	ri, rInt := asInt(r)
	if lInt && rInt {
		switch op {
		case "+":
			if res := li + ri; (res > li) == (ri > 0) || ri == 0 {
				return res, nil
			}
			return nil, bigIntError()
		case "-":
			if res := li - ri; (res < li) == (ri > 0) || ri == 0 {
				return res, nil
			}
			return nil, bigIntError()
		case "*":
			return mulInt(li, ri)
		case "/":
			if ri == 0 {
				return nil, errorf("ZeroDivisionError", "division by zero")
			}
			return float64(li) / float64(ri), nil
		case "//":
			if ri == 0 {
				return nil, errorf("ZeroDivisionError", "integer division or modulo by zero")
			}
			return floorDiv(li, ri), nil
		case "%":
			if ri == 0 {
				return nil, errorf("ZeroDivisionError", "integer division or modulo by zero")
			}
			return li - floorDiv(li, ri)*ri, nil
		case "**":
			if ri < 0 {
				return math.Pow(float64(li), float64(ri)), nil
			}
			res := int64(1)
			for i := int64(0); i < ri; i++ {
				next, err := mulInt(res, li)
				if err != nil {
					return nil, err
				}
				res = next.(int64)
				if res == 0 || res == 1 && li == 1 {
					break
				}
			}
			return res, nil
		case "|":
			return li | ri, nil
		case "&":
			return li & ri, nil
		case "^":
			return li ^ ri, nil
		case "<<":
			if ri < 0 {
				return nil, errorf("ValueError", "negative shift count")
			}
			if ri >= 63 || li != 0 && (li<<uint(ri))>>uint(ri) != li {
				if li == 0 {
					return int64(0), nil
				}
				return nil, bigIntError()
			}
			return li << uint(ri), nil
		case ">>":
			return li >> uint(ri), nil
		}
	}
	lf, _, lNum := numeric(l)
	rf, _, rNum := numeric(r)
	if lNum && rNum {
		switch op {
		case "+":
			return lf + rf, nil
		case "-":
			return lf - rf, nil
		case "*":
			return lf * rf, nil
		case "/":
			if rf == 0 {
				return nil, errorf("ZeroDivisionError", "float division by zero")
			}
			return lf / rf, nil
		case "//":
			if rf == 0 {
				return nil, errorf("ZeroDivisionError", "float floor division by zero")
			}
			return math.Floor(lf / rf), nil
		case "%":
			if rf == 0 {
				return nil, errorf("ZeroDivisionError", "float modulo")
			}
			m := math.Mod(lf, rf)
			if m != 0 && (m < 0) != (rf < 0) {
				m += rf
			}
			return m, nil
		case "**":
			return math.Pow(lf, rf), nil
		}
	}
	switch a := l.(type) {
	case string:
		switch op {
		case "+":
			if b, ok := r.(string); ok {
				return a + b, nil
			}
		case "*":
			if n, ok := asInt(r); ok {
				if n < 0 {
					n = 0
				}
				return strings.Repeat(a, int(n)), nil
			}
		case "%":
			return percentFormat(a, r)
		}
	case *List:
		if b, ok := r.(*List); ok && a.Set && b.Set {
			if res, ok := setOp(op, a, b); ok {
				return res, nil
			}
			break
		}
		switch op {
		case "+":
			if b, ok := r.(*List); ok && a.Tuple == b.Tuple && !a.Set && !b.Set {
				items := append(append([]any{}, a.Items...), b.Items...)
				return &List{Items: items, Tuple: a.Tuple}, nil
			}
		case "*":
			if n, ok := asInt(r); ok {
				var items []any
				for i := int64(0); i < n; i++ {
					items = append(items, a.Items...)
				}
				return &List{Items: items, Tuple: a.Tuple}, nil
			}
		}
	case *Dict:
		if b, ok := r.(*Dict); ok && op == "|" {
			c := a.Copy()
			for _, k := range b.keys {
				v, _ := b.Get(k)
				c.Set(k, v)
			}
			return c, nil
		}
	}
	if op == "*" {
		if _, ok := asInt(l); ok {
			switch r.(type) {
			case string, *List:
				return BinaryOp(op, r, l)
			}
		}
	}
	if op == "+" {
		switch l.(type) {
		case string, *List:
			if lt, rt := TypeName(l), TypeName(r); lt == "str" || lt == "list" || lt == "tuple" {
				return nil, errorf("TypeError", "can only concatenate %s (not \"%s\") to %s", lt, rt, lt)
			}
		}
	}
	return nil, errorf("TypeError", "unsupported operand type(s) for %s: '%s' and '%s'", op, TypeName(l), TypeName(r))
}

func floorDiv(a, b int64) int64 {
	q := a / b
	if (a%b != 0) && ((a < 0) != (b < 0)) {
		q--
	}
	return q
}

func compareOp(op string, l, r any) (bool, error) {
	switch op {
	case "==":
		return Equal(l, r), nil
	case "!=":
		return !Equal(l, r), nil
	case "is":
		return identical(l, r), nil
	case "is not":
		return !identical(l, r), nil
	case "in", "not in":
		ok, err := Contains(r, l)
		if op == "not in" {
			ok = !ok
		}
		return ok, err
	}
	c, err := Compare(l, r)
	if err != nil {
		return false, &Error{Type: "TypeError", Message: strings.Replace(err.(*Error).Message, "'<'", "'"+op+"'", 1)}
	}
	switch op {
	case "<":
		return c < 0, nil
	case ">":
		return c > 0, nil
	case "<=":
		return c <= 0, nil
	}
	return c >= 0, nil
}

func identical(a, b any) bool {
	switch a.(type) {
	case nil, bool:
		return a == b
	case *List, *Dict, *Module:
		return a == b
	}
	return Equal(a, b) && TypeName(a) == TypeName(b)
}

// Contains implements the Python "in" operator (needle in container).
func Contains(container, needle any) (bool, error) {
	switch c := container.(type) {
	case string:
		n, ok := needle.(string)
		if !ok {
			return false, errorf("TypeError", "'in <string>' requires string as left operand, not %s", TypeName(needle))
		}
		return strings.Contains(c, n), nil
	case *List:
		for _, it := range c.Items {
			if Equal(it, needle) {
				return true, nil
			}
		}
		return false, nil
	case *Dict:
		_, ok := c.Get(needle)
		return ok, nil
	case []byte:
		switch n := needle.(type) {
		case []byte:
			return bytes.Contains(c, n), nil
		case int64:
			if n < 0 || n > 255 {
				return false, errorf("ValueError", "byte must be in range(0, 256)")
			}
			return bytes.IndexByte(c, byte(n)) >= 0, nil
		}
		return false, errorf("TypeError", "a bytes-like object is required, not '%s'", TypeName(needle))
	}
	return false, errorf("TypeError", "argument of type '%s' is not iterable", TypeName(container))
}

// Iterate returns the items produced by iterating a value.
func Iterate(v any) ([]any, error) {
	switch x := v.(type) {
	case *List:
		return x.Items, nil
	case *Generator:
		return x.next(), nil
	case *Dict:
		return x.Keys(), nil
	case string:
		var out []any
		for _, r := range x {
			out = append(out, string(r))
		}
		return out, nil
	case []byte:
		out := make([]any, len(x))
		for i, c := range x {
			out[i] = int64(c)
		}
		return out, nil
	case ListLike:
		items, ok, err := x.AsList()
		if err != nil || ok {
			return items, err
		}
	}
	return nil, errorf("TypeError", "'%s' object is not iterable", TypeName(v))
}

func normIndex(i int64, n int) (int, bool) {
	if i < 0 {
		i += int64(n)
	}
	return int(i), i >= 0 && i < int64(n)
}

// Index implements value[idx].
// Subscriptable objects support obj[key] (foreign objects).
type Subscriptable interface {
	GetItem(key any) (any, error)
}

// PyRepresented objects know their Python repr().
type PyRepresented interface {
	PyRepr() string
}

// SliceValue is a Python slice object.
type SliceValue struct{ Lo, Hi, Step any }

func Index(v, idx any) (any, error) {
	if sub, ok := v.(Subscriptable); ok {
		return sub.GetItem(idx)
	}
	if l, ok := v.(*List); ok && l.Set {
		return nil, errorf("TypeError", "'%s' object is not subscriptable", TypeName(v))
	}
	if sl, ok := idx.(*SliceValue); ok {
		if _, isDict := v.(*Dict); !isDict {
			return Slice(v, sl.Lo, sl.Hi, sl.Step)
		}
	}
	switch x := v.(type) {
	case []byte:
		i, ok := asInt(idx)
		if !ok {
			return nil, errorf("TypeError", "byte indices must be integers or slices, not %s", TypeName(idx))
		}
		j, ok := normIndex(i, len(x))
		if !ok {
			return nil, errorf("IndexError", "index out of range")
		}
		return int64(x[j]), nil
	case *List:
		i, ok := asInt(idx)
		if !ok {
			return nil, errorf("TypeError", "%s indices must be integers or slices, not %s", TypeName(v), TypeName(idx))
		}
		j, ok := normIndex(i, len(x.Items))
		if !ok {
			return nil, errorf("IndexError", "%s index out of range", TypeName(v))
		}
		return x.Items[j], nil
	case string:
		i, ok := asInt(idx)
		if !ok {
			return nil, errorf("TypeError", "string indices must be integers, not '%s'", TypeName(idx))
		}
		rs := []rune(x)
		j, ok := normIndex(i, len(rs))
		if !ok {
			return nil, errorf("IndexError", "string index out of range")
		}
		return string(rs[j]), nil
	case *Dict:
		val, ok := x.Get(idx)
		if !ok {
			return nil, errorf("KeyError", "%s", Repr(idx))
		}
		return val, nil
	}
	return nil, errorf("TypeError", "'%s' object is not subscriptable", TypeName(v))
}

func sliceBounds(n int, lo, hi, step any) (int, int, int, error) {
	st := int64(1)
	if step != nil {
		var ok bool
		if st, ok = asInt(step); !ok || st == 0 {
			return 0, 0, 0, errorf("ValueError", "slice step cannot be zero")
		}
	}
	conv := func(v any, def int64) (int64, error) {
		if v == nil {
			return def, nil
		}
		i, ok := asInt(v)
		if !ok {
			return 0, errorf("TypeError", "slice indices must be integers or None")
		}
		if i < 0 {
			i += int64(n)
			if i < 0 {
				if st < 0 {
					i = -1
				} else {
					i = 0
				}
			}
		}
		if i > int64(n) {
			if st < 0 {
				i = int64(n) - 1
			} else {
				i = int64(n)
			}
		}
		return i, nil
	}
	var a, b int64
	var err error
	if st > 0 {
		a, err = conv(lo, 0)
		if err == nil {
			b, err = conv(hi, int64(n))
		}
	} else {
		a, err = conv(lo, int64(n)-1)
		if err == nil {
			b, err = conv(hi, -1)
			if hi == nil {
				b = -1
			}
		}
	}
	return int(a), int(b), int(st), err
}

// Slice implements value[lo:hi:step].
func Slice(v, lo, hi, step any) (any, error) {
	if sub, ok := v.(Subscriptable); ok {
		return sub.GetItem(&SliceValue{Lo: lo, Hi: hi, Step: step})
	}
	pick := func(n int) ([]int, error) {
		a, b, st, err := sliceBounds(n, lo, hi, step)
		if err != nil {
			return nil, err
		}
		var idx []int
		for i := a; (st > 0 && i < b) || (st < 0 && i > b); i += st {
			if i >= 0 && i < n {
				idx = append(idx, i)
			}
		}
		return idx, nil
	}
	switch x := v.(type) {
	case *List:
		idx, err := pick(len(x.Items))
		if err != nil {
			return nil, err
		}
		out := make([]any, 0, len(idx))
		for _, i := range idx {
			out = append(out, x.Items[i])
		}
		return &List{Items: out, Tuple: x.Tuple}, nil
	case string:
		rs := []rune(x)
		idx, err := pick(len(rs))
		if err != nil {
			return nil, err
		}
		var b strings.Builder
		for _, i := range idx {
			b.WriteRune(rs[i])
		}
		return b.String(), nil
	case []byte:
		idx, err := pick(len(x))
		if err != nil {
			return nil, err
		}
		out := make([]byte, 0, len(idx))
		for _, i := range idx {
			out = append(out, x[i])
		}
		return out, nil
	}
	return nil, errorf("TypeError", "'%s' object is not subscriptable", TypeName(v))
}

// Call invokes a callable value.
func Call(fn any, args []any, kwargs map[string]any) (any, error) {
	if o, ok := fn.(Object); ok {
		return o.Call(args, kwargs)
	}
	c, ok := fn.(Callable)
	if !ok {
		return nil, errorf("TypeError", "'%s' object is not callable", TypeName(fn))
	}
	return c(args, kwargs)
}

// checkHashable raises Python's TypeError for unhashable keys.
func checkHashable(k any) error {
	switch x := k.(type) {
	case *Dict:
		return errorf("TypeError", "unhashable type: '%s'", TypeName(k))
	case *List:
		if !x.Tuple && !x.Frozen {
			return errorf("TypeError", "unhashable type: '%s'", TypeName(k))
		}
		for _, it := range x.Items {
			if err := checkHashable(it); err != nil {
				return err
			}
		}
	}
	return nil
}

// CheckHashable reports TypeError for values that cannot be dict keys or set items.
func CheckHashable(k any) error { return checkHashable(k) }
