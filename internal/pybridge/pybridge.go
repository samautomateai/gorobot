// Package pybridge serves keywords from Python libraries through a
// long-lived Python subprocess speaking a JSON-lines protocol. Python is a
// keyword provider only: suites, variables and control flow always run in
// the native Go engine.
package pybridge

import (
	"bufio"
	_ "embed"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"io"
	"math"
	"math/big"
	"os"
	"os/exec"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/samautomateai/gorobot/internal/pyexpr"
)

//go:embed bridge.py
var bridgeSource string

// Ref is an opaque Python object that stays in the provider process.
type Ref struct {
	ID       string
	Repr     string
	Type     string
	pyRepr   string
	mapping  bool
	getItem  bool
	setItem  bool
	rfType   string
	provider *Provider
	// Kinds are the abstract base classes the object is an instance of
	// (Sequence, Mapping, Real...); StrError is set when str() fails.
	Kinds    []string
	StrError string
	Classes  []string
}

// IsInstance tells whether the object is an instance of the class with the
// given wrapper identity.
func (r *Ref) IsInstance(class string) bool {
	for _, c := range r.Classes {
		if c == class {
			return true
		}
	}
	return false
}

// HasKind tells whether the object is an instance of an abstract base class.
func (r *Ref) HasKind(kind string) bool {
	for _, k := range r.Kinds {
		if k == kind {
			return true
		}
	}
	return false
}

// Recreate creates an object of the same type from a converted value
// (type(obj)(value)).
func (r *Ref) Recreate(value any) (any, error) {
	if r.provider == nil {
		return nil, fmt.Errorf("cannot recreate %s", r.Type)
	}
	return r.provider.simple(map[string]any{"method": "recreate", "ref": r.ID, "value": Encode(value)})
}

// StrFailure is the error message of str(obj), if it fails.
func (r *Ref) StrFailure() string { return r.StrError }

// Coerce converts the object to a standard value (float, int, str, list, dict).
func (r *Ref) Coerce(kind string) (any, error) {
	if r.provider == nil {
		return nil, fmt.Errorf("cannot convert %s", r.Type)
	}
	return r.provider.simple(map[string]any{"method": "coerce", "ref": r.ID, "kind": kind})
}

// HasSetItem tells whether obj[key] = value is supported.
func (r *Ref) HasSetItem() bool { return r.setItem }

// RFTypeName is robot.utils.type_name of the object.
func (r *Ref) RFTypeName() string {
	if r.rfType == "" {
		return strings.Trim(r.Type, "_")
	}
	return r.rfType
}

// SetItem is obj[key] = value.
func (r *Ref) SetItem(key, value any) error {
	if r.provider == nil {
		return &pyexpr.Error{Type: "TypeError", Message: fmt.Sprintf("'%s' object does not support item assignment", r.Type)}
	}
	_, err := r.provider.simple(map[string]any{"method": "setitem", "ref": r.ID, "key": Encode(key), "value": Encode(value)})
	return err
}

// IsMapping tells whether the object is a collections.abc.Mapping.
func (r *Ref) IsMapping() bool { return r.mapping }

// HasGetItem tells whether the object supports obj[item].
func (r *Ref) HasGetItem() bool { return r.getItem }

// PyRepr is repr() of the Python object.
func (r *Ref) PyRepr() string {
	if r.pyRepr == "" {
		return r.Repr
	}
	return r.pyRepr
}

// GetItem is obj[key].
func (r *Ref) GetItem(key any) (any, error) {
	if r.provider == nil {
		return nil, &pyexpr.Error{Type: "TypeError", Message: fmt.Sprintf("'%s' object is not subscriptable", r.Type)}
	}
	return r.provider.simple(map[string]any{"method": "getitem", "ref": r.ID, "key": Encode(key)})
}

func (r *Ref) String() string { return r.Repr }

// TypeName returns the Python type name.
func (r *Ref) TypeName() string { return r.Type }

// GetAttr reads an attribute of the Python object.
func (r *Ref) GetAttr(name string) (any, error) {
	if r.provider == nil {
		return nil, &pyexpr.Error{Type: "AttributeError", Message: fmt.Sprintf("'%s' object has no attribute '%s'", r.Type, name)}
	}
	return r.provider.simple(map[string]any{"method": "getattr", "ref": r.ID, "name": name})
}

