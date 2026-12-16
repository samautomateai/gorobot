package running

import (
	"strings"
	"testing"

	"github.com/samautomateai/gorobot/internal/pybridge"
	"github.com/samautomateai/gorobot/internal/pyexpr"
)

func TestDecimalAndPathHelpers(t *testing.T) {
	for in, want := range map[string]string{
		"1.50": "1.50", "+1": "1", "-0": "-0", ".5": "0.5", "5.": "5", "1e2": "1E+2", "0.00": "0.00",
		"1E-7": "1E-7", "123.456e-2": "1.23456", " 7 ": "7", "inf": "Infinity", "-Infinity": "-Infinity", "nan": "NaN",
		"0.000001": "0.000001", "0.0000001": "1E-7",
	} {
		d, ok := decimalFromString(in)
		if !ok || d.S != want {
			t.Errorf("Decimal(%q) = %v %v, want %s", in, d, ok, want)
		}
	}
	for _, bad := range []string{"", "x", "1.2.3", "1e", "--1", "."} {
		if _, ok := decimalFromString(bad); ok {
			t.Errorf("Decimal(%q) accepted", bad)
		}
	}
	for in, want := range map[float64]string{1.5: "1.5", 2: "2", 0.1: "0.1000000000000000055511151231257827021181583404541015625", 0: "0"} {
		if got := decimalFromFloat(in).S; got != want {
			t.Errorf("Decimal(%v) = %s", in, got)
		}
	}
	for in, want := range map[string]string{"": ".", "a//b/": "a/b", "./a": "a", "/x/./y": "/x/y", "//net/p": "//net/p", "///x": "/x", ".": "."} {
		if got := cleanPosixPath(in); got != want {
			t.Errorf("Path(%q) = %q want %q", in, got, want)
		}
	}
	set := pyexpr.NewSet(false, int64(1))
	frozen := pyexpr.NewSet(true, int64(1))
	tuple := &pyexpr.List{Tuple: true}
	cases := []struct {
		v    any
		abc  string
		want bool
	}{
		{int64(1), "Integral", true}, {1.5, "Integral", false}, {1.5, "Real", true}, {pyexpr.NewList(), "Sequence", true},
		{tuple, "MutableSequence", false}, {set, "Sequence", false}, {set, "Collection", true}, {"x", "Sequence", true},
		{"x", "MutableSequence", false}, {pyexpr.NewDict(), "Mapping", true}, {pyexpr.NewDict(), "Collection", true},
		{set, "MutableSet", true}, {frozen, "MutableSet", false}, {frozen, "Set", true}, {&pyexpr.Path{S: "x"}, "PathLike", true},
		{&pyexpr.ByteArray{}, "Sequence", true}, {int64(1), "Unknown", false},
	}
	for _, c := range cases {
		if got := isInstanceABC(c.v, c.abc); got != c.want {
			t.Errorf("isinstance(%s, %s) = %v", pyexpr.Repr(c.v), c.abc, got)
		}
	}
}

