package pybridge

import (
	"math"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/samautomateai/gorobot/internal/pyexpr"
)

func provider(t *testing.T) *Provider {
	t.Helper()
	exe := Executable()
	if exe == "" {
		t.Skip("no Python interpreter")
	}
	p, err := Start(exe)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { p.Close() })
	// The engine binds and converts arguments; tests pass them through.
	p.Arguments = func(kind, name string, spec Spec, args []any) ([]any, [][2]any, error) {
		var pos []any
		var kw [][2]any
		for _, a := range args {
			if n, ok := a.(*Named); ok {
				kw = append(kw, [2]any{n.Name, n.Value})
			} else {
				pos = append(pos, a)
			}
		}
		return pos, kw, nil
	}
	return p
}

func TestProviderRoundTrip(t *testing.T) {
	p := provider(t)
	dir := t.TempDir()
	lib := filepath.Join(dir, "Lib.py")
	os.WriteFile(lib, []byte(`
from robot.api.deco import keyword
from robot.libraries.BuiltIn import BuiltIn

class Lib:
    def __init__(self, a, b=None):
        self.a, self.b = a, b
    def echo(self, value, *rest, flag=False, **kw):
        return [value, list(rest), flag, kw, self.a, self.b]
    def obj(self):
        class O:
            name = "n"
            def greet(self, who):
                return "hi " + who
            def __str__(self):
                return "O!"
        return O()
    def floats(self):
        return [float("nan"), float("inf"), float("-inf"), b"by", (1,)]
    def take(self, v):
        return repr(v)
    def boom(self):
        class Custom(Exception):
            ROBOT_CONTINUE_ON_FAILURE = True
        raise Custom("")
    def skipper(self):
        class S(Exception):
            ROBOT_SKIP_EXECUTION = True
            ROBOT_SUPPRESS_NAME = True
        raise S("skipped")
    def fatal(self):
        class F(RuntimeError):
            ROBOT_EXIT_ON_FAILURE = True
        raise F("stop")
    def callback(self):
        return BuiltIn().run_keyword("Echo Back", 1, k="v")
    def html_print(self):
        print("*HTML* <b>x</b>")
`), 0o600)
	handle, kws, err := p.Import(lib, []any{"A"}, [][2]any{{"b", "B"}}, []string{dir})
	if err != nil {
		t.Fatal(err)
	}
	names := map[string]Keyword{}
	for _, k := range kws {
		names[k.Name] = k
	}
	if names["Echo"].Spec.VarArgs != "rest" || names["Echo"].Spec.KwArgs != "kw" || len(names["Echo"].Spec.NamedOnly) != 1 {
		t.Fatalf("spec: %+v", names["Echo"].Spec)
	}
	d := pyexpr.NewDict()
	d.Set("k", int64(1))
	v, _, err := p.Call(handle, "echo", []any{"x", pyexpr.NewList("r")}, [][2]any{{"flag", true}, {"extra", d}}, nil)
	if err != nil || pyexpr.Repr(v) != "['x', [['r']], True, {'extra': {'k': 1}}, 'A', 'B']" {
		t.Fatalf("echo: %v %s", err, pyexpr.Repr(v))
	}
	obj, _, err := p.Call(handle, "obj", nil, nil, nil)
	if err != nil || pyexpr.Str(obj) != "O!" || pyexpr.TypeName(obj) != "O" {
		t.Fatalf("obj: %v %v", err, obj)
	}
	name, err := pyexpr.GetAttr(obj, "name")
	if err != nil || name != "n" {
		t.Fatalf("getattr: %v %v", name, err)
	}
	greet, _ := pyexpr.GetAttr(obj, "greet")
	if out, err := pyexpr.Call(greet, []any{"you"}, map[string]any{}); err != nil || out != "hi you" {
		t.Fatalf("call ref: %v %v", out, err)
	}
	if _, err := pyexpr.GetAttr(obj, "missing"); err == nil {
		t.Fatal("missing attribute")
	}
	if back, _, err := p.Call(handle, "take", []any{obj}, nil, nil); err != nil || !strings.Contains(back.(string), "O object") {
		t.Fatalf("ref round trip: %v %v", back, err)
	}
	f, _, err := p.Call(handle, "floats", nil, nil, nil)
	items := f.(*pyexpr.List).Items
	if err != nil || !math.IsNaN(items[0].(float64)) || !math.IsInf(items[1].(float64), 1) || !math.IsInf(items[2].(float64), -1) || string(items[3].([]byte)) != "by" || !items[4].(*pyexpr.List).Tuple {
		t.Fatalf("floats: %v %v", err, f)
	}
	if v, _, _ := p.Call(handle, "take", []any{math.NaN(), math.Inf(1), math.Inf(-1), []byte("b"), &pyexpr.List{Items: []any{int64(1)}, Tuple: true}}, nil, nil); v == nil {
		_ = v
	}
	_, _, err = p.Call(handle, "boom", nil, nil, nil)
	if fe, ok := err.(*Failure); !ok || !fe.Continuable || fe.Message != "Custom" {
		t.Fatalf("boom: %#v", err)
	}
	_, _, err = p.Call(handle, "skipper", nil, nil, nil)
	if fe, ok := err.(*Failure); !ok || !fe.Skip || fe.Message != "skipped" {
		t.Fatalf("skip: %#v", err)
	}
	_, _, err = p.Call(handle, "fatal", nil, nil, nil)
	if fe, ok := err.(*Failure); !ok || !fe.Fatal || fe.Message != "F: stop" {
		t.Fatalf("fatal: %#v", err)
	}
	v, _, err = p.Call(handle, "callback", nil, nil, func(name string, args []any, kwargs [][2]any) (any, error) {
		return name + pyexpr.Repr(pyexpr.NewList(args...)) + kwargs[0][0].(string), nil
	})
	if err != nil || v != "Echo Back[1]k" {
		t.Fatalf("callback: %v %v", v, err)
	}
	if _, _, err := p.Call(handle, "callback", nil, nil, nil); err == nil {
		t.Fatal("callback without handler must fail")
	}
	_, logs, _ := p.Call(handle, "html_print", nil, nil, nil)
	if len(logs) != 1 || !logs[0].HTML {
		t.Fatalf("html log: %v", logs)
	}
	if _, _, err := p.Import("no_such_module_xyz", nil, nil, nil); err == nil {
		t.Fatal("missing module")
	}
	if _, _, err := p.Call("99", "x", nil, nil, nil); err == nil {
		t.Fatal("bad handle")
	}
	if (&Failure{Message: "m"}).Error() != "m" {
		t.Fatal("failure error")
	}
	if Encode(struct{}{}) != "{}" {
		t.Fatalf("fallback encode %v", Encode(struct{}{}))
	}
	r := &Ref{Type: "T"}
	if _, err := r.GetAttr("x"); err == nil {
		t.Fatal("detached getattr")
	}
	if _, err := r.Call(nil, nil); err == nil {
		t.Fatal("detached call")
	}
}

