package stdlibs

import (
	"bytes"
	"os"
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
	if err := writeTestFile(p, src); err != nil {
		t.Fatal(err)
	}
	got := run(t, p)
	for name, tr := range got {
		if tr.Status != running.PASS {
			t.Errorf("%s: %s", name, strings.ReplaceAll(tr.Message, "\n", " | "))
		}
	}
}

func TestOperatingSystem(t *testing.T) {
	_, file, _, _ := runtime.Caller(0)
	got := run(t, filepath.Join(filepath.Dir(file), "..", "..", "compatibility", "execution", "operatingsystem.robot"))
	for _, name := range []string{"Files", "Directories", "Paths", "Environment", "Run Commands"} {
		if got[name].Status != running.PASS {
			t.Errorf("%s: %s", name, got[name].Message)
		}
	}
	dir := t.TempDir()
	src := `*** Settings ***
Library    OperatingSystem

*** Test Cases ***
Errors And Extras
    Run Keyword And Expect Error    *not empty*    File Should Be Empty    ${CURDIR}${/}s.robot
    Run Keyword And Expect Error    *is empty*    File Should Not Be Empty    ${CURDIR}${/}e.txt
    Run Keyword And Expect Error    *does not exist*    File Should Be Empty    ${CURDIR}${/}none
    Run Keyword And Expect Error    *does not exist*    File Should Not Be Empty    ${CURDIR}${/}none
    Run Keyword And Expect Error    *is not empty*    Directory Should Be Empty    ${CURDIR}
    Run Keyword And Expect Error    *is empty*    Directory Should Not Be Empty    ${CURDIR}${/}emptydir
    Run Keyword And Expect Error    *does not exist*    List Directory    ${CURDIR}${/}none
    Run Keyword And Expect Error    *exists*    Should Not Exist    ${CURDIR}
    Run Keyword And Expect Error    *does not exist*    Should Exist    ${CURDIR}${/}none
    Run Keyword And Expect Error    *exists*    File Should Not Exist    ${CURDIR}${/}s.robot
    Run Keyword And Expect Error    *exists*    Directory Should Not Exist    ${CURDIR}
    Run Keyword And Expect Error    *not a directory*    Create Directory    ${CURDIR}${/}s.robot
    Run Keyword And Expect Error    *not a file*    Remove File    ${CURDIR}${/}emptydir
    Run Keyword And Expect Error    *not a directory*    Remove Directory    ${CURDIR}${/}s.robot
    Run Keyword And Expect Error    *not empty*    Remove Directory    ${CURDIR}
    Run Keyword And Expect Error    *does not exist*    Empty Directory    ${CURDIR}${/}none
    Run Keyword And Expect Error    *does not exist*    Copy File    ${CURDIR}${/}none    x
    Run Keyword And Expect Error    *does not exist*    Copy Directory    ${CURDIR}${/}none    x
    Run Keyword And Expect Error    *does not exist*    Move Directory    ${CURDIR}${/}none    x
    Run Keyword And Expect Error    *does not exist*    Get File Size    ${CURDIR}${/}none
    Run Keyword And Expect Error    *does not exist*    Get Modified Time    ${CURDIR}${/}none
    Run Keyword And Expect Error    FileNotFoundError*    Get Binary File    ${CURDIR}${/}none
    Run Keyword And Expect Error    FileNotFoundError*    Grep File    ${CURDIR}${/}none    x
    Run Keyword And Expect Error    FileNotFoundError*    Log File    ${CURDIR}${/}none
    Run Keyword And Expect Error    *directory*    Touch    ${CURDIR}
    Run Keyword And Expect Error    *was not created*    Wait Until Created    ${CURDIR}${/}none    20ms
    Run Keyword And Expect Error    *was not removed*    Wait Until Removed    ${CURDIR}    20ms
    Run Keyword And Expect Error    *Invalid time*    Wait Until Created    x    bad
    Run Keyword And Expect Error    custom    Environment Variable Should Be Set    GOROBOT_NONE_X    msg=custom
    Wait Until Created    ${CURDIR}
    Wait Until Removed    ${CURDIR}${/}none
    Create Binary File    ${CURDIR}${/}bin.dat    abc
    ${b}=    Get Binary File    ${CURDIR}${/}bin.dat
    ${b2}=    Convert To Bytes    xyz
    Create Binary File    ${CURDIR}${/}bin2.dat    ${b2}
    ${t}=    Get Modified Time    ${CURDIR}${/}bin.dat
    ${e}=    Get Modified Time    ${CURDIR}${/}bin.dat    epoch
    Touch    ${CURDIR}${/}bin.dat
    ${g}=    Grep File    ${CURDIR}${/}s.robot    Err*Extras
    ${g}=    Grep File    ${CURDIR}${/}s.robot    ^Errors    regexp=True
    Log File    ${CURDIR}${/}bin.dat
    ${n}=    Count Items In Directory    ${CURDIR}
    ${n}=    Count Directories In Directory    ${CURDIR}
    ${l}=    List Directory    ${CURDIR}    absolute=True
    Copy File    ${CURDIR}${/}bin.dat    ${CURDIR}${/}newdir${/}
    Move Directory    ${CURDIR}${/}newdir    ${CURDIR}${/}emptydir
    Empty Directory    ${CURDIR}${/}emptydir
    Remove Files    ${CURDIR}${/}bin*.dat
    Remove File    ${CURDIR}${/}none
    Remove Directory    ${CURDIR}${/}none
    ${paths}=    Join Paths    base    a    /abs
    ${n}=    Normalize Path    ${EMPTY}
    ${n}=    Normalize Path    ~/x    case_normalize=True
    ${r}=    Split Path    /x
    ${s}=    Split Extension    .bashrc
    Append To Environment Variable    GOROBOT_APPEND    a    b    separator=:
    Append To Environment Variable    GOROBOT_APPEND    c
    ${all}=    Get Environment Variables
    Run Keyword And Expect Error    *is set*    Environment Variable Should Not Be Set    GOROBOT_APPEND
`
	os.MkdirAll(filepath.Join(dir, "emptydir"), 0o755)
	os.WriteFile(filepath.Join(dir, "e.txt"), nil, 0o600)
	p := filepath.Join(dir, "s.robot")
	if err := writeTestFile(p, src); err != nil {
		t.Fatal(err)
	}
	for name, tr := range run(t, p) {
		if tr.Status != running.PASS {
			t.Errorf("%s: %s", name, strings.ReplaceAll(tr.Message, "\n", " | "))
		}
	}
}

