package pybridge

import (
	"encoding/json"
	"strings"
	"testing"

	"github.com/samautomateai/gorobot/internal/pyexpr"
)

func TestPrintableName(t *testing.T) {
	cases := map[string]string{
		"my_keyword":      "My Keyword",
		"myKeyword":       "My Keyword",
		"lowercase":       "Lowercase",
		"HTTPServer":      "HTTP Server",
		"keyword2Go":      "Keyword 2 Go",
		"already Spaced":  "Already Spaced",
		"":                "",
		"äöKeyword":       "Äö Keyword",
		"Run Keyword 123": "Run Keyword 123",
	}
	for in, want := range cases {
		if got := PrintableName(in, true); got != want {
			t.Errorf("PrintableName(%q) = %q, want %q", in, got, want)
		}
	}
	if got := PrintableName("my_kw", false); got != "My_kw" {
		t.Errorf("non-code style: %q", got)
	}
}

func tuple(items ...any) *pyexpr.List { return &pyexpr.List{Items: items, Tuple: true} }

func TestValidateDynamicSpec(t *testing.T) {
	cases := []struct {
		args []any
		err  string
	}{
		{[]any{"a", "b=1", "*c", "d", "**e"}, ""},
		{[]any{"**e", "a"}, "Only last argument can be kwargs."},
		{[]any{"/", "/"}, "Too many positional-only separators."},
		{[]any{"*", "/"}, "Positional-only separator must be before named-only arguments."},
		{[]any{"*a", "*b"}, "Cannot have multiple varargs."},
		{[]any{"a=1", "b"}, "Non-default argument after default arguments."},
		{[]any{tuple("a", int64(1)), tuple("b")}, "Non-default argument after default arguments."},
		{[]any{tuple("*a", int64(1))}, "Invalid argument"},
		{[]any{tuple(int64(1))}, "Invalid argument"},
		{[]any{tuple("a", "b", "c")}, "Invalid argument"},
		{[]any{int64(1)}, "Invalid argument"},
	}
	for _, c := range cases {
		err := validateDynamicSpec(c.args)
		if c.err == "" && err != nil || c.err != "" && (err == nil || !strings.Contains(err.Error(), c.err)) {
			t.Errorf("%v: got %v, want %q", c.args, err, c.err)
		}
	}
	spec := dynamicSpec([]any{"p", "/", "a", tuple("b", int64(2)), "*rest", "n", "m=x", "**kw"})
	if spec.PositionalOnly != 1 || len(spec.Positional) != 3 || spec.VarArgs != "rest" || spec.KwArgs != "kw" ||
		len(spec.NamedOnly) != 2 || len(spec.Defaults) != 2 {
		t.Fatalf("spec = %+v", spec)
	}
	if s := dynamicSpec([]any{"*", "a"}); s.VarArgs != "" || len(s.NamedOnly) != 1 {
		t.Fatalf("bare star = %+v", s)
	}
}

func TestDynamicConversions(t *testing.T) {
	c := &dynamicCall{Method: "get_keyword_names"}
	if v, err := c.toString([]byte("x"), false, false); err != nil || v != "x" {
		t.Fatal(v, err)
	}
	if _, err := c.toString([]byte{0xff}, false, false); err == nil {
		t.Fatal("invalid utf-8 accepted")
	}
	if v, err := c.toString(nil, false, true); err != nil || v != nil {
		t.Fatal(v, err)
	}
	if _, err := c.toString(int64(1), true, false); err == nil || !strings.Contains(err.Error(), "non-empty tuple, got integer") {
		t.Fatal(err)
	}
	if _, err := c.toListOfStrings("x", false); err == nil || !strings.Contains(err.Error(), "got string") {
		t.Fatal(err)
	}
	if _, err := c.toListOfStrings(&pyexpr.List{Items: []any{tuple()}}, true); err == nil {
		t.Fatal("empty tuple accepted")
	}
	if l, err := c.toListOfStrings(nil, false); err != nil || l != nil {
		t.Fatal(l, err)
	}
	for v, want := range map[any]string{nil: "None", true: "boolean", "s": "string", int64(1): "integer", 1.5: "float"} {
		if got := rfTypeName(v); got != want {
			t.Errorf("rfTypeName(%v) = %q", v, got)
		}
	}
	if _, err := (&dynamicCall{TypeError: "boom"}).result(); err == nil || err.Error() != "boom" {
		t.Fatal(err)
	}
}

