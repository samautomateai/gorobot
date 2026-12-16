package running

import (
	"fmt"
	"math"
	"math/big"
	"strconv"
	"strings"
	"time"
	"unicode"

	"github.com/samautomateai/gorobot/internal/pyexpr"
	"github.com/samautomateai/gorobot/internal/syntax"
)

// This file ports robot.running.arguments.typeinfo, typeinfoparser and the
// TypeConverter family used for argument and variable conversion. Values use
// the pyexpr model: sets are represented as lists, and datetime, date,
// timedelta, Path and Decimal values are represented with their nearest Go
// equivalents (strings or floats).

// TypeInfo is a parsed type such as int, list[int] or int | None.
type TypeInfo struct {
	Name   string
	Kind   string // canonical kind from typeNames; "" when unrecognized
	Nested []*TypeInfo
	// Literal values (Literal[...] parameters).
	literal    bool
	litValue   any
	nestedSeen bool // name[...] syntax was used (possibly empty)
	// Foreign types described by library wrappers.
	alias       string
	enum        *enumInfo
	typed       *typedDictInfo
	custom      *customInfo
	recursiveID string
	target      *TypeInfo
	// abc is the abstract base class (or "exact:Name" subclass) used for
	// isinstance checks; mutable marks mutable abstract containers.
	abc     string
	mutable bool
	// class is the wrapper identity of the type for isinstance checks.
	class string
}

// foreign tells whether the type is a foreign type with its own converter.
func (t *TypeInfo) foreign() bool {
	return t.enum != nil && !t.literal || t.typed != nil || t.custom != nil || t.recursiveID != ""
}

var typeNames = map[string]string{
	"...": "ellipsis", "ellipsis": "ellipsis", "any": "any", "object": "object",
	"str": "str", "string": "str", "unicode": "str", "bool": "bool", "boolean": "bool",
	"int": "int", "integer": "int", "long": "int", "float": "float", "double": "float",
	"decimal": "decimal", "bytes": "bytes", "bytearray": "bytearray", "datetime": "datetime",
	"date": "date", "timedelta": "timedelta", "path": "path", "none": "none",
	"sequence": "sequence", "list": "list", "tuple": "tuple", "set": "set", "frozenset": "frozenset",
	"mapping": "mapping", "map": "mapping", "dictionary": "dict", "dict": "dict",
	"union": "union", "literal": "literal", "secret": "secret",
}

func newTypeInfo(name string) *TypeInfo {
	return &TypeInfo{Name: name, Kind: typeNames[strings.ToLower(name)]}
}

func (t *TypeInfo) isUnion() bool { return t.Name != "" && syntax.PyTitle(t.Name) == "Union" }

// String is TypeInfo.__str__.
func (t *TypeInfo) String() string {
	if t.alias != "" {
		return t.alias
	}
	if t.recursiveID != "" {
		return t.Name
	}
	if t.isUnion() {
		parts := make([]string, len(t.Nested))
		for i, n := range t.Nested {
			parts[i] = n.String()
		}
		return strings.Join(parts, " | ")
	}
	if !t.nestedSeen {
		return t.Name
	}
	parts := make([]string, len(t.Nested))
	for i, n := range t.Nested {
		parts[i] = n.String()
	}
	return t.Name + "[" + strings.Join(parts, ", ") + "]"
}

// --- parser (TypeInfoTokenizer / TypeInfoParser) ---

type typeToken struct {
	kind  byte // 'n' name, '[', ']', '|', ','
	value string
	pos   int
}

func tokenizeType(src string) []typeToken {
	var toks []typeToken
	rs := []rune(src)
	i := 0
	for i < len(rs) {
		start := i
		c := rs[i]
		i++
		switch {
		case strings.ContainsRune("[]|,", c):
			toks = append(toks, typeToken{byte(c), string(c), start})
		case !unicode.IsSpace(c):
			endAt := "[]|,"
			closing := rune(0)
			if c == '"' || c == '\'' {
				endAt, closing = "", c
			} else if c == 'b' && i < len(rs) && (rs[i] == '"' || rs[i] == '\'') {
				endAt, closing = "", rs[i]
				i++
			}
			for i < len(rs) {
				ch := rs[i]
				if endAt != "" && strings.ContainsRune(endAt, ch) {
					break
				}
				i++
				if closing != 0 && ch == closing {
					break
				}
			}
			toks = append(toks, typeToken{'n', strings.TrimSpace(string(rs[start:i])), start})
		}
	}
	return toks
}

type typeParser struct {
	src  string
	toks []typeToken
	cur  int
}

func (p *typeParser) peek() *typeToken {
	if p.cur < len(p.toks) {
		return &p.toks[p.cur]
	}
	return nil
}

func (p *typeParser) errorf(msg string) error {
	pos := "end"
	if t := p.peek(); t != nil {
		pos = fmt.Sprintf("index %d", t.pos)
	}
	return dataErrorf("Parsing type %s failed: Error at %s: %s", pyexpr.Repr(p.src), pos, msg)
}