func TestDateTime(t *testing.T) {
	_, file, _, _ := runtime.Caller(0)
	got := run(t, filepath.Join(filepath.Dir(file), "..", "..", "compatibility", "execution", "datetime.robot"))
	for _, name := range []string{"Convert Date Formats", "Convert Time Formats", "Arithmetic", "Current Date"} {
		if got[name].Status != running.PASS {
			t.Errorf("%s: %s", name, got[name].Message)
		}
	}
	dir := t.TempDir()
	src := `*** Settings ***
Library    DateTime

*** Test Cases ***
Extras
    ${e}=    Convert Date    ${1402480062}    epoch
    ${e}=    Convert Date    ${1402480062.5}    epoch    exclude_millis=True
    ${d}=    Convert Date    ${1402480062}    datetime
    ${d}=    Convert Date    ${d}    date
    ${d}=    Convert Date    ${d}
    Run Keyword And Expect Error    *does not match format*    Convert Date    1402480062    datetime
    Run Keyword And Expect Error    ValueError: Argument 'result_format' got value 'bogus' that cannot be converted to 'number', 'verbose', 'compact', 'timer' or 'timedelta'.    Convert Time    1    bogus
    Run Keyword And Expect Error    ValueError: Argument 'time_zone' got value 'x' that cannot be converted to 'local' or 'UTC'.    Get Current Date    x
    ${d}=    Get Current Date    utc    result_format=epoch
    ${d}=    Get Current Date    UTC    result_format=%Y
    Run Keyword And Expect Error    ValueError: Cannot convert 'inf' to time string.    Convert Time    inf    verbose
    Run Keyword And Expect Error    ValueError: *    Convert Time    nan    timedelta
    ${t}=    Convert Time    1 day 2 hours 3 minutes 4 seconds 5 milliseconds 6 microseconds 7 nanoseconds 1 week
    ${t}=    Convert Time    -01:02:03.5    verbose
    ${d}=    Convert Date    2014-06-11 10:07:42    %j %w %f %%
    ${d}=    Convert Date    2014-06-11 10:07:42.5    %S    exclude_millis=True
    ${t}=    Convert Time    -90    compact
    ${t}=    Convert Time    -90    timer
    ${t}=    Convert Time    0    compact
    ${t}=    Convert Time    ${1.5}    timedelta
    ${t}=    Convert Time    ${2}
    ${t}=    Subtract Date From Date    2014-01-01    2014-01-02    timer    exclude_millis=True
    ${d}=    Get Current Date    increment=1 day
    Run Keyword And Expect Error    *does not match format*    Convert Date    x    date_format=%Y
    Run Keyword And Expect Error    *Unknown format*    Convert Date    2014-01-01    bogus
    Run Keyword And Expect Error    *Invalid time*    Get Current Date    increment=x
    Run Keyword And Expect Error    *Invalid time*    Add Time To Date    2014-01-01    x
    Run Keyword And Expect Error    *Invalid timestamp*    Add Time To Date    x    1
    Run Keyword And Expect Error    *Invalid timestamp*    Subtract Time From Date    x    1
    Run Keyword And Expect Error    *Invalid time*    Subtract Time From Date    2014-01-01    x
    Run Keyword And Expect Error    *Invalid timestamp*    Subtract Date From Date    x    2014-01-01
    Run Keyword And Expect Error    *Invalid timestamp*    Subtract Date From Date    2014-01-01    x
    Run Keyword And Expect Error    *Invalid time*    Add Time To Time    x    1
    Run Keyword And Expect Error    *Invalid time*    Add Time To Time    1    x
    Run Keyword And Expect Error    *Invalid time*    Subtract Time From Time    x    1
    Run Keyword And Expect Error    *Invalid time*    Subtract Time From Time    1    x
`
	p := filepath.Join(dir, "d.robot")
	if err := writeTestFile(p, src); err != nil {
		t.Fatal(err)
	}
	for name, tr := range run(t, p) {
		if tr.Status != running.PASS {
			t.Errorf("%s: %s", name, tr.Message)
		}
	}
}