func TestDescriptorTypes(t *testing.T) {
	ctx := &descContext{aliases: map[string]*TypeInfo{}}
	desc := map[string]any{"kind": "enum", "name": "Color", "type": "1", "int": true,
		"members": []any{[]any{"RED", int64(1)}, []any{"GREEN", int64(2)}, []any{"DARK_BLUE", int64(3)}}}
	enum, err := typeFromTopDescriptor(desc, ctx)
	if err != nil {
		t.Fatal(err)
	}
	conv := func(info *TypeInfo, v any) string {
		n := "arg"
		out, err := info.Convert(v, &n, "Argument")
		if err != nil {
			return "ERR " + err.Error()
		}
		return pyexpr.Repr(out)
	}
	for in, want := range map[any]string{
		"RED":       "<Color.RED: 1>",
		"dark-blue": "<Color.DARK_BLUE: 3>",
		"2":         "<Color.GREEN: 2>",
		int64(3):    "<Color.DARK_BLUE: 3>",
		"bad":       "ERR Argument 'arg' got value 'bad' that cannot be converted to Color: Color does not have member 'bad'. Available: 'DARK_BLUE (3)', 'GREEN (2)' and 'RED (1)'",
		int64(9):    "ERR Argument 'arg' got value '9' (integer) that cannot be converted to Color: Color does not have value '9'. Available: '1', '2' and '3'",
	} {
		if got := conv(enum, in); got != want {
			t.Errorf("enum %v: %s", in, got)
		}
	}
	td, err := typeFromTopDescriptor(map[string]any{"kind": "typeddict", "name": "Movie",
		"items":    []any{[]any{"title", map[string]any{"kind": "str", "name": "str"}}, []any{"year", map[string]any{"kind": "int", "name": "int"}}},
		"required": []any{"title"}}, ctx)
	if err != nil {
		t.Fatal(err)
	}
	for in, want := range map[string]string{
		"{'title': 'x', 'year': '2000'}": "{'title': 'x', 'year': 2000}",
		"{'year': 1}":                    "ERR Argument 'arg' got value '{'year': 1}' that cannot be converted to Movie: Required item 'title' missing.",
		"{'title': 'x', 'bad': 1}":       "ERR Argument 'arg' got value '{'title': 'x', 'bad': 1}' that cannot be converted to Movie: Item 'bad' not allowed. Available item: 'year'",
		"[]":                             "ERR Argument 'arg' got value '[]' that cannot be converted to Movie: Value is list, not dict.",
	} {
		if got := conv(td, in); got != want {
			t.Errorf("typeddict %s: %s", in, got)
		}
	}
	lit, err := typeFromTopDescriptor(map[string]any{"kind": "literal", "name": "Literal", "nested": []any{
		map[string]any{"kind": "literal_value", "name": "'a'", "value": "a"},
		map[string]any{"kind": "literal_value", "name": "RED", "value": map[string]any{"__enum__": []any{"1", "Color", "RED", int64(1), true}}, "enum": desc},
	}}, ctx)
	if err != nil {
		t.Fatal(err)
	}
	if got := conv(lit, "red"); got != "<Color.RED: 1>" {
		t.Errorf("literal enum: %s", got)
	}
	if got := conv(lit, "A"); got != "'a'" {
		t.Errorf("literal str: %s", got)
	}
	for _, bad := range []map[string]any{
		{"kind": "union", "name": "Union", "nested": []any{}},
		{"kind": "literal", "name": "Literal", "nested": []any{}},
		{"kind": "literal", "name": "Literal", "nested": []any{map[string]any{"kind": "literal_value", "name": "1.5", "invalid": "float"}}},
		{"string": "list[int, str]"},
		{"kind": "list", "name": "List", "nested": []any{map[string]any{"kind": "int"}, map[string]any{"kind": "int"}}},
	} {
		if _, err := typeFromTopDescriptor(bad, ctx); err == nil {
			t.Errorf("accepted %v", bad)
		}
	}
	// Recursive alias: Tree = list[Tree] | int
	rctx := &descContext{aliases: map[string]*TypeInfo{}}
	tree, err := typeFromTopDescriptor(map[string]any{"kind": "union", "name": "Union", "alias": "Tree", "alias_id": "t", "nested": []any{
		map[string]any{"kind": "list", "name": "list", "nested": []any{map[string]any{"kind": "recursive", "name": "Tree", "id": "t"}}},
		map[string]any{"kind": "int", "name": "int"},
	}}, rctx)
	if err != nil {
		t.Fatal(err)
	}
	if got := conv(tree, "[1, [2, '3']]"); got != "[1, [2, 3]]" {
		t.Errorf("recursive: %s", got)
	}
	if tree.String() != "Tree" {
		t.Errorf("alias name %s", tree)
	}
	single, _ := typeFromTopDescriptor(map[string]any{"kind": "union", "name": "Union", "nested": []any{map[string]any{"kind": "int", "name": "int"}}}, ctx)
	if single.Kind != "int" {
		t.Errorf("single union %v", single)
	}
	other, _ := typeFromTopDescriptor(map[string]any{"kind": "MyClass", "name": "MyClass", "class": "7"}, ctx)
	if other.converts() {
		t.Error("unknown type converts")
	}
	if info, _ := typeFromDescriptor("bad", ctx); info.Kind != "" {
		t.Error("bad descriptor")
	}
}

