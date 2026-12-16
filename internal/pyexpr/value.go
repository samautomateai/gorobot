// Package pyexpr implements the Python-compatible value model and the
// expression subset Robot Framework evaluates natively (IF/WHILE conditions,
// Evaluate and inline ${{ }} expressions). It never launches Python.
package pyexpr

import (
	"fmt"
	"math"
	"reflect"
	"sort"
	"strconv"
	"strings"
	"unicode"
)

// List is a mutable Python list, or an immutable tuple when Tuple is set.
type List struct {
	Items []any
	Tuple bool
	// Set marks a Python set (unique items, unordered equality); Frozen
	// together with Set marks a frozenset.
	Set    bool
	Frozen bool
}

// NewSet builds a set (or frozenset) from items, dropping duplicates.
func NewSet(frozen bool, items ...any) *List {
	var out []any
	for _, it := range items {
		out = appendUnique(out, it)
	}
	return &List{Items: out, Set: true, Frozen: frozen}
}

func setEqual(x, y *List) bool {
	if len(x.Items) != len(y.Items) {
		return false
	}
	for _, it := range x.Items {
		if !containsValue(y.Items, it) {
			return false
		}
	}
	return true
}

func containsValue(items []any, v any) bool {
	for _, it := range items {
		if Equal(it, v) {
			return true
		}
	}
	return false
}

// Dict is an insertion-ordered Python dictionary.
type Dict struct {
	// Dot marks Robot Framework's DotDict: items are also attributes.
	Dot bool
	// Normalized marks robot.utils.NormalizedDict (as used by Metadata):
	// string keys compare case, space and underscore insensitively, the first
	// spelling of a key is kept and iteration is sorted by normalized key.
	Normalized bool
	keys       []any
	values     map[string]any
	index      map[string]int
}

// NewDict returns an empty ordered dictionary.
func NewDict() *Dict {
	return &Dict{values: map[string]any{}, index: map[string]int{}}
}

func hashKey(k any) string {
	switch v := k.(type) {
	case bool:
		if v {
			return "n:1"
		}
		return "n:0"
	case int64:
		return "n:" + strconv.FormatInt(v, 10)
	case float64:
		if v == math.Trunc(v) && math.Abs(v) < 1e18 {
			return "n:" + strconv.FormatInt(int64(v), 10)
		}
		return "f:" + strconv.FormatFloat(v, 'g', -1, 64)
	case string:
		return "s:" + v
	case nil:
		return "none"
	case Identified:
		return "i:" + v.Identity()
	}
	return "r:" + Repr(k)
}

// NewNormalizedDict returns an empty NormalizedDict ignoring case, spaces
// and underscores.
func NewNormalizedDict() *Dict {
	d := NewDict()
	d.Normalized = true
	return d
}

func normalizeKey(s string) string {
	var b strings.Builder
	for _, r := range strings.ToLower(s) {
		if r == '_' || unicode.IsSpace(r) {
			continue
		}
		b.WriteRune(r)
	}
	return b.String()
}

func (d *Dict) hash(k any) string {
	if s, ok := k.(string); ok && d.Normalized {
		return "s:" + normalizeKey(s)
	}
	return hashKey(k)
}

// Set stores a value, keeping the original insertion position for updates.
func (d *Dict) Set(k, v any) {
	h := d.hash(k)
	if _, ok := d.index[h]; !ok {
		if d.Normalized {
			i := sort.Search(len(d.keys), func(i int) bool { return d.hash(d.keys[i]) > h })
			d.keys = append(d.keys, nil)
			copy(d.keys[i+1:], d.keys[i:])
			d.keys[i] = k
			for j := i; j < len(d.keys); j++ {
				d.index[d.hash(d.keys[j])] = j
			}
		} else {
			d.index[h] = len(d.keys)
			d.keys = append(d.keys, k)
		}
	}
	d.values[h] = v
}

// Get returns a value and whether it exists.
func (d *Dict) Get(k any) (any, bool) {
	v, ok := d.values[d.hash(k)]
	return v, ok
}