func (p *typeParser) match(kind byte) bool {
	if t := p.peek(); t != nil && t.kind == kind {
		p.cur++
		return true
	}
	return false
}

// ParseType is TypeInfo.from_string.
func ParseType(src string) (*TypeInfo, error) {
	p := &typeParser{src: src, toks: tokenizeType(src)}
	info, err := p.typ()
	if err != nil {
		return nil, err
	}
	if p.peek() != nil {
		return nil, p.errorf(fmt.Sprintf("Extra content after '%s'.", info))
	}
	if info.isUnion() && len(info.Nested) < 2 {
		if len(info.Nested) == 0 {
			return nil, p.errorf("Union cannot be empty.")
		}
		return info.Nested[0], nil
	}
	if err := info.validateNested(); err != nil {
		return nil, err
	}
	return info, nil
}

func (p *typeParser) typ() (*TypeInfo, error) {
	t := p.peek()
	if t == nil || t.kind != 'n' {
		return nil, p.errorf("Type name missing.")
	}
	p.cur++
	info := newTypeInfo(t.value)
	if p.match('[') {
		params, err := p.params(info.Kind == "literal")
		if err != nil {
			return nil, err
		}
		info.Nested, info.nestedSeen = params, true
	}
	if p.match('|') {
		rest, err := p.union()
		if err != nil {
			return nil, err
		}
		info = &TypeInfo{Name: "Union", Kind: "union", Nested: append([]*TypeInfo{info}, rest...), nestedSeen: true}
	}
	return info, nil
}

func (p *typeParser) params(literal bool) ([]*TypeInfo, error) {
	var params []*TypeInfo
	var prev *typeToken
	for {
		t := p.peek()
		if t == nil {
			return nil, p.errorf("Closing ']' missing.")
		}
		if t.kind == ']' {
			p.cur++
			break
		}
		if t.kind == ',' {
			if prev == nil || prev.kind == ',' {
				return nil, p.errorf("Type missing before ','.")
			}
			p.cur++
			prev = t
			continue
		}
		var param *TypeInfo
		var err error
		switch t.kind {
		case 'n':
			param, err = p.typ()
		case '[':
			p.cur++
			param = &TypeInfo{nestedSeen: true}
			param.Nested, err = p.params(false)
		default:
			return nil, p.errorf("Type name missing.")
		}
		if err != nil {
			return nil, err
		}
		if literal {
			lit, err := literalParam(param)
			if err != nil {
				return nil, p.errorf(err.Error())
			}
			param = lit
		}
		params = append(params, param)
		prev = t
	}
	if literal && len(params) == 0 {
		return nil, p.errorf("Literal cannot be empty.")
	}
	return params, nil
}

func literalParam(param *TypeInfo) (*TypeInfo, error) {
	if param.Name == "" {
		return nil, &convError{"Invalid literal value " + pyexpr.Repr(param.String()) + "."}
	}
	v, err := pyexpr.Evaluate(param.Name, &pyexpr.Env{Names: map[string]any{}})
	if err != nil {
		return nil, &convError{"Invalid literal value " + pyexpr.Repr(param.String()) + "."}
	}
	switch v.(type) {
	case int64, string, []byte, bool, nil:
	default:
		return nil, &convError{"Invalid literal value " + pyexpr.Repr(param.String()) + "."}
	}
	return &TypeInfo{Name: pyexpr.Repr(v), Kind: "literalvalue", literal: true, litValue: v}, nil
}

func (p *typeParser) union() ([]*TypeInfo, error) {
	var types []*TypeInfo
	for len(types) == 0 || p.match('|') {
		info, err := p.typ()
		if err != nil {
			return nil, err
		}
		if info.isUnion() {
			types = append(types, info.Nested...)
		} else {
			types = append(types, info)
		}
	}
	return types, nil
}

// validateNested is the TypeInfo.nested setter validation.
func (t *TypeInfo) validateNested() error {
	for _, n := range t.Nested {
		if err := n.validateNested(); err != nil {
			return err
		}
	}
	if t.isUnion() || !t.nestedSeen || t.Kind == "" {
		return nil
	}
	count := func(expected int, kind string, offset int) error {
		if len(t.Nested) != expected {
			return t.nestedError(expected, kind, offset)
		}
		return nil
	}
	switch t.Kind {
	case "literal", "literalvalue":
		return nil
	case "tuple":
		if len(t.Nested) > 0 && t.Nested[len(t.Nested)-1].Kind == "ellipsis" {
			return count(2, "Homogenous tuple", -1)
		}
		return nil
	case "list", "sequence", "set", "frozenset":
		return count(1, "", 0)
	case "dict", "mapping":
		return count(2, "", 0)
	}
	return t.nestedError(0, "", 0)
}