func TestStandardConversionsForLibraries(t *testing.T) {
	cases := []struct{ typ, in, want string }{
		{"decimal", "1_000.50", "Decimal('1000.50')"}, {"path", "a//b", (&pyexpr.Path{}).TypeName() + "('a/b')"},
		{"bytearray", "ab", "bytearray(b'ab')"}, {"frozenset[int]", "[1, '1']", "frozenset({1})"},
		{"int", "1e30", "1000000000000000000000000000000"}, {"str", "x", "'x'"},
	}
	for _, c := range cases {
		info, err := ParseType(c.typ)
		if err != nil {
			t.Fatal(err)
		}
		out, err := info.Convert(c.in, nil, "Argument")
		if err != nil || pyexpr.Repr(out) != c.want {
			t.Errorf("%s(%q) = %v %v want %s", c.typ, c.in, out, err, c.want)
		}
	}
	str := newTypeInfo("str")
	if out, _ := str.Convert(&pyexpr.ByteArray{B: []byte{0, 255}}, nil, "Argument"); out != "\x00ÿ" {
		t.Errorf("str(bytearray) = %q", out)
	}
	bytes := newTypeInfo("bytes")
	if out, _ := bytes.Convert(&pyexpr.ByteArray{B: []byte("x")}, nil, "Argument"); pyexpr.Repr(out) != "b'x'" {
		t.Errorf("bytes(bytearray) = %v", out)
	}
	seq := &TypeInfo{Name: "MutableSequence", Kind: "sequence", abc: "MutableSequence", mutable: true}
	if out, _ := seq.Convert(&pyexpr.List{Items: []any{int64(1)}, Tuple: true}, nil, "Argument"); pyexpr.Repr(out) != "[1]" {
		t.Errorf("MutableSequence(tuple) = %v", pyexpr.Repr(out))
	}
	if _, err := newTypeInfo("list").Convert("{1}", nil, "Argument"); err == nil {
		t.Error("set accepted as list")
	}
	if _, err := newTypeInfo("set").Convert("{{1}}", nil, "Argument"); err == nil {
		t.Error("unhashable set accepted")
	}
	pure := &TypeInfo{Name: "PurePath", Kind: "path", abc: "PurePath"}
	p := &pyexpr.Path{S: "x", Pure: true}
	if out, _ := pure.Convert(p, nil, "Argument"); out != p {
		t.Error("PurePath converted")
	}
}

