package variables

import (
	"strings"
	"testing"

	"github.com/samautomateai/gorobot/internal/pyexpr"
)

func TestReplaceStringIgnoreErrors(t *testing.T) {
	r := newResolver()
	if got := r.ReplaceStringIgnoreErrors(`a ${missing} \${x} ${list}[0] ${unclosed`); got != "a ${missing} ${x} a ${unclosed" {
		t.Fatalf("got %q", got)
	}
}

func TestKeywordAndSuiteLocalScopes(t *testing.T) {
	s := NewScopes()
	s.StartSuite()
	if err := s.SetTest("outside", "suite level"); err != nil {
		t.Fatal(err)
	}
	if v, ok := s.Get("outside"); !ok || v != "suite level" {
		t.Fatalf("suite level test variable %v %v", v, ok)
	}
	s.StartTest()
	if _, ok := s.Get("outside"); ok {
		t.Fatal("suite level test variable visible in test")
	}
	if _, ok := s.Visible()["outside"]; ok {
		t.Fatal("suite level test variable listed in test")
	}
	s.EndTest()
	s.SetSuite("outside", "real")
	s.StartTest()
	if v, _ := s.Get("outside"); v != "real" {
		t.Fatalf("suite variable %v", v)
	}
	s.StartKeyword()
	s.SetKeyword("kw", 1)
	s.StartKeyword()
	if v, ok := s.Get("kw"); !ok || v != 1 {
		t.Fatal("keyword variable not inherited")
	}
	s.EndKeyword()
	s.EndKeyword()
	if _, ok := s.Get("kw"); ok {
		t.Fatal("keyword variable leaked")
	}
	s.EndTest()
	s.EndSuite()
	if err := NewScopes().SetTest("x", 1); err == nil {
		t.Fatal("expected error outside suites")
	}
}

func TestFinderHelpers(t *testing.T) {
	for in, want := range map[string][2]string{
		"obj.attr":  {"obj", ".attr"},
		"a b * 2":   {"a b ", "* 2"},
		"x[0]":      {"x", "[0]"},
		"ä.upper()": {"ä", ".upper()"},
	} {
		if b, e, ok := splitExtended(in); !ok || b != want[0] || e != want[1] {
			t.Errorf("splitExtended(%q) = %q %q %v", in, b, e, ok)
		}
	}
	for _, in := range []string{"name", "x.", "a"} {
		if _, _, ok := splitExtended(in); ok {
			t.Errorf("splitExtended(%q) should not match", in)
		}
	}
	msg := notFoundPlain("$strng", map[string]any{"string": "x", "list": pyexpr.NewList()})
	if msg != "Variable '$strng' not found. Did you mean:\n    $string" {
		t.Fatalf("got %q", msg)
	}
	err := notFound("@{lst}", map[string]any{"list": pyexpr.NewList(), "lst2": "str"}, "")
	if err.Error() != "Variable '@{lst}' not found. Did you mean:\n    @{list}" {
		t.Fatalf("got %q", err)
	}
	if _, err := EvaluateExpression(" ", &pyexpr.Env{}, nil); err == nil || !strings.Contains(err.Error(), "Expression cannot be empty.") {
		t.Fatalf("got %v", err)
	}
	if _, err := EvaluateExpression("$x", &pyexpr.Env{}, nil); err == nil || err.Error() != "Evaluating expression '$x' failed: Variable '$x' not found." {
		t.Fatalf("got %v", err)
	}
	if _, err := EvaluateExpression("nope", &pyexpr.Env{}, nil); err == nil || !strings.Contains(err.Error(), "nor importable as module") {
		t.Fatalf("got %v", err)
	}
	if extendedError(&pyexpr.Error{Type: "SyntaxError", Message: "invalid syntax"}) != "SyntaxError: invalid syntax (<string>, line 1)" {
		t.Fatal("extendedError")
	}
}

func TestSearchStrict(t *testing.T) {
	for in, want := range map[string]string{
		"${a":       "Variable '${a' was not closed properly.",
		"x ${a}[0":  "Variable item '${a}[0' was not closed properly.",
		"${a${b}":   "Variable '${a${b}' was not closed properly.",
		"%{a}[x":    "",
		"\\${a":     "",
		"${a}[0][1": "Variable item '${a}[0][1' was not closed properly.",
	} {
		_, _, err := SearchStrict(in, 0)
		got := ""
		if err != nil {
			got = err.Error()
		}
		if got != want {
			t.Errorf("SearchStrict(%q) error %q, want %q", in, got, want)
		}
	}
}

func TestRecommendSpecialVariables(t *testing.T) {
	for in, want := range map[string]string{
		`${x} == 'x'`:          `Variables in the original expression "${x} == 'x'" were resolved before the expression was evaluated. Try using "$x == 'x'" syntax to avoid that. See Evaluating Expressions appendix in Robot Framework User Guide for more details.`,
		`'${x}' == 'x'`:        `Variables in the original expression "'${x}' == 'x'" were resolved before the expression was evaluated. Try using "$x == 'x'" syntax to avoid that. See Evaluating Expressions appendix in Robot Framework User Guide for more details.`,
		`${condition}`:         `Variables in the original expression '${condition}' were resolved before the expression was evaluated. Try using '$condition' syntax to avoid that. See Evaluating Expressions appendix in Robot Framework User Guide for more details.`,
		`"""${a}""" + ${b}[0]`: `Variables in the original expression '"""${a}""" + ${b}[0]' were resolved before the expression was evaluated. Try using '$a + $b' syntax to avoid that. See Evaluating Expressions appendix in Robot Framework User Guide for more details.`,
		`no variables`:         ``,
	} {
		if got := recommendSpecialVariables(in); got != want {
			t.Errorf("%s:\n got %s\nwant %s", in, got, want)
		}
	}
}

func TestEvaluateExpressionFallback(t *testing.T) {
	env := &pyexpr.Env{
		Variable: func(name string) (any, bool) { return int64(1), name == "x" },
		Names:    map[string]any{"n": int64(2), "m": &pyexpr.Module{}},
		Fallback: func(src string, vars, names map[string]any) (any, bool, error) {
			if _, ok := names["m"]; ok {
				t.Fatal("modules must not be passed")
			}
			if src == "fails()" {
				return nil, true, errf("boom")
			}
			return len(vars) + len(names), true, nil
		},
	}
	v, err := EvaluateExpression("type('A', (), {})($x, $y)", env, nil)
	if err != nil || v != 2 {
		t.Fatalf("got %v %v", v, err)
	}
	if _, err := EvaluateExpression("fails()", env, nil); err == nil || !strings.Contains(err.Error(), "NameError") {
		t.Fatalf("got %v", err)
	}
}

func TestSearchIdentifiers(t *testing.T) {
	m, ok, err := SearchIdentifiers("@{a} &{b} %{c}", 0, "$%")
	if err != nil || !ok || m.Identifier != '%' || m.Base != "c" {
		t.Fatalf("%+v %v %v", m, ok, err)
	}
	if _, ok, _ := SearchIdentifiers("@{a}", 0, "$%"); ok {
		t.Fatal("unexpected match")
	}
	if _, _, err := SearchIdentifiers("${broken", 0, "$"); err == nil {
		t.Fatal("expected error")
	}
}