func (t *TypeInfo) nestedError(expected int, kind string, offset int) error {
	expected += offset
	actual := len(t.Nested) + offset
	args := make([]string, len(t.Nested))
	for i, n := range t.Nested {
		args[i] = n.String()
	}
	if kind == "" {
		kind = "'" + t.Name
		if expected > 0 {
			kind += "[]"
		}
		kind += "'"
	}
	if expected == 0 {
		return dataErrorf("%s does not accept parameters, '%s[%s]' has %d.", kind, t.Name, strings.Join(args, ", "), actual)
	}
	return dataErrorf("%s requires exactly %d parameter%s, '%s[%s]' has %d.", kind, expected, pluralS(expected), t.Name, strings.Join(args, ", "), actual)
}

// TypeFromVariable is TypeInfo.from_variable: ${x: int}, @{x: int} gives
// list[int], &{x: int} dict[Any, int] and &{x: str=int} dict[str, int].
func TypeFromVariable(identifier byte, typ string) (*TypeInfo, error) {
	switch identifier {
	case '@':
		typ = "list[" + typ + "]"
	case '&':
		kt, vt, ok := strings.Cut(typ, "=")
		if !ok {
			kt, vt = "Any", typ
		}
		typ = "dict[" + kt + ", " + vt + "]"
	}
	info, err := ParseType(typ)
	if err != nil {
		return nil, err
	}
	return info, info.validateVarType()
}

func (t *TypeInfo) validateVarType() error {
	if t.Kind == "" && !t.literal {
		return dataErrorf("Unrecognized type '%s'.", t.Name)
	}
	if t.Kind != "literal" {
		for _, n := range t.Nested {
			if err := n.validateVarType(); err != nil {
				return err
			}
		}
	}
	return nil
}

// --- converters ---

var converterTypeNames = map[string]string{
	"any": "Any", "object": "object", "str": "string", "bool": "boolean", "int": "integer",
	"float": "float", "decimal": "decimal", "bytes": "bytes", "bytearray": "bytearray",
	"datetime": "datetime", "date": "date", "timedelta": "timedelta", "path": "Path",
	"none": "None", "sequence": "Sequence", "list": "list", "tuple": "tuple", "mapping": "Mapping",
	"dict": "dictionary", "set": "set", "frozenset": "frozenset", "secret": "Secret",
}

// TypeName is the converter's type_name used in error messages.
func (t *TypeInfo) TypeName() string {
	if t.foreign() {
		return t.String()
	}
	switch {
	case t.isUnion():
		names := make([]string, len(t.Nested))
		for i, n := range t.Nested {
			names[i] = n.TypeName()
		}
		return seqJoin(names, " or ")
	case t.Kind == "literal":
		names := make([]string, len(t.Nested))
		for i, n := range t.Nested {
			names[i] = n.Name
		}
		return seqJoin(names, " or ")
	}
	if n, ok := converterTypeNames[t.Kind]; ok && len(t.Nested) == 0 {
		return n
	}
	return t.String()
}

func seqJoin(items []string, lastSep string) string {
	if len(items) <= 1 {
		return strings.Join(items, "")
	}
	return strings.Join(items[:len(items)-1], ", ") + lastSep + items[len(items)-1]
}

// convError is a ValueError raised by a converter; empty means no details.
type convError struct{ msg string }

func (e *convError) Error() string { return e.msg }

// Convert is TypeInfo.convert: kind is "Argument", "Return value", ...
func (t *TypeInfo) Convert(v any, name *string, kind string) (any, error) {
	if t.custom != nil {
		return t.convertCustom(v, name, kind)
	}
	if t.recursiveID != "" && t.target != nil {
		out, err := t.target.Convert(v, nil, "Argument")
		if err != nil {
			return nil, t.conversionError(v, name, kind, &convError{err.Error()})
		}
		return out, nil
	}
	if t.noConversionNeeded(v) {
		return v, nil
	}
	if t.Kind == "secret" {
		// SecretConverter: only Secret objects are accepted.
		if kind == strings.ToLower(kind) {
			kind = strings.ToUpper(kind[:1]) + kind[1:]
		}
		if name == nil {
			return nil, &convError{fmt.Sprintf("%s must have type 'Secret', got %s.", kind, typeNameRF(v))}
		}
		return nil, &convError{fmt.Sprintf("%s '%s' must have type 'Secret', got %s.", kind, *name, typeNameRF(v))}
	}
	if !t.handlesValue(v) {
		return nil, t.conversionError(v, name, kind, nil)
	}
	out, err := t.convertValue(v)
	if err != nil {
		return nil, t.conversionError(v, name, kind, err)
	}
	return out, nil
}

func (t *TypeInfo) conversionError(v any, name *string, kind string, err *convError) error {
	typ := ""
	if _, isStr := v.(string); !isStr {
		typ = " (" + typeNameRF(v) + ")"
	}
	ending := "."
	if err != nil && err.msg != "" {
		ending = ": " + err.msg
	}
	if kind == strings.ToLower(kind) {
		kind = strings.ToUpper(kind[:1]) + kind[1:]
	}
	cannot := "cannot be converted to " + t.TypeName() + ending
	if name == nil {
		return &convError{fmt.Sprintf("%s '%s'%s %s", kind, valueText(v), typ, cannot)}
	}
	return &convError{fmt.Sprintf("%s '%s' got value '%s'%s that %s", kind, *name, valueText(v), typ, cannot)}
}