// Delete removes a key if present.
func (d *Dict) Delete(k any) bool {
	h := d.hash(k)
	i, ok := d.index[h]
	if !ok {
		return false
	}
	d.keys = append(d.keys[:i], d.keys[i+1:]...)
	delete(d.values, h)
	delete(d.index, h)
	for j := i; j < len(d.keys); j++ {
		d.index[d.hash(d.keys[j])] = j
	}
	return true
}

// Keys returns keys in insertion order.
func (d *Dict) Keys() []any { return append([]any(nil), d.keys...) }

// Len returns the number of items.
func (d *Dict) Len() int { return len(d.keys) }

// Copy returns a shallow copy.
func (d *Dict) Copy() *Dict {
	c := NewDict()
	c.Dot = d.Dot
	c.Normalized = d.Normalized
	for _, k := range d.keys {
		v, _ := d.Get(k)
		c.Set(k, v)
	}
	return c
}

// ToDotDict is robot.utils.DotDict(value): a new DotDict whose nested
// dictionaries (also inside lists, which are updated in place) are DotDicts.
func ToDotDict(d *Dict) *Dict {
	c := NewDict()
	c.Dot = true
	for _, k := range d.keys {
		v, _ := d.Get(k)
		c.Set(k, convertNestedDicts(v))
	}
	return c
}

func convertNestedDicts(v any) any {
	switch x := v.(type) {
	case *Dict:
		if x.Dot {
			return x
		}
		return ToDotDict(x)
	case *List:
		if !x.Tuple {
			for i, it := range x.Items {
				x.Items[i] = convertNestedDicts(it)
			}
		}
	}
	return v
}

// NewList builds a list value.
func NewList(items ...any) *List { return &List{Items: items} }

// TypeName returns the Python type name of a value.
func TypeName(v any) string {
	switch x := v.(type) {
	case nil:
		return "NoneType"
	case *SliceValue:
		return "slice"
	case *Generator:
		if x.kind != "" {
			return x.kind
		}
		return "generator"
	case bool:
		return "bool"
	case int64:
		return "int"
	case float64:
		return "float"
	case string:
		return "str"
	case []byte:
		return "bytes"
	case *List:
		if x.Tuple {
			return "tuple"
		}
		if x.Set {
			if x.Frozen {
				return "frozenset"
			}
			return "set"
		}
		return "list"
	case *Dict:
		if x.Dot {
			return "DotDict"
		}
		return "dict"
	case *Module:
		return "module"
	case Callable:
		return "builtin_function_or_method"
	case *EnumMember:
		return x.TypeName
	case interface{ TypeName() string }:
		return x.TypeName()
	}
	return fmt.Sprintf("%T", v)
}

// Truthy implements Python truth testing.
func Truthy(v any) bool {
	switch x := v.(type) {
	case nil:
		return false
	case bool:
		return x
	case int64:
		return x != 0
	case float64:
		return x != 0
	case string:
		return x != ""
	case *List:
		return len(x.Items) > 0
	case *Dict:
		return x.Len() > 0
	}
	return true
}

// FormatFloat mirrors Python's float repr.
func FormatFloat(f float64) string {
	switch {
	case math.IsInf(f, 1):
		return "inf"
	case math.IsInf(f, -1):
		return "-inf"
	case math.IsNaN(f):
		return "nan"
	}
	s := strconv.FormatFloat(f, 'e', -1, 64)
	mant, expPart, _ := strings.Cut(s, "e")
	exp, _ := strconv.Atoi(expPart)
	if exp < -4 || exp >= 16 {
		sign := "+"
		if exp < 0 {
			sign = "-"
			exp = -exp
		}
		return fmt.Sprintf("%se%s%02d", mant, sign, exp)
	}
	s = strconv.FormatFloat(f, 'f', -1, 64)
	if !strings.ContainsAny(s, ".") {
		s += ".0"
	}
	return s
}

// Str mirrors Python str().
func Str(v any) string {
	switch x := v.(type) {
	case string:
		return x
	case []byte:
		return Repr(x)
	case PyRepresented:
		// Foreign objects know both str() and repr().
		if st, ok := v.(fmt.Stringer); ok {
			return st.String()
		}
	}
	return Repr(v)
}

