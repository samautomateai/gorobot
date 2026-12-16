package running

import (
	"encoding/json"
	"fmt"
	"sort"
	"strings"

	"github.com/samautomateai/gorobot/internal/pybridge"
	"github.com/samautomateai/gorobot/internal/pyexpr"
)

// Argument binding and conversion for library keywords, initializers and
// variable file functions implemented in other languages. The library
// wrapper only describes signatures and types; this engine decides named
// arguments and converts values (robot.running.arguments.ArgumentConverter).

// argConverter converts the arguments of one callable.
type argConverter struct {
	types        map[string]*TypeInfo // nil: no conversion (robot_types=None)
	defaults     map[string]any
	defaultTypes map[string]*TypeInfo
}

// specFromWrapper builds an ArgSpec and raw default values.
func specFromWrapper(ws pybridge.Spec) (ArgSpec, map[string]any) {
	spec := ArgSpec{Positional: ws.Positional, VarArgs: ws.VarArgs, KwArgs: ws.KwArgs, NamedOnly: ws.NamedOnly,
		PositionalOnly: ws.PositionalOnly, Defaults: map[string]any{}}
	raw := map[string]any{}
	for _, d := range ws.Defaults {
		name := fmt.Sprint(d[0])
		repr := "None"
		if d[1] != nil {
			repr = fmt.Sprint(d[1])
			if b, ok := d[1].(bool); ok {
				repr = map[bool]string{true: "True", false: "False"}[b]
			}
		}
		spec.Defaults[name] = pythonDefault{repr: repr}
		raw[name] = pybridge.Decode(d[1])
	}
	return spec, raw
}

func (s ArgSpec) argumentNames() []string {
	names := append([]string{}, s.Positional...)
	if s.VarArgs != "" {
		names = append(names, s.VarArgs)
	}
	names = append(names, s.NamedOnly...)
	if s.KwArgs != "" {
		names = append(names, s.KwArgs)
	}
	return names
}

// newArgConverter is ArgumentSpec.types setter plus the converter setup.
func (r *Runner) newArgConverter(handle string, ws pybridge.Spec, spec ArgSpec, defaults map[string]any) (*argConverter, error) {
	c := &argConverter{defaults: defaults, defaultTypes: map[string]*TypeInfo{}}
	ctx := &descContext{r: r, handle: handle, aliases: map[string]*TypeInfo{}}
	for name, d := range ws.DefaultTypes {
		if info, err := typeFromTopDescriptor(normalizeJSON(d), ctx); err == nil {
			c.defaultTypes[name] = info
		}
	}
	if ws.TypeInfo == nil {
		return c, nil
	}
	m, _ := normalizeJSON(ws.TypeInfo).(map[string]any)
	kind, _ := m["kind"].(string)
	items, _ := m["items"].([]any)
	c.types = map[string]*TypeInfo{}
	names := spec.argumentNames()
	switch kind {
	case "dict":
		var extra []string
		for _, it := range items {
			pair, _ := it.([]any)
			if len(pair) != 2 {
				continue
			}
			name := fmt.Sprint(pair[0])
			if !contains(names, name) {
				extra = append(extra, name)
				continue
			}
			info, err := typeFromTopDescriptor(pair[1], ctx)
			if err != nil {
				return nil, err
			}
			c.types[name] = info
		}
		if len(extra) > 0 {
			sort.Strings(extra)
			return nil, dataErrorf("Type information given to non-existing argument%s %s.", pluralS(len(extra)), seq2str(toAny(extra)))
		}
	case "list":
		if len(items) > len(names) {
			return nil, dataErrorf("Type information given to %d argument%s but keyword has only %d argument%s.",
				len(items), pluralS(len(items)), len(names), pluralS(len(names)))
		}
		for i, it := range items {
			if it == nil {
				continue
			}
			info, err := typeFromTopDescriptor(it, ctx)
			if err != nil {
				return nil, err
			}
			c.types[names[i]] = info
		}
	default:
		name, _ := m["name"].(string)
		return nil, dataErrorf("Type information must be given as a dictionary or a list, got %s.", name)
	}
	return c, nil
}

// normalizeJSON turns json.Number values into float64 for descriptor parsing.
func normalizeJSON(v any) any {
	switch x := v.(type) {
	case json.Number:
		f, _ := x.Float64()
		return f
	case map[string]any:
		out := make(map[string]any, len(x))
		for k, val := range x {
			if k == "value" || k == "members" {
				out[k] = val // decoded by pybridge.Decode
				continue
			}
			out[k] = normalizeJSON(val)
		}
		return out
	case []any:
		out := make([]any, len(x))
		for i, val := range x {
			out[i] = normalizeJSON(val)
		}
		return out
	}
	return v
}

// convert is ArgumentConverter._convert.
func (c *argConverter) convert(name string, value any) (any, error) {
	if c == nil || c.types == nil || name == "" {
		return value, nil
	}
	if value == nil {
		if d, ok := c.defaults[name]; ok && d == nil {
			return value, nil
		}
	}
	var convErr error
	if info, ok := c.types[name]; ok && info.converts() {
		n := name
		out, err := info.Convert(value, &n, "Argument")
		if err == nil {
			return out, nil
		}
		convErr = err
	}
	if d, ok := c.defaults[name]; ok {
		if info := c.defaultType(name, d, value); info != nil && info.converts() {
			n := name
			if out, err := info.Convert(value, &n, "Argument"); err == nil {
				return out, nil
			}
		}
	}
	if convErr != nil {
		if _, isConv := convErr.(*convError); isConv {
			return nil, &ExecError{Message: "ValueError: " + convErr.Error()}
		}
		return nil, convErr
	}
	return value, nil
}