// SetAttr sets an attribute on the Python object (extended assignment).
func (r *Ref) SetAttr(name string, value any) error {
	if r.provider == nil {
		return &pyexpr.Error{Type: "AttributeError", Message: fmt.Sprintf("'%s' object has no attribute '%s'", r.Type, name)}
	}
	_, err := r.provider.simple(map[string]any{"method": "setattr", "ref": r.ID, "name": name, "value": Encode(value)})
	return err
}

// Call invokes the Python object.
func (r *Ref) Call(args []any, kwargs map[string]any) (any, error) {
	if r.provider == nil {
		return nil, &pyexpr.Error{Type: "TypeError", Message: fmt.Sprintf("'%s' object is not callable", r.Type)}
	}
	enc := make([]any, len(args))
	for i, a := range args {
		enc[i] = Encode(a)
	}
	kw := [][2]any{}
	for k, v := range kwargs {
		kw = append(kw, [2]any{k, Encode(v)})
	}
	return r.provider.simple(map[string]any{"method": "call_ref", "ref": r.ID, "args": enc, "kwargs": kw})
}

// Identity identifies the Python object (Python's default equality).
func (r *Ref) Identity() string { return r.ID }

// PyLen is len(obj).
func (r *Ref) PyLen() (int, error) {
	if r.provider == nil {
		return 0, &pyexpr.Error{Type: "TypeError", Message: fmt.Sprintf("object of type '%s' has no len()", r.Type)}
	}
	v, err := r.provider.simple(map[string]any{"method": "len", "ref": r.ID})
	if err != nil {
		if f, ok := err.(*Failure); ok {
			typ, msg, _ := strings.Cut(f.Message, ": ")
			return 0, &pyexpr.Error{Type: typ, Message: msg}
		}
		return 0, err
	}
	n, _ := v.(int64)
	return int(n), nil
}

// AsList is list(obj) for list-like objects (robot.utils.is_list_like).
func (r *Ref) AsList() ([]any, bool, error) {
	if r.provider == nil {
		return nil, false, nil
	}
	v, err := r.provider.simple(map[string]any{"method": "as_list", "ref": r.ID})
	if err != nil || v == nil {
		return nil, false, err
	}
	l, ok := v.(*pyexpr.List)
	if !ok {
		return nil, false, nil
	}
	return l.Items, true, nil
}

// AsDict is dict(obj) for mappings (robot.utils.is_dict_like).
func (r *Ref) AsDict() (*pyexpr.Dict, bool, error) {
	if r.provider == nil {
		return nil, false, nil
	}
	v, err := r.provider.simple(map[string]any{"method": "as_dict", "ref": r.ID})
	if err != nil || v == nil {
		return nil, false, err
	}
	d, ok := v.(*pyexpr.Dict)
	return d, ok, nil
}

func (p *Provider) simple(req map[string]any) (any, error) {
	resp, err := p.request(req, nil)
	if err != nil {
		return nil, err
	}
	if resp.Error != nil {
		return nil, resp.Error
	}
	return p.decodeResult(resp.Result)
}

func (p *Provider) decodeResult(raw json.RawMessage) (any, error) {
	var v any
	dec := json.NewDecoder(bytesReader(raw))
	dec.UseNumber()
	if err := dec.Decode(&v); err != nil {
		return nil, err
	}
	out := Decode(v)
	p.attach(out)
	return out, nil
}

func (p *Provider) attach(v any) {
	switch x := v.(type) {
	case *Ref:
		x.provider = p
	case *pyexpr.List:
		for _, it := range x.Items {
			p.attach(it)
		}
	case *pyexpr.Dict:
		for _, k := range x.Keys() {
			val, _ := x.Get(k)
			p.attach(val)
		}
	}
}

// Spec describes a Python keyword's arguments.
type Spec struct {
	Positional []string          `json:"positional"`
	Defaults   [][2]any          `json:"defaults"`
	VarArgs    string            `json:"varargs"`
	KwArgs     string            `json:"kwargs"`
	NamedOnly  []string          `json:"named_only"`
	Types      map[string]string `json:"types"`
	// PositionalOnly is the number of leading positional-only parameters.
	PositionalOnly int `json:"positional_only"`
	// TypeInfo describes argument types (nil: no conversion), DefaultTypes
	// the types of default values; see the wrapper protocol document.
	TypeInfo     any            `json:"type_info"`
	DefaultTypes map[string]any `json:"default_types"`
}