func TestStartErrors(t *testing.T) {
	if _, err := Start(""); err == nil {
		t.Fatal("empty interpreter accepted")
	}
	if _, err := Start(filepath.Join(t.TempDir(), "no-python")); err == nil {
		t.Fatal("missing interpreter accepted")
	}
	t.Setenv("GOROBOT_PYTHON", "custom-python")
	if Executable() != "custom-python" {
		t.Fatal("GOROBOT_PYTHON ignored")
	}
}

func TestVariables(t *testing.T) {
	p := provider(t)
	dir := t.TempDir()
	py := filepath.Join(dir, "v.py")
	os.WriteFile(py, []byte("A = 1\nLIST__L = ('x',)\nDICT__D = {'k': 'v'}\nimport os\ndef f(): pass\n"), 0o600)
	vars, err := p.Variables(py, nil)
	// Like Robot Framework, module variable files also expose functions and
	// imported modules.
	if err != nil || len(vars) != 5 {
		t.Fatalf("vars: %v %v", vars, err)
	}
	if _, err := p.Variables(py, []any{"arg"}); err == nil || !strings.Contains(err.Error(), "Static variable files do not accept arguments.") {
		t.Errorf("static with args: %v", err)
	}
	cls := filepath.Join(dir, "Cls.py")
	os.WriteFile(cls, []byte("class Cls:\n    X = 1\n    def method(self): pass\n"), 0o600)
	if vars, err := p.Variables(cls, nil); err != nil || len(vars) != 1 || vars[0][0] != "X" {
		t.Errorf("class variable file: %v %v", vars, err)
	}
	dyn := filepath.Join(dir, "dyn.py")
	os.WriteFile(dyn, []byte("from collections import UserDict\ndef get_variables(a, b: 'int | float' = 1, s: str = 'x'):\n    return UserDict(a=a, b=b, s=s, LIST__bad=1)\n"), 0o600)
	if _, err := p.Variables(dyn, []any{"1", "2.5", int64(3)}); err == nil || !strings.Contains(err.Error(), "Expected a list-like value, got integer.") {
		t.Errorf("LIST__ validation: %v", err)
	}
	bad := filepath.Join(dir, "bad.py")
	os.WriteFile(bad, []byte("def get_variables():\n    return 1\n"), 0o600)
	if _, err := p.Variables(bad, []any{"x"}); err == nil {
		t.Fatal("bad get_variables accepted")
	}
	if _, err := p.Variables(bad, nil); err == nil || !strings.Contains(err.Error(), "Expected 'get_variables' to return a dictionary-like value, got integer.") {
		t.Errorf("get_variables result: %v", err)
	}
	foreign := filepath.Join(dir, "foreign.py")
	os.WriteFile(foreign, []byte("import io\nfrom collections import OrderedDict, UserDict\n"+
		"def get_variables():\n    return {'LIST__gen': (i for i in 'ab'), 'LIST__keys': {'k': 1}, 'LIST__file': io.StringIO('x'),\n"+
		"            'DICT__ud': UserDict(a={'b': 1}, l=[{'c': 2}]), 'plain': 1}\n"), 0o600)
	if _, err := p.Variables(foreign, nil); err == nil || !strings.Contains(err.Error(), "Invalid variable 'LIST__file': Expected a list-like value, got file.") {
		t.Errorf("file object accepted as list: %v", err)
	}
	os.WriteFile(foreign, []byte("from collections import UserDict\n"+
		"def get_variables():\n    return {'LIST__gen': (i for i in 'ab'), 'LIST__keys': {'k': 1},\n"+
		"            'DICT__ud': UserDict(a={'b': 1}, l=[{'c': 2}]), 'DICT__bad': 1}\n"), 0o600)
	if _, err := p.Variables(foreign, nil); err == nil || !strings.Contains(err.Error(), "Invalid variable 'DICT__bad': Expected a dictionary-like value, got integer.") {
		t.Errorf("DICT__ validation: %v", err)
	}
	os.WriteFile(foreign, []byte("from collections import UserDict\n"+
		"def get_variables():\n    return {'LIST__gen': (i for i in 'ab'), 'LIST__keys': {'k': 1},\n"+
		"            'DICT__ud': UserDict(a={'b': 1}, l=[{'c': 2}]), 'DICT__dd': {'x': 1}}\n"), 0o600)
	vars, err = p.Variables(foreign, nil)
	if err != nil || len(vars) != 4 {
		t.Fatalf("foreign values: %v %v", vars, err)
	}
	got := map[string]string{}
	for _, v := range vars {
		got[v[0].(string)] = pyexpr.Repr(v[1])
	}
	if got["gen"] != "['a', 'b']" || got["keys"] != "['k']" || !strings.Contains(got["ud"], "'b': 1") {
		t.Errorf("converted values: %v", got)
	}
	for _, v := range vars {
		if v[0] == "ud" {
			d := v[1].(*pyexpr.Dict)
			a, _ := d.Get("a")
			l, _ := d.Get("l")
			if !d.Dot || !a.(*pyexpr.Dict).Dot || !l.(*pyexpr.List).Items[0].(*pyexpr.Dict).Dot {
				t.Errorf("DICT__ value not dotted: %v", d)
			}
		}
	}
	yml := filepath.Join(dir, "v.yaml")
	os.WriteFile(yml, []byte("d:\n  k: v\nl:\n  - {a: 1}\n"), 0o600)
	vars, err = p.Variables(yml, nil)
	if err != nil && strings.Contains(err.Error(), "No module named 'yaml'") {
		// YAML variable files require PyYAML, as in Robot Framework; the
		// engine-side semantics are covered by TestYAMLVariables.
		return
	}
	if err != nil || len(vars) != 2 || !vars[0][1].(*pyexpr.Dict).Dot || !vars[1][1].(*pyexpr.List).Items[0].(*pyexpr.Dict).Dot {
		t.Errorf("yaml values: %v %v", vars, err)
	}
	os.WriteFile(yml, []byte(""), 0o600)
	if _, err := p.Variables(yml, nil); err == nil || !strings.Contains(err.Error(), "got None.") {
		t.Errorf("empty yaml: %v", err)
	}
}

