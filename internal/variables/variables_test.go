package variables

import (
	"os"
	"strings"
	"testing"

	"github.com/samautomateai/gorobot/internal/pyexpr"
)

func newResolver() *Resolver {
	s := NewScopes()
	s.StartSuite()
	d := pyexpr.NewDict()
	d.Dot = true
	d.Set("key", "value")
	d.Set("n", int64(3))
	s.SetLocal("dict", d)
	s.SetLocal("list", pyexpr.NewList("a", "b", "c"))
	s.SetLocal("My Var", "hello")
	s.SetLocal("idx", int64(1))
	s.SetLocal("name", "My Var")
	s.SetLocal("num", int64(7))
	s.SetLocal("str", "text")
	return &Resolver{Scopes: s}
}

func TestReplaceScalar(t *testing.T) {
	os.Setenv("GOROBOT_VAR_TEST", "env")
	cases := map[string]string{
		"${my_var}":                    "'hello'",
		"${MYVAR}":                     "'hello'",
		"Say ${My Var}!":               "'Say hello!'",
		"${list}":                      "['a', 'b', 'c']",
		"${list}[0]":                   "'a'",
		"${list}[-1]":                  "'c'",
		"${list}[${idx}]":              "'b'",
		"${list}[1:]":                  "['b', 'c']",
		"${list}[::2]":                 "['a', 'c']",
		"${dict}[key]":                 "'value'",
		"${dict.key}":                  "'value'",
		"${dict}[n]":                   "3",
		"${str}[0]":                    "'t'",
		"${str}[1:3]":                  "'ex'",
		"${${name}}":                   "'hello'",
		"${num + 1}":                   "8",
		"${num * 2}":                   "14",
		"${My Var.upper()}":            "'HELLO'",
		"${SPACE * 3}":                 "'   '",
		"${1}":                         "1",
		"${-2}":                        "-2",
		"${1.5}":                       "1.5",
		"${1e3}":                       "1000.0",
		"${0x10}":                      "16",
		"${0b11}":                      "3",
		"${1_000}":                     "1000",
		"${True}":                      "True",
		"${false}":                     "False",
		"${None}":                      "None",
		"${null}":                      "None",
		"${EMPTY}":                     "''",
		"@{EMPTY}":                     "[]",
		"&{EMPTY}":                     "{}",
		"@{dict}":                      "['key', 'n']",
		"${{ 1 + 2 }}":                 "3",
		"${{ $num * 2 }}":              "14",
		"${{ {'a': 1} }}":              "{'a': 1}",
		"%{GOROBOT_VAR_TEST}":          "'env'",
		"%{GOROBOT_VAR_UNSET=dflt}":    "'dflt'",
		"\\${not}":                     "'${not}'",
		"a\\\\b":                       "'a\\\\b'",
		"tab\\there\\nnl":              "'tab\\there\\nnl'",
		"\\x41\\u0042\\U00000043\\xZZ": "'ABCxZZ'",
		"trailing\\":                   "'trailing'",
		"${list}[0] and ${num}":        "'a and 7'",
		"plain":                        "'plain'",
		"\\[x]":                        "'[x]'",
	}
	r := newResolver()
	for in, want := range cases {
		v, err := r.ReplaceScalar(in)
		if err != nil {
			t.Errorf("%s: %v", in, err)
			continue
		}
		if pyexpr.Repr(v) != want {
			t.Errorf("%s: got %s want %s", in, pyexpr.Repr(v), want)
		}
	}
}