// defaultType is the conversion based on the type of the default value.
func (c *argConverter) defaultType(name string, d, value any) *TypeInfo {
	if info, ok := c.defaultTypes[name]; ok {
		if info.Kind == "int" && info.abc == "" {
			return &TypeInfo{Name: "Union", Kind: "union", nestedSeen: true, Nested: []*TypeInfo{newTypeInfo("int"), newTypeInfo("float")}}
		}
		return info
	}
	switch d.(type) {
	case string:
		return nil
	case nil:
		if s, ok := value.(string); ok && s == "" {
			return nil
		}
		return newTypeInfo("None")
	case bool:
		return newTypeInfo("bool")
	case int64:
		return &TypeInfo{Name: "Union", Kind: "union", nestedSeen: true, Nested: []*TypeInfo{newTypeInfo("int"), newTypeInfo("float")}}
	}
	return c.defaultTypes[name]
}

// converts tells whether a type has a converter (UnknownConverter does not).
func (t *TypeInfo) converts() bool {
	return t.Kind != "" || t.foreign() || t.literal
}

// argumentName is the declared name an argument value is bound to.
func argumentName(spec ArgSpec, index int, named string) string {
	if named == "" {
		if index < len(spec.Positional) {
			return spec.Positional[index]
		}
		return spec.VarArgs
	}
	if contains(spec.Positional, named) || contains(spec.NamedOnly, named) {
		return named
	}
	return spec.KwArgs
}

// convertCall converts positional and named arguments for a call.
func (c *argConverter) convertCall(spec ArgSpec, pos []any, kwargs [][2]any) ([]any, [][2]any, error) {
	if c == nil || c.types == nil {
		return pos, kwargs, nil
	}
	outPos := make([]any, len(pos))
	for i, v := range pos {
		out, err := c.convert(argumentName(spec, i, ""), v)
		if err != nil {
			return nil, nil, err
		}
		outPos[i] = out
	}
	outKw := make([][2]any, len(kwargs))
	for i, kv := range kwargs {
		out, err := c.convert(argumentName(spec, -1, fmt.Sprint(kv[0])), kv[1])
		if err != nil {
			return nil, nil, err
		}
		outKw[i] = [2]any{kv[0], out}
	}
	return outPos, outKw, nil
}

// pythonArguments is the provider's Arguments hook: it binds the arguments
// of a library initializer, variable file function or listener.
func (r *Runner) pythonArguments(kind, name string, ws pybridge.Spec, args []any) ([]any, [][2]any, error) {
	spec, defaults := specFromWrapper(ws)
	spec.Type, spec.Name = kind, name
	var items []argItem
	for _, a := range args {
		switch x := a.(type) {
		case *pybridge.Named:
			items = append(items, argItem{name: x.Name, named: true, value: x.Value})
		case *pybridge.MaybeNamed:
			if spec.accepts(x.Name) {
				items = append(items, argItem{name: x.Name, named: true, value: x.Value})
			} else {
				items = append(items, argItem{value: x.Full})
			}
		case string:
			if kind == "Variable file" {
				if n, v, ok := splitNamed(x); ok && spec.accepts(n) && !strings.ContainsAny(n, " ") {
					items = append(items, argItem{name: n, named: true, value: v})
					continue
				}
			}
			items = append(items, argItem{value: x})
		default:
			items = append(items, argItem{value: a})
		}
	}
	b, err := bind(name, spec, items)
	if err != nil {
		return nil, nil, err
	}
	pos, kwargs := callArguments(spec, b)
	conv, err := r.newArgConverter("", ws, spec, defaults)
	if err != nil {
		return nil, nil, err
	}
	return conv.convertCall(spec, pos, kwargs)
}

// callArguments maps bound values to positional and keyword arguments,
// leaving parameters not given to their own defaults.
func callArguments(spec ArgSpec, b *Bound) ([]any, [][2]any) {
	var pos []any
	var kwargs [][2]any
	positional := true
	for _, p := range spec.Positional {
		v, given := b.Values[p]
		if _, isDefault := v.(pythonDefault); isDefault || !given {
			positional = false
			continue
		}
		if positional {
			pos = append(pos, v)
		} else {
			kwargs = append(kwargs, [2]any{p, v})
		}
	}
	pos = append(pos, b.VarArgs...)
	for _, p := range spec.NamedOnly {
		if v, ok := b.Values[p]; ok {
			if _, isDefault := v.(pythonDefault); !isDefault {
				kwargs = append(kwargs, [2]any{p, v})
			}
		}
	}
	if b.KwArgs != nil {
		for _, key := range b.KwArgs.Keys() {
			v, _ := b.KwArgs.Get(key)
			kwargs = append(kwargs, [2]any{pyexpr.Str(key), v})
		}
	}
	return pos, kwargs
}