func TestRealRobotIsPatched(t *testing.T) {
	if Executable() == "" {
		t.Skip("no Python interpreter")
	}
	fake := t.TempDir()
	files := map[string]string{
		"robot/__init__.py":             "",
		"robot/libraries/__init__.py":   "",
		"robot/libraries/BuiltIn.py":    "class BuiltIn:\n    pass\n",
		"robot/output/__init__.py":      "",
		"robot/output/librarylogger.py": "def write(msg, level='INFO', html=False):\n    raise RuntimeError('not running')\n",
		"robot/api/__init__.py":         "from robot.api import logger\n",
		"robot/api/logger.py":           "def info(msg, html=False, also_console=False):\n    raise RuntimeError('not running')\n",
	}
	for name, content := range files {
		p := filepath.Join(fake, name)
		os.MkdirAll(filepath.Dir(p), 0o755)
		os.WriteFile(p, []byte(content), 0o600)
	}
	t.Setenv("PYTHONPATH", fake)
	p := provider(t)
	lib := filepath.Join(t.TempDir(), "UsesReal.py")
	os.WriteFile(lib, []byte("from robot.api import logger\nfrom robot.libraries.BuiltIn import BuiltIn\ndef go():\n    logger.info('patched')\n    return BuiltIn().run_keyword('X')\n"), 0o600)
	handle, _, err := p.Import(lib, nil, nil, nil)
	if err != nil {
		t.Fatal(err)
	}
	v, logs, err := p.Call(handle, "go", nil, nil, func(name string, args []any, kwargs [][2]any) (any, error) { return "cb:" + name, nil })
	if err != nil || v != "cb:X" || len(logs) != 1 || logs[0].Message != "patched" {
		if f, ok := err.(*Failure); ok {
			t.Log(f.Traceback)
		}
		t.Fatalf("real robot not patched: %v %v %v", v, logs, err)
	}
}

