package running

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"unicode"

	"github.com/samautomateai/gorobot/internal/pybridge"
	"github.com/samautomateai/gorobot/internal/pyexpr"
)

// pythonLibrary imports a Python keyword library through the provider bridge.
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
	p.Arguments = r.pythonArguments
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
		kw, err := r.pythonKeyword(handle, k)
		if err != nil {
			errs = append(errs, fmt.Sprintf("Adding keyword '%s' failed: %s", k.Method, asExec(err).Message))
			continue
		}
		keywords = append(keywords, kw)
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

// libraryScopeEvent implements the library scope managers of
// robot.running.libraryscopes: suite and test scoped libraries get new
// instances, and library listeners are registered in the current suite scope
// (output.listeners.LibraryListeners).
func (r *Runner) libraryScopeEvent(handle, event string) {
	p := r.python
	scope := p.LibraryScope(handle)
	if scope == "GLOBAL" {
		switch event {
		case "start_suite":
			r.registerLibraryListeners(handle)
		case "end_suite":
			r.unregisterLibraryListeners(handle, false)
		case "close_global":
			r.registerLibraryListeners(handle)
			r.unregisterLibraryListeners(handle, true)
		}
		return
	}
	switch {
	case event == "start_suite":
		_ = p.PushInstance(handle)
		r.registerLibraryListeners(handle)
	case event == "end_suite":
		r.unregisterLibraryListeners(handle, true)
		_ = p.PopInstance(handle)
	case scope == "TEST" && event == "start_test":
		r.unregisterLibraryListeners(handle, false)
		_ = p.PushInstance(handle)
		r.registerLibraryListeners(handle)
	case scope == "TEST" && event == "end_test":
		r.unregisterLibraryListeners(handle, true)
		_ = p.PopInstance(handle)
		r.registerLibraryListeners(handle)
	}
}

// libraryListeners returns the current instance's listeners. Whether a
// library has listeners is decided from its first instance (TestLibrary.listeners).
func (r *Runner) libraryListeners(handle string) ([]*pybridge.Listener, error) {
	if r.hasLibListeners == nil {
		r.hasLibListeners = map[string]bool{}
	}
	if has, known := r.hasLibListeners[handle]; known && !has {
		return nil, nil
	}
	listeners, err := r.python.LibraryListeners(handle)
	if err != nil {
		r.hasLibListeners[handle] = false
		return nil, err
	}
	if _, known := r.hasLibListeners[handle]; !known {
		r.hasLibListeners[handle] = len(listeners) > 0
	}
	return listeners, nil
}

func (r *Runner) registerLibraryListeners(handle string) {
	listeners, err := r.libraryListeners(handle)
	if err != nil {
		msg := err.Error()
		if f, ok := err.(*pybridge.Failure); ok {
			msg = f.Message
		}
		r.reportError(fmt.Sprintf("Error in library '%s': Registering listeners failed: %s", r.pyHandleNames[handle], msg))
		return
	}
	if len(listeners) == 0 {
		return
	}
	if len(r.libListeners) == 0 {
		r.libListeners = append(r.libListeners, nil)
	}
	top := len(r.libListeners) - 1
	for _, l := range listeners {
		r.libListeners[top] = append(r.libListeners[top], &pyListener{r: r, l: l, library: handle})
	}
}

func (r *Runner) unregisterLibraryListeners(handle string, closeThem bool) {
	if has, known := r.hasLibListeners[handle]; known && !has {
		return
	}
	if _, known := r.hasLibListeners[handle]; !known {
		if listeners, _ := r.libraryListeners(handle); len(listeners) == 0 {
			return
		}
	}
	if len(r.libListeners) == 0 {
		return
	}
	top := len(r.libListeners) - 1
	var remaining []*pyListener
	for _, l := range r.libListeners[top] {
		if l.library != handle {
			remaining = append(remaining, l)
		} else if closeThem {
			r.inListener = true
			l.Close()
			r.inListener = false
		}
	}
	r.libListeners[top] = remaining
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

func (r *Runner) pythonKeyword(handle string, k pybridge.Keyword) (*LibKeyword, error) {
	spec, rawDefaults := specFromWrapper(k.Spec)
	conv, err := r.newArgConverter(handle, k.Spec, spec, rawDefaults)
	if err != nil {
		return nil, err
	}
	method := k.Method
	return &LibKeyword{Name: k.Name, Spec: spec, Doc: k.Doc, Tags: k.Tags, Types: k.Spec.Types, Run: func(r *Runner, b *Bound) (any, error) {
		if k.Dynamic {
			return r.callDynamic(handle, method, k, spec, rawDefaults, conv, b)
		}
		pos, kwargs := callArguments(spec, b)
		pos, kwargs, err := conv.convertCall(spec, pos, kwargs)
		if err != nil {
			return nil, err
		}
		value, logs, err := r.python.Call(handle, method, pos, kwargs, r.pythonCallback)
		for _, l := range logs {
			r.Log(l.Level, l.Message, l.HTML)
		}
		if err != nil {
			return nil, providerFailure(r, err)
		}
		return value, nil
	}}, nil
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
func (r *Runner) callDynamic(handle, method string, k pybridge.Keyword, spec ArgSpec, defaults map[string]any, conv *argConverter, b *Bound) (any, error) {
	var pos []any
	var kwargs [][2]any
	if k.NamedSupport {
		var err error
		if pos, kwargs, err = conv.convertCall(spec, b.Positional, b.Named); err != nil {
			return nil, err
		}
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
				v, err := conv.convert(p, b.Values[p])
				if err != nil {
					return nil, err
				}
				pos = append(pos, v)
			} else {
				pos = append(pos, defaults[p])
			}
		}
		for _, v := range b.VarArgs {
			cv, err := conv.convert(spec.VarArgs, v)
			if err != nil {
				return nil, err
			}
			pos = append(pos, cv)
		}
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
