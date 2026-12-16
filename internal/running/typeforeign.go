package running

import (
	"fmt"
	"math/big"
	"runtime"
	"sort"
	"strconv"
	"strings"

	"github.com/samautomateai/gorobot/internal/pybridge"
	"github.com/samautomateai/gorobot/internal/pyexpr"
)

// Library keywords written in other languages describe their argument types
// with language neutral descriptors (see docs/development/library-wrapper-protocol.md).
// This file turns descriptors into TypeInfo and implements the conversions
// that only foreign types need: enumerations, TypedDicts, custom converters
// and recursive type aliases.

type enumInfo struct {
	typeRef  string
	typeName string
	intEnum  bool
	members  []enumMember
}

type enumMember struct {
	name  string
	value any
}

type typedDictInfo struct {
	items    []typedDictItem
	required []string
}

type typedDictItem struct {
	key  string
	info *TypeInfo
}

type customInfo struct {
	r      *Runner
	handle string
	index  int
}

// descContext collects type aliases so that recursive aliases can be linked.
type descContext struct {
	r          *Runner
	handle     string
	aliases    map[string]*TypeInfo
	recursives []*TypeInfo
}

// typeFromDescriptor builds a TypeInfo from a wrapper type descriptor.
func typeFromDescriptor(d any, ctx *descContext) (*TypeInfo, error) {
	m, ok := d.(map[string]any)
	if !ok {
		return &TypeInfo{}, nil
	}
	if s, ok := m["string"].(string); ok {
		info, err := ParseType(s)
		if err != nil {
			return nil, err
		}
		return info, nil
	}
	kind, _ := m["kind"].(string)
	name, _ := m["name"].(string)
	info := &TypeInfo{Name: name, Kind: kind}
	nested := func() error {
		list, ok := m["nested"].([]any)
		if !ok {
			return nil
		}
		info.nestedSeen = true
		for _, n := range list {
			ni, err := typeFromDescriptor(n, ctx)
			if err != nil {
				return err
			}
			info.Nested = append(info.Nested, ni)
		}
		return nil
	}
	switch kind {
	case "union":
		if err := nested(); err != nil {
			return nil, err
		}
		if len(info.Nested) == 0 {
			return nil, dataErrorf("Union cannot be empty.")
		}
		var flat []*TypeInfo
		for _, n := range info.Nested {
			if n.isUnion() {
				flat = append(flat, n.Nested...)
			} else {
				flat = append(flat, n)
			}
		}
		if len(flat) == 1 {
			return flat[0], nil
		}
		info.Name, info.Nested, info.nestedSeen = "Union", flat, true
	case "literal":
		list, _ := m["nested"].([]any)
		if len(list) == 0 {
			return nil, dataErrorf("Literal cannot be empty.")
		}
		info.nestedSeen = true
		for _, item := range list {
			lm, _ := item.(map[string]any)
			lname, _ := lm["name"].(string)
			if invalid, ok := lm["invalid"].(string); ok {
				return nil, dataErrorf("Literal supports only integers, strings, bytes, Booleans, enums and None, value %s is %s.", lname, invalid)
			}
			value := pybridge.Decode(lm["value"])
			lit := &TypeInfo{Name: lname, Kind: "literalvalue", literal: true, litValue: value}
			if e, ok := lm["enum"]; ok {
				ei, err := typeFromDescriptor(e, ctx)
				if err != nil {
					return nil, err
				}
				lit.enum = ei.enum
			}
			info.Nested = append(info.Nested, lit)
		}
	case "enum":
		e := &enumInfo{typeName: name}
		e.typeRef, _ = m["type"].(string)
		e.intEnum, _ = m["int"].(bool)
		members, _ := m["members"].([]any)
		for _, mm := range members {
			pair, _ := mm.([]any)
			if len(pair) == 2 {
				e.members = append(e.members, enumMember{name: fmt.Sprint(pair[0]), value: pybridge.Decode(pair[1])})
			}
		}
		info.enum = e
	case "typeddict":
		td := &typedDictInfo{}
		items, _ := m["items"].([]any)
		for _, it := range items {
			pair, _ := it.([]any)
			if len(pair) != 2 {
				continue
			}
			ni, err := typeFromDescriptor(pair[1], ctx)
			if err != nil {
				return nil, err
			}
			td.items = append(td.items, typedDictItem{key: fmt.Sprint(pair[0]), info: ni})
		}
		required, _ := m["required"].([]any)
		for _, r := range required {
			td.required = append(td.required, fmt.Sprint(r))
		}
		info.typed = td
	case "custom":
		index, _ := m["converter"].(float64)
		info.custom = &customInfo{r: ctx.r, handle: ctx.handle, index: int(index)}
	case "recursive":
		id, _ := m["id"].(string)
		info.recursiveID = id
		ctx.recursives = append(ctx.recursives, info)
	case "any", "object", "str", "bool", "int", "float", "decimal", "bytes", "bytearray", "datetime",
		"date", "timedelta", "path", "none", "sequence", "list", "tuple", "mapping", "dict", "set",
		"frozenset", "secret", "ellipsis":
		if err := nested(); err != nil {
			return nil, err
		}
	default:
		info.Kind = ""
		if err := nested(); err != nil {
			return nil, err
		}
	}
	info.abc, _ = m["abc"].(string)
	info.class, _ = m["class"].(string)
	info.mutable, _ = m["mutable"].(bool)
	if alias, ok := m["alias"].(string); ok {
		info.alias = alias
		if id, ok := m["alias_id"].(string); ok && ctx.aliases != nil {
			ctx.aliases[id] = info
		}
	}
	return info, nil
}