func TestProcess(t *testing.T) {
	_, file, _, _ := runtime.Caller(0)
	got := run(t, filepath.Join(filepath.Dir(file), "..", "..", "compatibility", "execution", "process.robot"))
	for name, tr := range got {
		// cmd.exe keeps the space before a redirection, so stderr text differs on Windows.
		if runtime.GOOS == "windows" && name == "Run Process Stderr To Stdout" {
			continue
		}
		if name != "Missing Command" && tr.Status != running.PASS {
			t.Errorf("%s: %s", name, tr.Message)
		}
	}
	if runtime.GOOS == "windows" {
		return
	}
	dir := t.TempDir()
	src := `*** Settings ***
Library    Process

*** Test Cases ***
Extras
    Run Keyword And Expect Error    No active process.    Is Process Running
    ${pid}=    Start Process    sleep 5    shell=True    alias=sleeper
    ${running}=    Is Process Running    sleeper
    Should Be True    ${running}
    Process Should Be Running
    Run Keyword And Expect Error    custom    Process Should Be Stopped    error_message=custom
    Run Keyword And Expect Error    Getting results of unfinished processes is not supported.    Get Process Result
    ${id}=    Get Process Id
    ${r}=    Wait For Process    timeout=10ms
    Should Be Equal    ${r}    ${None}
    ${r}=    Wait For Process    timeout=10ms    on_timeout=terminate
    Run Keyword And Expect Error    custom2    Process Should Be Running    error_message=custom2
    ${rc}=    Get Process Result    rc=True
    ${rc}    ${out}=    Get Process Result    sleeper    rc=True    stdout=True
    ${all}=    Get Process Result
    Start Process    sleep 5    shell=True    alias=second
    Terminate Process    kill=True
    Start Process    sleep 5    shell=True
    Terminate Process
    Start Process    sleep 5    shell=True
    Terminate All Processes    kill=True
    Start Process    sleep 5    shell=True    alias=sig
    ${obj}=    Get Process Object    sig
    Send Signal To Process    SIGKILL    sig
    Wait For Process    sig
    ${obj}=    Get Process Object    sig
    Run Keyword And Expect Error    Unsupported signal*    Send Signal To Process    WHAT    sig
    Switch Process    sleeper
    Run Keyword And Expect Error    Non-existing index or alias 'nope'.    Switch Process    nope
    ${r}=    Run Process    echo $GR_TEST    shell=True    env:GR_TEST=v    cwd=${CURDIR}
    Should Be Equal    ${r.stdout}    v
    ${r}=    Run Process    sh    -c    echo $A    env=${{{'A': 'x', 'PATH': '/usr/bin:/bin'}}}
    Should Be Equal    ${r.stdout}    x
    ${r}=    Run Process    cat    stdin=fed    stdout=${CURDIR}${/}out.txt    stderr=${CURDIR}${/}err.txt
    Should Be Equal    ${r.stdout}    fed
    ${r}=    Run Process    sleep 5    shell=True    timeout=20ms    on_timeout=kill
    Run Keyword And Expect Error    *Invalid time*    Run Process    true    timeout=bad
    Run Keyword And Expect Error    *No closing quotation*    Split Command Line    "open
    ${j}=    Join Command Line    ${{['a', '']}}    x"y
`
	p := filepath.Join(dir, "p.robot")
	if err := writeTestFile(p, src); err != nil {
		t.Fatal(err)
	}
	for name, tr := range run(t, p) {
		if tr.Status != running.PASS {
			t.Errorf("%s: %s", name, tr.Message)
		}
	}
	if args, _ := splitCommandLine(`a\ b c`); len(args) != 2 {
		t.Fatalf("escape split: %v", args)
	}
}