// Keyword is a keyword exposed by a Python library.
type Keyword struct {
	Name   string   `json:"name"`
	Method string   `json:"method"`
	Spec   Spec     `json:"spec"`
	Doc    string   `json:"doc"`
	Tags   []string `json:"tags"`
	// Dynamic keywords run through run_keyword; NamedSupport tells whether
	// it accepts (name, args, kwargs).
	Dynamic      bool `json:"dynamic"`
	NamedSupport bool `json:"named_support"`
	// Error tells why the keyword could not be created.
	Error string `json:"error"`
}

// Log is a message emitted by Python code during a call.
type Log struct {
	Level   string `json:"level"`
	Message string `json:"message"`
	HTML    bool   `json:"html"`
}

// Failure is an exception raised by a Python keyword.
type Failure struct {
	Message string `json:"message"`
	// Plain errors are reported as they are, without context prefixes.
	Plain       bool   `json:"plain"`
	Continuable bool   `json:"continuable"`
	Fatal       bool   `json:"fatal"`
	Skip        bool   `json:"skip"`
	Traceback   string `json:"traceback"`
}

func (f *Failure) Error() string { return f.Message }

// Callback handles requests from Python code back into the engine.
type Callback func(name string, args []any, kwargs [][2]any) (any, error)

// Unresolved marks a callback argument that must be resolved like keyword
// data (variables and escapes), as BuiltIn.run_keyword does.
type Unresolved string

// Provider is a running Python keyword provider process. It is not safe for
// concurrent use; nested requests issued from callbacks are supported.
type Provider struct {
	cmd    *exec.Cmd
	stdin  io.WriteCloser
	out    *bufio.Reader
	nextID int
	script string
	// DefaultCallback handles callbacks during requests made without an
	// explicit callback (for example BuiltIn() use while importing).
	DefaultCallback Callback
	// Arguments resolves and converts the arguments of a library
	// initializer, variable file function or listener for the wrapper.
	Arguments   ArgumentsHook
	pending     []any
	pendingName string
	scopes      map[string]string
}

// ArgumentsHook binds args to spec and converts them; handle identifies the
// library being imported (empty for other callables).
type ArgumentsHook func(kind, name string, spec Spec, args []any) (pos []any, kwargs [][2]any, err error)

// Executable returns the Python interpreter to use, or "" if none is found.
func Executable() string {
	if p := os.Getenv("GOROBOT_PYTHON"); p != "" {
		return p
	}
	for _, name := range []string{"python3", "python"} {
		if p, err := exec.LookPath(name); err == nil {
			return p
		}
	}
	return ""
}

// Start launches a provider process using the given interpreter.
func Start(python string) (*Provider, error) {
	if python == "" {
		return nil, fmt.Errorf("no Python interpreter found (set GOROBOT_PYTHON)")
	}
	dir, err := os.MkdirTemp("", "gorobot-bridge-*")
	if err != nil {
		return nil, err
	}
	script := filepath.Join(dir, "bridge.py")
	for name, src := range map[string]string{"bridge.py": bridgeSource} {
		if err := os.WriteFile(filepath.Join(dir, name), []byte(src), 0o600); err != nil {
			os.RemoveAll(dir)
			return nil, err
		}
	}
	cmd := exec.Command(python, "-u", script)
	cmd.Stderr = os.Stderr
	stdin, err := cmd.StdinPipe()
	if err != nil {
		return nil, err
	}
	stdout, err := cmd.StdoutPipe()
	if err != nil {
		return nil, err
	}
	if err := cmd.Start(); err != nil {
		os.RemoveAll(dir)
		return nil, err
	}
	return &Provider{cmd: cmd, stdin: stdin, out: bufio.NewReaderSize(stdout, 1<<20), script: dir}, nil
}

type response struct {
	ID       *int            `json:"id"`
	Result   json.RawMessage `json:"result"`
	Error    *Failure        `json:"error"`
	Logs     []Log           `json:"logs"`
	Callback string          `json:"callback"`
	Name     string          `json:"name"`
	Args     []any           `json:"args"`
	Kwargs   [][2]any        `json:"kwargs"`
	Spec     json.RawMessage `json:"spec"`
	Kind     string          `json:"kind"`
}