func TestBuildDynamicKeywords(t *testing.T) {
	call := func(method string, value any) map[string]any {
		if l, ok := value.(*pyexpr.List); ok {
			value = l.Items
		}
		return map[string]any{"method": method, "value": value}
	}
	fail := func(method, msg string) map[string]any {
		return map[string]any{"method": method, "error": map[string]any{"name": "Exception", "text": msg}}
	}
	lib := map[string]any{
		"library": "Dyn", "run_keyword": "run_keyword", "named_support": false,
		"names": call("get_keyword_names", &pyexpr.List{Items: []any{"first_kw", "second", "first_kw", "bad", "named", "kw", "tags", "doc", "types"}}),
		"keywords": []any{
			map[string]any{"name": "first_kw", "get_keyword_arguments": call("get_keyword_arguments", &pyexpr.List{Items: []any{"a", "b=1"}}),
				"get_keyword_tags":          call("get_keyword_tags", &pyexpr.List{Items: []any{"t1"}}),
				"get_keyword_documentation": call("get_keyword_documentation", "Doc."),
				"get_keyword_types":         call("get_keyword_types", nil)},
			map[string]any{"name": "bad", "get_keyword_arguments": fail("get_keyword_arguments", "Oops")},
			map[string]any{"name": "named", "get_keyword_arguments": call("get_keyword_arguments", &pyexpr.List{Items: []any{"*", "x"}})},
			map[string]any{"name": "kw", "get_keyword_arguments": call("get_keyword_arguments", &pyexpr.List{Items: []any{"**x"}})},
			map[string]any{"name": "tags", "get_keyword_tags": call("get_keyword_tags", "nope")},
			map[string]any{"name": "doc", "get_keyword_documentation": call("get_keyword_documentation", int64(1))},
			map[string]any{"name": "types", "get_keyword_types": fail("get_keyword_types", "Types fail")},
		},
	}
	raw, _ := json.Marshal(lib)
	kws, err := buildDynamicKeywords(raw)
	if err != nil {
		t.Fatal(err)
	}
	got := map[string]Keyword{}
	for _, k := range kws {
		got[k.Name] = k
	}
	if len(kws) != 8 {
		t.Fatalf("keywords = %d", len(kws))
	}
	first := got["First Kw"]
	if first.Error != "" || first.Doc != "Doc." || len(first.Tags) != 1 || len(first.Spec.Positional) != 2 {
		t.Fatalf("first = %+v", first)
	}
	expect := map[string]string{
		"Bad":   "Calling dynamic method 'get_keyword_arguments' failed: Oops",
		"Named": "Too few 'run_keyword' method parameters to support named-only arguments.",
		"Kw":    "Too few 'run_keyword' method parameters to support free named arguments.",
		"Tags":  "Return value must be a list of strings, got string.",
		"Doc":   "Return value must be a string, got integer.",
		"Types": "Types fail",
	}
	for name, msg := range expect {
		if !strings.Contains(got[name].Error, msg) {
			t.Errorf("%s error = %q, want %q", name, got[name].Error, msg)
		}
	}
	lib["names"] = call("get_keyword_names", "notalist")
	raw, _ = json.Marshal(lib)
	if _, err := buildDynamicKeywords(raw); err == nil || !strings.Contains(err.Error(), "Getting keyword names from library 'Dyn' failed") {
		t.Fatal(err)
	}
	lib["names"] = call("get_keyword_names", &pyexpr.List{Items: []any{"x"}})
	lib["hybrid"] = true
	raw, _ = json.Marshal(lib)
	if kws, err := buildDynamicKeywords(raw); err != nil || kws != nil {
		t.Fatal(kws, err)
	}
	if _, err := buildDynamicKeywords(json.RawMessage("{")); err == nil {
		t.Fatal("bad json accepted")
	}
}

func TestStaticTags(t *testing.T) {
	p := &Provider{}
	k := Keyword{RobotTags: []any{"a", json.Number("1")}}
	p.staticTags(&k)
	if len(k.Tags) != 2 || k.Tags[1] != "1" || k.Error != "" {
		t.Fatalf("%+v", k)
	}
	k = Keyword{RobotTags: "tag"}
	p.staticTags(&k)
	if k.Error != "Expected tags to be list-like, got string." {
		t.Fatalf("%+v", k)
	}
	k = Keyword{RobotTags: map[string]any{"__dict__": []any{[]any{"x", json.Number("1")}}}}
	p.staticTags(&k)
	if len(k.Tags) != 1 || k.Tags[0] != "x" {
		t.Fatalf("dict tags %+v", k)
	}
	k = Keyword{Error: "first"}
	p.staticTags(&k)
	if k.Error != "first" || k.Tags != nil {
		t.Fatalf("%+v", k)
	}
}

func TestExceptionMessage(t *testing.T) {
	cases := []struct {
		name, text string
		suppress   bool
		want       string
	}{
		{"ValueError", "", false, "ValueError"},
		{"ValueError", "bad", false, "ValueError: bad"},
		{"AssertionError", "bad", false, "bad"},
		{"Custom", "bad", true, "bad"},
		{"ValueError", "*HTML* Invalid <b>value</b>", false, "*HTML* ValueError: Invalid <b>value</b>"},
		{"RuntimeError", "*HTML* x", false, "*HTML* x"},
	}
	for _, c := range cases {
		if got := exceptionMessage(c.name, c.text, c.suppress); got != c.want {
			t.Errorf("%v: %q", c, got)
		}
	}
	var f Failure
	if err := json.Unmarshal([]byte(`{"name": "KeyError", "text": "'x'", "fatal": true}`), &f); err != nil || f.Message != "KeyError: 'x'" || !f.Fatal {
		t.Fatalf("%+v %v", f, err)
	}
	if err := json.Unmarshal([]byte(`{"message": 1}`), &f); err == nil {
		t.Fatal("invalid failure accepted")
	}
}
