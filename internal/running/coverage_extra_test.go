package running

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/samautomateai/gorobot/internal/pyexpr"
	"github.com/samautomateai/gorobot/internal/syntax"
)

// Messages below were checked against Robot Framework 7.5.1.
func TestTypedConversions(t *testing.T) {
	for _, c := range []struct {
		value any
		typ   string
		want  any
	}{
		{"42", "int", int64(42)},
		{"1.5", "float", 1.5},
		{"yes", "bool", true},
		{"[1, 2]", "list", pyexpr.NewList(int64(1), int64(2))},
		{"x", "str", "x"},
		{"BOOK", "Literal['book', 'bottle']", "book"},
		{"2", "Literal[1, 2]", int64(2)},
		{"True", "Literal[True]", true},
		{"none", "Literal[None]", nil},
		{"7", "int | str", "7"},
		{"abc", "int | str", "abc"},
	} {
		got, err := convertTyped(c.value, c.typ)
		if err != nil || !pyexpr.Equal(got, c.want) {
			t.Errorf("convertTyped(%v, %s) = %v, %v; want %v", c.value, c.typ, got, err, c.want)
		}
	}
	for _, typ := range []string{"Literal['a', 'b']", "int"} {
		if _, err := convertTyped("zzz", typ); err == nil {
			t.Errorf("%s accepted zzz", typ)
		}
	}
	if _, err := convertTyped("a_b", "Literal['a-b', 'ab']"); err == nil {
		t.Error("ambiguous literal accepted")
	}
	if got := typeDisplay("Literal['book', 'bottle']"); got != "'book' or 'bottle'" {
		t.Error(got)
	}
	if got := typeDisplay("Literal['x']"); got != "'x'" {
		t.Error(got)
	}
	if got := typeDisplay("int | float | str"); got != "integer, float or string" {
		t.Error(got)
	}
	if _, err := ParseType("Literal[oops"); err == nil {
		t.Error("bad literal parsed")
	}
	if _, err := ParseType("Literal[1 +]"); err == nil {
		t.Error("unparseable literal parsed")
	}
	if n, typ := splitTyped("x: int"); n != "x" || typ != "int" {
		t.Error(n, typ)
	}
	if n, typ := splitTyped("x: not valid!"); n != "x" || typ != "not valid!" {
		t.Error(n, typ)
	}
	if n, _ := splitTyped(": int"); n != ": int" {
		t.Error(n)
	}
}