func (p *Provider) request(req map[string]any, cb Callback) (*response, error) {
	p.nextID++
	req["id"] = p.nextID
	data, _ := json.Marshal(req)
	if _, err := p.stdin.Write(append(data, '\n')); err != nil {
		return nil, fmt.Errorf("python provider stopped: %v", err)
	}
	for {
		line, err := p.out.ReadBytes('\n')
		if err != nil {
			return nil, fmt.Errorf("python provider stopped: %v", err)
		}
		var resp response
		dec := json.NewDecoder(bytesReader(line))
		dec.UseNumber()
		if err := dec.Decode(&resp); err != nil {
			return nil, fmt.Errorf("invalid provider response: %v", err)
		}
		if resp.Callback == "" {
			return &resp, nil
		}
		reply := map[string]any{}
		if cb == nil {
			cb = p.DefaultCallback
		}
		if resp.Callback == "arguments" {
			p.argumentsReply(resp.Kind, resp.Name, resp.Spec, reply)
		} else if cb == nil {
			reply["callback_error"] = "callbacks are not available"
		} else {
			args := make([]any, len(resp.Args))
			for i, a := range resp.Args {
				args[i] = Decode(a)
				// BuiltIn.run_keyword from Python: string arguments are
				// resolved again like keyword data.
				if str, ok := args[i].(string); ok && resp.Callback == "run_keyword_raw" {
					args[i] = Unresolved(str)
				}
			}
			kwargs := make([][2]any, len(resp.Kwargs))
			for i, kv := range resp.Kwargs {
				kwargs[i] = [2]any{fmt.Sprint(kv[0]), Decode(kv[1])}
			}
			v, err := cb(resp.Name, args, kwargs)
			if err != nil {
				reply["callback_error"] = err.Error()
			} else {
				reply["callback_result"] = Encode(v)
			}
		}
		data, _ := json.Marshal(reply)
		if _, err := p.stdin.Write(append(data, '\n')); err != nil {
			return nil, fmt.Errorf("python provider stopped: %v", err)
		}
	}
}

func (p *Provider) argumentsReply(kind, name string, raw json.RawMessage, reply map[string]any) {
	var spec Spec
	dec := json.NewDecoder(bytesReader(raw))
	dec.UseNumber()
	if err := dec.Decode(&spec); err != nil {
		reply["callback_error"] = err.Error()
		return
	}
	if name == "" {
		name = p.pendingName
	}
	pos, kwargs := p.pending, [][2]any(nil)
	if p.Arguments != nil {
		var err error
		if pos, kwargs, err = p.Arguments(kind, name, spec, p.pending); err != nil {
			reply["callback_error"] = err.Error()
			return
		}
	}
	encArgs := make([]any, len(pos))
	for i, a := range pos {
		encArgs[i] = Encode(a)
	}
	encKw := make([]any, len(kwargs))
	for i, kv := range kwargs {
		encKw[i] = []any{kv[0], Encode(kv[1])}
	}
	reply["callback_result"] = map[string]any{"args": encArgs, "kwargs": encKw}
}

// Import loads a library and returns its handle, keywords and documentation.
func (p *Provider) Import(name string, args []any, kwargs [][2]any, paths []string) (string, []Keyword, error) {
	encoded := make([]any, 0, len(args)+len(kwargs))
	for _, a := range args {
		encoded = append(encoded, Encode(a))
	}
	for _, kv := range kwargs {
		encoded = append(encoded, []any{"__named__", []any{kv[0], Encode(kv[1])}})
	}
	p.pending = append(append([]any{}, args...), namedArgs(kwargs)...)
	p.pendingName = name
	defer func() { p.pending, p.pendingName = nil, "" }()
	resp, err := p.request(map[string]any{"method": "import", "name": name, "args": encoded, "paths": paths}, nil)
	if err != nil {
		return "", nil, err
	}
	if resp.Error != nil {
		return "", nil, resp.Error
	}
	var result struct {
		Handle   string          `json:"handle"`
		Keywords []Keyword       `json:"keywords"`
		Scope    string          `json:"scope"`
		Dynamic  json.RawMessage `json:"dynamic"`
	}
	dec := json.NewDecoder(bytesReader(resp.Result))
	dec.UseNumber() // keep 3 and 3.0 distinct in argument defaults
	if err := dec.Decode(&result); err != nil {
		return "", nil, err
	}
	for i := range result.Keywords {
		if result.Keywords[i].Name == "" {
			// Keyword names come from robot.utils.printable_name in Go.
			result.Keywords[i].Name = PrintableName(result.Keywords[i].Method, true)
		}
	}
	if len(result.Dynamic) > 0 {
		kws, err := buildDynamicKeywords(result.Dynamic)
		if err != nil {
			return "", nil, err
		}
		result.Keywords = kws
	}
	sort.SliceStable(result.Keywords, func(i, j int) bool { return result.Keywords[i].Name < result.Keywords[j].Name })
	if p.scopes == nil {
		p.scopes = map[string]string{}
	}
	p.scopes[result.Handle] = result.Scope
	return result.Handle, result.Keywords, nil
}