// Repr mirrors Python repr().
func Repr(v any) string {
	if pr, ok := v.(PyRepresented); ok {
		return pr.PyRepr()
	}
	switch x := v.(type) {
	case nil:
		return "None"
	case *SliceValue:
		return fmt.Sprintf("slice(%s, %s, %s)", Repr(x.Lo), Repr(x.Hi), Repr(x.Step))
	case *Generator:
		if x.kind != "" {
			return fmt.Sprintf("<%s object at %p>", x.kind, x)
		}
		return fmt.Sprintf("<generator object <genexpr> at %p>", x)
	case bool:
		if x {
			return "True"
		}
		return "False"
	case int64:
		return strconv.FormatInt(x, 10)
	case int:
		return strconv.Itoa(x)
	case float64:
		return FormatFloat(x)
	case string:
		return reprString(x)
	case []byte:
		return reprBytes(x)
	case *List:
		parts := make([]string, len(x.Items))
		for i, it := range x.Items {
			parts[i] = Repr(it)
		}
		if x.Tuple {
			if len(parts) == 1 {
				return "(" + parts[0] + ",)"
			}
			return "(" + strings.Join(parts, ", ") + ")"
		}
		if x.Set {
			body := "{" + strings.Join(parts, ", ") + "}"
			if len(parts) == 0 {
				body = ""
			}
			if x.Frozen {
				return "frozenset(" + body + ")"
			}
			if body == "" {
				return "set()"
			}
			return body
		}
		return "[" + strings.Join(parts, ", ") + "]"
	case *Dict:
		parts := make([]string, 0, x.Len())
		for _, k := range x.keys {
			val, _ := x.Get(k)
			parts = append(parts, Repr(k)+": "+Repr(val))
		}
		return "{" + strings.Join(parts, ", ") + "}"
	case *Module:
		return "<module '" + x.Name + "'>"
	case Callable:
		return "<built-in function>"
	case *Type:
		return x.String()
	}
	return fmt.Sprint(v)
}

func reprString(s string) string {
	quote := byte('\'')
	if strings.Contains(s, "'") && !strings.Contains(s, "\"") {
		quote = '"'
	}
	var b strings.Builder
	b.WriteByte(quote)
	for _, r := range s {
		switch {
		case r == '\\':
			b.WriteString(`\\`)
		case r == rune(quote):
			b.WriteByte('\\')
			b.WriteRune(r)
		case r == '\n':
			b.WriteString(`\n`)
		case r == '\r':
			b.WriteString(`\r`)
		case r == '\t':
			b.WriteString(`\t`)
		case r < 0x20 || r == 0x7f:
			fmt.Fprintf(&b, `\x%02x`, r)
		default:
			b.WriteRune(r)
		}
	}
	b.WriteByte(quote)
	return b.String()
}

func numeric(v any) (float64, bool, bool) {
	switch x := v.(type) {
	case bool:
		if x {
			return 1, true, true
		}
		return 0, true, true
	case int64:
		return float64(x), true, true
	case float64:
		return x, false, true
	}
	return 0, false, false
}

// Equal mirrors Python ==.
func Equal(a, b any) bool {
	if eq, ok := equalForeign(a, b); ok {
		return eq
	}
	if fa, _, ok := numeric(a); ok {
		if fb, _, ok2 := numeric(b); ok2 {
			ia, aInt := asInt(a)
			ib, bInt := asInt(b)
			if aInt && bInt {
				return ia == ib
			}
			return fa == fb
		}
		return false
	}
	if c, ok := datetimeCompare(a, b); ok {
		return c == 0
	}
	if ia, ok := a.(Identified); ok {
		ib, ok := b.(Identified)
		return ok && ia.Identity() == ib.Identity()
	}
	switch x := a.(type) {
	case nil:
		return b == nil
	case string:
		y, ok := b.(string)
		return ok && x == y
	case *List:
		y, ok := b.(*List)
		if ok && (x.Set || y.Set) {
			return x.Set && y.Set && setEqual(x, y)
		}
		if !ok || x.Tuple != y.Tuple || len(x.Items) != len(y.Items) {
			return false
		}
		for i := range x.Items {
			if !Equal(x.Items[i], y.Items[i]) {
				return false
			}
		}
		return true
	case *Dict:
		y, ok := b.(*Dict)
		if !ok || x.Len() != y.Len() {
			return false
		}
		for _, k := range x.keys {
			va, _ := x.Get(k)
			vb, ok := y.Get(k)
			if !ok || !Equal(va, vb) {
				return false
			}
		}
		return true
	case []byte:
		y, ok := b.([]byte)
		return ok && string(x) == string(y)
	}
	// Python == never raises for unrelated types; Go panics when comparing
	// uncomparable dynamic types, so check comparability first.
	ta, tb := reflect.TypeOf(a), reflect.TypeOf(b)
	if ta == nil || tb == nil || ta != tb || !ta.Comparable() {
		return false
	}
	return a == b
}