// typeFromTopDescriptor parses and validates one argument's descriptor.
func typeFromTopDescriptor(d any, ctx *descContext) (*TypeInfo, error) {
	info, err := typeFromDescriptor(d, ctx)
	if err != nil {
		return nil, err
	}
	for _, rec := range ctx.recursives {
		rec.target = ctx.aliases[rec.recursiveID]
	}
	ctx.recursives = nil
	if err := info.validateNested(); err != nil {
		return nil, err
	}
	return info, nil
}

// --- enumerations ---

func (t *TypeInfo) enumNoConversion(v any) bool {
	m, ok := v.(*pyexpr.EnumMember)
	return ok && m.Type == t.enum.typeRef
}

func (t *TypeInfo) enumMember(m enumMember) *pyexpr.EnumMember {
	return &pyexpr.EnumMember{Type: t.enum.typeRef, TypeName: t.enum.typeName, Name: m.name, Value: m.value, Int: t.enum.intEnum}
}

func (t *TypeInfo) convertEnum(v any) (any, *convError) {
	e := t.enum
	s, isStr := v.(string)
	if !isStr {
		return t.enumByInt(v)
	}
	for _, m := range e.members {
		if m.name == s {
			return t.enumMember(m), nil
		}
	}
	names := make([]string, len(e.members))
	for i, m := range e.members {
		names[i] = m.name
	}
	sort.Strings(names)
	norm := func(x string) string {
		x = normName(x)
		return strings.ReplaceAll(x, "-", "")
	}
	var matches []string
	for _, n := range names {
		if norm(n) == norm(s) {
			matches = append(matches, n)
		}
	}
	if len(matches) == 1 {
		for _, m := range e.members {
			if m.name == matches[0] {
				return t.enumMember(m), nil
			}
		}
	}
	if len(matches) > 1 {
		return nil, &convError{fmt.Sprintf("%s has multiple members matching '%s'. Available: %s", t.TypeName(), s, quotedSeq(matches))}
	}
	available := names
	if e.intEnum {
		if out, err := t.enumByInt(s); err == nil {
			return out, nil
		}
		available = make([]string, len(names))
		for i, n := range names {
			for _, m := range e.members {
				if m.name == n {
					available[i] = fmt.Sprintf("%s (%s)", n, pyexpr.Str(m.value))
				}
			}
		}
	}
	return nil, &convError{fmt.Sprintf("%s does not have member '%s'. Available: %s", t.TypeName(), s, quotedSeq(available))}
}

