package running

import (
	"strings"
	"testing"

	"github.com/samautomateai/gorobot/internal/pyexpr"
)

// Expected messages were produced with Robot Framework 7.5.1's TypeInfo.
func TestParseTypeErrors(t *testing.T) {
	for src, want := range map[string]string{
		"list[int":        "Parsing type 'list[int' failed: Error at end: Closing ']' missing.",
		"int]":            "Parsing type 'int]' failed: Error at index 3: Extra content after 'int'.",
		"list[,int]":      "Parsing type 'list[,int]' failed: Error at index 5: Type missing before ','.",
		"Literal[]":       "Parsing type 'Literal[]' failed: Error at end: Literal cannot be empty.",
		"|":               "Parsing type '|' failed: Error at index 0: Type name missing.",
		"list[int, str]":  "'list[]' requires exactly 1 parameter, 'list[int, str]' has 2.",
		"dict[int]":       "'dict[]' requires exactly 2 parameters, 'dict[int]' has 1.",
		"int[str]":        "'int' does not accept parameters, 'int[str]' has 1.",
		"tuple[int, ...]": "",
		"tuple[...]":      "Homogenous tuple requires exactly 1 parameter, 'tuple[...]' has 0.",
		"Literal[1 +]":    "Parsing type 'Literal[1 +]' failed: Error at index 11: Invalid literal value '1 +'.",
	} {
		_, err := ParseType(src)
		got := ""
		if err != nil {
			got = err.Error()
		}
		if got != want {
			t.Errorf("ParseType(%q) error = %q, want %q", src, got, want)
		}
	}
	if _, err := TypeFromVariable('&', "aa=bb"); err == nil || err.Error() != "Unrecognized type 'aa'." {
		t.Errorf("dict type: %v", err)
	}
	info, _ := ParseType("int | list[str] | Literal['a', 1]")
	if info.String() != "int | list[str] | Literal['a', 1]" || info.TypeName() != "integer, list[str] or 'a' or 1" {
		t.Errorf("names: %s / %s", info, info.TypeName())
	}
}

func TestTypeConverters(t *testing.T) {
	name := "x"
	for _, c := range []struct {
		typ  string
		in   any
		want string // repr
	}{
		{"int", "1_000", "1000"}, {"int", "0x1F", "31"}, {"int", "1.0", "1"}, {"int", 2.0, "2"},
		{"float", "1 000.5", "1000.5"}, {"float", int64(2), "2.0"}, {"float", true, "1.0"},
		{"bool", "yes", "True"}, {"bool", "none", "None"}, {"bool", "maybe", "'maybe'"}, {"bool", int64(5), "5"},
		{"str", int64(1), "'1'"}, {"str", []byte("\xe4"), "'ä'"}, {"None", "", "None"},
		{"bytes", "ä", `b'\xe4'`}, {"bytes", int64(65), "b'A'"}, {"bytes", pyexpr.NewList(int64(1)), `b'\x01'`},
		{"list[int]", "['1', 2]", "[1, 2]"}, {"list", []byte("a"), "[97]"}, {"Sequence", "(1, 2)", "(1, 2)"},
		{"tuple[int, str]", "[1, 2]", "(1, '2')"}, {"tuple[int, ...]", pyexpr.NewList("1", "2"), "(1, 2)"},
		{"dict[str, int]", "{'a': '1'}", "{'a': 1}"}, {"Mapping", "{}", "{}"}, {"set[int]", "[1, '1']", "[1]"},
		{"int | None", "", "None"}, {"Literal['A', 2]", "a", "'A'"}, {"Literal[True]", "yes", "True"},
		{"unknown | int", "x", "'x'"}, {"Any", pyexpr.NewList(), "[]"}, {"timedelta", "1 minute", "datetime.timedelta(seconds=60)"}, {"timedelta", int64(2), "datetime.timedelta(seconds=2)"}, {"datetime", "2014-06-11 10:07:42.5", "datetime.datetime(2014, 6, 11, 10, 7, 42, 500000)"}, {"date", "2014-06-11", "datetime.date(2014, 6, 11)"},
	} {
		info, err := ParseType(c.typ)
		if err != nil {
			t.Fatalf("%s: %v", c.typ, err)
		}
		got, err := info.Convert(c.in, &name, "Argument")
		if err != nil || pyexpr.Repr(got) != c.want {
			t.Errorf("%s(%s) = %s, %v; want %s", c.typ, pyexpr.Repr(c.in), pyexpr.Repr(got), err, c.want)
		}
	}
	for _, c := range []struct {
		typ string
		in  any
		msg string
	}{
		{"int", "1.5", "Argument 'x' got value '1.5' that cannot be converted to integer: Conversion would lose precision."},
		{"int", pyexpr.NewList(), "Argument 'x' got value '[]' (list) that cannot be converted to integer."},
		{"list[int]", "kala", "Argument 'x' got value 'kala' that cannot be converted to list[int]: Invalid expression."},
		{"list", "1", "Argument 'x' got value '1' that cannot be converted to list: Value is integer, not list."},
		{"list[int]", "['a']", "Argument 'x' got value '['a']' that cannot be converted to list[int]: Item '0' got value 'a' that cannot be converted to integer."},
		{"tuple[int]", "[1, 2]", "Argument 'x' got value '[1, 2]' that cannot be converted to tuple[int]: Expected 1 item, got 2."},
		{"dict[int, int]", "{'a': 1}", "Argument 'x' got value '{'a': 1}' that cannot be converted to dict[int, int]: Key 'a' cannot be converted to integer."},
		{"bytes", "€", "Argument 'x' got value '€' that cannot be converted to bytes: Character '€' cannot be mapped to a byte."},
		{"bytes", pyexpr.NewList(int64(300)), "Argument 'x' got value '[300]' (list) that cannot be converted to bytes: 300 is not in range 0-255."},
		{"None", "x", "Argument 'x' got value 'x' that cannot be converted to None."},
		{"Literal[1, 2]", "3", "Argument 'x' got value '3' that cannot be converted to 1 or 2."},
		{"Literal['a-b', 'ab']", "a_b", "Argument 'x' got value 'a_b' that cannot be converted to 'a-b' or 'ab': No unique match found."},
		{"int | float", "x", "Argument 'x' got value 'x' that cannot be converted to integer or float."},
		{"float", "x", "Argument 'x' got value 'x' that cannot be converted to float."},
	} {
		info, _ := ParseType(c.typ)
		if _, err := info.Convert(c.in, &name, "Argument"); err == nil || err.Error() != c.msg {
			t.Errorf("%s(%v): %v\n want %s", c.typ, c.in, err, c.msg)
		}
	}
	info, _ := ParseType("int")
	if _, err := info.Convert("x", nil, "return value"); err == nil || !strings.HasPrefix(err.Error(), "Return value 'x' cannot") {
		t.Error(err)
	}
}