func valueText(v any) string { return safeStrValue(v) }

func (t *TypeInfo) noConversionNeeded(v any) bool {
	switch {
	case t.enum != nil && !t.literal:
		return t.enumNoConversion(v)
	case t.typed != nil:
		return t.typedNoConversion(v)
	case t.custom != nil, t.recursiveID != "":
		return false
	case t.abc != "":
		if strings.HasPrefix(t.abc, "exact:") {
			fv, ok := v.(foreignValue)
			if !ok || !fv.IsInstance(t.class) {
				return false
			}
		} else if !isInstanceABC(v, t.abc) {
			return false
		}
		if _, isStr := v.(string); isStr && t.Kind != "str" {
			return false
		}
		if len(t.Nested) == 0 {
			return true
		}
		if _, foreign := v.(foreignValue); foreign {
			return t.foreignItemsNeedNoConversion(v)
		}
	}
	if fv, ok := v.(foreignValue); ok && t.Kind != "union" && t.Kind != "literal" && t.Kind != "any" && t.Kind != "object" {
		return t.class != "" && len(t.Nested) == 0 && fv.IsInstance(t.class)
	}
	switch t.Kind {
	case "", "any", "object":
		return t.Kind != "" || false
	case "union":
		for _, n := range t.Nested {
			if n.Kind != "object" && n.noConversionNeeded(v) {
				return true
			}
		}
		return false
	case "literal":
		for _, n := range t.Nested {
			if pyexpr.TypeName(v) == pyexpr.TypeName(n.litValue) && pyexpr.Equal(v, n.litValue) {
				return true
			}
		}
		return false
	case "str":
		_, ok := v.(string)
		return ok
	case "secret":
		_, ok := v.(*pyexpr.Secret)
		return ok
	case "bool":
		_, ok := v.(bool)
		return ok
	case "int":
		switch v.(type) {
		case int64, bool, *pyexpr.BigInt:
			return true
		}
		return false
	case "float":
		_, ok := v.(float64)
		return ok
	case "decimal":
		_, ok := v.(*pyexpr.Decimal)
		return ok
	case "path":
		p, ok := v.(*pyexpr.Path)
		return ok && !p.Pure
	case "bytes":
		_, ok := v.([]byte)
		return ok
	case "bytearray":
		_, ok := v.(*pyexpr.ByteArray)
		return ok
	case "none":
		return v == nil
	case "timedelta":
		_, ok := v.(*pyexpr.Timedelta)
		return ok
	case "datetime":
		_, ok := v.(*pyexpr.Datetime)
		return ok
	case "date":
		_, ok := v.(*pyexpr.Date)
		return ok
	case "list", "tuple", "sequence", "set", "frozenset":
		l, ok := v.(*pyexpr.List)
		if !ok {
			return false
		}
		switch t.Kind {
		case "list":
			if l.Tuple || l.Set {
				return false
			}
		case "sequence":
			if l.Set {
				return false
			}
		case "set":
			if !l.Set || l.Frozen {
				return false
			}
		case "frozenset":
			if !l.Frozen {
				return false
			}
		case "tuple":
			if !l.Tuple {
				return false
			}
		}
		if len(t.Nested) == 0 {
			return true
		}
		if t.Kind == "tuple" && t.Nested[len(t.Nested)-1].Kind != "ellipsis" {
			if len(l.Items) != len(t.Nested) {
				return false
			}
			for i, it := range l.Items {
				if !t.Nested[i].noConversionNeeded(it) {
					return false
				}
			}
			return true
		}
		for _, it := range l.Items {
			if !t.Nested[0].noConversionNeeded(it) {
				return false
			}
		}
		return true
	case "dict", "mapping":
		d, ok := v.(*pyexpr.Dict)
		if !ok {
			return false
		}
		if len(t.Nested) < 2 {
			return true
		}
		for _, k := range d.Keys() {
			val, _ := d.Get(k)
			if !t.Nested[0].noConversionNeeded(k) || !t.Nested[1].noConversionNeeded(val) {
				return false
			}
		}
		return true
	}
	return false
}