func TestLibraryScopesAndModules(t *testing.T) {
	p := provider(t)
	dir := t.TempDir()
	lib := filepath.Join(dir, "Scoped.py")
	os.WriteFile(lib, []byte(`
class Scoped:
    ROBOT_LIBRARY_SCOPE = "TEST"
    created = 0
    def __init__(self):
        type(self).created += 1
        self.n = type(self).created
    def number(self):
        return self.n
`), 0o644)
	handle, _, err := p.Import(lib, nil, nil, []string{dir})
	if err != nil {
		t.Fatal(err)
	}
	call := func(h string) any {
		v, _, err := p.Call(h, "number", nil, nil, nil)
		if err != nil {
			t.Fatal(err)
		}
		return v
	}
	if p.LibraryScope(handle) != "TEST" {
		t.Fatalf("scope %s", p.LibraryScope(handle))
	}
	if err := p.PushInstance(handle); err != nil {
		t.Fatal(err)
	}
	if v := call(handle); v != int64(2) {
		t.Errorf("suite instance %v", v)
	}
	p.PushInstance(handle)
	if v := call(handle); v != int64(3) {
		t.Errorf("test instance %v", v)
	}
	p.PopInstance(handle)
	if v := call(handle); v != int64(2) {
		t.Errorf("restored instance %v", v)
	}
	copied, err := p.Copy(handle)
	if err != nil || copied == handle {
		t.Fatalf("copy %q %v", copied, err)
	}
	if v := call(copied); v != int64(2) {
		t.Errorf("copy shares the current instance: %v", v)
	}
	inst, err := p.Instance(handle)
	if ref, ok := inst.(*Ref); err != nil || !ok || ref.Type != "Scoped" {
		t.Errorf("instance %v %v", inst, err)
	}
	p.PopInstance(handle)
	if m, err := p.ImportModule("json", nil, false); err != nil || m == nil {
		t.Errorf("json module %v %v", m, err)
	}
	if m, err := p.ImportModule("no_such_module_x", nil, false); err != nil || m != nil {
		t.Errorf("missing module %v %v", m, err)
	}
	if _, err := p.ImportModule("no_such_module_x", nil, true); err == nil || !strings.Contains(err.Error(), "No module named") {
		t.Errorf("strict import: %v", err)
	}
}

