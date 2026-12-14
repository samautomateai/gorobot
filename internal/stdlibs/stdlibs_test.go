package stdlibs

import (
	"bytes"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"github.com/samautomateai/gorobot/internal/running"
)

func run(t *testing.T, path string) map[string]*running.TestResult {
	t.Helper()
	s, err := running.Build([]string{path}, running.BuildOptions{})
	if err != nil {
		t.Fatal(err)
	}
	var buf bytes.Buffer
	r := running.NewRunner(running.Options{Console: &buf})
	out := map[string]*running.TestResult{}
	for _, tr := range r.Run(s).AllTests() {
		out[tr.Name] = tr
	}
	return out
}

func TestStdlibFixture(t *testing.T) {
	_, file, _, _ := runtime.Caller(0)
	got := run(t, filepath.Join(filepath.Dir(file), "..", "..", "compatibility", "execution", "stdlibs.robot"))
	pass := []string{"List Keywords", "Dictionary Keywords", "Match Keywords", "String Keywords"}
	for _, name := range pass {
		if got[name].Status != running.PASS {
			t.Errorf("%s: %s %s", name, got[name].Status, got[name].Message)
		}
	}
	fails := map[string]string{
		"Get From List Out Of Range":      "IndexError: Given index 5 is out of the range 0-1.",
		"List Should Contain Value Fails": "[ a | b ] does not contain value 'x'.",
		"Lists Differ":                    "Lists are different:\nIndex 1: b != c",
		"Lists Differ In Length":          "Lengths are different: 1 != 2",
		"Get From Dictionary Missing":     "Dictionary does not contain key 'b'.",
		"Dictionary Item Mismatch":        "Value of dictionary key 'a' does not match: 1 != 2",
		"Should Contain Match Fails":      "[ apple ] does not contain match for pattern 'z*'.",
		"Should Be Lower Case Fails":      "'Abc' is not lower case.",
		"Should Be String Fails":          "1 is integer, not a string.",
	}
	for name, msg := range fails {
		if got[name].Status != running.FAIL || got[name].Message != msg {
			t.Errorf("%s: %s %q", name, got[name].Status, got[name].Message)
		}
	}
}

func TestStdlibErrors(t *testing.T) {
	dir := t.TempDir()
	src := `*** Settings ***
Library    Collections
Library    String

*** Test Cases ***
Wrong Types
    Run Keyword And Expect Error    *to be a list*    Append To List    abc    x
    Run Keyword And Expect Error    *to be a dictionary*    Get From Dictionary    abc    x
    Run Keyword And Expect Error    *to be a list or list-like*    Get From List    ${1}    0
    Run Keyword And Expect Error    Cannot convert index 'x' to an integer.    Get From List    ${{[1]}}    x
    Run Keyword And Expect Error    *even number*    Set To Dictionary    ${{{}}}    a
    Run Keyword And Expect Error    KeyError: 'x'    Pop From Dictionary    ${{{}}}    x
    Run Keyword And Expect Error    *    Convert To List    ${1}
    Run Keyword And Expect Error    *    Decode Bytes To String    abc    UTF-8
    Run Keyword And Expect Error    Invalid mode 'x'.    Strip String    a    mode=x
    Run Keyword And Expect Error    *    Get Line    a    5
    Run Keyword And Expect Error    *    Get Regexp Matches    a    (a)    9
    Run Keyword And Expect Error    *not upper case*    Should Be Upper Case    a
    Run Keyword And Expect Error    *is a string*    Should Not Be String    a
    Run Keyword And Expect Error    *not a byte string*    Should Be Byte String    a
    Run Keyword And Expect Error    *not title case*    Should Be Title Case    hello
    Run Keyword And Expect Error    *contains match*    Should Not Contain Match    ${{['ab']}}    a*
    Run Keyword And Expect Error    custom    Lists Should Be Equal    ${{[1]}}    ${{[2]}}    msg=custom    values=False
    Run Keyword And Expect Error    m: Lists are different:*    Lists Should Be Equal    ${{[1]}}    ${{[2]}}    msg=m    names=${{['first']}}
    Run Keyword And Expect Error    *not found from first list*    List Should Contain Sub List    ${{[1]}}    ${{[2]}}
    Run Keyword And Expect Error    *contains key*    Dictionary Should Not Contain Key    ${{{'a': 1}}}    a
    Run Keyword And Expect Error    *does not contain value*    Dictionary Should Contain Value    ${{{'a': 1}}}    2
    Run Keyword And Expect Error    *contains value*    Dictionary Should Not Contain Value    ${{{'a': 1}}}    ${1}
    Run Keyword And Expect Error    *does not contain key*    Dictionary Should Contain Item    ${{{'a': 1}}}    b    1
    Run Keyword And Expect Error    *missing from first*    Dictionary Should Contain Sub Dictionary    ${{{'a': 1}}}    ${{{'b': 1}}}
    Run Keyword And Expect Error    *    Sort List    ${{[1, 'a']}}
    Run Keyword And Expect Error    *    Get Matches    ${{['a']}}    regexp=(
    Run Keyword And Expect Error    *    Get Matches    ${1}    a

Misc Passing
    ${d}=    Copy Dictionary    ${{{'a': [1]}}}    deepcopy=True
    ${l}=    Copy List    ${{[[1]]}}    deepcopy=True
    ${items}=    Get Dictionary Items    ${{{'b': 1, 'a': 2}}}
    Should Be Equal    ${items}    ${{['a', 2, 'b', 1]}}
    ${v}=    Pop From Dictionary    ${{{}}}    x    default=d
    Dictionaries Should Be Equal    ${{{'a': 1, 'x': 2}}}    ${{{'A': 1}}}    ignore_keys=${{['x']}}    ignore_case=True
    Log List    ${{[]}}
    Log List    ${{[1]}}
    Log Dictionary    ${{{}}}
    Log Dictionary    ${{{'a': 1}}}
    ${c}=    Convert To Dictionary    ${{{'a': 1}}}
    ${b}=    Encode String To Bytes    abc    UTF-8
    ${s}=    Decode Bytes To String    ${b}    UTF-8
    Should Be Equal    ${s}    abc
    Should Be Byte String    ${b}
    Should Be Unicode String    abc
    Should Be Title Case    Hello World
    List Should Contain Value    ${{['A']}}    a    ignore_case=True
    ${m}=    Get Regexp Matches    k1=v1    (?P<key>\\w+)=(\\w+)    key    2
    ${l}=    Get Lines Matching Pattern    FOO    f*    case_insensitive=True
    ${l}=    Get Lines Containing String    FOO    foo    case_insensitive=True
    ${l}=    Get Lines Matching Regexp    xfoo    foo    partial_match=True
    ${r}=    Remove String Using Regexp    a1b2    \\d
    Should Be Equal    ${r}    ab
    ${s}=    Strip String    xax    mode=right    characters=x
    ${s}=    Strip String    xax    mode=none
    ${e}=    Generate Random String    0
    ${i}=    Insert Into List    ${{[1]}}    0    0
`
	p := filepath.Join(dir, "s.robot")
	if err := writeFile(p, src); err != nil {
		t.Fatal(err)
	}
	got := run(t, p)
	for name, tr := range got {
		if tr.Status != running.PASS {
			t.Errorf("%s: %s", name, strings.ReplaceAll(tr.Message, "\n", " | "))
		}
	}
}