func (t *TypeInfo) handlesValue(v any) bool {
	_, isStr := v.(string)
	switch {
	case t.enum != nil && !t.literal:
		if t.enum.intEnum {
			switch v.(type) {
			case string, int64:
				return true
			}
			return false
		}
		return isStr
	case t.typed != nil:
		if _, ok := v.(*pyexpr.Dict); ok {
			return true
		}
		_, ok := v.(pyexpr.DictLike)
		return isStr || ok
	}
	if fv, ok := v.(foreignValue); ok {
		switch t.Kind {
		case "", "any", "object", "str", "union", "literal":
			return true
		case "float":
			return fv.HasKind("Real")
		case "list", "tuple", "sequence", "bytes", "bytearray":
			return fv.HasKind("Sequence")
		case "set", "frozenset":
			return fv.HasKind("Collection")
		case "dict", "mapping":
			return fv.HasKind("Mapping")
		case "path":
			return fv.HasKind("PurePath")
		}
		return false
	}
	switch t.Kind {
	case "", "any", "object", "str", "union", "literal":
		return true
	case "bool":
		switch v.(type) {
		case string, int64, float64, nil:
			return true
		}
	case "int":
		switch v.(type) {
		case string, float64:
			return true
		}
	case "float":
		switch v.(type) {
		case string, int64, float64, bool:
			return true
		}
	case "decimal":
		switch v.(type) {
		case string, int64, float64:
			return true
		}
	case "path":
		switch v.(type) {
		case string, *pyexpr.Path:
			return true
		}
	case "bytes", "bytearray":
		switch x := v.(type) {
		case string, []byte, *pyexpr.ByteArray, int64:
			return true
		case *pyexpr.List:
			return !x.Set
		}
	case "list", "tuple", "sequence":
		switch x := v.(type) {
		case string, []byte:
			return true
		case *pyexpr.List:
			return !x.Set
		case pyexpr.ListLike:
			return true
		}
	case "set", "frozenset":
		switch v.(type) {
		case string, *pyexpr.List, *pyexpr.Dict, []byte, pyexpr.ListLike:
			return true
		}
	case "dict", "mapping":
		switch v.(type) {
		case string, *pyexpr.Dict:
			return true
		case pyexpr.DictLike:
			_, ok := dictLike(v)
			return ok
		}
	case "timedelta", "datetime":
		switch v.(type) {
		case string, int64, float64:
			return true
		}
	default:
		return isStr
	}
	return false
}

