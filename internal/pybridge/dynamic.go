package pybridge

import (
	"encoding/json"
	"fmt"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/samautomateai/gorobot/internal/pyexpr"
)

// The dynamic library API (get_keyword_names, run_keyword, ...) is called
// by the wrapper, which returns the raw results. This file validates them
// and builds keywords like Robot Framework's DynamicKeywordCreator.

type dynamicCall struct {
	Method    string   `json:"method"`
	Value     any      `json:"value"`
	Error     *Failure `json:"error"`
	TypeError string   `json:"type_error"`
}

type dynamicKeyword struct {
	Name         any            `json:"name"`
	Args         *dynamicCall   `json:"get_keyword_arguments"`
	Tags         *dynamicCall   `json:"get_keyword_tags"`
	Doc          *dynamicCall   `json:"get_keyword_documentation"`
	Types        *dynamicCall   `json:"get_keyword_types"`
	DefaultTypes map[string]any `json:"default_types"`
}

type dynamicLibrary struct {
	Library      string           `json:"library"`
	Names        dynamicCall      `json:"names"`
	RunKeyword   string           `json:"run_keyword"`
	NamedSupport bool             `json:"named_support"`
	Hybrid       bool             `json:"hybrid"`
	Keywords     []dynamicKeyword `json:"keywords"`
}

type dynamicError struct{ msg string }

func (e *dynamicError) Error() string { return e.msg }

func (c *dynamicCall) failed(format string, args ...any) error {
	return &dynamicError{fmt.Sprintf("Calling dynamic method '%s' failed: %s", c.Method, fmt.Sprintf(format, args...))}
}

// rfTypeName is robot.utils.type_name for decoded values.
func rfTypeName(v any) string {
	if t, ok := v.(interface{ RFTypeName() string }); ok {
		return t.RFTypeName()
	}
	switch x := v.(type) {
	case nil:
		return "None"
	case string:
		return "string"
	case bool:
		return "boolean"
	case int64:
		return "integer"
	case float64:
		return "float"
	case []byte:
		return "bytes"
	case *pyexpr.Dict:
		if x.Dot {
			return "DotDict"
		}
		return "dictionary"
	}
	return pyexpr.TypeName(v)
}

// toString is _to_string: strings, UTF-8 bytes, optionally tuples and None.
func (c *dynamicCall) toString(v any, allowTuple, allowNone bool) (any, error) {
	switch x := v.(type) {
	case string:
		return x, nil
	case []byte:
		if !utf8.Valid(x) {
			return nil, c.failed("'utf-8' codec can't decode bytes: invalid UTF-8")
		}
		return string(x), nil
	case *pyexpr.List:
		if allowTuple && !x.Set && len(x.Items) > 0 {
			return x, nil
		}
	case nil:
		if allowNone {
			return nil, nil
		}
	}
	allowed := "a string"
	if allowTuple {
		allowed = "a string or a non-empty tuple"
	}
	return nil, c.failed("Return value must be %s, got %s.", allowed, rfTypeName(v))
}

// toListOfStrings is _to_list_of_strings.
func (c *dynamicCall) toListOfStrings(v any, allowTuples bool) ([]any, error) {
	allowed := "strings"
	if allowTuples {
		allowed = "strings or non-empty tuples"
	}
	invalid := c.failed("Return value must be a list of %s, got %s.", allowed, rfTypeName(v))
	if v == nil {
		return nil, nil
	}
	l, ok := v.(*pyexpr.List)
	if !ok {
		return nil, invalid
	}
	out := []any{}
	for _, it := range l.Items {
		switch x := it.(type) {
		case string, []byte:
		case *pyexpr.List:
			if !allowTuples || x.Set || len(x.Items) == 0 {
				return nil, invalid
			}
		default:
			return nil, invalid
		}
		s, err := c.toString(it, allowTuples, false)
		if err != nil {
			return nil, err
		}
		out = append(out, s)
	}
	return out, nil
}

func (c *dynamicCall) result() (any, error) {
	if c.Error != nil {
		return nil, c.failed("%s", c.Error.Message)
	}
	if c.TypeError != "" {
		return nil, &dynamicError{c.TypeError}
	}
	return Decode(c.Value), nil
}