// enumByInt is EnumConverter._find_by_int_value.
func (t *TypeInfo) enumByInt(v any) (any, *convError) {
	n, err := ToInteger(v, nil)
	if err != nil {
		return nil, &convError{}
	}
	var values []int64
	for _, m := range t.enum.members {
		if mv, ok := m.value.(int64); ok {
			if mv == n {
				return t.enumMember(m), nil
			}
			values = append(values, mv)
		}
	}
	sort.Slice(values, func(i, j int) bool { return values[i] < values[j] })
	strs := make([]string, len(values))
	for i, x := range values {
		strs[i] = strconv.FormatInt(x, 10)
	}
	return nil, &convError{fmt.Sprintf("%s does not have value '%d'. Available: %s", t.TypeName(), n, quotedSeq(strs))}
}

func quotedSeq(items []string) string {
	q := make([]string, len(items))
	for i, s := range items {
		q[i] = "'" + s + "'"
	}
	return seqJoin(q, " and ")
}

// --- TypedDict ---

func (t *TypeInfo) typedItem(key string) (*TypeInfo, bool) {
	for _, it := range t.typed.items {
		if it.key == key {
			return it.info, true
		}
	}
	return nil, false
}

func (t *TypeInfo) typedNoConversion(v any) bool {
	d, ok := v.(*pyexpr.Dict)
	if !ok {
		return false
	}
	for _, k := range d.Keys() {
		ks, ok := k.(string)
		if !ok {
			return false
		}
		info, known := t.typedItem(ks)
		if !known {
			return false
		}
		val, _ := d.Get(k)
		if !info.noConversionNeeded(val) {
			return false
		}
	}
	for _, r := range t.typed.required {
		if _, ok := d.Get(r); !ok {
			return false
		}
	}
	return true
}

func (t *TypeInfo) convertTypedDict(v any) (any, *convError) {
	var d *pyexpr.Dict
	switch x := v.(type) {
	case string:
		parsed, err := literalEval(x, "dict", func(p any) bool {
			_, ok := p.(*pyexpr.Dict)
			return ok
		})
		if err != nil {
			return nil, err
		}
		d = parsed.(*pyexpr.Dict)
	case *pyexpr.Dict:
		d = x
	default:
		dd, ok := dictLike(v)
		if !ok {
			return nil, &convError{}
		}
		d = dd
	}
	out := pyexpr.NewDict()
	var notAllowed []string
	for _, k := range d.Keys() {
		val, _ := d.Get(k)
		info, known := t.typedItem(pyexpr.Str(k))
		if _, isStr := k.(string); !isStr || !known {
			notAllowed = append(notAllowed, pyexpr.Str(k))
			out.Set(k, val)
			continue
		}
		if info.Kind != "" || info.custom != nil || info.enum != nil || info.typed != nil {
			key := pyexpr.Str(k)
			c, err := info.Convert(val, &key, "Item")
			if err != nil {
				return nil, &convError{err.Error()}
			}
			val = c
		}
		out.Set(k, val)
	}
	if len(notAllowed) > 0 {
		sort.Strings(notAllowed)
		msg := fmt.Sprintf("Item%s %s not allowed.", pluralS(len(notAllowed)), quotedSeq(notAllowed))
		var available []string
		for _, it := range t.typed.items {
			if _, ok := out.Get(it.key); !ok {
				available = append(available, it.key)
			}
		}
		if len(available) > 0 {
			sort.Strings(available)
			msg += fmt.Sprintf(" Available item%s: %s", pluralS(len(available)), quotedSeq(available))
		}
		return nil, &convError{msg}
	}
	var missing []string
	for _, r := range t.typed.required {
		if _, ok := out.Get(r); !ok {
			missing = append(missing, r)
		}
	}
	if len(missing) > 0 {
		sort.Strings(missing)
		return nil, &convError{fmt.Sprintf("Required item%s %s missing.", pluralS(len(missing)), quotedSeq(missing))}
	}
	return out, nil
}

