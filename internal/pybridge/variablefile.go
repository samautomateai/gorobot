package pybridge

import (
	"fmt"

	"github.com/samautomateai/gorobot/internal/pyexpr"
)

// Variable file semantics (robot.variables.filesetter) live in the engine.
// The wrapper only imports the file, calls get_variables or lists the
// module's attributes, and reports the raw values.

// Variables loads a Python or YAML variable file.
func (p *Provider) Variables(path string, args []any) ([][2]any, error) {
	enc := make([]any, len(args))
	for i, a := range args {
		enc[i] = Encode(a)
	}
	p.pending = args
	defer func() { p.pending = nil }()
	v, err := p.simple(map[string]any{"method": "variables", "path": path, "args": enc})
	if err != nil {
		return nil, err
	}
	result, ok := v.(*pyexpr.Dict)
	if !ok {
		return nil, rfErrorf("Invalid variable file result %s.", pyexpr.Repr(v))
	}
	if data, ok := result.Get("yaml"); ok {
		return yamlVariables(data, args)
	}
	getter, _ := result.Get("getter")
	if name, ok := getter.(string); ok {
		value, _ := result.Get("value")
		d, ok := p.dictLike(value)
		if !ok {
			return nil, rfErrorf("Expected '%s' to return a dictionary-like value, got %s.", name, rfTypeName(value))
		}
		return p.decorateVariables(dictItems(d))
	}
	if len(args) > 0 {
		return nil, rfErrorf("Static variable files do not accept arguments.")
	}
	items, _ := result.Get("items")
	var pairs [][2]any
	if l, ok := items.(*pyexpr.List); ok {
		for _, it := range l.Items {
			pair := it.(*pyexpr.List).Items
			pairs = append(pairs, [2]any{pyexpr.Str(pair[0]), pair[1]})
		}
	}
	return p.decorateVariables(pairs)
}

// yamlVariables is YamlImporter.import_variables.
func yamlVariables(data any, args []any) ([][2]any, error) {
	if len(args) > 0 {
		return nil, rfErrorf("YAML variable files do not accept arguments.")
	}
	d, ok := data.(*pyexpr.Dict)
	if !ok {
		return nil, rfErrorf("YAML variable file must be a mapping, got %s.", rfTypeName(data))
	}
	pairs := dictItems(d)
	for i := range pairs {
		pairs[i][1] = dotDictTree(pairs[i][1])
	}
	return pairs, nil
}

func dictItems(d *pyexpr.Dict) [][2]any {
	var out [][2]any
	for _, k := range d.Keys() {
		v, _ := d.Get(k)
		out = append(out, [2]any{pyexpr.Str(k), v})
	}
	return out
}

// decorateVariables is PythonImporter._decorate_and_validate.
func (p *Provider) decorateVariables(pairs [][2]any) ([][2]any, error) {
	out := make([][2]any, 0, len(pairs))
	for _, pair := range pairs {
		name, value := pair[0].(string), pair[1]
		switch {
		case len(name) > 6 && name[:6] == "LIST__":
			items, ok := p.listLike(value)
			if !ok {
				return nil, rfErrorf("Invalid variable '%s': Expected a list-like value, got %s.", name, rfTypeName(value))
			}
			name, value = name[6:], pyexpr.NewList(items...)
		case len(name) > 6 && name[:6] == "DICT__":
			d, ok := p.dictLike(value)
			if !ok {
				return nil, rfErrorf("Invalid variable '%s': Expected a dictionary-like value, got %s.", name, rfTypeName(value))
			}
			name, value = name[6:], dotDict(d)
		}
		out = append(out, [2]any{name, value})
	}
	return out, nil
}

// listLike is robot.utils.is_list_like followed by list(value).
func (p *Provider) listLike(v any) ([]any, bool) {
	switch x := v.(type) {
	case *pyexpr.List:
		return append([]any(nil), x.Items...), true
	case *pyexpr.Dict:
		return x.Keys(), true
	case *Ref:
		if !x.HasKind("Iterable") || x.HasKind("IOBase") || x.HasKind("UserString") {
			return nil, false
		}
		if x.provider == nil {
			x.provider = p
		}
		l, err := x.Coerce("list")
		if list, ok := l.(*pyexpr.List); ok && err == nil {
			return list.Items, true
		}
	}
	return nil, false
}

// dictLike is robot.utils.is_dict_like, converting mappings to dicts.
func (p *Provider) dictLike(v any) (*pyexpr.Dict, bool) {
	switch x := v.(type) {
	case *pyexpr.Dict:
		return x, true
	case *Ref:
		if !x.HasKind("Mapping") {
			return nil, false
		}
		if x.provider == nil {
			x.provider = p
		}
		d, err := x.Coerce("dict")
		if dict, ok := d.(*pyexpr.Dict); ok && err == nil {
			return dict, true
		}
	}
	return nil, false
}

// dotDict is DotDict(value): nested plain dicts (also inside lists) become
// DotDicts.
func dotDict(d *pyexpr.Dict) *pyexpr.Dict {
	out := pyexpr.NewDict()
	out.Dot = true
	for _, k := range d.Keys() {
		v, _ := d.Get(k)
		out.Set(k, dotNested(v))
	}
	return out
}

func dotNested(v any) any {
	switch x := v.(type) {
	case *pyexpr.Dict:
		if x.Dot {
			return x
		}
		return dotDict(x)
	case *pyexpr.List:
		if !x.Tuple && !x.Set {
			for i, it := range x.Items {
				x.Items[i] = dotNested(it)
			}
		}
	}
	return v
}

// dotDictTree is YamlImporter._dot_dict.
func dotDictTree(v any) any {
	switch x := v.(type) {
	case *pyexpr.Dict:
		out := pyexpr.NewDict()
		out.Dot = true
		for _, k := range x.Keys() {
			val, _ := x.Get(k)
			out.Set(k, dotDictTree(val))
		}
		return out
	case *pyexpr.List:
		items := make([]any, len(x.Items))
		for i, it := range x.Items {
			items[i] = dotDictTree(it)
		}
		return pyexpr.NewList(items...)
	}
	return v
}

// rfErrorf creates an error carrying a Robot Framework message as is.
func rfErrorf(format string, args ...any) error {
	return &dynamicError{fmt.Sprintf(format, args...)}
}
