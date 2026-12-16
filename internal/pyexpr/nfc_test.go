package pyexpr

import (
	"strings"
	"testing"
)

func TestNFC(t *testing.T) {
	cases := []struct{ in, want string }{
		{"abc", "abc"},
		{"A\u0308", "\u00c4"},
		{"e\u0323\u0302", "\u1ec7"},
		{"e\u0302\u0323", "\u1ec7"},
		{"\u1100\u1161\u11a8", "\uac01"},
		{"\uac00\u11a8", "\uac01"},
		{"\u00c5\u0308x", "\u00c5\u0308x"},
		{"\u212b", "\u00c5"},
		{"a\u0301\u0301", "\u00e1\u0301"},
		{"\U0001d15e", "\U0001d157\U0001d165"},
		{"stra\u00dfe", "stra\u00dfe"},
	}
	for _, c := range cases {
		if got := NFC(c.in); got != c.want {
			t.Errorf("NFC(%+q) = %+q, want %+q", c.in, got, c.want)
		}
	}
}

func TestCaseFold(t *testing.T) {
	cases := map[string]string{"Stra\u00dfe": "strasse", "\u03a3\u0391\u03a3": "\u03c3\u03b1\u03c3", "\u0130": "i\u0307", "ABC": "abc", "\ufb01": "fi"}
	for in, want := range cases {
		if got := CaseFold(in); got != want {
			t.Errorf("CaseFold(%q) = %q, want %q", in, got, want)
		}
	}
}

func TestASCII(t *testing.T) {
	cases := []struct {
		in   any
		want string
	}{
		{"\u00c4", `'\xc4'`},
		{"A\u0308", `'A\u0308'`},
		{"\U0001f600", `'\U0001f600'`},
		{"plain", `'plain'`},
	}
	for _, c := range cases {
		if got := ASCII(c.in); got != c.want {
			t.Errorf("ASCII(%+q) = %s, want %s", c.in, got, c.want)
		}
	}
}

func TestBytesContains(t *testing.T) {
	b := []byte("abc")
	if ok, _ := Contains(b, []byte("bc")); !ok {
		t.Error("bytes should contain bc")
	}
	if ok, _ := Contains(b, int64('a')); !ok {
		t.Error("bytes should contain 97")
	}
	if _, err := Contains(b, int64(300)); err == nil {
		t.Error("expected range error")
	}
	if _, err := Contains(b, "a"); err == nil {
		t.Error("expected type error")
	}
}

func TestVariableNotFoundError(t *testing.T) {
	_, err := Evaluate("$nope", &Env{})
	if e, ok := err.(*VariableNotFound); !ok || e.Name != "nope" || e.Error() != "Variable '$nope' not found." {
		t.Fatalf("got %#v", err)
	}
}

func TestConcatenateErrors(t *testing.T) {
	for src, want := range map[string]string{
		"'a' + 1":    `TypeError: can only concatenate str (not "int") to str`,
		"[1] + 1":    `TypeError: can only concatenate list (not "int") to list`,
		"(1,) + 1":   `TypeError: can only concatenate tuple (not "int") to tuple`,
		"[1] + (1,)": `TypeError: can only concatenate list (not "tuple") to list`,
		"1 + 'a'":    `TypeError: unsupported operand type(s) for +: 'int' and 'str'`,
	} {
		if _, err := Evaluate(src, &Env{}); err == nil || err.Error() != want {
			t.Errorf("%s: got %v, want %s", src, err, want)
		}
	}
}

func TestGeneratorIsConsumedOnce(t *testing.T) {
	g, err := Evaluate("(i for i in range(5))", &Env{})
	if err != nil {
		t.Fatal(err)
	}
	if TypeName(g) != "generator" || !strings.HasPrefix(Repr(g), "<generator object <genexpr> at ") {
		t.Fatalf("got %s %s", TypeName(g), Repr(g))
	}
	env := &Env{Names: map[string]any{"g": g}}
	if v, _ := Evaluate("sum(g)", env); v != int64(10) {
		t.Fatalf("first sum %v", v)
	}
	if v, _ := Evaluate("sum(g)", env); v != int64(0) {
		t.Fatalf("second sum %v", v)
	}
}