// dictLike converts mapping objects of other languages to dictionaries.
func dictLike(v any) (*pyexpr.Dict, bool) {
	if dl, ok := v.(pyexpr.DictLike); ok {
		if d, ok, err := dl.AsDict(); err == nil && ok {
			return d, true
		}
	}
	return nil, false
}

// --- custom converters ---

// convertCustom asks the library wrapper to run a custom converter.
func (t *TypeInfo) convertCustom(v any, name *string, kind string) (any, error) {
	c := t.custom
	if c.r == nil || c.r.python == nil {
		return v, nil
	}
	out, status, msg, err := c.r.python.ConvertCustom(c.handle, c.index, v)
	if err != nil {
		return nil, err
	}
	switch status {
	case "ok":
		return out, nil
	case "rejected":
		return nil, t.conversionError(v, name, kind, nil)
	}
	return nil, t.conversionError(v, name, kind, &convError{msg})
}

// --- Decimal, Path ---

// decimalFromString is decimal.Decimal(string) with its canonical str().
func decimalFromString(s string) (*pyexpr.Decimal, bool) {
	s = strings.TrimSpace(s)
	sign := ""
	body := s
	if strings.HasPrefix(body, "+") || strings.HasPrefix(body, "-") {
		if body[0] == '-' {
			sign = "-"
		}
		body = body[1:]
	}
	switch strings.ToLower(body) {
	case "inf", "infinity":
		return &pyexpr.Decimal{S: sign + "Infinity"}, true
	case "nan":
		return &pyexpr.Decimal{S: "NaN"}, true
	}
	mant, expPart := body, ""
	hasExp := false
	if i := strings.IndexAny(body, "eE"); i >= 0 {
		mant, expPart, hasExp = body[:i], body[i+1:], true
	}
	exp := 0
	if hasExp {
		n, err := strconv.Atoi(expPart)
		if err != nil {
			return nil, false
		}
		exp = n
	}
	intPart, frac, _ := strings.Cut(mant, ".")
	if intPart == "" && frac == "" || strings.Count(mant, ".") > 1 {
		return nil, false
	}
	for _, c := range intPart + frac {
		if c < '0' || c > '9' {
			return nil, false
		}
	}
	digits := strings.TrimLeft(intPart+frac, "0")
	if digits == "" {
		digits = "0"
	}
	return &pyexpr.Decimal{S: sign + decimalString(digits, exp-len(frac))}, true
}

// decimalString is Decimal.__str__ (to-scientific-string) for digits and exponent.
func decimalString(digits string, exp int) string {
	leftdigits := exp + len(digits)
	dotplace := 1
	if exp <= 0 && leftdigits > -6 {
		dotplace = leftdigits
	}
	var intpart, fracpart string
	switch {
	case dotplace <= 0:
		intpart, fracpart = "0", "."+strings.Repeat("0", -dotplace)+digits
	case dotplace >= len(digits):
		intpart = digits + strings.Repeat("0", dotplace-len(digits))
	default:
		intpart, fracpart = digits[:dotplace], "."+digits[dotplace:]
	}
	e := ""
	if leftdigits != dotplace {
		e = fmt.Sprintf("E%+d", leftdigits-dotplace)
	}
	return intpart + fracpart + e
}