// buildDynamicKeywords turns raw dynamic API results into keywords.
func buildDynamicKeywords(raw json.RawMessage) ([]Keyword, error) {
	var lib dynamicLibrary
	dec := json.NewDecoder(bytesReader(raw))
	dec.UseNumber()
	if err := dec.Decode(&lib); err != nil {
		return nil, err
	}
	namesValue, err := lib.Names.result()
	var names []any
	if err == nil {
		names, err = lib.Names.toListOfStrings(namesValue, false)
	}
	if err != nil {
		return nil, &Failure{Message: fmt.Sprintf("Getting keyword names from library '%s' failed: %s", lib.Library, err), Plain: true}
	}
	if lib.Hybrid {
		return nil, nil
	}
	byName := map[string]dynamicKeyword{}
	for _, k := range lib.Keywords {
		byName[fmt.Sprint(nameString(Decode(k.Name)))] = k
	}
	seen := map[string]bool{}
	var out []Keyword
	for _, n := range names {
		name := n.(string)
		if seen[name] {
			continue
		}
		seen[name] = true
		k := Keyword{Name: PrintableName(name, true), Method: "__dynamic__:" + name, Dynamic: true,
			NamedSupport: lib.NamedSupport, Tags: []string{}}
		k.Spec = dynamicSpec([]any{"*varargs"})
		if err := buildDynamicKeyword(&k, byName[name], lib); err != nil {
			k.Error = err.Error()
		}
		out = append(out, k)
	}
	return out, nil
}

func nameString(v any) any {
	if b, ok := v.([]byte); ok {
		return string(b)
	}
	return v
}

func buildDynamicKeyword(k *Keyword, raw dynamicKeyword, lib dynamicLibrary) error {
	var args []any
	if raw.Args != nil {
		value, err := raw.Args.result()
		if err != nil {
			return err
		}
		if value != nil {
			if args, err = raw.Args.toListOfStrings(value, true); err != nil {
				return err
			}
		}
	}
	if args == nil {
		args = []any{"*varargs"}
		if lib.NamedSupport {
			args = append(args, "**kwargs")
		}
	}
	if err := validateDynamicSpec(args); err != nil {
		return err
	}
	spec := dynamicSpec(args)
	if !lib.NamedSupport {
		prefix := fmt.Sprintf("Too few '%s' method parameters to support ", lib.RunKeyword)
		if len(spec.NamedOnly) > 0 {
			return &dynamicError{prefix + "named-only arguments."}
		}
		if spec.KwArgs != "" {
			return &dynamicError{prefix + "free named arguments."}
		}
	}
	spec.TypeInfo = map[string]any{"kind": "dict", "items": []any{}}
	if raw.Types != nil {
		if raw.Types.Error != nil || raw.Types.TypeError != "" {
			_, err := raw.Types.result()
			return err
		}
		spec.TypeInfo = raw.Types.Value
	}
	spec.DefaultTypes = raw.DefaultTypes
	k.Spec = spec
	if raw.Tags != nil {
		value, err := raw.Tags.result()
		if err != nil {
			return err
		}
		tags, err := raw.Tags.toListOfStrings(value, false)
		if err != nil {
			return err
		}
		for _, t := range tags {
			k.Tags = append(k.Tags, t.(string))
		}
	}
	if raw.Doc != nil {
		value, err := raw.Doc.result()
		if err != nil {
			return err
		}
		if value != nil && value != "" {
			doc, err := raw.Doc.toString(value, false, true)
			if err != nil {
				return err
			}
			if doc != nil {
				k.Doc = doc.(string)
			}
		}
	}
	return nil
}

// argument splits a dynamic argument into name and default.
func argument(a any) (name string, def any, hasDefault bool, valid bool) {
	switch x := a.(type) {
	case string:
		if n, d, ok := strings.Cut(x, "="); ok {
			return n, d, true, true
		}
		return x, nil, false, true
	case *pyexpr.List:
		if len(x.Items) < 1 || len(x.Items) > 2 {
			return "", nil, false, false
		}
		n, ok := x.Items[0].(string)
		if !ok || strings.HasPrefix(n, "*") && len(x.Items) == 2 {
			return "", nil, false, false
		}
		if len(x.Items) == 2 {
			return n, x.Items[1], true, true
		}
		return n, nil, false, true
	}
	return "", nil, false, false
}