func TestEvaluateSetsAndConversion(t *testing.T) {
	p := provider(t)
	v, err := p.Evaluate("type('C', (), {'x': $a})().x | frozenset({3})", map[string]any{"a": pyexpr.NewSet(true, int64(1), int64(2))}, map[string]any{"extra": int64(1)}, nil)
	if err != nil {
		t.Fatal(err)
	}
	if got := pyexpr.Repr(v); got != "frozenset({1, 2, 3})" {
		t.Fatalf("got %s", got)
	}
	if _, err := p.Evaluate("$missing", nil, nil, nil); err == nil {
		t.Fatal("expected error")
	}
	s, err := p.Evaluate("{1}", nil, nil, nil)
	if err != nil || pyexpr.Repr(s) != "{1}" {
		t.Fatalf("got %v %v", s, err)
	}
	dir := t.TempDir()
	lib := filepath.Join(dir, "Conv.py")
	os.WriteFile(lib, []byte(`
from typing import Literal
class Conv:
    ROBOT_LIBRARY_CONVERTERS = {complex: lambda v: complex(v)}
    def flag(self, value: bool):
        return value
    def same(self, a: list, b: list):
        return a is b
    def lit(self, v: Literal["one", 2]):
        return v
    def cpx(self, v: complex):
        return v.real

class Dyn_:
    def get_keyword_names(self):
        return ["kw"]
    def run_keyword(self, name, args, kwargs):
        return args[0]
    def get_keyword_arguments(self, name):
        return ["value", ("other", 1)]
    def get_keyword_types(self, name):
        return [int]
`), 0o644)
	handle, _, err := p.Import(lib, nil, nil, []string{dir})
	if err != nil {
		t.Fatal(err)
	}
	l := pyexpr.NewList(int64(1))
	if v, _, err := p.Call(handle, "same", []any{l, l}, nil, nil); err != nil || v != true {
		t.Fatalf("same: %v %v", v, err)
	}
	if v, status, _, err := p.ConvertCustom(handle, 0, "2+1j"); err != nil || status != "ok" || v == nil {
		t.Fatalf("custom: %v %v %v", v, status, err)
	}
	if _, status, _, _ := p.ConvertCustom(handle, 0, pyexpr.NewList(int64(1))); status != "error" {
		t.Fatalf("custom error status %v", status)
	}
	_, kws, err := p.Import(lib, nil, nil, []string{dir})
	if err != nil {
		t.Fatal(err)
	}
	for _, k := range kws {
		if k.Method == "lit" && k.Spec.TypeInfo == nil {
			t.Fatal("missing type info")
		}
	}
	os.WriteFile(filepath.Join(dir, "Dyn.py"), []byte("from Conv import Dyn_ as Dyn\n"), 0o644)
	_, dkws, err := p.Import(filepath.Join(dir, "Dyn.py"), nil, nil, []string{dir})
	if err != nil || len(dkws) != 1 || dkws[0].Spec.TypeInfo == nil {
		t.Fatalf("dynamic: %+v %v", dkws, err)
	}
}