func TestArgConverterTypeInformation(t *testing.T) {
	r := NewRunner(Options{})
	spec := ArgSpec{Positional: []string{"a", "b"}, VarArgs: "rest", NamedOnly: []string{"c"}, KwArgs: "kw", Defaults: map[string]any{}}
	intDesc := map[string]any{"kind": "int", "name": "int"}
	for _, c := range []struct {
		info any
		err  string
	}{
		{map[string]any{"kind": "dict", "items": []any{[]any{"x", intDesc}}}, "Type information given to non-existing argument 'x'."},
		{map[string]any{"kind": "list", "items": []any{intDesc, intDesc, intDesc, intDesc, intDesc, intDesc}}, "Type information given to 6 arguments but keyword has only 5 arguments."},
		{map[string]any{"kind": "invalid", "name": "integer"}, "Type information must be given as a dictionary or a list, got integer."},
	} {
		_, err := r.newArgConverter("", pybridge.Spec{TypeInfo: c.info}, spec, nil)
		if err == nil || asExec(err).Message != c.err {
			t.Errorf("%v: %v", c.info, err)
		}
	}
	conv, err := r.newArgConverter("", pybridge.Spec{
		TypeInfo:     map[string]any{"kind": "list", "items": []any{intDesc, nil, map[string]any{"kind": "float", "name": "float"}}},
		DefaultTypes: map[string]any{"c": map[string]any{"kind": "bool", "name": "bool"}},
	}, spec, map[string]any{"b": int64(1), "c": true})
	if err != nil {
		t.Fatal(err)
	}
	pos, kw, err := conv.convertCall(spec, []any{"1", "2", "3.5"}, [][2]any{{"c", "no"}, {"other", "x"}})
	if err != nil || pyexpr.Repr(pyexpr.NewList(pos...)) != "[1, 2, 3.5]" || kw[0][1] != false || kw[1][1] != "x" {
		t.Fatalf("got %v %v %v", pos, kw, err)
	}
	if _, _, err := conv.convertCall(spec, []any{"x"}, nil); err == nil || asExec(err).Message != "ValueError: Argument 'a' got value 'x' that cannot be converted to integer." {
		t.Fatalf("error %v", err)
	}
	none, _ := r.newArgConverter("", pybridge.Spec{}, spec, nil)
	if out, _ := none.convert("a", "1"); out != "1" {
		t.Error("converted without types")
	}
	if argumentName(spec, 3, "") != "rest" || argumentName(spec, -1, "zz") != "kw" {
		t.Error("argument names")
	}
}

const conversionLib = `
import enum
from decimal import Decimal
from fractions import Fraction
from pathlib import Path
from typing import TypedDict, Literal


class Color(enum.Enum):
    RED = 1
    GREEN = 2


class Number:
    def __init__(self, value):
        self.value = value


def parse_number(value: str):
    if value == "bad":
        raise ValueError(f"Bad number '{value}'.")
    return Number(int(value))


class Point(TypedDict):
    x: int
    y: int


class ConversionLib:
    ROBOT_LIBRARY_CONVERTERS = {Number: parse_number}

    def __init__(self, port: int = 0, debug: bool = False):
        self.port = port
        self.debug = debug

    def init_values(self):
        return [self.port, self.debug]

    def color(self, c: Color):
        return c.name

    def number(self, n: Number):
        return n.value

    def point(self, p: Point):
        return p["x"] + p["y"]

    def literal(self, v: Literal["one", Color.GREEN]):
        return str(v)

    def decimal(self, d: Decimal):
        return type(d).__name__ + ":" + str(d)

    def path(self, p: Path):
        return type(p).__name__

    def real(self, f: float):
        return f

    def fraction(self):
        return Fraction(1, 2)

    def defaults(self, n=1, items=()):
        return [n, items]


class DynLib:
    def get_keyword_names(self):
        return ["Dyn Int"]

    def run_keyword(self, name, args, kwargs):
        return [args, kwargs]

    def get_keyword_arguments(self, name):
        return ["a", "*rest", "**kw"]

    def get_keyword_types(self, name):
        return {"a": int, "rest": float, "kw": bool}
`

const conversionVars = `
def get_variables(count: int, flag: bool = False):
    return {"COUNT": count, "FLAG": flag}
`

