package running

import (
	"fmt"

	"github.com/samautomateai/gorobot/internal/pyexpr"
)

// libraryByName is KeywordStore.get_library for names: an exact name wins,
// otherwise exactly one case, space and underscore insensitive match.
func (ns *Namespace) libraryByName(name any) (*Library, error) {
	if name == nil {
		return nil, failf("Library can not be None.")
	}
	s, ok := name.(string)
	if !ok {
		return nil, failf("No library '%s' found.", pyexpr.Str(name))
	}
	for _, lib := range ns.libraries {
		if lib.Name == s {
			return lib, nil
		}
	}
	var matches []*Library
	for _, lib := range ns.libraries {
		if normName(lib.Name) == normName(s) {
			matches = append(matches, lib)
		}
	}
	switch len(matches) {
	case 1:
		return matches[0], nil
	case 0:
		return nil, failf("No library '%s' found.", s)
	}
	return nil, failf("Multiple libraries matching '%s' found.", s)
}

// libraryInstance returns the current instance of a library: the Python
// object for Python libraries, and a keyword proxy for native ones.
func (r *Runner) libraryInstance(lib *Library) (any, error) {
	if lib.handle != "" && r.python != nil {
		return r.python.Instance(lib.handle)
	}
	return &nativeLibraryInstance{r: r, lib: lib}, nil
}

// nativeLibraryInstance exposes the keywords of a native library as methods
// named like the Python implementation (convert_to_integer).
type nativeLibraryInstance struct {
	r   *Runner
	lib *Library
}

func (n *nativeLibraryInstance) TypeName() string { return n.lib.RealName() }

func (n *nativeLibraryInstance) String() string {
	return fmt.Sprintf("<%s library>", n.lib.RealName())
}

func (n *nativeLibraryInstance) GetAttr(name string) (any, error) {
	for _, kw := range n.lib.Keywords {
		if normName(kw.Name) == normName(name) {
			kw := kw
			return pyexpr.Callable(func(args []any, kwargs map[string]any) (any, error) {
				items := valueItems(args)
				for k, v := range kwargs {
					items = append(items, argItem{name: k, named: true, value: v})
				}
				h := &handler{lib: kw, library: n.lib}
				v, err := n.r.invoke(h, items, nil)
				if err != nil {
					return nil, &pyexpr.Error{Type: "RuntimeError", Message: asExec(err).Message}
				}
				return v, nil
			}), nil
		}
	}
	return nil, &pyexpr.Error{Type: "AttributeError", Message: fmt.Sprintf("'%s' object has no attribute '%s'", n.lib.RealName(), name)}
}

func (n *nativeLibraryInstance) Call([]any, map[string]any) (any, error) {
	return nil, &pyexpr.Error{Type: "TypeError", Message: fmt.Sprintf("'%s' object is not callable", n.lib.RealName())}
}