// decimalFromFloat is Decimal(float): the exact binary value.
func decimalFromFloat(f float64) *pyexpr.Decimal {
	r := new(big.Rat)
	if r.SetFloat64(f) == nil {
		return &pyexpr.Decimal{S: pyexpr.FormatFloat(f)}
	}
	s := r.FloatString(1100)
	s = strings.TrimRight(s, "0")
	s = strings.TrimSuffix(s, ".")
	if s == "-0" || s == "" {
		s = "0"
	}
	d, _ := decimalFromString(s)
	if f == 0 && strings.HasPrefix(pyexpr.FormatFloat(f), "-") {
		return &pyexpr.Decimal{S: "-0"}
	}
	return d
}

// cleanPath is the string form of pathlib.Path(s).
func cleanPath(s string) string {
	if runtime.GOOS == "windows" {
		return strings.ReplaceAll(cleanPosixPath(strings.ReplaceAll(s, "\\", "/")), "/", "\\")
	}
	return cleanPosixPath(s)
}

func cleanPosixPath(s string) string {
	if s == "" {
		return "."
	}
	prefix := ""
	switch {
	case strings.HasPrefix(s, "//") && !strings.HasPrefix(s, "///"):
		prefix = "//"
	case strings.HasPrefix(s, "/"):
		prefix = "/"
	}
	var parts []string
	for _, p := range strings.Split(s, "/") {
		if p != "" && p != "." {
			parts = append(parts, p)
		}
	}
	out := prefix + strings.Join(parts, "/")
	if out == "" {
		return "."
	}
	return out
}

// foreignValue is an object of a library's language (a wrapper reference).
type foreignValue interface {
	HasKind(kind string) bool
	Coerce(kind string) (any, error)
	StrFailure() string
	IsInstance(class string) bool
	Recreate(value any) (any, error)
}

// isInstanceABC is isinstance(value, abc) for the abstract base classes that
// descriptors refer to.
func isInstanceABC(v any, abc string) bool {
	if fv, ok := v.(foreignValue); ok {
		return fv.HasKind(abc)
	}
	switch abc {
	case "Integral":
		switch v.(type) {
		case int64, bool, *pyexpr.BigInt:
			return true
		}
	case "Real", "Complex", "Number":
		switch v.(type) {
		case int64, bool, float64, *pyexpr.BigInt:
			return true
		}
	case "Rational":
		switch v.(type) {
		case int64, bool, *pyexpr.BigInt:
			return true
		}
	case "Sequence", "MutableSequence", "Collection":
		switch x := v.(type) {
		case *pyexpr.List:
			if x.Set {
				return abc == "Collection" && true
			}
			return abc != "MutableSequence" || !x.Tuple
		case string, []byte:
			return abc != "MutableSequence"
		case *pyexpr.ByteArray:
			return true
		case *pyexpr.Dict:
			return abc == "Collection"
		}
	case "Mapping", "MutableMapping":
		_, ok := v.(*pyexpr.Dict)
		return ok
	case "Set", "MutableSet":
		x, ok := v.(*pyexpr.List)
		return ok && x.Set && (abc == "Set" || !x.Frozen)
	case "PathLike", "PurePath":
		_, ok := v.(*pyexpr.Path)
		return ok
	}
	return false
}

// foreignItemsNeedNoConversion checks the items of a foreign container
// against nested types (no_conversion_needed of container converters).
func (t *TypeInfo) foreignItemsNeedNoConversion(v any) bool {
	switch t.Kind {
	case "mapping", "dict":
		d, ok := dictLike(v)
		if !ok || len(t.Nested) != 2 {
			return false
		}
		for _, k := range d.Keys() {
			val, _ := d.Get(k)
			if !t.Nested[0].noConversionNeeded(k) || !t.Nested[1].noConversionNeeded(val) {
				return false
			}
		}
		return true
	case "sequence", "list", "set", "frozenset":
		ll, ok := v.(pyexpr.ListLike)
		if !ok {
			return false
		}
		items, isList, err := ll.AsList()
		if err != nil || !isList {
			return false
		}
		for _, it := range items {
			if !t.Nested[0].noConversionNeeded(it) {
				return false
			}
		}
		return true
	}
	return false
}
