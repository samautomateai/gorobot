package running

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"unicode"

	"github.com/samautomateai/gorobot/internal/pybridge"
	"github.com/samautomateai/gorobot/internal/pyexpr"
	"github.com/samautomateai/gorobot/internal/syntax"
)

// pythonLibrary imports a Python keyword library through the provider bridge.
func init() {
	pybridge.BooleanStrings = func() ([]string, []string) { return syntax.Active.BooleanStrings() }
}

func (r *Runner) ensurePython() error {
	if r.python != nil {
		return nil
	}
	exe := pybridge.Executable()
	if exe == "" {
		return errNoPython
	}
	p, err := pybridge.Start(exe)
	if err != nil {
		return err
	}
	p.DefaultCallback = r.pythonCallback
	r.python = p
	return nil
}

func (r *Runner) pythonLibrary(name string, args []any) (*Library, error) {
	if err := r.ensurePython(); err != nil {
		return nil, err
	}
	// Like Robot Framework, module names are searched from the module search
	// path (--pythonpath and the current directory), not the suite directory.
	paths := append([]string{}, r.opts.PythonPath...)
	if wd, err := os.Getwd(); err == nil {
		paths = append(paths, wd)
	}
	handle, kws, err := r.python.Import(name, args, nil, paths)
	if err != nil {
		return nil, err
	}
	libName := name
	if strings.HasSuffix(strings.ToLower(name), ".py") || strings.ContainsAny(name, "/\\") {
		libName = strings.TrimSuffix(filepath.Base(name), filepath.Ext(name))
	}
	return r.pythonLibraryFor(libName, handle, kws), nil
}

// pythonLibraryFor builds the keywords of a Python library bound to handle.
func (r *Runner) pythonLibraryFor(libName, handle string, kws []pybridge.Keyword) *Library {
	var keywords []*LibKeyword
	var errs []string
	for _, k := range kws {
		if k.Error != "" {
			errs = append(errs, fmt.Sprintf("Adding keyword '%s' failed: %s", k.Method, k.Error))
			continue
		}
		keywords = append(keywords, r.pythonKeyword(handle, k))
	}
	lib := NewLibrary(libName, false, keywords)
	lib.Errors = append(errs, lib.Errors...)
	lib.handle, lib.pyKeywords = handle, kws
	if r.pyHandleNames == nil {
		r.pyHandleNames = map[string]string{}
	}
	r.pyHandleNames[handle] = libName
	return lib
}

// pythonScope forwards a library scope event to the libraries of ns.
func (r *Runner) pythonScope(ns *Namespace, event string) {
	if ns == nil || r.python == nil {
		return
	}
	for _, h := range ns.pyHandles {
		r.libraryScopeEvent(h, event)
	}
}

// libraryScopeEvent sends a scope event to a Python library and applies the
// resulting library listener changes (output.listeners.LibraryListeners).
func (r *Runner) libraryScopeEvent(handle, event string) {
	actions, err := r.python.Scope(handle, event)
	if err != nil {
		return
	}
	for _, a := range actions {
		switch a.Kind {
		case "register":
			if len(r.libListeners) == 0 {
				r.libListeners = append(r.libListeners, nil)
			}
			top := len(r.libListeners) - 1
			for _, l := range a.Listeners {
				r.libListeners[top] = append(r.libListeners[top], &pyListener{r: r, l: l, library: handle})
			}
		case "unregister":
			if len(r.libListeners) == 0 {
				continue
			}
			top := len(r.libListeners) - 1
			var remaining []*pyListener
			for _, l := range r.libListeners[top] {
				if l.library != handle {
					remaining = append(remaining, l)
				} else if a.Close {
					r.inListener = true
					l.Close()
					r.inListener = false
				}
			}
			r.libListeners[top] = remaining
		case "error":
			r.reportError(fmt.Sprintf("Error in library '%s': %s", r.pyHandleNames[handle], a.Error))
		}
	}
}

// pythonImport is the expression evaluator's import hook: modules the native
// evaluator does not implement are imported in the Python provider, as
// Robot Framework's evaluation namespace does. Without Python nothing is
// importable.
func (r *Runner) pythonImport(name string) (any, error) {
	if !validModuleName(name) || r.ensurePython() != nil {
		return nil, nil
	}
	v, err := r.python.ImportModule(name, r.opts.PythonPath, false)
	if err != nil {
		if f, ok := err.(*pybridge.Failure); ok {
			typ, msg, found := strings.Cut(f.Message, ": ")
			if !found {
				typ, msg = "Exception", f.Message
			}
			return nil, &pyexpr.Error{Type: typ, Message: msg}
		}
		return nil, err
	}
	return v, nil
}