func TestLibraryListenerActions(t *testing.T) {
	p := provider(t)
	dir := t.TempDir()
	os.WriteFile(filepath.Join(dir, "LibListeners.py"), []byte(`
class Listener:
    ROBOT_LISTENER_API_VERSION = 2
    def start_test(self, name, attrs):
        pass

class BadVersion:
    ROBOT_LISTENER_API_VERSION = 5

class LibListeners:
    ROBOT_LIBRARY_SCOPE = "SUITE"
    def __init__(self, kind="ok"):
        self.ROBOT_LIBRARY_LISTENER = {"ok": ["LibListeners.Listener", Listener()], "bad": BadVersion(),
                                       "missing": "NoSuchModule:arg"}[kind]
`), 0o644)
	for kind, wantErr := range map[string]bool{"ok": false, "bad": true, "missing": true} {
		handle, _, err := p.Import(filepath.Join(dir, "LibListeners.py"), []any{kind}, nil, []string{dir})
		if err != nil {
			t.Fatal(err)
		}
		listeners, err := p.LibraryListeners(handle)
		if (err != nil) != wantErr {
			t.Fatalf("%s: %v %v", kind, listeners, err)
		}
		if kind == "ok" && (len(listeners) != 2 || !listeners[0].Events["start_test"]) {
			t.Fatalf("listeners %+v %+v", listeners[0], listeners[1])
		}
	}
}

func TestForeignValueRoundTrip(t *testing.T) {
	p := provider(t)
	for expr, want := range map[string]string{
		"pathlib.Path('a/b')":                    (&pyexpr.Path{S: "a/b"}).TypeName() + "('a/b')",
		"pathlib.PurePath('a')":                  (&pyexpr.Path{Pure: true}).TypeName() + "('a')",
		"decimal.Decimal('1.50')":                "Decimal('1.50')",
		"bytearray(b'x')":                        "bytearray(b'x')",
		"10**30":                                 "1000000000000000000000000000000",
		"enum.Enum('E', 'A B').B":                "<E.B: 2>",
		"collections.deque([1])":                 "deque([1])",
		"__import__('fractions').Fraction(1, 2)": "Fraction(1, 2)",
	} {
		v, err := p.Evaluate(expr, nil, nil, nil)
		if err != nil {
			t.Fatalf("%s: %v", expr, err)
		}
		if got := pyexpr.Repr(v); got != want {
			t.Errorf("%s: %s", expr, got)
		}
		back, err := p.Evaluate("repr($v)", map[string]any{"v": v}, nil, nil)
		if err != nil || pyexpr.Str(back) != want {
			t.Errorf("%s back: %v %v", expr, back, err)
		}
	}
	frac, _ := p.Evaluate("__import__('fractions').Fraction(1, 2)", nil, nil, nil)
	ref := frac.(*Ref)
	if !ref.HasKind("Real") || ref.HasKind("Mapping") || len(ref.Classes) == 0 || !ref.IsInstance(ref.Classes[0]) || ref.IsInstance("x") {
		t.Fatalf("kinds %v classes %v", ref.Kinds, ref.Classes)
	}
	if f, err := ref.Coerce("float"); err != nil || f != 0.5 {
		t.Fatalf("coerce %v %v", f, err)
	}
	for _, kind := range []string{"int", "str", "list", "dict", "bad"} {
		ref.Coerce(kind)
	}
	bad, _ := p.Evaluate("type('Bang', (), {'__str__': lambda self: 1/0})()", nil, nil, nil)
	if bad.(*Ref).StrFailure() == "" {
		t.Fatal("missing str failure")
	}
	if (&Ref{}).StrFailure() != "" {
		t.Fatal("unexpected str failure")
	}
	if _, err := (&Ref{}).Coerce("float"); err == nil {
		t.Fatal("coerce without provider")
	}
}