// validateDynamicSpec is ArgumentSpecParser.parse validation for dynamic libraries.
func validateDynamicSpec(args []any) error {
	fail := func(msg string) error { return &dynamicError{"Invalid argument specification: " + msg} }
	varNamed, namedOnly, positionalOnly, defaults := false, false, false, false
	for _, a := range args {
		name, _, hasDefault, valid := argument(a)
		if !valid {
			return fail(fmt.Sprintf("Invalid argument \"%s\".", pyexpr.Repr(a)))
		}
		switch {
		case varNamed:
			return fail("Only last argument can be kwargs.")
		case name == "/":
			if positionalOnly {
				return fail("Too many positional-only separators.")
			}
			if namedOnly {
				return fail("Positional-only separator must be before named-only arguments.")
			}
			positionalOnly, defaults = true, false
		case hasDefault:
			defaults = true
		case strings.HasPrefix(name, "**"):
			varNamed = true
		case strings.HasPrefix(name, "*"):
			if namedOnly {
				return fail("Cannot have multiple varargs.")
			}
			namedOnly = true
		case defaults && !namedOnly:
			return fail("Non-default argument after default arguments.")
		}
	}
	return nil
}

// dynamicSpec is DynamicArgumentParser.parse for a validated specification.
func dynamicSpec(args []any) Spec {
	spec := Spec{Types: map[string]string{}}
	namedOnly := false
	for _, a := range args {
		name, def, hasDefault, valid := argument(a)
		if !valid || spec.KwArgs != "" {
			continue
		}
		switch {
		case name == "/":
			spec.PositionalOnly = len(spec.Positional)
		case hasDefault:
			if namedOnly {
				spec.NamedOnly = append(spec.NamedOnly, name)
			} else {
				spec.Positional = append(spec.Positional, name)
			}
			spec.Defaults = append(spec.Defaults, [2]any{name, Encode(def)})
		case strings.HasPrefix(name, "**"):
			spec.KwArgs = name[2:]
		case strings.HasPrefix(name, "*"):
			if !namedOnly && name != "*" {
				spec.VarArgs = name[1:]
			}
			namedOnly = true
		case namedOnly:
			spec.NamedOnly = append(spec.NamedOnly, name)
		default:
			spec.Positional = append(spec.Positional, name)
		}
	}
	return spec
}

// PrintableName is robot.utils.printable_name.
func PrintableName(s string, codeStyle bool) string {
	if codeStyle && strings.Contains(s, "_") {
		s = strings.ReplaceAll(s, "_", " ")
	}
	parts := strings.FieldsFunc(s, unicode.IsSpace)
	if codeStyle && len(parts) == 1 && !(isAlpha(s) && strings.ToLower(s) == s) {
		parts = splitCamelCase(parts[0])
	}
	for i, p := range parts {
		r, size := utf8.DecodeRuneInString(p)
		parts[i] = string(unicode.ToUpper(r)) + p[size:]
	}
	return strings.Join(parts, " ")
}

func isAlpha(s string) bool {
	if s == "" {
		return false
	}
	for _, r := range s {
		if !unicode.IsLetter(r) {
			return false
		}
	}
	return true
}

func splitCamelCase(s string) []string {
	rs := []rune(s)
	var tokens []string
	var token []rune
	for i, c := range rs {
		prev, next := ' ', ' '
		if i > 0 {
			prev = rs[i-1]
		}
		if i+1 < len(rs) {
			next = rs[i+1]
		}
		var boundary bool
		switch {
		case unicode.IsDigit(prev):
			boundary = !unicode.IsDigit(c)
		case unicode.IsUpper(c):
			boundary = unicode.IsLower(next) || unicode.IsLetter(prev) && !unicode.IsUpper(prev)
		default:
			boundary = unicode.IsDigit(c)
		}
		if boundary {
			if len(token) > 0 {
				tokens = append(tokens, string(token))
			}
			token = []rune{c}
		} else {
			token = append(token, c)
		}
	}
	if len(token) > 0 {
		tokens = append(tokens, string(token))
	}
	return tokens
}

// staticTags is StaticKeywordCreator.get_tags for the raw robot_tags.
func (p *Provider) staticTags(k *Keyword) {
	if k.RobotTags == nil {
		return
	}
	raw := Decode(k.RobotTags)
	k.RobotTags = nil
	k.Tags = []string{}
	list, ok := raw.(*pyexpr.List)
	if !ok {
		if items, isList := p.listLike(raw); isList {
			list, ok = pyexpr.NewList(items...), true
		}
	}
	if !ok {
		if k.Error == "" {
			k.Error = fmt.Sprintf("Expected tags to be list-like, got %s.", rfTypeName(raw))
		}
		return
	}
	for _, t := range list.Items {
		k.Tags = append(k.Tags, pyexpr.Str(t))
	}
}