// LibraryScope is the scope (GLOBAL, SUITE or TEST) of an imported library.
func (p *Provider) LibraryScope(handle string) string {
	if s := p.scopes[handle]; s != "" {
		return s
	}
	return "GLOBAL"
}

// PushInstance starts a new instance scope for a library: the next use
// creates a new instance.
func (p *Provider) PushInstance(handle string) error {
	_, err := p.simple(map[string]any{"method": "push_instance", "handle": handle})
	return err
}

// PopInstance ends an instance scope and restores the previous instance.
func (p *Provider) PopInstance(handle string) error {
	_, err := p.simple(map[string]any{"method": "pop_instance", "handle": handle})
	return err
}

// LibraryListeners returns the listeners of the library's current instance
// (ROBOT_LIBRARY_LISTENER), creating the instance if needed.
func (p *Provider) LibraryListeners(handle string) ([]*Listener, error) {
	v, err := p.simple(map[string]any{"method": "library_listeners", "handle": handle})
	if err != nil {
		return nil, err
	}
	var out []*Listener
	if list, ok := v.(*pyexpr.List); ok {
		for _, d := range list.Items {
			if dd, ok := d.(*pyexpr.Dict); ok {
				out = append(out, listenerFromDict(dd))
			}
		}
	}
	return out, nil
}

// ConvertCustom runs custom argument converter index of a library. Status
// is "ok" (out is the result), "rejected" (the converter does not accept
// the value's type) or "error" (msg is the error, already formatted).
func (p *Provider) ConvertCustom(handle string, index int, value any) (out any, status, msg string, err error) {
	v, err := p.simple(map[string]any{"method": "convert", "handle": handle, "converter": index, "value": Encode(value)})
	if err != nil {
		return nil, "", "", err
	}
	d, ok := v.(*pyexpr.Dict)
	if !ok {
		return v, "ok", "", nil
	}
	st, _ := d.Get("status")
	status = pyexpr.Str(st)
	out, _ = d.Get("result")
	m, _ := d.Get("message")
	if m != nil {
		msg = pyexpr.Str(m)
	}
	return out, status, msg, nil
}

// Copy returns a new handle for an aliased import of the same library.
func (p *Provider) Copy(handle string) (string, error) {
	v, err := p.simple(map[string]any{"method": "copy", "handle": handle})
	if err != nil {
		return "", err
	}
	s, _ := v.(string)
	if p.scopes == nil {
		p.scopes = map[string]string{}
	}
	p.scopes[s] = p.scopes[handle]
	return s, nil
}

// ImportModule is __import__(name) for expression evaluation. Unless strict,
// a module that cannot be imported yields nil without an error.
func (p *Provider) ImportModule(name string, paths []string, strict bool) (any, error) {
	return p.simple(map[string]any{"method": "import_module", "name": name, "paths": paths, "strict": strict})
}

// Evaluate evaluates a Python expression with Robot Framework's $name
// variable syntax; names are extra namespace entries.
func (p *Provider) Evaluate(src string, variables, names map[string]any, paths []string) (any, error) {
	vars := map[string]any{}
	for k, v := range variables {
		vars[k] = Encode(v)
	}
	ns := map[string]any{}
	for k, v := range names {
		ns[k] = Encode(v)
	}
	return p.simple(map[string]any{"method": "evaluate", "expression": src, "variables": vars, "names": ns, "paths": paths})
}