func TestRefOperations(t *testing.T) {
	p := provider(t)
	d, err := p.Evaluate("collections.OrderedDict(a=1)", nil, nil, nil)
	if err != nil {
		t.Fatal(err)
	}
	if dd, ok := d.(*pyexpr.Dict); ok {
		d = dd
	}
	obj, err := p.Evaluate("type('O', (), {'items': [1, 2], '__getitem__': lambda s, k: k * 2, '__setitem__': lambda s, k, v: None, '__len__': lambda s: 3, '__iter__': lambda s: iter([1, 2])})()", nil, nil, nil)
	if err != nil {
		t.Fatal(err)
	}
	r := obj.(*Ref)
	if !r.HasGetItem() || !r.HasSetItem() || r.IsMapping() || r.RFTypeName() != "O" || r.Identity() == "" || r.String() == "" || r.PyRepr() == "" {
		t.Fatalf("flags %+v", r)
	}
	if v, err := r.GetItem(int64(2)); err != nil || v != int64(4) {
		t.Fatalf("getitem %v %v", v, err)
	}
	if err := r.SetItem("k", int64(1)); err != nil {
		t.Fatal(err)
	}
	if err := r.SetAttr("x", int64(1)); err != nil {
		t.Fatal(err)
	}
	if n, err := r.PyLen(); err != nil || n != 3 {
		t.Fatalf("len %v %v", n, err)
	}
	if items, ok, err := r.AsList(); err != nil || !ok || len(items) != 2 {
		t.Fatalf("aslist %v %v %v", items, ok, err)
	}
	r.AsDict()
	empty := &Ref{Type: "X"}
	if _, err := empty.GetItem(1); err == nil {
		t.Fatal("getitem without provider")
	}
	if err := empty.SetItem(1, 1); err == nil {
		t.Fatal("setitem without provider")
	}
	if err := empty.SetAttr("a", 1); err == nil {
		t.Fatal("setattr without provider")
	}
	if _, err := empty.PyLen(); err == nil {
		t.Fatal("len without provider")
	}
	if _, ok, _ := empty.AsList(); ok {
		t.Fatal("aslist without provider")
	}
	if _, ok, _ := empty.AsDict(); ok {
		t.Fatal("asdict without provider")
	}
	if empty.RFTypeName() != "X" {
		t.Fatal("rf type name")
	}
	dir := t.TempDir()
	os.WriteFile(filepath.Join(dir, "MyListener.py"), []byte(`
class MyListener:
    ROBOT_LISTENER_API_VERSION = 2
    def __init__(self, arg="x"):
        self.arg = arg
    def startTest(self, name, attrs):
        pass
`), 0o644)
	l, err := p.ImportListener(filepath.Join(dir, "MyListener.py"), []any{"a"}, []string{dir})
	if err != nil || !l.Events["start_test"] {
		t.Fatalf("listener %+v %v", l, err)
	}
	attrs := pyexpr.NewDict()
	attrs.Set("name", "T")
	if _, err := p.Event(l, "start_test", attrs, nil); err != nil {
		t.Fatal(err)
	}
}

func TestYAMLVariables(t *testing.T) {
	if _, err := yamlVariables(pyexpr.NewList(int64(1)), nil); err == nil || err.Error() != "YAML variable file must be a mapping, got list." {
		t.Errorf("list: %v", err)
	}
	if _, err := yamlVariables(nil, nil); err == nil || err.Error() != "YAML variable file must be a mapping, got None." {
		t.Errorf("None: %v", err)
	}
	inner := pyexpr.NewDict()
	inner.Set("a", int64(1))
	data := pyexpr.NewDict()
	data.Set("d", inner)
	data.Set("l", pyexpr.NewList(inner, "x"))
	if _, err := yamlVariables(data, []any{"x"}); err == nil || err.Error() != "YAML variable files do not accept arguments." {
		t.Errorf("args: %v", err)
	}
	vars, err := yamlVariables(data, nil)
	if err != nil || len(vars) != 2 || !vars[0][1].(*pyexpr.Dict).Dot || !vars[1][1].(*pyexpr.List).Items[0].(*pyexpr.Dict).Dot {
		t.Errorf("values: %v %v", vars, err)
	}
	if inner.Dot {
		t.Error("original dict modified")
	}
}