func TestNewerKeywords(t *testing.T) {
	dir := t.TempDir()
	src := `*** Settings ***
Library    OperatingSystem
Library    Process
Library    XML

*** Test Cases ***
New Keywords
    Create File    ${CURDIR}${/}a.txt    a
    Create File    ${CURDIR}${/}b.txt    b
    Copy Files    ${CURDIR}${/}a.txt    ${CURDIR}${/}b.txt    ${CURDIR}${/}copies
    File Should Exist    ${CURDIR}${/}copies${/}b.txt
    Move Files    ${CURDIR}${/}copies${/}*.txt    ${CURDIR}${/}moved
    File Should Exist    ${CURDIR}${/}moved${/}a.txt
    Run Keyword And Expect Error    Must contain*    Copy Files    x
    Run Keyword And Expect Error    No matching*    Copy Files    ${CURDIR}${/}nope*    ${CURDIR}${/}d
    Set Modified Time    ${CURDIR}${/}a.txt    1600000000
    ${e}=    Get Modified Time    ${CURDIR}${/}a.txt    epoch
    Should Be Equal    ${e}    ${1600000000}
    Set Modified Time    ${CURDIR}${/}a.txt    NOW
    Set Modified Time    ${CURDIR}${/}a.txt    NOW - 1 day
    Set Modified Time    ${CURDIR}${/}a.txt    UTC
    Set Modified Time    ${CURDIR}${/}a.txt    2020-01-01 10:00:00
    Run Keyword And Expect Error    Invalid time format*    Set Modified Time    ${CURDIR}${/}a.txt    bad
    Run Keyword And Expect Error    Invalid time format*    Set Modified Time    ${CURDIR}${/}a.txt    NOW+
    Run Keyword And Expect Error    *does not exist*    Set Modified Time    ${CURDIR}${/}none    NOW
    ${env}=    Log Environment Variables
    ${c}=    Evaluate Xpath    <r><a/><a/></r>    count(a)
    Should Be Equal    ${c}    ${2.0}
    ${els}=    Evaluate Xpath    <r><a/><a/></r>    a
    Length Should Be    ${els}    2
    Run Keyword And Expect Error    *SyntaxError*    Evaluate Xpath    <r/>    count(/x)
    Run Keyword And Expect Error    *SyntaxError*    Evaluate Xpath    <r/>    /x
`
	p := filepath.Join(dir, "n.robot")
	writeTestFile(p, src)
	for name, tr := range run(t, p) {
		if tr.Status != running.PASS {
			t.Errorf("%s: %s", name, tr.Message)
		}
	}
	if _, err := parseSignal("SIGTERM"); err != nil {
		t.Fatal(err)
	}
	if _, err := parseSignal(int64(9)); err != nil {
		t.Fatal(err)
	}
	if _, err := parseSignal("15"); err != nil {
		t.Fatal(err)
	}
	if _, err := parseSignal("NOPE"); err == nil {
		t.Fatal("bad signal")
	}
}