func TestLibdocAndHelpers(t *testing.T) {
	dir := t.TempDir()
	res := filepath.Join(dir, "lib.resource")
	if err := os.WriteFile(res, []byte("*** Settings ***\nDocumentation    Resource doc.\n\n*** Keywords ***\nB Keyword\n    [Arguments]    ${a}    ${b}=x    @{rest}\n    [Documentation]    First line.\n    ...    Second line.\n    No Operation\nA Keyword\n    No Operation\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	r := NewRunner(Options{})
	doc, err := r.Libdoc(res, nil)
	if err != nil || len(doc.Keywords) != 2 || doc.Keywords[0].Name != "A Keyword" || doc.Type != "RESOURCE" {
		t.Fatalf("resource libdoc: %v %+v", err, doc)
	}
	if _, err := r.Libdoc(filepath.Join(dir, "missing.resource"), nil); err == nil {
		t.Error("missing resource documented")
	}
	bi, err := r.Libdoc("BuiltIn", nil)
	if err != nil || len(bi.Keywords) < 100 {
		t.Fatalf("BuiltIn libdoc: %v", err)
	}
	if _, err := r.Libdoc("NoSuchLibraryAnywhere", nil); err == nil {
		t.Error("missing library documented")
	}
	if got := quoteList([]string{"a", "b"}); !strings.Contains(got, "'a'") {
		t.Error(got)
	}
	s := &Suite{Suites: []*Suite{{}}}
	applySetTags(s, []string{"x"})
	if len(s.Suites[0].TestTags) != 1 {
		t.Error("set tags not applied to children")
	}
	if got := joinDoc([]string{"a", "", "b", "c"}, []int{1, 2, 3, 3}); !strings.Contains(got, "\n") {
		t.Errorf("joinDoc: %q", got)
	}
}

func TestRandomizeAndStdlibPreference(t *testing.T) {
	mk := func() *Suite {
		root := &Suite{Name: "R"}
		for _, n := range []string{"a", "b", "c", "d"} {
			child := &Suite{Name: n}
			for _, tn := range []string{"1", "2", "3"} {
				child.Tests = append(child.Tests, &Test{Name: n + tn})
			}
			root.Suites = append(root.Suites, child)
		}
		return root
	}
	for _, mode := range []string{"all:1", "suites:2", "tests:3", "none", ""} {
		r := NewRunner(Options{Randomize: mode})
		s := mk()
		r.randomize(s)
		if len(s.Suites) != 4 || len(s.Suites[0].Tests) != 3 {
			t.Errorf("%s changed counts", mode)
		}
	}
	std := &Library{Name: "BuiltIn", Standard: true}
	custom := &Library{Name: "Mine"}
	remote := &Library{Name: "Remote", Standard: true}
	h := func(l *Library) *handler { return &handler{library: l, lib: &LibKeyword{Name: "K"}} }
	if got := filterStdlib([]*handler{h(std), h(custom)}); len(got) != 1 || got[0].library != custom {
		t.Error("custom should win (std first)")
	}
	if got := filterStdlib([]*handler{h(custom), h(std)}); len(got) != 1 || got[0].library != custom {
		t.Error("custom should win (custom first)")
	}
	if got := filterStdlib([]*handler{h(remote), h(custom)}); len(got) != 2 {
		t.Error("Remote is not a standard library for this rule")
	}
	if got := filterStdlib([]*handler{h(std), h(custom), h(custom)}); len(got) != 3 {
		t.Error("only exactly two matches are filtered")
	}
}

func TestBDDWithLanguages(t *testing.T) {
	defer func() { _ = syntax.Active.Reset() }()
	if err := syntax.Active.Reset("fi"); err != nil {
		t.Fatal(err)
	}
	got := runSource(t, "*** Test Cases ***\nT\n    Oletetaan No Operation\nU\n    Given Nope\nV\n    oletetaan no operation\n", Options{}, nil)
	check(t, got, map[string]outcome{
		"T": {PASS, ""},
		"U": {FAIL, "No keyword with name 'Given Nope' found."},
		"V": {PASS, ""},
	})
	if _, ok := bddRest("Given", "Given"); ok {
		t.Error("prefix without keyword matched")
	}
}

func TestNormalizeHelpers(t *testing.T) {
	if got := string(normalizeBytes([]byte("  A\t B  "), true, true, true)); got != "a b" {
		t.Errorf("normalizeBytes = %q", got)
	}
	if got := string(normalizeBytes([]byte("  A "), false, "LEADING", false)); got != "A " {
		t.Errorf("normalizeBytes leading = %q", got)
	}
	if got := normalizeStr(" Straße  x ", true, "TRAILING", true); got != " strasse x" {
		t.Errorf("normalizeStr = %q", got)
	}
	d := pyexpr.NewDict()
	d.Set(" A", " B")
	if l, ok := normalizeContainer(d, true, true, false).(*pyexpr.List); !ok || len(l.Items) != 1 || l.Items[0] != "a" {
		t.Errorf("normalizeContainer = %#v", l)
	}
	if nd, ok := normalizeValue(d, true, true, false).(*pyexpr.Dict); !ok {
		t.Error("dict expected")
	} else if v, _ := nd.Get("a"); v != "b" {
		t.Errorf("normalized dict value %v", v)
	}
	if got := splitLinesKeep("a\r\nb\rc\nd"); len(got) != 4 || got[0] != "a\r\n" || got[3] != "d" {
		t.Errorf("splitLinesKeep = %q", got)
	}
	if _, err := ensureBytes([]byte("x"), int64(666)); err == nil {
		t.Error("expected bytes conversion error")
	}
	if n, err := countOf([]byte("aaa"), []byte("a")); err != nil || n != 3 {
		t.Errorf("countOf bytes = %d %v", n, err)
	}
	if n, _ := countOf([]byte("ab"), []byte{}); n != 3 {
		t.Errorf("countOf empty = %d", n)
	}
	if n, _ := countOf([]byte("ab"), int64('a')); n != 1 {
		t.Errorf("countOf int = %d", n)
	}
	if _, err := countOf([]byte("ab"), "a"); err == nil {
		t.Error("countOf str in bytes should fail")
	}
}