// Instance returns the current library instance (Get Library Instance).
func (p *Provider) Instance(handle string) (any, error) {
	return p.simple(map[string]any{"method": "instance", "handle": handle})
}

// Call runs a keyword method with arguments.
func (p *Provider) Call(handle, method string, args []any, kwargs [][2]any, cb Callback) (any, []Log, error) {
	return p.CallKeyword(handle, method, args, kwargs, false, cb)
}

// CallKeyword is Call with dynamic library named-argument support: when
// namedSupport is set, run_keyword receives (name, args, kwargs).
func (p *Provider) CallKeyword(handle, method string, args []any, kwargs [][2]any, namedSupport bool, cb Callback) (any, []Log, error) {
	enc := make([]any, len(args))
	for i, a := range args {
		enc[i] = Encode(a)
	}
	kw := make([][2]any, len(kwargs))
	for i, kv := range kwargs {
		kw[i] = [2]any{kv[0], Encode(kv[1])}
	}
	req := map[string]any{"method": "call", "handle": handle, "method_name": method, "args": enc, "kwargs": kw, "named_support": namedSupport}
	resp, err := p.request(req, cb)
	if err != nil {
		return nil, nil, err
	}
	if resp.Error != nil {
		return nil, resp.Logs, resp.Error
	}
	v, err := p.decodeResult(resp.Result)
	return v, resp.Logs, err
}

// Close stops the provider process.
func (p *Provider) Close() error {
	_, _ = p.request(map[string]any{"method": "close"}, nil)
	p.stdin.Close()
	err := p.cmd.Wait()
	os.RemoveAll(p.script)
	return err
}

// Named is an argument that is named for sure.
type Named struct {
	Name  string
	Value any
}

func namedArgs(kwargs [][2]any) []any {
	out := make([]any, len(kwargs))
	for i, kv := range kwargs {
		out[i] = &Named{Name: fmt.Sprint(kv[0]), Value: kv[1]}
	}
	return out
}

// MaybeNamed is a library import argument written as name=value in the
// data: it is a named argument if the library accepts that name, otherwise
// the full string is used positionally.
type MaybeNamed struct {
	Name  string
	Value any
	Full  any
}

// PyRepr is the repr of the positional form.
func (m *MaybeNamed) PyRepr() string { return pyexpr.Repr(m.Full) }

// String is the positional form.
func (m *MaybeNamed) String() string { return pyexpr.Str(m.Full) }

// Encode converts a Go value into the JSON wire format.
func Encode(v any) any {
	switch x := v.(type) {
	case nil, bool, string, int64:
		return x
	case float64:
		switch {
		case math.IsNaN(x):
			return map[string]any{"__float__": "nan"}
		case math.IsInf(x, 1):
			return map[string]any{"__float__": "inf"}
		case math.IsInf(x, -1):
			return map[string]any{"__float__": "-inf"}
		case x == math.Trunc(x):
			// JSON would turn 2.0 into the integer 2.
			return map[string]any{"__float__": strconv.FormatFloat(x, 'f', 1, 64)}
		}
		return x
	case []byte:
		return map[string]any{"__bytes__": base64.StdEncoding.EncodeToString(x)}
	case *pyexpr.Generator:
		items, _ := pyexpr.Iterate(x)
		enc := make([]any, len(items))
		for i, it := range items {
			enc[i] = Encode(it)
		}
		return map[string]any{"__generator__": enc}
	case *pyexpr.List:
		items := make([]any, len(x.Items))
		for i, it := range x.Items {
			items[i] = Encode(it)
		}
		if x.Tuple {
			return map[string]any{"__tuple__": items, "oid": fmt.Sprintf("%p", x)}
		}
		if x.Set {
			return map[string]any{"__set__": items, "frozen": x.Frozen, "oid": fmt.Sprintf("%p", x)}
		}
		return map[string]any{"__list__": items, "oid": fmt.Sprintf("%p", x)}
	case *pyexpr.Dict:
		pairs := make([]any, 0, x.Len())
		for _, k := range x.Keys() {
			val, _ := x.Get(k)
			pairs = append(pairs, []any{Encode(k), Encode(val)})
		}
		if x.Dot {
			return map[string]any{"__dict__": pairs, "dot": true, "oid": fmt.Sprintf("%p", x)}
		}
		return map[string]any{"__dict__": pairs, "oid": fmt.Sprintf("%p", x)}
	case *Ref:
		return map[string]any{"__ref__": x.ID}
	case *pyexpr.Secret:
		return map[string]any{"__secret__": Encode(x.Value)}
	case *pyexpr.EnumMember:
		return map[string]any{"__enum__": []any{x.Type, x.Name}}
	case *pyexpr.Path:
		return map[string]any{"__path__": x.S, "pure": x.Pure}
	case *pyexpr.BigInt:
		return map[string]any{"__bigint__": x.V.String()}
	case *pyexpr.Decimal:
		return map[string]any{"__decimal__": x.S}
	case *pyexpr.ByteArray:
		return map[string]any{"__bytearray__": base64.StdEncoding.EncodeToString(x.B)}
	case *MaybeNamed:
		return []any{"__maybe_named__", []any{x.Name, Encode(x.Value), Encode(x.Full)}}
	case *pyexpr.Datetime:
		t := x.T
		return map[string]any{"__datetime__": []any{t.Year(), int(t.Month()), t.Day(), t.Hour(), t.Minute(), t.Second(), t.Nanosecond() / 1000}}
	case *pyexpr.Date:
		return map[string]any{"__date__": []any{x.T.Year(), int(x.T.Month()), x.T.Day()}}
	case *pyexpr.Timedelta:
		return map[string]any{"__timedelta__": x.Micros}
	case *pyexpr.SliceValue:
		return map[string]any{"__slice__": []any{Encode(x.Lo), Encode(x.Hi), Encode(x.Step)}}
	}
	return pyexpr.Str(v)
}

