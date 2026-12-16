package pybridge

import (
	"fmt"
	"math"
	"os"
	"strconv"
	"strings"
	"unicode"

	"github.com/samautomateai/gorobot/internal/pyexpr"
)

// Listener semantics (robot.output.listeners): API version validation,
// mapping events to listener methods and the arguments each event gets.
// The wrapper only reports which candidate methods exist and calls them.

// Listener is a Python listener instance in the provider.
type Listener struct {
	Handle  string
	Version int
	Events  map[string]bool
	methods map[string]string
}

var listenerEvents = []string{"start_suite", "end_suite", "start_test", "end_test", "start_keyword", "end_keyword",
	"log_message", "message", "output_file", "log_file", "report_file", "xunit_file", "close"}

// listenerMethodNames lists the method names tried for an event: the
// event name, its camelCase form and, for library listeners, the same
// with a leading underscore.
func listenerMethodNames(event string, library bool) []string {
	parts := strings.Split(event, "_")
	camel := parts[0]
	for _, p := range parts[1:] {
		camel += strings.ToUpper(p[:1]) + p[1:]
	}
	names := []string{event, camel}
	if library {
		names = append(names, "_"+event, "_"+camel)
	}
	return names
}

func listenerCandidates(library bool) []string {
	var out []string
	seen := map[string]bool{}
	for _, e := range listenerEvents {
		for _, n := range listenerMethodNames(e, library) {
			if !seen[n] {
				seen[n] = true
				out = append(out, n)
			}
		}
	}
	return out
}

// listenerCall is the call shape of an event for the wrapper.
func listenerCall(event string, version int) []string {
	switch {
	case event == "close":
		return []string{}
	case strings.HasSuffix(event, "_file"):
		return []string{"payload"}
	case event == "log_message" || event == "message":
		if version == 2 {
			return []string{"payload"}
		}
		return []string{"model"}
	case version == 2:
		return []string{"name", "payload"}
	}
	return []string{"model", "model"}
}

// listenerVersion is int(ROBOT_LISTENER_API_VERSION) validated to 2 or 3.
func listenerVersion(has bool, v any) (int, error) {
	if !has {
		return 3, nil
	}
	n, ok := pythonInt(v)
	if !ok {
		return 0, rfErrorf("Unsupported API version '%s'.", pyexpr.Str(v))
	}
	if n != 2 && n != 3 {
		return 0, rfErrorf("Unsupported API version '%d'.", n)
	}
	return int(n), nil
}

// pythonInt is int(value) for the values int() accepts.
func pythonInt(v any) (int64, bool) {
	switch x := v.(type) {
	case bool:
		if x {
			return 1, true
		}
		return 0, true
	case int64:
		return x, true
	case float64:
		if math.IsNaN(x) || math.IsInf(x, 0) {
			return 0, false
		}
		return int64(x), true
	case string:
		s := strings.TrimFunc(x, unicode.IsSpace)
		if strings.Contains(s, "__") || strings.HasPrefix(s, "_") || strings.HasSuffix(s, "_") {
			return 0, false
		}
		n, err := strconv.ParseInt(strings.ReplaceAll(s, "_", ""), 10, 64)
		return n, err == nil
	}
	return 0, false
}

func (p *Provider) listenerFromDescription(v any, library bool) (*Listener, error) {
	d, ok := v.(*pyexpr.Dict)
	if !ok {
		return nil, fmt.Errorf("invalid listener description %s", pyexpr.Repr(v))
	}
	get := func(k string) any { x, _ := d.Get(k); return x }
	has, _ := get("has_version").(bool)
	version, err := listenerVersion(has, get("version"))
	if err != nil {
		return nil, err
	}
	available := map[string]bool{}
	if list, ok := get("methods").(*pyexpr.List); ok {
		for _, m := range list.Items {
			available[pyexpr.Str(m)] = true
		}
	}
	l := &Listener{Handle: pyexpr.Str(get("handle")), Version: version, Events: map[string]bool{}, methods: map[string]string{}}
	for _, e := range listenerEvents {
		for _, n := range listenerMethodNames(e, library) {
			if available[n] {
				l.Events[e], l.methods[e] = true, n
				break
			}
		}
	}
	return l, nil
}

// ImportListener loads a Python listener class or module.
func (p *Provider) ImportListener(name string, args []any, paths []string) (*Listener, error) {
	enc := make([]any, len(args))
	for i, a := range args {
		enc[i] = Encode(a)
	}
	p.pending = args
	defer func() { p.pending = nil }()
	v, err := p.simple(map[string]any{"method": "listener", "name": name, "args": enc, "paths": paths,
		"candidates": listenerCandidates(false)})
	if err != nil {
		return nil, rfErrorf("Importing listener '%s' failed: %s", name, err)
	}
	return p.listenerFromDescription(v, false)
}

// LibraryListeners returns the listeners of the library's current instance
// (ROBOT_LIBRARY_LISTENER), creating the instance if needed.
func (p *Provider) LibraryListeners(handle string) ([]*Listener, error) {
	v, err := p.simple(map[string]any{"method": "library_listeners", "handle": handle,
		"candidates": listenerCandidates(true)})
	if err != nil {
		return nil, err
	}
	var out []*Listener
	list, _ := v.(*pyexpr.List)
	if list == nil {
		return nil, nil
	}
	for _, item := range list.Items {
		if d, ok := item.(*pyexpr.Dict); ok {
			if s, ok := d.Get("string"); ok {
				if strings.ToUpper(pyexpr.Str(s)) == "SELF" {
					v, err := p.simple(map[string]any{"method": "library_instance_listener", "handle": handle,
						"candidates": listenerCandidates(true)})
					if err != nil {
						return nil, err
					}
					l, err := p.listenerFromDescription(v, true)
					if err != nil {
						return nil, err
					}
					out = append(out, l)
					continue
				}
				name, args := SplitArgsFromNameOrPath(pyexpr.Str(s))
				vals := make([]any, len(args))
				for i, a := range args {
					vals[i] = a
				}
				l, err := p.ImportListener(name, vals, nil)
				if err != nil {
					return nil, err
				}
				out = append(out, l)
				continue
			}
		}
		l, err := p.listenerFromDescription(item, true)
		if err != nil {
			return nil, err
		}
		out = append(out, l)
	}
	return out, nil
}

// SplitArgsFromNameOrPath is robot.utils.split_args_from_name_or_path.
func SplitArgsFromNameOrPath(name string) (string, []string) {
	if _, err := os.Stat(name); err == nil {
		return name, nil
	}
	sep := ":"
	if strings.Contains(name, ";") {
		sep = ";"
	}
	if sep == ":" && len(name) > 2 && name[1] == ':' && (name[2] == '/' || name[2] == '\\') {
		parts := strings.Split(name[2:], sep)
		return name[:2] + parts[0], parts[1:]
	}
	parts := strings.Split(name, sep)
	return parts[0], parts[1:]
}