func TestPythonArgumentConversionEndToEnd(t *testing.T) {
	if pybridge.Executable() == "" {
		t.Skip("no Python interpreter")
	}
	got := runSource(t, `*** Settings ***
Library      ConversionLib.py    port=8080    debug=yes
Library      ConversionLib.py    1    AS    Positional
Library      DynLib.py    WITH NAME    Dyn
Variables    conv_vars.py    42    flag=on

*** Test Cases ***
Init arguments
    ${v} =    ConversionLib.Init Values
    Should Be Equal    ${v}    ${{[8080, True]}}
    ${v} =    Positional.Init Values
    Should Be Equal    ${v}    ${{[1, False]}}

Variable file arguments
    Should Be Equal    ${COUNT}    ${42}
    Should Be Equal    ${FLAG}    ${True}

Converted keyword arguments
    ${c} =    ConversionLib.Color    green
    Should Be Equal    ${c}    GREEN
    ${n} =    ConversionLib.Number    5
    Should Be Equal    ${n}    ${5}
    ${p} =    ConversionLib.Point    {'x': '1', 'y': 2}
    Should Be Equal    ${p}    ${3}
    ${l} =    ConversionLib.Literal    green
    Should Be Equal    ${l}    Color.GREEN
    ${d} =    ConversionLib.Decimal    1.5
    Should Be Equal    ${d}    Decimal:1.5
    ${t} =    ConversionLib.Path    x/y
    Should End With    ${t}    Path
    ${f} =    ConversionLib.Fraction
    ${r} =    ConversionLib.Real    ${f}
    Should Be Equal    ${r}    ${0.5}
    ${v} =    ConversionLib.Defaults    2    ${{[1]}}
    Should Be Equal    ${v}    ${{[2, (1,)]}}
    ${v} =    Dyn.Dyn Int    1    2.5    kw=no
    Should Be Equal    ${v}    ${{[(1, 2.5), {'kw': False}]}}

Custom converter failure
    ConversionLib.Number    bad

Enum failure
    ConversionLib.Color    blue
`, Options{}, map[string]string{"ConversionLib.py": conversionLib, "DynLib.py": "from ConversionLib import DynLib\n", "conv_vars.py": conversionVars})
	want := map[string]string{
		"Custom converter failure": "ValueError: Argument 'n' got value 'bad' that cannot be converted to Number: Bad number 'bad'.",
		"Enum failure":             "ValueError: Argument 'c' got value 'blue' that cannot be converted to Color: Color does not have member 'blue'. Available: 'GREEN' and 'RED'",
	}
	for name, tr := range got {
		if msg, failing := want[name]; failing {
			if tr.Status != FAIL || tr.Message != msg {
				t.Errorf("%s: %s %q", name, tr.Status, tr.Message)
			}
		} else if tr.Status != PASS {
			t.Errorf("%s: %s %q", name, tr.Status, tr.Message)
		}
	}
}

func TestPythonArgumentsBinding(t *testing.T) {
	r := NewRunner(Options{})
	ws := pybridge.Spec{Positional: []string{"a", "b"}, Defaults: [][2]any{{"b", "x"}},
		TypeInfo: map[string]any{"kind": "dict", "items": []any{[]any{"a", map[string]any{"kind": "int", "name": "int"}}}}}
	pos, kw, err := r.pythonArguments("Library", "Lib", ws, []any{&pybridge.MaybeNamed{Name: "zz", Value: "1", Full: "zz=1"}})
	if err == nil {
		t.Fatalf("expected conversion error, got %v %v", pos, kw)
	}
	pos, kw, err = r.pythonArguments("Library", "Lib", ws, []any{"5", &pybridge.Named{Name: "b", Value: "y"}})
	if err != nil || pos[0] != int64(5) || pos[1] != "y" || len(kw) != 0 {
		t.Fatalf("got %v %v %v", pos, kw, err)
	}
	pos, kw, err = r.pythonArguments("Variable file", "", ws, []any{"7", "b=z"})
	if err != nil || pos[0] != int64(7) || pos[1] != "z" {
		t.Fatalf("variable file: %v %v %v", pos, kw, err)
	}
	_, _, err = r.pythonArguments("Library", "Lib", ws, []any{"1", "2", "3"})
	if err == nil || asExec(err).Message != "Library 'Lib' expected 1 to 2 arguments, got 3." {
		t.Fatalf("count: %v", err)
	}
	custom := &TypeInfo{Name: "X", custom: &customInfo{}}
	if out, err := custom.Convert("v", nil, "Argument"); err != nil || out != "v" {
		t.Fatalf("custom without wrapper: %v %v", out, err)
	}
	if !custom.foreign() || custom.TypeName() != "X" {
		t.Fatal("custom type name")
	}
}