// Decode converts the JSON wire format into Python-compatible Go values.
func Decode(v any) any {
	switch x := v.(type) {
	case json.Number:
		if n, err := x.Int64(); err == nil {
			return n
		}
		f, _ := x.Float64()
		return f
	case float64:
		return x
	case []any:
		out := make([]any, len(x))
		for i, it := range x {
			out[i] = Decode(it)
		}
		return pyexpr.NewList(out...)
	case map[string]any:
		if ref, ok := x["__ref__"]; ok {
			r := &Ref{ID: fmt.Sprint(ref), Repr: fmt.Sprint(x["repr"]), Type: fmt.Sprint(x["type"])}
			if pr, ok := x["pyrepr"].(string); ok {
				r.pyRepr = pr
			}
			r.mapping, _ = x["mapping"].(bool)
			r.getItem, _ = x["getitem"].(bool)
			r.setItem, _ = x["setitem"].(bool)
			r.rfType, _ = x["rftype"].(string)
			r.StrError, _ = x["strerror"].(string)
			if classes, ok := x["classes"].([]any); ok {
				for _, c := range classes {
					r.Classes = append(r.Classes, fmt.Sprint(c))
				}
			}
			if kinds, ok := x["kinds"].([]any); ok {
				for _, k := range kinds {
					r.Kinds = append(r.Kinds, fmt.Sprint(k))
				}
			}
			return r
		}
		if parts, ok := x["__datetime__"].([]any); ok && len(parts) == 7 {
			n := make([]int, 7)
			for i, p := range parts {
				n[i] = int(toFloat(p))
			}
			return &pyexpr.Datetime{T: time.Date(n[0], time.Month(n[1]), n[2], n[3], n[4], n[5], n[6]*1000, time.UTC)}
		}
		if parts, ok := x["__date__"].([]any); ok && len(parts) == 3 {
			return &pyexpr.Date{T: time.Date(int(toFloat(parts[0])), time.Month(int(toFloat(parts[1]))), int(toFloat(parts[2])), 0, 0, 0, 0, time.UTC)}
		}
		if us, ok := x["__timedelta__"]; ok {
			if n, ok := us.(json.Number); ok {
				if i, err := n.Int64(); err == nil {
					return &pyexpr.Timedelta{Micros: i}
				}
			}
			return &pyexpr.Timedelta{Micros: int64(toFloat(us))}
		}
		if b, ok := x["__bytes__"]; ok {
			data, _ := base64.StdEncoding.DecodeString(fmt.Sprint(b))
			return data
		}
		if t, ok := x["__tuple__"].([]any); ok {
			l := Decode(t).(*pyexpr.List)
			l.Tuple = true
			return l
		}
		if e, ok := x["__enum__"].([]any); ok && len(e) == 5 {
			isInt, _ := e[4].(bool)
			return &pyexpr.EnumMember{Type: fmt.Sprint(e[0]), TypeName: fmt.Sprint(e[1]), Name: fmt.Sprint(e[2]), Value: Decode(e[3]), Int: isInt}
		}
		if v, ok := x["__path__"].(string); ok {
			pure, _ := x["pure"].(bool)
			return &pyexpr.Path{S: v, Pure: pure}
		}
		if v, ok := x["__bigint__"].(string); ok {
			n, _ := new(big.Int).SetString(v, 10)
			return &pyexpr.BigInt{V: n}
		}
		if v, ok := x["__decimal__"].(string); ok {
			return &pyexpr.Decimal{S: v}
		}
		if v, ok := x["__bytearray__"].(string); ok {
			b, _ := base64.StdEncoding.DecodeString(v)
			return &pyexpr.ByteArray{B: b}
		}
		if v, ok := x["__secret__"]; ok {
			return pyexpr.NewSecret(Decode(v))
		}
		if t, ok := x["__set__"].([]any); ok {
			l := Decode(t).(*pyexpr.List)
			l.Set = true
			l.Frozen, _ = x["frozen"].(bool)
			return l
		}
		if f, ok := x["__float__"]; ok {
			switch f {
			case "nan":
				return math.NaN()
			case "inf":
				return math.Inf(1)
			}
			return math.Inf(-1)
		}
		d := pyexpr.NewDict()
		if pairs, ok := x["__dict__"].([]any); ok {
			for _, p := range pairs {
				kv := p.([]any)
				d.Set(Decode(kv[0]), Decode(kv[1]))
			}
		}
		d.Dot = x["dot"] == true
		return d
	}
	return v
}

