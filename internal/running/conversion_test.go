package running

import (
	"testing"

	"github.com/samautomateai/gorobot/internal/pyexpr"
)

// Expected values were checked against Robot Framework 7.5.1.
func TestIntegerAndNumberConversion(t *testing.T) {
	for _, c := range []struct {
		in   any
		base any
		want int64
	}{
		{"1_000", nil, 1000}, {" - 0x FF ", nil, -255}, {"0b101", nil, 5}, {"+0o17", nil, 15},
		{"ff", int64(16), 255}, {"0xff", "16", 255}, {"-10", "", -10}, {true, nil, 1}, {2.9, nil, 2}, {int64(7), nil, 7},
	} {
		got, err := ToInteger(c.in, c.base)
		if err != nil || got != c.want {
			t.Errorf("ToInteger(%v, %v) = %v, %v", c.in, c.base, got, err)
		}
	}
	for _, c := range []struct {
		in   any
		base any
		msg  string
	}{
		{"A", nil, "ValueError: 'A' cannot be converted to an integer: invalid literal for int() with base 10: 'a'"},
		{"0xXXX", nil, "ValueError: '0xXXX' cannot be converted to an integer: invalid literal for int() with base 16: 'xxx'"},
		{"1", "bad", "ValueError: Argument 'base' got value 'bad' that cannot be converted to integer or None."},
		{int64(1), int64(16), "ValueError: '1' cannot be converted to an integer: integer objects do not support base."},
		{pyexpr.NewList(), nil, "ValueError: '[]' cannot be converted to an integer: int() argument must be a string, a bytes-like object or a real number, not 'list'"},
	} {
		if _, err := ToInteger(c.in, c.base); err == nil || err.Error() != c.msg {
			t.Errorf("ToInteger(%v, %v) error %v, want %q", c.in, c.base, err, c.msg)
		}
	}
	if f, err := ToNumber(" 1_000.5 ", nil); err != nil || f != 1000.5 {
		t.Error(f, err)
	}
	if f, err := ToNumber("0x10", nil); err != nil || f != 16 {
		t.Error(f, err)
	}
	if _, err := ToNumber("bad", nil); err == nil {
		t.Error("bad number accepted")
	}
	if _, err := ToNumber(pyexpr.NewList(), nil); err == nil {
		t.Error("list accepted")
	}
}

func TestConvertToBytes(t *testing.T) {
	for _, c := range []struct {
		in   any
		typ  string
		want string
	}{
		{"hyvä", "text", "hyv\xe4"}, {[]byte("x"), "text", "x"}, {pyexpr.NewList("a", int64(98)), "text", "ab"},
		{"0 255", "int", "\x00\xff"}, {int64(7), "int", "\x07"}, {pyexpr.NewList("1", int64(2)), "int", "\x01\x02"},
		{"ff 00", "hex", "\xff\x00"}, {pyexpr.NewList("0a"), "hex", "\n"}, {"00000001", "bin", "\x01"},
	} {
		got, err := convertToBytes(c.in, c.typ)
		if err != nil || string(got) != c.want {
			t.Errorf("convertToBytes(%v, %s) = %q, %v", c.in, c.typ, got, err)
		}
	}
	for _, c := range []struct {
		in  any
		typ string
	}{
		{"€", "text"}, {pyexpr.NewList("ab"), "text"}, {int64(1), "text"}, {"256", "int"}, {"x", "int"},
		{"f", "hex"}, {"zz", "hex"}, {"1", "bin"}, {"x", "nope"}, {pyexpr.NewList(int64(300)), "text"}, {int64(1), "hex"},
	} {
		if _, err := convertToBytes(c.in, c.typ); err == nil {
			t.Errorf("convertToBytes(%v, %s) accepted", c.in, c.typ)
		}
	}
}

func TestAssignmentFeatures(t *testing.T) {
	got := runSource(t, `*** Test Cases ***
Extended
    &{d}=    Create Dictionary    a=1
    ${d.b}=    Set Variable    2
    @{d.l: int}=    Create List    1    2
    &{d.m: int=float}=    Create Dictionary    1=2.5
    Should Be Equal    ${d.m}[${1}]    ${2.5}
    Should Be Equal    ${d.l}    ${{[1, 2]}}
Extended List Fails
    &{d}=    Create Dictionary
    @{d.x}=    Set Variable    ${1}
Extended Dict Fails
    &{d}=    Create Dictionary
    &{d.x}=    Set Variable    ${1}
Extended On List Fails
    @{l}=    Create List
    ${l.x}=    Set Variable    1
Slices
    @{l}=    Create List    a    b    c
    ${l}[:1]=    Create List    X    Y
    ${l}[-1:]=    Create List
    Should Be Equal    ${l}    ${{['X', 'Y', 'b']}}
Bad Slice
    @{l}=    Create List    a
    ${l}[x:y]=    Create List
Bad Slice Value
    @{l}=    Create List    a
    ${l}[0:1]=    Set Variable    ${1}
Bytes Join
    ${b}=    Convert To Bytes    ab
    ${c}=    Set Variable    ${b}${b}
    Should Be Equal    ${c}    ${{b'abab'}}
    ${s}=    Set Variable    -${b}-
    Should Be Equal    ${s}    -ab-
Create Dictionary Separate
    &{d}=    Create Dictionary    k    v    a=b
    Should Be Equal    ${d}[k]    v
Create Dictionary Odd
    Create Dictionary    k
Typed Wrong
    @{x: int}=    Create List    a
Return Value List
    @{r}=    Return List
    Should Be Equal    ${r}    ${{[]}}

*** Keywords ***
Return List
    RETURN    @{EMPTY}
`, Options{}, nil)
	check(t, got, map[string]outcome{
		"Extended":                   {PASS, ""},
		"Extended List Fails":        {FAIL, "Setting '@{d.x}' failed: Expected list-like value, got integer."},
		"Extended Dict Fails":        {FAIL, "Setting '&{d.x}' failed: Expected dictionary-like value, got integer."},
		"Extended On List Fails":     {FAIL, "Setting '${l.x}' failed: AttributeError: 'list' object has no attribute 'x'"},
		"Slices":                     {PASS, ""},
		"Bad Slice":                  {FAIL, "Setting value to list variable '${l}' at index [x:y] failed: TypeError: list indices must be integers or slices, not str"},
		"Bad Slice Value":            {FAIL, "Setting value to list variable '${l}' at index [0:1] failed: TypeError: must assign iterable to extended slice"},
		"Bytes Join":                 {PASS, ""},
		"Create Dictionary Separate": {PASS, ""},
		"Create Dictionary Odd":      {FAIL, "Expected even number of keys and values, got 1."},
		"Return Value List":          {PASS, ""},
	})
	if got["Typed Wrong"].Status != FAIL {
		t.Error("typed list conversion accepted invalid value")
	}
}
