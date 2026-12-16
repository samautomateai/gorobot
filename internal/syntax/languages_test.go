package syntax

import (
	"strings"
	"testing"
)

func TestFindLanguage(t *testing.T) {
	for _, name := range []string{"fi", "FI", "Finnish", "finnish", "pt-BR", "ptbr", "Brazilian Portuguese", "zh-cn"} {
		if _, ok := FindLanguage(name); !ok {
			t.Errorf("%s not found", name)
		}
	}
	if _, ok := FindLanguage("Klingon"); ok {
		t.Fatal("unexpected language")
	}
	if len(BuiltinLanguages()) < 20 {
		t.Fatal("languages not loaded")
	}
}

func TestLanguagesTranslate(t *testing.T) {
	l, err := NewLanguages("fi", "Finnish")
	if err != nil {
		t.Fatal(err)
	}
	if got := l.Codes(); strings.Join(got, ",") != "en,fi" {
		t.Fatalf("codes %v", got)
	}
	if h := l.Header("***   asetukset ***"); h != "Settings" {
		t.Fatalf("header %q", h)
	}
	if h := l.Header("*** Unknown ***"); h != "" {
		t.Fatalf("header %q", h)
	}
	if s := l.Setting("testin  tunnisteet"); s != "Test Tags" {
		t.Fatalf("setting %q", s)
	}
	if s := l.Setting("Testin Tagit"); s != "Test Tags" {
		t.Fatalf("deprecated setting %q", s)
	}
	if s := l.Setting("Whatever"); s != "Whatever" {
		t.Fatalf("setting %q", s)
	}
	prefixes := l.BDDPrefixes()
	if prefixes[0] != "Oletetaan" && len(prefixes[0]) < len(prefixes[len(prefixes)-1]) {
		t.Fatalf("prefix order %v", prefixes)
	}
	if !l.IsTrue("kyllä") || !l.IsTrue("TRUE") || l.IsTrue("ei") {
		t.Fatal("true strings")
	}
	if !l.IsFalse("ei") || !l.IsFalse("none") || l.IsFalse("kyllä") {
		t.Fatal("false strings")
	}
	if _, err := NewLanguages("nope"); err == nil {
		t.Fatal("expected error")
	}
	if err := l.Reset("nope"); err == nil {
		t.Fatal("expected error")
	}
	if err := l.Reset("de"); err != nil || l.Header("*** Einstellungen ***") != "Settings" || l.Header("*** Asetukset ***") != "" {
		t.Fatalf("reset failed: %v", err)
	}
}

func TestPyTitle(t *testing.T) {
	for in, want := range map[string]string{"hello world": "Hello World", "it's": "It'S", "ÄÄNI ok": "Ääni Ok", "x1y": "X1Y", "测试": "测试"} {
		if got := PyTitle(in); got != want {
			t.Errorf("PyTitle(%q) = %q, want %q", in, got, want)
		}
	}
}

func TestParseLanguageConfiguration(t *testing.T) {
	defer func() { _ = Active.Reset() }()
	doc, err := Parse("Language: Finnish\nlanguage:  Bad\nnot config\n\n*** Testit ***\nT\n    [Tunnisteet]    x\n    Log    y\n")
	if err != nil {
		t.Fatal(err)
	}
	if len(doc.Sections) != 1 || doc.Sections[0].Kind != "tests" {
		t.Fatalf("sections %+v", doc.Sections)
	}
	if len(doc.Errors) != 1 || doc.Errors[0].Line != 2 || !strings.Contains(doc.Errors[0].Message, "'Bad'") {
		t.Fatalf("errors %+v", doc.Errors)
	}
	m, err := BuildModel(doc)
	if err != nil {
		t.Fatal(err)
	}
	in := m.Tests[0].Body[0]
	if in.Name != "[Tags]" || in.Orig != "Tunnisteet" {
		t.Fatalf("setting %+v", in)
	}
	for kind, header := range map[string]string{"settings": "Asetukset", "variables": "Muuttujat", "keywords": "Avainsanat", "comments": "Kommentit", "tasks": "Tehtävät"} {
		doc, err := Parse("*** " + header + " ***\n")
		if err != nil || doc.Sections[0].Kind != kind {
			t.Fatalf("%s: %v %+v", header, err, doc.Sections)
		}
	}
}

func TestBooleanStrings(t *testing.T) {
	l, err := NewLanguages("fi")
	if err != nil {
		t.Fatal(err)
	}
	trues, falses := l.BooleanStrings()
	has := func(list []string, s string) bool {
		for _, x := range list {
			if x == s {
				return true
			}
		}
		return false
	}
	if !has(trues, "Tosi") || !has(trues, "True") || !has(falses, "Epätosi") || !has(falses, "") {
		t.Fatalf("unexpected booleans %v %v", trues, falses)
	}
}