type byteReader struct {
	b []byte
	i int
}

func (r *byteReader) Read(p []byte) (int, error) {
	if r.i >= len(r.b) {
		return 0, io.EOF
	}
	n := copy(p, r.b[r.i:])
	r.i += n
	return n, nil
}

func bytesReader(b []byte) io.Reader { return &byteReader{b: b} }

// Variables loads a Python or YAML variable file and returns name/value pairs.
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
	var out [][2]any
	for _, item := range v.(*pyexpr.List).Items {
		pair := item.(*pyexpr.List).Items
		out = append(out, [2]any{pyexpr.Str(pair[0]), pair[1]})
	}
	return out, nil
}

// Listener is a Python listener instance in the provider.
type Listener struct {
	Handle  string
	Version int
	Events  map[string]bool
}

// ImportListener loads a Python listener class or module.
func (p *Provider) ImportListener(name string, args []any, paths []string) (*Listener, error) {
	enc := make([]any, len(args))
	for i, a := range args {
		enc[i] = Encode(a)
	}
	p.pending = args
	defer func() { p.pending = nil }()
	v, err := p.simple(map[string]any{"method": "listener", "name": name, "args": enc, "paths": paths})
	if err != nil {
		return nil, err
	}
	return listenerFromDict(v.(*pyexpr.Dict)), nil
}

func listenerFromDict(d *pyexpr.Dict) *Listener {
	handle, _ := d.Get("handle")
	version, _ := d.Get("version")
	events, _ := d.Get("events")
	n, _ := version.(int64)
	l := &Listener{Handle: pyexpr.Str(handle), Version: int(n), Events: map[string]bool{}}
	if list, ok := events.(*pyexpr.List); ok {
		for _, e := range list.Items {
			l.Events[pyexpr.Str(e)] = true
		}
	}
	return l
}

// Event sends a listener event; callbacks let listeners run keywords.
func (p *Provider) Event(l *Listener, event string, payload any, cb Callback) ([]Log, error) {
	if !l.Events[event] {
		return nil, nil
	}
	resp, err := p.request(map[string]any{"method": "event", "handle": l.Handle, "event": event, "version": l.Version, "payload": Encode(payload)}, cb)
	if err != nil {
		return nil, err
	}
	if resp.Error != nil {
		return resp.Logs, resp.Error
	}
	return resp.Logs, nil
}

func toFloat(v any) float64 {
	switch x := v.(type) {
	case float64:
		return x
	case int64:
		return float64(x)
	case json.Number:
		f, _ := x.Float64()
		return f
	case int:
		return float64(x)
	}
	return 0
}
