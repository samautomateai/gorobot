package running

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"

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
	r.python = p
	return nil
}

func (r *Runner) pythonLibrary(name string, args []any) (*Library, error) {
	if err := r.ensurePython(); err != nil {
		return nil, err
	}
	paths := append([]string{}, r.opts.PythonPath...)
	if r.suiteModel != nil && r.suiteModel.Source != "" {
		dir := r.suiteModel.Source
		if st, err := os.Stat(dir); err == nil && !st.IsDir() {
			dir = filepath.Dir(dir)
		}
		paths = append(paths, dir)
	}
	if wd, err := os.Getwd(); err == nil {
		paths = append(paths, wd)
	}
	var pos []any
	var named [][2]any
	for _, a := range args {
		if s, ok := a.(string); ok {
			if n, v, isNamed := splitNamed(s); isNamed && !strings.ContainsAny(n, " ") {
				named = append(named, [2]any{n, v})
				continue
			}
		}
		pos = append(pos, a)
	}
	handle, kws, err := r.python.Import(name, pos, named, paths)
	if err != nil {
		return nil, err
	}
	libName := name
	if strings.HasSuffix(strings.ToLower(name), ".py") || strings.ContainsAny(name, "/\\") {
		libName = strings.TrimSuffix(filepath.Base(name), filepath.Ext(name))
	}
	var keywords []*LibKeyword
	for _, k := range kws {
		keywords = append(keywords, r.pythonKeyword(handle, k))
	}
	return NewLibrary(libName, false, keywords), nil
}

type pythonError struct{ msg string }

func (e *pythonError) Error() string { return e.msg }

var errNoPython = &pythonError{"No Python interpreter available for Python keyword libraries"}

func (r *Runner) pythonKeyword(handle string, k pybridge.Keyword) *LibKeyword {
	spec := ArgSpec{Positional: k.Spec.Positional, VarArgs: k.Spec.VarArgs, KwArgs: k.Spec.KwArgs, NamedOnly: k.Spec.NamedOnly, Defaults: map[string]any{}}
	for _, d := range k.Spec.Defaults {
		repr := "None"
		if d[1] != nil {
			repr = fmt.Sprint(d[1])
			if b, ok := d[1].(bool); ok {
				repr = map[bool]string{true: "True", false: "False"}[b]
			}
		}
		spec.Defaults[d[0].(string)] = pythonDefault{repr: repr}
	}
	method := k.Method
	return &LibKeyword{Name: k.Name, Spec: spec, Doc: k.Doc, Types: k.Spec.Types, Run: func(r *Runner, b *Bound) (any, error) {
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
			if f, ok := err.(*pybridge.Failure); ok {
				e := &ExecError{Message: f.Message, Continuable: f.Continuable}
				switch {
				case f.Skip:
					e.Kind = KindSkip
				case f.Fatal:
					e.Kind, e.Exit = KindFatal, true
					r.fatal = true
				}
				return nil, e
			}
			return nil, err
		}
		return value, nil
	}}
}

// pythonDefault marks a Python parameter left to its own default value.
type pythonDefault struct{ repr string }

func (r *Runner) pythonCallback(name string, args []any, kwargs [][2]any) (any, error) {
	items := valueItems(args)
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