func TestReplaceErrors(t *testing.T) {
	cases := map[string]string{
		"${missing}":           "Variable '${missing}' not found.",
		"x ${missing} y":       "Variable '${missing}' not found.",
		"@{missing}":           "Variable '@{missing}' not found.",
		"%{GOROBOT_UNSET_ENV}": "Environment variable '%{GOROBOT_UNSET_ENV}' not found.",
		"${list}[9]":           "List '${list}' has no item in index 9.",
		"${str}[9]":            "String '${str}' has no item in index 9.",
		"${list}[x]":           "List '${list}' used with invalid index 'x'.",
		"${list}[a:b]":         "List '${list}' used with invalid index 'a:b'.",
		"${dict}[missing]":     "Dictionary '${dict}' has no key 'missing'.",
		"${num}[0]":            "Variable '${num}' is integer, which is not subscriptable",
		"@{str}":               "Value of variable '@{str}' is not list or list-like.",
		"@{list}[0]":           "Value of variable '@{list}[0]' is not list or list-like.",
		"&{dict}[key]":         "Value of variable '&{dict}[key]' is not dictionary or dictionary-like.",
		"&{list}":              "Value of variable '&{list}' is not dictionary or dictionary-like.",
		"${num.nope}":          "Resolving variable '${num.nope}' failed",
		"${{ 1 / 0 }}":         "ZeroDivisionError",
		"${${missing}}":        "Variable '${missing}' not found.",
		"${list}[${missing}]":  "Variable '${missing}' not found.",
		"${list}[0":            "Variable item '${list}[0' was not closed properly.",
		"x ${foo":              "Variable '${foo' was not closed properly.",
		"${str} ${b":           "Variable '${b' was not closed properly.",
	}
	r := newResolver()
	for in, want := range cases {
		_, err := r.ReplaceScalar(in)
		if err == nil || !strings.Contains(err.Error(), want) {
			t.Errorf("%s: got %v want %q", in, err, want)
		}
	}
	if _, err := r.ReplaceList([]string{"@{num}"}); err == nil {
		t.Fatal("non-list expansion must fail")
	}
	if _, err := r.ReplaceList([]string{"@{missing}"}); err == nil {
		t.Fatal("missing list must fail")
	}
	if _, err := r.ReplaceList([]string{"${missing}"}); err == nil {
		t.Fatal("missing scalar must fail")
	}
}

func TestReplaceList(t *testing.T) {
	r := newResolver()
	got, err := r.ReplaceList([]string{"x", "@{list}", "${num}", "@{list}[1:]", "@{EMPTY}"})
	if err != nil {
		t.Fatal(err)
	}
	if pyexpr.Repr(pyexpr.NewList(got...)) != "['x', 'a', 'b', 'c', 7, 'b', 'c']" {
		t.Fatalf("got %s", pyexpr.Repr(pyexpr.NewList(got...)))
	}
}

func TestScopes(t *testing.T) {
	s := NewScopes()
	if err := s.SetTest("x", 1); err == nil {
		t.Fatal("SetTest outside test must fail")
	}
	s.StartSuite()
	s.SetLocal("suiteLocal", "s")
	s.StartTest()
	if s.InTest() != true {
		t.Fatal("expected test")
	}
	s.SetLocal("testLocal", "t")
	s.StartKeyword()
	if _, ok := s.Get("testLocal"); ok {
		t.Fatal("keyword must not see caller locals")
	}
	s.SetLocal("kwLocal", 1)
	if err := s.SetTest("tv", "test"); err != nil {
		t.Fatal(err)
	}
	s.SetSuite("sv", "suite")
	s.SetGlobal("gv", "global")
	s.EndKeyword()
	for _, n := range []string{"tv", "sv", "gv", "testLocal"} {
		if _, ok := s.Get(n); !ok {
			t.Fatalf("%s not visible after keyword", n)
		}
	}
	if _, ok := s.Get("kwLocal"); ok {
		t.Fatal("keyword local leaked")
	}
	s.EndTest()
	if _, ok := s.Get("tv"); ok {
		t.Fatal("test variable leaked out of test")
	}
	if _, ok := s.Get("sv"); !ok {
		t.Fatal("suite variable lost")
	}
	s.StartSuite()
	if _, ok := s.Get("sv"); ok {
		t.Fatal("child suite must not see parent suite variables")
	}
	if _, ok := s.Get("gv"); !ok {
		t.Fatal("global variable missing in child suite")
	}
	s.EndSuite()
	s.EndSuite()
	if s.Suite() != s.Global {
		t.Fatal("expected global suite store outside suites")
	}
	st := NewStore()
	st.Set("A_b", 1)
	if names := st.Names(); len(names) != 1 || names[0] != "A_b" {
		t.Fatal("names")
	}
	c := st.Copy()
	c.Delete("ab")
	if _, ok := c.Get("A b"); ok {
		t.Fatal("delete")
	}
	if _, ok := st.Get("a B"); !ok {
		t.Fatal("copy must be independent")
	}
}