func (t *TypeInfo) convertValue(v any) (any, *convError) {
	s, isStr := v.(string)
	switch {
	case t.enum != nil && !t.literal:
		return t.convertEnum(v)
	case t.typed != nil:
		return t.convertTypedDict(v)
	}
	switch t.Kind {
	case "":
		return v, nil
	case "any", "object":
		return v, nil
	case "str":
		if isStr {
			return s, nil
		}
		if _, secret := v.(*pyexpr.Secret); secret {
			return nil, &convError{}
		}
		if fv, ok := v.(foreignValue); ok && fv.StrFailure() != "" {
			return nil, &convError{fv.StrFailure()}
		}
		if b, ok := v.(*pyexpr.ByteArray); ok {
			return latin1(b.B), nil
		}
		if b, ok := v.([]byte); ok {
			return latin1(b), nil
		}
		return safeStrValue(v), nil
	case "bool":
		if !isStr {
			return v, nil
		}
		norm := syntax.PyTitle(s)
		if norm == "None" {
			return nil, nil
		}
		if syntax.Active.IsTrue(s) {
			return true, nil
		}
		if syntax.Active.IsFalse(s) {
			return false, nil
		}
		return s, nil
	case "int":
		if f, ok := v.(float64); ok {
			if f == math.Trunc(f) && !math.IsInf(f, 0) {
				return int64(f), nil
			}
			return nil, &convError{"Conversion would lose precision."}
		}
		return convertIntString(s)
	case "decimal":
		switch x := v.(type) {
		case int64:
			return &pyexpr.Decimal{S: strconv.FormatInt(x, 10)}, nil
		case float64:
			return decimalFromFloat(x), nil
		}
		d, ok := decimalFromString(removeNumberSeparators(s))
		if !ok {
			return nil, &convError{}
		}
		return d, nil
	case "float":
		if fv, ok := v.(foreignValue); ok {
			out, err := fv.Coerce("float")
			if err != nil {
				return nil, &convError{}
			}
			return out, nil
		}
		switch x := v.(type) {
		case int64:
			return float64(x), nil
		case bool:
			if x {
				return 1.0, nil
			}
			return 0.0, nil
		case float64:
			return x, nil
		}
		f, err := pyexpr.ToFloat(removeNumberSeparators(s))
		if err != nil {
			return nil, &convError{}
		}
		return f, nil
	case "none":
		if strings.ToUpper(s) == "NONE" || s == "" {
			return nil, nil
		}
		return nil, &convError{}
	case "bytes", "bytearray":
		if b, ok := v.(*pyexpr.ByteArray); ok {
			if t.Kind == "bytes" {
				return append([]byte{}, b.B...), nil
			}
			v = b.B
		}
		out, err := convertBytesValue(v)
		if err != nil || t.Kind == "bytes" {
			return out, err
		}
		return &pyexpr.ByteArray{B: out.([]byte)}, nil
	case "list", "sequence", "set", "frozenset":
		var l *pyexpr.List
		switch x := v.(type) {
		case string:
			if t.Kind == "frozenset" && x == "frozenset()" {
				return pyexpr.NewSet(true), nil
			}
			name := map[string]string{"list": "list", "sequence": "Sequence", "set": "set", "frozenset": "set"}[t.Kind]
			setOK := t.Kind == "set" || t.Kind == "frozenset"
			parsed, err := literalEval(x, name, func(p any) bool {
				l, ok := p.(*pyexpr.List)
				return ok && (setOK || !l.Set)
			})
			if err != nil {
				return nil, err
			}
			l = parsed.(*pyexpr.List)
		case *pyexpr.List:
			l = x
		case []byte:
			items := make([]any, len(x))
			for i, c := range x {
				items[i] = int64(c)
			}
			l = pyexpr.NewList(items...)
		case *pyexpr.Dict:
			l = pyexpr.NewList(x.Keys()...)
		case pyexpr.ListLike:
			items, ok, err := x.AsList()
			if err != nil || !ok {
				return nil, &convError{}
			}
			l = pyexpr.NewList(items...)
		}
		if l == nil {
			return nil, &convError{}
		}
		if fv, ok := v.(foreignValue); ok && t.Kind == "sequence" && (!t.mutable || fv.HasKind("MutableSequence")) {
			// SequenceConverter keeps the object type: type(value)(converted items).
			if len(t.Nested) == 0 {
				return v, nil
			}
			items := make([]any, len(l.Items))
			for i, it := range l.Items {
				idx := strconv.Itoa(i)
				c, err := t.Nested[0].Convert(it, &idx, "Item")
				if err != nil {
					return nil, &convError{err.Error()}
				}
				items[i] = c
			}
			out, err := fv.Recreate(pyexpr.NewList(items...))
			if err != nil {
				return nil, &convError{"Cannot recreate object after converting items."}
			}
			return out, nil
		}
		tuple := l.Tuple && t.Kind == "sequence" && !t.mutable
		items := append([]any{}, l.Items...)
		if len(t.Nested) > 0 {
			for i, it := range items {
				idx := strconv.Itoa(i)
				namePtr := &idx
				if t.Kind == "set" || t.Kind == "frozenset" {
					namePtr = nil
				}
				c, err := t.Nested[0].Convert(it, namePtr, "Item")
				if err != nil {
					return nil, &convError{err.Error()}
				}
				items[i] = c
			}
		}
		if t.Kind == "set" || t.Kind == "frozenset" {
			for _, it := range items {
				if err := pyexpr.CheckHashable(it); err != nil {
					return nil, &convError{err.Error()}
				}
			}
			return pyexpr.NewSet(t.Kind == "frozenset", items...), nil
		}
		return &pyexpr.List{Items: items, Tuple: tuple}, nil
	case "tuple":
		var items []any
		switch x := v.(type) {
		case string:
			parsed, err := literalEval(x, "tuple", func(p any) bool {
				l, ok := p.(*pyexpr.List)
				return ok && !l.Set
			})
			if err != nil {
				return nil, err
			}
			items = append(items, parsed.(*pyexpr.List).Items...)
		case *pyexpr.List:
			items = append(items, x.Items...)
		case []byte:
			for _, c := range x {
				items = append(items, int64(c))
			}
		}
		if len(t.Nested) > 0 {
			homogenous := t.Nested[len(t.Nested)-1].Kind == "ellipsis"
			if !homogenous && len(items) != len(t.Nested) {
				return nil, &convError{fmt.Sprintf("Expected %d item%s, got %d.", len(t.Nested), pluralS(len(t.Nested)), len(items))}
			}
			for i, it := range items {
				conv := t.Nested[0]
				if !homogenous {
					conv = t.Nested[i]
				}
				idx := strconv.Itoa(i)
				c, err := conv.Convert(it, &idx, "Item")
				if err != nil {
					return nil, &convError{err.Error()}
				}
				items[i] = c
			}
		}
		return &pyexpr.List{Items: items, Tuple: true}, nil
	case "dict", "mapping":
		var d *pyexpr.Dict
		if isStr {
			name := "dict"
			if t.Kind == "mapping" {
				name = "Mapping"
			}
			parsed, err := literalEval(s, name, func(p any) bool {
				_, ok := p.(*pyexpr.Dict)
				return ok
			})
			if err != nil {
				return nil, err
			}
			d = parsed.(*pyexpr.Dict)
		} else if dd, ok := v.(*pyexpr.Dict); ok {
			d = dd
		} else if dd, ok := dictLike(v); ok {
			d = dd
		} else {
			return nil, &convError{}
		}
		fv, foreign := v.(foreignValue)
		if foreign && t.Kind == "mapping" && (!t.mutable || fv.HasKind("MutableMapping")) && len(t.Nested) < 2 {
			return v, nil
		}
		out := pyexpr.NewDict()
		for _, k := range d.Keys() {
			val, _ := d.Get(k)
			if len(t.Nested) == 2 {
				ck, err := t.Nested[0].Convert(k, nil, "Key")
				if err != nil {
					return nil, &convError{err.Error()}
				}
				keyName := safeStrValue(k)
				cv, err := t.Nested[1].Convert(val, &keyName, "Item")
				if err != nil {
					return nil, &convError{err.Error()}
				}
				k, val = ck, cv
			}
			out.Set(k, val)
		}
		if foreign && t.Kind == "mapping" && (!t.mutable || fv.HasKind("MutableMapping")) {
			rec, err := fv.Recreate(out)
			if err != nil {
				return nil, &convError{"Cannot recreate object after converting items."}
			}
			return rec, nil
		}
		return out, nil
	case "union":
		unknown := false
		for _, n := range t.Nested {
			if n.Kind == "" {
				unknown = true
				continue
			}
			if out, err := n.Convert(v, nil, "Argument"); err == nil {
				return out, nil
			}
		}
		if unknown {
			return v, nil
		}
		return nil, &convError{}
	case "literal":
		var matches []any
		for _, n := range t.Nested {
			expected := n.litValue
			if pyexpr.TypeName(v) == pyexpr.TypeName(expected) && pyexpr.Equal(v, expected) {
				return expected, nil
			}
			conv := newTypeInfo(map[string]string{"str": "str", "int": "int", "bool": "bool", "NoneType": "none", "bytes": "bytes"}[pyexpr.TypeName(expected)])
			if n.enum != nil {
				conv = &TypeInfo{Name: n.enum.typeName, enum: n.enum}
			}
			converted, err := conv.Convert(v, nil, "Argument")
			if err != nil {
				continue
			}
			if es, ok := expected.(string); ok {
				if cs, ok := converted.(string); ok && normalizeLiteral(cs) == normalizeLiteral(es) {
					matches = append(matches, expected)
				}
			} else if pyexpr.Equal(converted, expected) {
				matches = append(matches, expected)
			}
		}
		if len(matches) == 1 {
			return matches[0], nil
		}
		if len(matches) > 1 {
			return nil, &convError{"No unique match found."}
		}
		return nil, &convError{}
	case "datetime", "date", "timedelta", "secret":
		switch t.Kind {
		case "timedelta":
			secs, err := TimestrToSecs(v)
			if err != nil {
				return nil, &convError{strings.TrimPrefix(asExec(err).Message, "ValueError: ")}
			}
			return &pyexpr.Timedelta{Micros: int64(math.RoundToEven(secs * 1e6))}, nil
		case "datetime", "date":
			if isStr && (strings.EqualFold(s, "now") || strings.EqualFold(s, "today")) {
				if t.Kind == "date" {
					return pyexpr.NewDate(time.Now()), nil
				}
				return pyexpr.NewDatetime(time.Now()), nil
			}
			dt, cerr := convertDateValue(v)
			if cerr != nil {
				return nil, cerr
			}
			if t.Kind == "datetime" {
				return dt, nil
			}
			if dt.T.Hour() != 0 || dt.T.Minute() != 0 || dt.T.Second() != 0 || dt.T.Nanosecond() != 0 {
				return nil, &convError{"Value is datetime, not date."}
			}
			return pyexpr.NewDate(dt.T), nil
		}
		return v, nil
	case "path":
		if p, ok := v.(*pyexpr.Path); ok {
			return &pyexpr.Path{S: p.S}, nil
		}
		if fv, ok := v.(foreignValue); ok {
			out, err := fv.Coerce("str")
			if err != nil {
				return nil, &convError{}
			}
			return &pyexpr.Path{S: cleanPath(pyexpr.Str(out))}, nil
		}
		return &pyexpr.Path{S: cleanPath(s)}, nil
	}
	return v, nil
}

