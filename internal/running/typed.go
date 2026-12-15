package running

import (
	"regexp"
	"strings"

	"github.com/samautomateai/gorobot/internal/pyexpr"
)

var typeRe = regexp.MustCompile(`^[A-Za-z_][\w\[\], |.'"=-]*$`)

// splitTyped separates "name: type" (Robot Framework 7.3 typed variables).
func splitTyped(base string) (string, string) {
	i := strings.Index(base, ": ")
	if i <= 0 {
		return base, ""
	}
	typ := strings.TrimSpace(base[i+2:])
	if !typeRe.MatchString(typ) {
		return base, ""
	}
	return strings.TrimSpace(base[:i]), typ
}

var typeNames = map[string]string{
	"int": "integer", "integer": "integer", "float": "float", "bool": "boolean", "boolean": "boolean",
	"str": "string", "string": "string", "list": "list", "dict": "dictionary", "dictionary": "dictionary",
	"tuple": "tuple", "set": "set", "bytes": "bytes", "none": "None", "any": "any", "number": "number",
}

// typeDisplay returns the Robot Framework display name of a type spec.
func typeDisplay(typ string) string {
	if lits, ok := literalValues(typ); ok {
		names := make([]string, len(lits))
		for i, l := range lits {
			names[i] = pyexpr.Repr(l)
		}
		if len(names) == 1 {
			return names[0]
		}
		return strings.Join(names[:len(names)-1], ", ") + " or " + names[len(names)-1]
	}
	var names []string
	for _, alt := range strings.Split(typ, "|") {
		alt = strings.TrimSpace(alt)
		n := typeNames[strings.ToLower(alt)]
		if n == "" {
			n = alt
		}
		names = append(names, n)
	}
	if len(names) == 1 {
		return names[0]
	}
	return strings.Join(names[:len(names)-1], ", ") + " or " + names[len(names)-1]
}

// convertTyped converts a value to the named type using Robot Framework's
// argument conversion rules for the supported built-in types.
func convertTyped(v any, typ string) (any, error) {
	for _, alt := range strings.Split(typ, "|") {
		if out, err := convertOne(v, strings.TrimSpace(alt)); err == nil {
			return out, nil
		}
	}
	return nil, dataErrorf("Value '%s' cannot be converted to %s.", pyexpr.Str(v), typeDisplay(typ))
}

func convertOne(v any, typ string) (any, error) {
	if lits, ok := literalValues(typ); ok {
		return convertLiteral(v, lits)
	}
	low := strings.ToLower(typ)
	if i := strings.IndexByte(low, '['); i > 0 {
		low = low[:i]
	}
	s, isStr := v.(string)
	switch low {
	case "any", "object":
		return v, nil
	case "int", "integer":
		switch x := v.(type) {
		case int64:
			return x, nil
		case bool:
			return nil, dataErrorf("bool")
		case float64:
			if x == float64(int64(x)) {
				return int64(x), nil
			}
			return nil, dataErrorf("fraction")
		}
		if isStr {
			n, err := ToInteger(strings.TrimSpace(s), nil)
			if err == nil && !strings.Contains(s, ".") {
				return n, nil
			}
		}
	case "float", "number":
		switch x := v.(type) {
		case float64:
			return x, nil
		case int64:
			if low == "number" {
				return x, nil
			}
			return float64(x), nil
		}
		if isStr {
			if low == "number" {
				if n, err := pyexpr.ToInt(strings.TrimSpace(s), 10); err == nil {
					return n, nil
				}
			}
			if f, err := pyexpr.ToFloat(s); err == nil {
				return f, nil
			}
		}
	case "bool", "boolean":
		if b, ok := v.(bool); ok {
			return b, nil
		}
		if isStr {
			switch strings.ToUpper(strings.TrimSpace(s)) {
			case "TRUE", "YES", "ON", "1":
				return true, nil
			case "FALSE", "NO", "OFF", "0", "", "NONE":
				return false, nil
			}
		}
		if n, ok := v.(int64); ok {
			return n != 0, nil
		}
	case "str", "string":
		return pyexpr.Str(v), nil
	case "none":
		if v == nil || isStr && strings.EqualFold(s, "none") {
			return nil, nil
		}
	case "list", "tuple", "set", "sequence":
		if l, ok := v.(*pyexpr.List); ok {
			return &pyexpr.List{Items: append([]any{}, l.Items...), Tuple: low == "tuple"}, nil
		}
		if isStr {
			if parsed, err := pyexpr.Evaluate(s, nil); err == nil {
				if l, ok := parsed.(*pyexpr.List); ok {
					return &pyexpr.List{Items: l.Items, Tuple: low == "tuple"}, nil
				}
			}
		}
	case "dict", "dictionary", "mapping":
		if d, ok := v.(*pyexpr.Dict); ok {
			return d, nil
		}
		if isStr {
			if parsed, err := pyexpr.Evaluate(s, nil); err == nil {
				if d, ok := parsed.(*pyexpr.Dict); ok {
					return d, nil
				}
			}
		}
	case "bytes":
		if b, ok := v.([]byte); ok {
			return b, nil
		}
		if isStr {
			return []byte(s), nil
		}
	default:
		return nil, dataErrorf("Unrecognized type '%s'.", typ)
	}
	return nil, dataErrorf("cannot convert")
}

// literalValues parses Literal[...] type specs.
func literalValues(typ string) ([]any, bool) {
	t := strings.TrimSpace(typ)
	if !strings.HasPrefix(t, "Literal[") || !strings.HasSuffix(t, "]") {
		return nil, false
	}
	v, err := pyexpr.Evaluate("["+t[len("Literal["):len(t)-1]+"]", nil)
	if err != nil {
		return nil, false
	}
	l, ok := v.(*pyexpr.List)
	if !ok {
		return nil, false
	}
	return l.Items, true
}

// convertLiteral is LiteralConverter._convert.
func convertLiteral(v any, lits []any) (any, error) {
	var matches []any
	for _, expected := range lits {
		if pyexpr.TypeName(v) == pyexpr.TypeName(expected) && pyexpr.Equal(v, expected) {
			return expected, nil
		}
		var converted any
		var err error
		switch expected.(type) {
		case string:
			converted, err = pyexpr.Str(v), nil
		case bool:
			converted, err = convertOne(v, "bool")
		case int64:
			converted, err = convertOne(v, "int")
		case nil:
			converted, err = convertOne(v, "None")
		default:
			converted, err = v, nil
		}
		if err != nil {
			continue
		}
		if es, ok := expected.(string); ok {
			cs, isStr := converted.(string)
			norm := func(s string) string {
				return strings.ToLower(strings.NewReplacer(" ", "", "_", "", "-", "").Replace(strings.Join(strings.Fields(s), "")))
			}
			if isStr && norm(cs) == norm(es) {
				matches = append(matches, expected)
			}
		} else if pyexpr.Equal(converted, expected) {
			matches = append(matches, expected)
		}
	}
	if len(matches) == 1 {
		return matches[0], nil
	}
	return nil, dataErrorf("No unique match found.")
}