func TestSyntaxHelpers(t *testing.T) {
	if !IsVariable("${x}") || IsVariable("${x} y") || IsVariable("x") {
		t.Fatal("IsVariable")
	}
	for _, s := range []string{"${x}", "${x}=", "${x} =", "@{l}", "&{d}="} {
		if !IsAssign(s, false) {
			t.Errorf("%s should be assignable", s)
		}
	}
	for _, s := range []string{"%{x}", "x", "${x}y", "${x}[0]"} {
		if IsAssign(s, false) {
			t.Errorf("%s should not be assignable", s)
		}
	}
	if !IsAssign("${x}[0]=", true) {
		t.Fatal("item assignment")
	}
	m, _ := Search("a ${b}[1][2] c", 0)
	if m.Full() != "${b}[1][2]" || m.Name() != "${b}" {
		t.Fatalf("match %+v", m)
	}
	if _, ok := Search("${a\\}", 0); ok {
		t.Fatal("escaped brace")
	}
	if Normalize("My_Var Name") != "myvarname" {
		t.Fatal("normalize")
	}
	for _, bad := range []string{"", "0xZZ", "1__0", "_1", "ff", "0x", "1e", "inff"} {
		if _, ok := findNumber(bad); ok {
			t.Fatalf("%q is not a number variable", bad)
		}
	}
	for in, want := range map[string]string{" - 2 ": "-2", "0 X A": "10", "1_000": "1000", "0b1_0": "2", "1e3": "1000.0", "inf": "inf", "-INF": "-inf", ".5": "0.5", "1_000.5": "1000.5", "Infinity": "inf"} {
		if v, ok := findNumber(in); !ok || pyexpr.Repr(v) != want {
			t.Errorf("findNumber(%q) = %v %v, want %s", in, v, ok, want)
		}
	}
	if (&Error{Message: "m"}).Error() != "m" {
		t.Fatal("error")
	}
}

func TestSuiteChildrenScope(t *testing.T) {
	s := NewScopes()
	s.StartSuite()
	s.SetSuiteChildren("inherit", 1)
	s.SetSuite("own", 2)
	seed := s.Inherited()
	s.StartSuite()
	if _, ok := s.Get("inherit"); !ok {
		t.Fatal("child must see inherited variable")
	}
	if _, ok := s.Get("own"); ok {
		t.Fatal("child must not see parent suite variable")
	}
	s.EndSuite()
	s.EndSuite()
	w := NewScopes()
	w.SeedInherited(seed)
	w.StartSuite()
	if _, ok := w.Get("inherit"); !ok {
		t.Fatal("seeded inheritance lost")
	}
	if NewScopes().Inherited() == nil {
		t.Fatal("empty inherited store")
	}
}

func TestSetTopSuite(t *testing.T) {
	s := NewScopes()
	s.SetTopSuite("x", 1)
	if v, _ := s.Global.Get("x"); v != 1 {
		t.Errorf("without suites: %v", v)
	}
	s.StartSuite()
	s.StartSuite()
	s.SetTopSuite("y", 2)
	if _, ok := s.Suite().Get("y"); ok {
		t.Errorf("child suite should not see top-level only variable")
	}
	s.EndSuite()
	if v, _ := s.Suite().Get("y"); v != 2 {
		t.Errorf("top suite: %v", v)
	}
}