// literalOnly tells whether s could be accepted by ast.literal_eval: the
// only names allowed are True, False and None (and set() for an empty set).
func literalOnly(s string) bool {
	rs := []rune(s)
	for i := 0; i < len(rs); {
		c := rs[i]
		switch {
		case c == '\'' || c == '"':
			q := c
			triple := i+2 < len(rs) && rs[i+1] == q && rs[i+2] == q
			if triple {
				end := strings.Index(string(rs[i+3:]), strings.Repeat(string(q), 3))
				if end < 0 {
					return true // let the parser report it
				}
				i += 3 + len([]rune(string(rs[i+3:])[:end])) + 3
				continue
			}
			i++
			for i < len(rs) && rs[i] != q {
				if rs[i] == '\\' {
					i++
				}
				i++
			}
			i++
		case unicode.IsDigit(c):
			for i < len(rs) && (unicode.IsLetter(rs[i]) || unicode.IsDigit(rs[i]) || rs[i] == '_' || rs[i] == '.') {
				i++
			}
		case unicode.IsLetter(c) || c == '_':
			start := i
			for i < len(rs) && (unicode.IsLetter(rs[i]) || unicode.IsDigit(rs[i]) || rs[i] == '_') {
				i++
			}
			word := string(rs[start:i])
			if i < len(rs) && (rs[i] == '\'' || rs[i] == '"') && len(word) <= 2 && strings.Trim(strings.ToLower(word), "rbu") == "" {
				continue // string prefix
			}
			switch word {
			case "True", "False", "None":
			case "set":
				rest := strings.TrimLeft(string(rs[i:]), " ")
				if !strings.HasPrefix(rest, "()") {
					return false
				}
			default:
				return false
			}
		default:
			i++
		}
	}
	return true
}