// pythonEvaluate evaluates an expression with real Python when the native
// evaluator does not support it (robot.variables.evaluation semantics).
func (r *Runner) pythonEvaluate(src string, vars, names map[string]any) (any, bool, error) {
	if r.ensurePython() != nil {
		return nil, false, nil
	}
	v, err := r.python.Evaluate(src, vars, names, r.opts.PythonPath)
	return v, true, err
}

func validModuleName(name string) bool {
	for i, c := range name {
		if !(c == '_' || c == '.' || unicode.IsLetter(c) || (i > 0 && unicode.IsDigit(c))) {
			return false
		}
	}
	return name != ""
}

type pythonError struct{ msg string }

func (e *pythonError) Error() string { return e.msg }

var errNoPython = &pythonError{"No Python interpreter available for Python keyword libraries"}

func (r *Runner) pythonKeyword(handle string, k pybridge.Keyword) *LibKeyword {
	spec := ArgSpec{Positional: k.Spec.Positional, VarArgs: k.Spec.VarArgs, KwArgs: k.Spec.KwArgs, NamedOnly: k.Spec.NamedOnly,
		PositionalOnly: k.Spec.PositionalOnly, Defaults: map[string]any{}}
	rawDefaults := map[string]any{}
	for _, d := range k.Spec.Defaults {
		repr := "None"
		if d[1] != nil {
			repr = fmt.Sprint(d[1])
			if b, ok := d[1].(bool); ok {
				repr = map[bool]string{true: "True", false: "False"}[b]
			}
		}
		spec.Defaults[d[0].(string)] = pythonDefault{repr: repr}
		rawDefaults[d[0].(string)] = pybridge.Decode(d[1])
	}
	method := k.Method
	return &LibKeyword{Name: k.Name, Spec: spec, Doc: k.Doc, Types: k.Spec.Types, Run: func(r *Runner, b *Bound) (any, error) {
		if k.Dynamic {
			return r.callDynamic(handle, method, k, spec, rawDefaults, b)
		}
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
		value, logs, err := r.python.Call(handle, method, pos, kwargs, r.pythonCallback)
		for _, l := range logs {
			r.Log(l.Level, l.Message, l.HTML)
		}
		if err != nil {
			return nil, providerFailure(r, err)
		}
		return value, nil
	}}
}

// pythonDefault marks a Python parameter left to its own default value.
type pythonDefault struct{ repr string }

func (r *Runner) pythonCallback(name string, args []any, kwargs [][2]any) (any, error) {
	items := make([]argItem, len(args))
	for i, a := range args {
		if raw, ok := a.(pybridge.Unresolved); ok {
			items[i] = argItem{raw: string(raw), lazy: true}
		} else {
			items[i] = argItem{value: a}
		}
	}
	for _, kv := range kwargs {
		items = append(items, argItem{name: kv[0].(string), named: true, value: kv[1]})
	}
	return r.RunKeywordItems(name, items)
}

// Close releases external resources such as the Python provider. Listeners
// with pending output file events are closed by Finish instead.
func (r *Runner) Close() {
	if len(r.extraListeners) > 0 {
		return
	}
	if r.python != nil {
		r.python.Close()
		r.python = nil
	}
}

// Finish sends close events to listeners and stops the Python provider.
func (r *Runner) Finish() {
	r.CloseListeners()
	r.Close()
}

// callDynamic runs a dynamic library keyword. With named-argument support the
// arguments are passed as given; otherwise ArgumentSpec.map fills positional
// slots, using defaults for omitted middle arguments.
func (r *Runner) callDynamic(handle, method string, k pybridge.Keyword, spec ArgSpec, defaults map[string]any, b *Bound) (any, error) {
	var pos []any
	var kwargs [][2]any
	if k.NamedSupport {
		pos = b.Positional
		kwargs = b.Named
	} else {
		last := -1
		for i, p := range spec.Positional {
			if b.given[p] {
				last = i
			}
		}
		for i := 0; i <= last; i++ {
			p := spec.Positional[i]
			if b.given[p] {
				pos = append(pos, b.Values[p])
			} else {
				pos = append(pos, defaults[p])
			}
		}
		pos = append(pos, b.VarArgs...)
	}
	value, logs, err := r.python.CallKeyword(handle, method, pos, kwargs, k.NamedSupport, r.pythonCallback)
	for _, l := range logs {
		r.Log(l.Level, l.Message, l.HTML)
	}
	if err != nil {
		return nil, providerFailure(r, err)
	}
	return value, nil
}

// providerFailure converts a provider failure into an execution error.
func providerFailure(r *Runner, err error) error {
	f, ok := err.(*pybridge.Failure)
	if !ok {
		return err
	}
	e := &ExecError{Message: f.Message, Continuable: f.Continuable}
	switch {
	case f.Skip:
		e.Kind = KindSkip
	case f.Fatal:
		e.Kind, e.Exit = KindFatal, true
		r.fatal = true
	}
	return e
}