func asInt(v any) (int64, bool) {
	switch x := v.(type) {
	case bool:
		if x {
			return 1, true
		}
		return 0, true
	case int64:
		return x, true
	}
	return 0, false
}

// Compare returns -1, 0 or 1 for orderable values.
func Compare(a, b any) (int, error) {
	if c, ok := datetimeCompare(a, b); ok {
		return c, nil
	}
	if fa, _, ok := numeric(a); ok {
		if fb, _, ok2 := numeric(b); ok2 {
			ia, aInt := asInt(a)
			ib, bInt := asInt(b)
			if aInt && bInt {
				return cmp3(ia < ib, ia > ib), nil
			}
			return cmp3(fa < fb, fa > fb), nil
		}
	}
	switch x := a.(type) {
	case string:
		if y, ok := b.(string); ok {
			return strings.Compare(x, y), nil
		}
	case *List:
		if y, ok := b.(*List); ok && x.Tuple == y.Tuple {
			for i := 0; i < len(x.Items) && i < len(y.Items); i++ {
				if !Equal(x.Items[i], y.Items[i]) {
					return Compare(x.Items[i], y.Items[i])
				}
			}
			return cmp3(len(x.Items) < len(y.Items), len(x.Items) > len(y.Items)), nil
		}
	}
	return 0, &Error{Type: "TypeError", Message: fmt.Sprintf("'<' not supported between instances of '%s' and '%s'", TypeName(a), TypeName(b))}
}

func cmp3(less, greater bool) int {
	if less {
		return -1
	}
	if greater {
		return 1
	}
	return 0
}

// SortValues sorts in place using Python ordering.
func SortValues(items []any) error {
	var err error
	sort.SliceStable(items, func(i, j int) bool {
		c, e := Compare(items[i], items[j])
		if e != nil && err == nil {
			err = e
		}
		return c < 0
	})
	return err
}

// Error is a Python-style exception raised during evaluation.
// VariableNotFound reports a $name variable that does not exist; callers
// turn it into Robot Framework's "Variable '$name' not found." error.
type VariableNotFound struct{ Name string }

func (e *VariableNotFound) Error() string { return "Variable '$" + e.Name + "' not found." }

// Error is a Python exception raised during evaluation.
type Error struct {
	Type    string
	Message string
	// Plain errors are reported without the exception type name.
	Plain bool
}

func (e *Error) Error() string {
	if e.Plain {
		return e.Message
	}
	if e.Message == "" {
		return e.Type
	}
	return e.Type + ": " + e.Message
}

func errorf(kind, format string, args ...any) error {
	return &Error{Type: kind, Message: fmt.Sprintf(format, args...)}
}

// reprBytes mirrors Python's bytes repr: printable ASCII as is, common
// escapes, other bytes as \xNN.
func reprBytes(b []byte) string {
	quote := byte('\'')
	if strings.IndexByte(string(b), '\'') >= 0 && strings.IndexByte(string(b), '"') < 0 {
		quote = '"'
	}
	var sb strings.Builder
	sb.WriteString("b")
	sb.WriteByte(quote)
	for _, c := range b {
		switch {
		case c == '\\':
			sb.WriteString(`\\`)
		case c == quote:
			sb.WriteByte('\\')
			sb.WriteByte(c)
		case c == '\t':
			sb.WriteString(`\t`)
		case c == '\n':
			sb.WriteString(`\n`)
		case c == '\r':
			sb.WriteString(`\r`)
		case c >= 32 && c < 127:
			sb.WriteByte(c)
		default:
			fmt.Fprintf(&sb, `\x%02x`, c)
		}
	}
	sb.WriteByte(quote)
	return sb.String()
}