// latin1 is bytes.decode('latin-1').
func latin1(b []byte) string {
	r := make([]rune, len(b))
	for i, c := range b {
		r[i] = rune(c)
	}
	return string(r)
}

func normalizeLiteral(s string) string {
	return strings.ToLower(strings.NewReplacer("_", "", "-", "", " ", "").Replace(s))
}

func removeNumberSeparators(s string) string {
	return strings.NewReplacer(" ", "", "_", "").Replace(s)
}

// convertIntString is IntegerConverter._string_convert.
func convertIntString(s string) (any, *convError) {
	value := strings.ToLower(removeNumberSeparators(s))
	base := 10
	for _, pb := range []struct {
		prefix string
		base   int
	}{{"0x", 16}, {"0o", 8}, {"0b", 2}} {
		if parts := strings.Split(value, pb.prefix); len(parts) == 2 && (parts[0] == "" || parts[0] == "-" || parts[0] == "+") {
			value, base = parts[0]+parts[1], pb.base
			break
		}
	}
	if n, err := strconv.ParseInt(strings.TrimPrefix(value, "+"), base, 64); err == nil {
		return n, nil
	}
	if base == 10 {
		// Decimal(value).as_integer_ratio()
		if d, ok := decimalFromString(value); ok {
			if r, ok := new(big.Rat).SetString(d.S); ok {
				if !r.IsInt() {
					return nil, &convError{"Conversion would lose precision."}
				}
				if r.Num().IsInt64() {
					return r.Num().Int64(), nil
				}
				return &pyexpr.BigInt{V: r.Num()}, nil
			}
		}
	}
	return nil, &convError{}
}

// convertBytesValue is BytesConverter.
func convertBytesValue(v any) (any, *convError) {
	switch x := v.(type) {
	case string:
		out := make([]byte, 0, len(x))
		for _, r := range x {
			if r > 255 {
				return nil, &convError{fmt.Sprintf("Character '%c' cannot be mapped to a byte.", r)}
			}
			out = append(out, byte(r))
		}
		return out, nil
	case []byte:
		return append([]byte{}, x...), nil
	case int64:
		v = pyexpr.NewList(x)
	}
	var out []byte
	for _, it := range v.(*pyexpr.List).Items {
		n, err := ToInteger(it, nil)
		if err != nil {
			return nil, &convError{pyexpr.Repr(it) + " is not an integer."}
		}
		if n < 0 || n > 255 {
			return nil, &convError{fmt.Sprintf("%d is not in range 0-255.", n)}
		}
		out = append(out, byte(n))
	}
	return out, nil
}

// literalEval is TypeConverter._literal_eval.
func literalEval(s, name string, ok func(any) bool) (any, *convError) {
	if !literalOnly(s) {
		return nil, &convError{"Invalid expression."}
	}
	v, err := pyexpr.Evaluate(s, &pyexpr.Env{Names: map[string]any{}})
	if err != nil {
		if pe, isPy := err.(*pyexpr.Error); isPy && pe.Type == "TypeError" {
			return nil, &convError{"Evaluating expression failed: " + pe.Message}
		}
		return nil, &convError{"Invalid expression."}
	}
	if !ok(v) {
		return nil, &convError{fmt.Sprintf("Value is %s, not %s.", typeNameRF(v), name)}
	}
	return v, nil
}

// safeStrValue is robot.utils.safe_str.
func safeStrValue(v any) string {
	if b, ok := v.([]byte); ok {
		r := make([]rune, len(b))
		for i, c := range b {
			r[i] = rune(c)
		}
		return string(r)
	}
	return pyexpr.Str(v)
}

// convertDateValue is DateTime.convert_date(value, result_format="datetime").
func convertDateValue(v any) (*pyexpr.Datetime, *convError) {
	switch x := v.(type) {
	case *pyexpr.Datetime:
		return x, nil
	case *pyexpr.Date:
		return &pyexpr.Datetime{T: x.T}, nil
	case int64:
		return pyexpr.NewDatetime(time.Unix(x, 0)), nil
	case float64:
		sec, frac := math.Modf(x)
		return pyexpr.NewDatetime(time.Unix(int64(sec), int64(math.RoundToEven(frac*1e6))*1000)), nil
	}
	s := pyexpr.Str(v)
	var digits strings.Builder
	for _, r := range s {
		if r >= '0' && r <= '9' {
			digits.WriteRune(r)
		}
	}
	n := digits.String()
	if len(n) < 8 || len(n) > 20 {
		return nil, &convError{fmt.Sprintf("Invalid timestamp '%s'.", s)}
	}
	d, tm := n[:8], n[8:]+strings.Repeat("0", max(0, 12-len(n[8:])))
	ts := d[:4] + "-" + d[4:6] + "-" + d[6:8] + " " + tm[:2] + ":" + tm[2:4] + ":" + tm[4:6] + "." + tm[6:]
	dt, err := pyexpr.Strptime(ts, "%Y-%m-%d %H:%M:%S.%f")
	if err != nil {
		return nil, &convError{strings.TrimPrefix(err.Error(), "ValueError: ")}
	}
	return dt, nil
}