func TestLiteralOnlyAndContainers(t *testing.T) {
	for src, want := range map[string]bool{
		"[1, 'a', b'x', None, True]": true, "set()": true, "{'k': (1, 2.5e3)}": true, "'''x'''": true,
		"[len]": false, "frozenset()": false, "set([1])": false, "r'x' + u\"y\"": true, "0x1F": true, "'a\\'b'": true,
	} {
		if got := literalOnly(src); got != want {
			t.Errorf("literalOnly(%q) = %v", src, got)
		}
	}
	fs, _ := ParseType("frozenset")
	if out, err := fs.Convert("frozenset()", nil, "Argument"); err != nil || pyexpr.Repr(out) != "frozenset()" {
		t.Errorf("frozenset(): %v %v", out, err)
	}
	if _, err := newTypeInfo("set").Convert("({},)", nil, "Argument"); err == nil || !strings.Contains(err.Error(), "unhashable") {
		t.Errorf("unhashable: %v", err)
	}
	seqInt := &TypeInfo{Name: "Sequence", Kind: "sequence", abc: "Sequence", Nested: []*TypeInfo{newTypeInfo("int")}, nestedSeen: true}
	if seqInt.foreignItemsNeedNoConversion(int64(1)) {
		t.Error("non foreign")
	}
	m := &TypeInfo{Name: "Mapping", Kind: "mapping", abc: "Mapping", Nested: []*TypeInfo{newTypeInfo("int"), newTypeInfo("int")}, nestedSeen: true}
	if m.foreignItemsNeedNoConversion("x") || (&TypeInfo{Kind: "int"}).foreignItemsNeedNoConversion("x") {
		t.Error("foreign items")
	}
	if seqInt.noConversionNeeded("[1]") {
		t.Error("string is not a sequence argument")
	}
}

const containerLib = `
from collections import deque
from collections.abc import Mapping, Sequence


class Items(Sequence):
    def __init__(self, items):
        self.items = list(items)
    def __getitem__(self, i):
        return self.items[i]
    def __len__(self):
        return len(self.items)


class NoArgs(Sequence):
    def __init__(self):
        self.items = ["1"]
    def __getitem__(self, i):
        return self.items[i]
    def __len__(self):
        return 1


def make_deque():
    return deque([1, 2])

def make_items():
    return Items(["1", "2"])

def make_noargs():
    return NoArgs()

def same(value: Sequence[int], original):
    return value is original

def converted(value: Sequence[int]):
    return [type(value).__name__, list(value)]

def mapping(value: Mapping[str, int]):
    return dict(value)
`

func TestForeignContainerConversion(t *testing.T) {
	if pybridge.Executable() == "" {
		t.Skip("no Python interpreter")
	}
	got := runSource(t, `*** Settings ***
Library    ContainerLib.py

*** Test Cases ***
Kept
    ${d} =    Make Deque
    ${same} =    Same    ${d}    ${d}
    Should Be True    ${same}

Recreated
    ${i} =    Make Items
    ${v} =    Converted    ${i}
    Should Be Equal    ${v}    ${{['Items', [1, 2]]}}
    ${m} =    Mapping    {'a': '1'}
    Should Be Equal    ${m}    ${{{'a': 1}}}

Cannot recreate
    ${n} =    Make Noargs
    Converted    ${n}
`, Options{}, map[string]string{"ContainerLib.py": containerLib})
	for name, tr := range got {
		if name == "Cannot recreate" {
			if tr.Status != FAIL || !strings.Contains(tr.Message, "Cannot recreate object after converting items.") {
				t.Errorf("%s: %q", name, tr.Message)
			}
		} else if tr.Status != PASS {
			t.Errorf("%s: %s %q", name, tr.Status, tr.Message)
		}
	}
}
