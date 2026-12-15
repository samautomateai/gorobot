package running

import (
	"strings"
	"testing"

	"github.com/samautomateai/gorobot/internal/pyexpr"
)

const builtinParitySuite = `*** Settings ***
Metadata          Initial    Value

*** Test Cases ***
Start End Normalized
    Run Keyword And Expect Error    'yötä' does not end with 'yötä x'
    ...    Should End With    ${SPACE}YÖTÄ    yötä x    ignore_case=True    strip_spaces=True
    Should Start With    ${{b'abc'}}    ab
    Run Keyword And Expect Error    'abc' does not start with 'x'    Should Start With    ${{b'abc'}}    ${{b'x'}}
    Should Not End With    abc    b

Variable Exists
    ${name} =    Set Variable    scalar
    ${scalar} =    Set Variable    x
    Variable Should Exist    $${name}
    Variable Should Exist    \${TRUE}
    Variable Should Not Exist    \${nonex.attr}
    Run Keyword And Expect Error    Variable '\${10}' exists.    Variable Should Not Exist    \${10}
    Run Keyword And Expect Error    Custom x    Variable Should Exist    \${nonex}    Custom ${scalar}
    Run Keyword And Expect Error    Invalid variable name 'invalid'.    Variable Should Exist    invalid
    Run Keyword And Expect Error    Variable '\${nonex}' does not exist.    Variable Should Exist    $nonex

Metadata
    Set Suite Metadata    My Name    a
    Set Suite Metadata    MYname    b    append=yes    separator=/
    Should Be Equal    ${SUITE METADATA['my_name']}    a/b
    Set Suite Metadata    Top    t    top=yes
    Set Test Metadata    Some Key    1
    Set Test Metadata    somekey    2    append=yes
    Should Be Equal    ${TEST METADATA['Some Key']}    1 2

Html Message
    Set Test Message    My <b>
    Set Test Message    *HTML* <i>x</i>    append=yes    separator=&

Teardown Message
    [Teardown]    Set Test Message    continued    append=yes
    Fail    My failure
`

func TestBuiltinParity(t *testing.T) {
	got := runSource(t, builtinParitySuite, Options{}, nil)
	want := map[string]struct{ status, msg string }{
		"Start End Normalized": {PASS, ""},
		"Variable Exists":      {PASS, ""},
		"Metadata":             {PASS, ""},
		"Html Message":         {PASS, "*HTML* My &lt;b&gt;&amp;<i>x</i>"},
		"Teardown Message":     {FAIL, "My failure continued"},
	}
	for name, w := range want {
		tr := got[name]
		if tr == nil {
			t.Errorf("%s missing", name)
			continue
		}
		if tr.Status != w.status || tr.Message != w.msg {
			t.Errorf("%s: got %s %q, want %s %q", name, tr.Status, tr.Message, w.status, w.msg)
		}
	}
}

func TestNewText(t *testing.T) {
	cases := []struct {
		old, new string
		html     bool
		want     string
	}{
		{"", "x", true, "x"},
		{"*HTML* <b>", "a&b", true, "*HTML* <b> a&amp;b"},
		{"a", "b", false, "a b"},
	}
	for _, c := range cases {
		if got := newText(c.old, c.new, true, c.html, " "); got != c.want {
			t.Errorf("newText(%q, %q) = %q, want %q", c.old, c.new, got, c.want)
		}
	}
}

func TestNormalizedDict(t *testing.T) {
	d := pyexpr.NewNormalizedDict()
	d.Set("B key", 1)
	d.Set("a", 2)
	d.Set("b_KEY", 3)
	if d.Len() != 2 {
		t.Fatalf("len %d", d.Len())
	}
	keys := d.Keys()
	if keys[0] != "a" || keys[1] != "B key" {
		t.Errorf("keys %v", keys)
	}
	if v, _ := d.Get("bkey"); v != 3 {
		t.Errorf("value %v", v)
	}
	c := d.Copy()
	if !c.Normalized || !strings.EqualFold(pyexpr.Str(c.Keys()[1]), "b key") {
		t.Errorf("copy %v", c.Keys())
	}
	d.Delete("A")
	if d.Len() != 1 {
		t.Errorf("delete failed")
	}
}

func TestLibraryByName(t *testing.T) {
	ns := &Namespace{libraries: []*Library{
		NewLibrary("Same Name", false, nil),
		NewLibrary("samename", false, nil),
		NewLibrary("Other", false, nil),
	}}
	if lib, err := ns.libraryByName("samename"); err != nil || lib.Name != "samename" {
		t.Errorf("exact match: %v %v", lib, err)
	}
	if _, err := ns.libraryByName("SAME NAME"); err == nil || err.Error() != "Multiple libraries matching 'SAME NAME' found." {
		t.Errorf("multiple: %v", err)
	}
	if lib, err := ns.libraryByName("o t h e r"); err != nil || lib.Name != "Other" {
		t.Errorf("normalized: %v %v", lib, err)
	}
	if _, err := ns.libraryByName(int64(1)); err == nil {
		t.Errorf("non-string name should fail")
	}
	inst := &nativeLibraryInstance{lib: ns.libraries[2]}
	if inst.TypeName() != "Other" || inst.String() != "<Other library>" {
		t.Errorf("instance %s %s", inst.TypeName(), inst.String())
	}
	if _, err := inst.Call(nil, nil); err == nil {
		t.Errorf("instance call should fail")
	}
}
