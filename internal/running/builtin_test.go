package running

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

type outcome struct {
	status  string
	message string // substring; empty means not checked
}

func runSource(t *testing.T, src string, opts Options, extra map[string]string) map[string]*TestResult {
	t.Helper()
	dir := t.TempDir()
	for name, content := range extra {
		p := filepath.Join(dir, name)
		os.MkdirAll(filepath.Dir(p), 0o755)
		if err := os.WriteFile(p, []byte(content), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	p := filepath.Join(dir, "suite.robot")
	if err := os.WriteFile(p, []byte(src), 0o600); err != nil {
		t.Fatal(err)
	}
	s, err := Build([]string{p}, BuildOptions{})
	if err != nil {
		t.Fatal(err)
	}
	var buf bytes.Buffer
	opts.Console = &buf
	opts.PythonPath = append(opts.PythonPath, dir) // module libraries next to the suite
	r := NewRunner(opts)
	res := r.Run(s)
	out := map[string]*TestResult{}
	for _, tr := range res.AllTests() {
		out[tr.Name] = tr
	}
	return out
}

func check(t *testing.T, got map[string]*TestResult, want map[string]outcome) {
	t.Helper()
	for name, w := range want {
		tr, ok := got[name]
		if !ok {
			t.Errorf("%s: missing", name)
			continue
		}
		if tr.Status != w.status || w.message != "" && !strings.Contains(tr.Message, w.message) {
			t.Errorf("%s: got %s %q, want %s %q", name, tr.Status, tr.Message, w.status, w.message)
		}
	}
}

const builtinSuite = `*** Settings ***
Library    Collections
Library    NonExistingLibraryXyz

*** Variables ***
&{D}    a=1
@{L}    x    y

*** Test Cases ***
Log Variants
    Log    plain
    Log    <b>html</b>    html=True
    Log    warn    WARN
    Log    console    console=True
    Log    ${L}    formatter=repr
    Log    x    level=CONSOLE
    Log To Console    hi
    Log To Console    hi    no_newline=True
    Log To Console    hi    format=>5
    Log Variables
    Comment    ignored
    No Operation
Bad Log Level
    Log    x    level=bogus
Bad Formatter
    Log    x    formatter=bogus
Set Log Level
    ${old}=    Set Log Level    DEBUG
    Should Be Equal    ${old}    INFO
    ${old}=    Reset Log Level
    Should Be Equal    ${old}    DEBUG
    Set Test Metadata    k    v
    Set Test Metadata    k    w    append=True
    Set Task Metadata    k2    x
    Set Log Level    INFO
Bad Set Log Level
    Set Log Level    nope
Fatal
    Fatal Error    stop all
After Fatal
    Log    never
`

func TestBuiltinLoggingAndFatal(t *testing.T) {
	got := runSource(t, builtinSuite, Options{}, nil)
	check(t, got, map[string]outcome{
		"Log Variants":      {PASS, ""},
		"Bad Log Level":     {FAIL, "ValueError: Argument 'level' got value 'bogus' that cannot be converted to 'TRACE', 'DEBUG', 'INFO', 'CONSOLE', 'HTML', 'WARN' or 'ERROR'."},
		"Bad Formatter":     {FAIL, "ValueError: Argument 'formatter' got value 'bogus' that cannot be converted to 'str', 'repr', 'ascii', 'type' or 'len'."},
		"Set Log Level":     {PASS, ""},
		"Bad Set Log Level": {FAIL, "ValueError: Argument 'level' got value 'nope' that cannot be converted to 'TRACE', 'DEBUG', 'INFO', 'WARN', 'ERROR' or 'NONE'."},
		"Fatal":             {FAIL, "stop all"},
		"After Fatal":       {FAIL, "Test execution stopped due to a fatal error."},
	})
}

const builtinSuite2 = `*** Variables ***
@{L}    x    y
&{D}    a=1    b=2

*** Test Cases ***
Strings And Numbers
    Should Be Equal As Numbers    1.234567    1.2345671
    Should Be Equal As Numbers    1.2    1.3    precision=0
    Should Not Be Equal As Numbers    1    2
    Should Not Be Equal As Integers    1    2
    Should Be Equal As Integers    0b11    3
    Should Be Equal As Integers    11    011    base=2
    Should Be Equal As Strings    A B    a${SPACE}${SPACE}b    ignore_case=True    collapse_spaces=True
    Should Be Equal As Strings    ${SPACE}x    x    strip_spaces=LEADING
    Should Be Equal As Strings    x${SPACE}    x    strip_spaces=TRAILING
    Should Not Be Equal    A    b    ignore_case=True    values=False    msg=not used
    Should Be Equal    ${1}    1    type=int
    Should Be Equal    ${L}    ['x', 'y']    type=list
    Should Be Equal    ${{['A']}}    ${{['a']}}    ignore_case=True
Not Equal Numbers Fails
    Should Not Be Equal As Numbers    1.0    1
Not Equal Integers Fails
    Should Not Be Equal As Integers    1    01
Not Equal Strings Fails
    Should Not Be Equal As Strings    a    a
Bad Number
    Should Be Equal As Numbers    x    1
Multiline Diff
    Should Be Equal    a\nb\nc    a\nB\nc
Multiline Diff Custom Msg
    Should Be Equal    a\nb\nc\nd    a\nb\nc    msg=Differs
Repr Formatter
    Should Be Equal    a    b    formatter=repr
Len Formatter
    Log    ab    formatter=len
    Should Be Equal    ab    cd    formatter=LEN
Type Formatter
    Log    ab    formatter=type
    Should Be Equal    ab    cd    formatter=Ascii
Should Be True Msg
    Should Be True    False    msg=custom
Should Not Be True Msg
    Should Not Be True    True    msg=custom2
Contain Variants
    Should Contain    ${D}    a
    Should Not Contain    ${D}    z
    Should Contain    ${L}    X    ignore_case=True
    Should Contain Any    ${L}    q    y
    Should Not Contain Any    ${L}    q    r    ignore_case=True
    Should Contain X Times    ${L}    x    1
    Should Contain X Times    ${D}    a    1
    Should Contain X Times    abc    ${EMPTY}    4
    Should Contain    \ a${SPACE}    a    strip_spaces=True
Contain Any Fails
    Should Contain Any    abc    x    y
Not Contain Any Fails
    Should Not Contain Any    abc    a    msg=custom    values=False
Contain Any No Items
    Should Contain Any    abc
Not Contain Any No Items
    Should Not Contain Any    abc
List Not Contain Fails
    Should Not Contain    ${L}    x
Contain Bad Container
    Should Contain    ${1}    x
Contain X Times Msg
    Should Contain X Times    abc    a    2    msg=nope
Contain X Times Bad Container
    Should Contain X Times    ${1}    a    1
Get Count Bad
    Get Count    ${1}    a
Empty Msgs
    Should Be Empty    x    msg=m1
Not Empty Fails
    Should Not Be Empty    ${EMPTY}
Not Empty Msg
    Should Not Be Empty    ${EMPTY}    msg=m2
Length Msg
    Length Should Be    ab    3    msg=m3
Length Bad
    Get Length    ${1}
Length Bad Item
    Should Be Empty    ${1}
Length Bad Int
    Length Should Be    ab    x
Start End Fails
    Should End With    abc    x    msg=m4    values=False
Not Start Fails
    Should Not Start With    abc    a
Not End Fails
    Should Not End With    abc    c
Not Match Fails
    Should Not Match    abc    a*
Match Ignore Case
    Should Match    ABC    a*    ignore_case=True
Regexp Groups
    ${m}    ${g}=    Should Match Regexp    key=val    (\\w+)=val
    Should Be Equal    ${g}    key
    ${m}=    Should Match Regexp    ABC    abc    flags=IGNORECASE
Regexp Bad
    Should Match Regexp    a    (
Not Regexp Fails
    Should Not Match Regexp    abc    b
`

func TestBuiltinAssertions(t *testing.T) {
	got := runSource(t, builtinSuite2, Options{}, nil)
	check(t, got, map[string]outcome{
		"Strings And Numbers":           {PASS, ""},
		"Not Equal Numbers Fails":       {FAIL, "1.0 == 1.0"},
		"Not Equal Integers Fails":      {FAIL, "1 == 1"},
		"Not Equal Strings Fails":       {FAIL, "a == a"},
		"Bad Number":                    {FAIL, "'x' cannot be converted to a floating point number"},
		"Multiline Diff":                {FAIL, "Multiline strings are different:\n--- first\n+++ second\n@@ -1,3 +1,3 @@\n a\n-b\n+B\n c"},
		"Multiline Diff Custom Msg":     {FAIL, "Differs: Multiline strings are different:"},
		"Repr Formatter":                {FAIL, "'a' != 'b'"},
		"Len Formatter":                 {FAIL, "ValueError: Argument 'formatter' got value 'LEN' that cannot be converted to 'str', 'repr' or 'ascii'."},
		"Type Formatter":                {FAIL, "'ab' != 'cd'"},
		"Should Be True Msg":            {FAIL, "custom"},
		"Should Not Be True Msg":        {FAIL, "custom2"},
		"Contain Variants":              {PASS, ""},
		"Contain Any Fails":             {FAIL, "'abc' does not contain any of 'x' or 'y'"},
		"Not Contain Any Fails":         {FAIL, "custom"},
		"Contain Any No Items":          {FAIL, "One or more item required."},
		"Not Contain Any No Items":      {FAIL, "One or more item required."},
		"List Not Contain Fails":        {FAIL, "'['x', 'y']' contains 'x'"},
		"Contain Bad Container":         {FAIL, "Converting '1' to list failed"},
		"Contain X Times Msg":           {FAIL, "nope"},
		"Contain X Times Bad Container": {FAIL, "Converting '1' to list failed"},
		"Get Count Bad":                 {FAIL, "Converting '1' to list failed"},
		"Empty Msgs":                    {FAIL, "m1"},
		"Not Empty Fails":               {FAIL, "'' should not be empty."},
		"Not Empty Msg":                 {FAIL, "m2"},
		"Length Msg":                    {FAIL, "m3"},
		"Length Bad":                    {FAIL, "Could not get length of '1'."},
		"Length Bad Item":               {FAIL, "Could not get length of '1'."},
		"Length Bad Int":                {FAIL, "cannot be converted to an integer"},
		"Start End Fails":               {FAIL, "m4"},
		"Not Start Fails":               {FAIL, "'abc' starts with 'a'"},
		"Not End Fails":                 {FAIL, "'abc' ends with 'c'"},
		"Not Match Fails":               {FAIL, "'abc' matches 'a*'"},
		"Match Ignore Case":             {PASS, ""},
		"Regexp Groups":                 {PASS, ""},
		"Regexp Bad":                    {FAIL, "Invalid regular expression '('"},
		"Not Regexp Fails":              {FAIL, "'abc' matches 'b'"},
	})
}

const builtinSuite3 = `*** Settings ***
Suite Setup    Set Suite Documentation    New doc
Suite Teardown    Run Keyword If All Tests Passed    Log    all passed

*** Variables ***
${COUNTER}    ${0}

*** Test Cases ***
Conversions
    ${o}=    Convert To Octal    8    prefix=0o
    Should Be Equal    ${o}    0o10
    ${h}=    Convert To Hex    255    lowercase=True    length=4
    Should Be Equal    ${h}    00ff
    ${n}=    Convert To Hex    -1
    Should Be Equal    ${n}    -1
    ${b}=    Convert To Bytes    abc
    ${i}=    Convert To Bytes    65 66    int
    ${t}=    Convert To Boolean    TRUE
    Should Be True    ${t}
    ${t2}=    Convert To Boolean    ${0}
    Should Not Be True    ${t2}
    ${n2}=    Convert To Number    2.345    1
    Should Be Equal    ${n2}    ${2.3}
    ${i2}=    Convert To Integer    -0x1F
    Should Be Equal    ${i2}    ${-31}
    ${i3}=    Convert To Integer    ${2.9}
    Should Be Equal    ${i3}    ${2}
    ${i4}=    Convert To Integer    ${True}
    ${i5}=    Convert To Integer    ${1.5}
Bad Bytes Type
    Convert To Bytes    x    nope
Bad Bytes Int
    Convert To Bytes    300    int
Bad Base
    Convert To Integer    10    x
Dictionaries
    ${d}=    Create Dictionary    a    1    b=2
    Should Be Equal    ${d}[a]    1
    ${d2}=    Create Dictionary    &{d}    c=3
    Length Should Be    ${d2}    3
Odd Dictionary
    Create Dictionary    a    1    b
Variables Keywords
    Set Test Variable    $plain    p
    Should Be Equal    ${plain}    p
    Set Test Variable    \${escaped}    e
    Set Test Variable    @{lst}    a    b
    Set Test Variable    &{dct}    k=v
    Set Suite Variable    ${child}    c    children=True
    Set Local Variable    ${loc}    l
    ${vars}=    Get Variables
    ${vars2}=    Get Variables    no_decoration=True
    Should Be Equal    ${vars}[\${loc}]    l
    ${r}=    Replace Variables    \${loc}-x
    Should Be Equal    ${r}    l-x
    Set Test Variable    ${loc}
    Variable Should Exist    ${loc}    msg=unused
    Variable Should Not Exist    ${nope}
    ${g}=    Get Variable Value    @{lst}
Set Scalar With Many Values
    Set Test Variable    ${x}    a    b
Set Missing No Value
    Set Test Variable    ${missing_value}
Invalid Variable Name
    Set Test Variable    bad    x
Variable Should Exist Fails
    Variable Should Exist    ${nope}
Variable Should Exist Msg
    Variable Should Exist    ${nope}    custom msg
Variable Should Not Exist Fails
    Variable Should Not Exist    ${COUNTER}
Variable Should Not Exist Msg
    Variable Should Not Exist    ${COUNTER}    custom2
Run Keyword If Elif Else
    Run Keyword If    False    Fail    a    ELSE IF    False    Fail    b    ELSE    Log    c
    Run Keyword If    False    Fail    a
    Run Keyword Unless    True    Fail    x
Run Keywords Without And
    Run Keywords    No Operation    No Operation
Run Keywords Failing
    Run Keywords    Fail    one    AND    Log    not run
Run Keywords Bad And
    Run Keywords    AND    Log    x
Warn On Failure
    ${s}    ${m}=    Run Keyword And Warn On Failure    Fail    warned
    ${s2}    ${v}=    Run Keyword And Warn On Failure    Set Variable    ok
    Should Be Equal    ${v}    ok
Ignore Error Pass
    ${s}    ${v}=    Run Keyword And Ignore Error    Set Variable    ok
    Should Be Equal    ${s}:${v}    PASS:ok
Expect Error Patterns
    Run Keyword And Expect Error    REGEXP:\\d+    Fail    123
    Run Keyword And Expect Error    GLOB:a*    Fail    abc
Return From Keywords
    ${r}=    Return Early
    Should Be Equal    ${r}    early
    ${r2}=    Return If
    Should Be Equal    ${r2}    cond
    ${r3}=    Run And Return
    Should Be Equal    ${r3}    rr
    ${r4}=    Run And Return If
    Should Be Equal    ${r4}    rrif
Old Loop Keywords
    FOR    ${i}    IN RANGE    10
        Continue For Loop If    ${i} < 2
        Exit For Loop If    ${i} == 3
        Continue For Loop If    False
    END
    FOR    ${i}    IN    1
        Exit For Loop
    END
    FOR    ${i}    IN    1
        Continue For Loop
    END
Return Outside Keyword
    Return From Keyword    x
Return If Outside Keyword
    Return From Keyword If    True    x
Repeat Variants
    Repeat Keyword    0 times    Log    never
    Repeat Keyword    3x    Log    thrice
    Repeat Keyword    20ms    No Operation
Repeat Bad
    Repeat Keyword    nope    Log    x
Wait Until Fails Count
    Wait Until Keyword Succeeds    2x    1ms    Fail    still failing
Wait Until Fails Time
    Wait Until Keyword Succeeds    20ms    5ms    Fail    timed
Wait Until Bad Retry
    Wait Until Keyword Succeeds    0x    1ms    Log    x
Wait Until Bad Time
    Wait Until Keyword Succeeds    abc    1ms    Log    x
Wait Until Bad Interval
    Wait Until Keyword Succeeds    1x    abc    Log    x
Wait Until Succeeds Eventually
    ${v}=    Wait Until Keyword Succeeds    5x    1ms    Increment And Check
    Should Be Equal    ${v}    done
Get Time Variants
    ${t}=    Get Time
    ${e}=    Get Time    epoch
    ${y}    ${m}=    Get Time    year month
    ${d}=    Get Time    day    NOW + 1 day
    ${s}=    Get Time    sec    2020-01-02 03:04:05
    Should Be Equal    ${s}    05
    ${u}=    Get Time    hour    UTC
    ${x}=    Get Time    year    1577836800
Get Time Bad
    Get Time    year    not a time
Sleep Bad
    Sleep    xyz
Sleep Reason
    Sleep    1ms    because
Tags And Docs
    Set Tags    t1    t2
    Remove Tags    t*
    Set Test Documentation    doc
    Set Test Documentation    more    append=True
    Set Suite Metadata    Key    value
    Set Suite Metadata    Key    more    append=True
    Set Suite Metadata    Other    x    top=True
    Set Suite Documentation    extra    append=True    top=True
    ${old}=    Set Library Search Order    BuiltIn
    Pass Execution    done    pass-tag    -t1
Pass Execution Empty
    Pass Execution    ${SPACE}
Pass Execution If Empty
    Pass Execution If    True    ${EMPTY}
Pass Execution If False
    Pass Execution If    False    msg
Skip If Default Message
    Skip If    1 == 1
Regexp Escape
    ${e}=    Regexp Escape    a.b
    Should Be Equal    ${e}    a\\.b
    ${e2}    ${e3}=    Regexp Escape    a    b+
Call Method
    ${l}=    Create List    b    a
    Call Method    ${l}    sort
    Should Be Equal    ${l}    ${{['a', 'b']}}
    ${s}=    Call Method    abc    upper
    Should Be Equal    ${s}    ABC
    ${j}=    Call Method    -    join    ${l}
    ${sp}=    Call Method    a,b    split    sep=,
Call Method Missing
    Call Method    abc    nope
Call Method Error
    Call Method    abc    index    z
Keyword Should Exist Msg
    Keyword Should Exist    Nope    msg=custom
Keyword Should Exist Multiple Msg
    Keyword Should Exist    Dup    msg=custom dup
Multiple Matches
    Dup
Import Things
    Import Resource    ${CURDIR}/res.resource
    From Resource
    Import Variables    ${CURDIR}/vars.json
    Should Be Equal    ${JSON_VAR}    json
    Should Be Equal    ${JSON_LIST}[1]    ${2}
    Should Be Equal    ${JSON_DICT.nested}    ${1.5}
    Import Library    UnitTestLib    AS    Coll
    Coll.Echo    hi
    Import Library    UnitTestLib
    Import Library    BuiltIn
Import Library Missing
    Import Library    NoSuchLib
Import Variables Bad
    Import Variables    ${CURDIR}/vars.txt
Import Variables Missing
    Import Variables    ${CURDIR}/missing.json
Import Resource Missing
    Import Resource    ${CURDIR}/missing.resource
Library Instance
    ${lib} =    Get Library Instance    BuiltIn
    Should Be Equal    ${lib.convert_to_integer('42')}    ${42}
    Should Be Equal    ${lib.convert_to_integer(item='0x10')}    ${16}
    Run Keyword And Expect Error    *AttributeError: *    Evaluate    $lib.nonexisting
    Run Keyword And Expect Error    *RuntimeError: x    Evaluate    $lib.fail('x')
    ${all} =    Get Library Instance    all=True
    Should Be True    'BuiltIn' in $all
    Run Keyword And Expect Error    No library 'Nope' found.    Get Library Instance    Nope
    Run Keyword And Expect Error    Library can not be None.    Get Library Instance
    ${b} =    Get Library Instance    built in
    Should Be Equal    ${b.get_length('abc')}    ${3}
Reload
    Reload Library    BuiltIn
Evaluate Options
    ${v}=    Evaluate    x + 1    namespace=${{{'x': 1}}}
    Should Be Equal    ${v}    ${2}
    ${r}=    Evaluate    re.escape('.')    modules=re, os
    Run Keyword And Expect Error    Evaluating expression 5 failed: TypeError: Expression must be string, got integer.    Evaluate    ${5}
    ${g}=    Evaluate    list(filter(None, [0, 1, 2])) + list(map(lambda a, b: a * b, [1, 2], [3, 4, 5]))
    Should Be Equal    ${g}    ${{[1, 2, 3, 8]}}
    ${h}=    Evaluate    (getattr("a", "nope", 7), hasattr("a", "upper"), callable(len), divmod(7, 2), pow(2, 5, 3), bin(5), oct(-8))
    Should Be Equal    ${h}    ${{(7, True, True, (3, 1), 2, "0b101", "-0o10")}}
    Run Keyword And Expect Error    *Robot Framework variable '$v' is used in a scope where it cannot be seen.    Evaluate    (lambda: $v)()
    Run Keyword And Expect Error    *SyntaxError: '(' was never closed*    Evaluate    (1, 2
    Run Keyword And Expect Error    *SyntaxError: unmatched ')'*    Evaluate    1)
    Run Keyword And Expect Error    *closing parenthesis ']' does not match opening parenthesis '('*    Evaluate    (1]
    Run Keyword And Expect Error    *SyntaxError: invalid character '€' (U+20AC)*    Evaluate    €
Evaluate Bad Module
    Evaluate    1    modules=nosuchmod
Evaluate Empty
    Evaluate    ${SPACE}
Test Message Fails In Suite Teardown Check
    Run Keyword If Test Failed    Log    x
Timeout Occurred Outside Teardown
    Run Keyword If Timeout Occurred    Log    x
All Passed Outside Teardown
    Run Keyword If All Tests Passed    Log    x
Any Failed Outside Teardown
    Run Keyword If Any Tests Failed    Log    x
Run Keyword Empty
    Run Keyword    ${EMPTY}
Run Keyword If Empty Branch
    Run Keyword If    True
Run Keyword If Empty Else
    Run Keyword If    False    Log    x    ELSE
Run Keyword If Empty True Branch
    Run Keyword If    True    ELSE    Log    x
Too Few For Unless
    Run Keyword Unless    True
Too Few For Return If
    Run Keyword And Return If    True
Too Few For Repeat
    Repeat Keyword    1x
Too Few For Wait
    Wait Until Keyword Succeeds    1x
Too Few For Expect
    Run Keyword And Expect Error
Set Variable If Variants
    ${a}=    Set Variable If    False    x    ${None}
    Should Be Equal    ${a}    ${None}
    ${b}=    Set Variable If    False    x
    ${c}=    Set Variable If    False    x    False    y    z
    Should Be Equal    ${c}    z
    ${d}=    Set Variable If    False    x    False    y
Set Variable If Too Few
    Set Variable If    True
Var Kw Arg Count
    Variable Should Exist
Var Kw Arg Count 2
    Variable Should Not Exist
Var Kw Arg Count 3
    Get Variable Value
Set Test Variable No Args
    Set Test Variable

*** Keywords ***
Return Early
    Return From Keyword    early
    Fail    not reached
Return If
    Return From Keyword If    False    no
    Return From Keyword If    True    cond
Run And Return
    Run Keyword And Return    Set Variable    rr
Run And Return If
    Run Keyword And Return If    False    Set Variable    no
    Run Keyword And Return If    True    Set Variable    rrif
Increment And Check
    ${COUNTER}=    Evaluate    $COUNTER + 1
    Set Suite Variable    ${COUNTER}
    Should Be True    ${COUNTER} >= 3
    RETURN    done
Dup
    No Operation
Dup
    No Operation
`

func init() {
	RegisterLibrary("UnitTestLib", func(r *Runner, args []any) (*Library, error) {
		return NewLibrary("UnitTestLib", false, []*LibKeyword{NewKeyword("Echo", "value", "", func(r *Runner, a *Bound) (any, error) {
			return a.Get("value"), nil
		})}), nil
	})
	RegisterLibrary("FailingLib", func(r *Runner, args []any) (*Library, error) { return nil, Fail("init failed") })
}

func TestBuiltinKeywordsBroad(t *testing.T) {
	extra := map[string]string{
		"res.resource": "*** Keywords ***\nFrom Resource\n    Log    from resource\n",
		"vars.json":    `{"JSON_VAR": "json", "JSON_LIST": [1, 2], "JSON_DICT": {"nested": 1.5}}`,
		"vars.txt":     "A: 1\n",
	}
	got := runSource(t, builtinSuite3, Options{}, extra)
	check(t, got, map[string]outcome{
		"Conversions":                                {PASS, ""},
		"Bad Bytes Type":                             {FAIL, "ValueError: Argument 'input_type' got value 'nope' that cannot be converted to 'text', 'int', 'hex' or 'bin'."},
		"Bad Bytes Int":                              {FAIL, "Creating bytes failed"},
		"Bad Base":                                   {FAIL, "ValueError: Argument 'base' got value 'x' that cannot be converted to integer or None."},
		"Dictionaries":                               {PASS, ""},
		"Odd Dictionary":                             {FAIL, "Expected even number of keys and values, got 3."},
		"Variables Keywords":                         {PASS, ""},
		"Set Scalar With Many Values":                {FAIL, "Setting list value to scalar variable '${x}' is not supported anymore."},
		"Set Missing No Value":                       {FAIL, "Variable '${missing_value}' not found."},
		"Invalid Variable Name":                      {FAIL, "Invalid variable name 'bad'."},
		"Variable Should Exist Fails":                {FAIL, "Variable '${nope}' does not exist."},
		"Variable Should Exist Msg":                  {FAIL, "custom msg"},
		"Variable Should Not Exist Fails":            {FAIL, "Variable '${COUNTER}' exists."},
		"Variable Should Not Exist Msg":              {FAIL, "custom2"},
		"Run Keyword If Elif Else":                   {PASS, ""},
		"Run Keywords Without And":                   {PASS, ""},
		"Run Keywords Failing":                       {FAIL, "one"},
		"Run Keywords Bad And":                       {FAIL, "AND must have keyword before and after."},
		"Warn On Failure":                            {PASS, ""},
		"Ignore Error Pass":                          {PASS, ""},
		"Expect Error Patterns":                      {PASS, ""},
		"Return From Keywords":                       {PASS, ""},
		"Old Loop Keywords":                          {PASS, ""},
		"Return Outside Keyword":                     {FAIL, "Invalid 'RETURN' usage."},
		"Return If Outside Keyword":                  {FAIL, "Invalid 'RETURN' usage."},
		"Repeat Variants":                            {PASS, ""},
		"Repeat Bad":                                 {FAIL, "ValueError: 'nope' cannot be converted to an integer: invalid literal for int() with base 10: 'nope'"},
		"Wait Until Fails Count":                     {FAIL, "Keyword 'Fail' failed after retrying 2 times. The last error was: still failing"},
		"Wait Until Fails Time":                      {FAIL, "failed after retrying for 20 milliseconds. The last error was: timed"},
		"Wait Until Bad Retry":                       {FAIL, "ValueError: Retry count 0 is not positive."},
		"Wait Until Bad Time":                        {FAIL, "ValueError: Invalid retry value 'abc'."},
		"Wait Until Bad Interval":                    {FAIL, "Invalid time string 'abc'."},
		"Wait Until Succeeds Eventually":             {PASS, ""},
		"Get Time Variants":                          {PASS, ""},
		"Get Time Bad":                               {FAIL, "Invalid time format 'not a time'."},
		"Sleep Bad":                                  {FAIL, "Invalid time string 'xyz'."},
		"Sleep Reason":                               {PASS, ""},
		"Tags And Docs":                              {PASS, "done"},
		"Pass Execution Empty":                       {FAIL, "Message cannot be empty."},
		"Pass Execution If Empty":                    {FAIL, "Message cannot be empty."},
		"Pass Execution If False":                    {PASS, ""},
		"Skip If Default Message":                    {SKIP, "1 == 1"},
		"Regexp Escape":                              {PASS, ""},
		"Call Method":                                {PASS, ""},
		"Call Method Missing":                        {FAIL, "Object 'abc' does not have method 'nope'."},
		"Call Method Error":                          {FAIL, "Calling method 'index' failed"},
		"Keyword Should Exist Msg":                   {FAIL, "custom"},
		"Keyword Should Exist Multiple Msg":          {FAIL, "custom dup"},
		"Multiple Matches":                           {FAIL, "Keyword with same name defined multiple times."},
		"Import Things":                              {PASS, ""},
		"Import Library Missing":                     {FAIL, "Importing library 'NoSuchLib' failed"},
		"Import Variables Bad":                       {FAIL, "unsupported variable file type"},
		"Import Variables Missing":                   {FAIL, "does not exist"},
		"Import Resource Missing":                    {FAIL, "does not exist"},
		"Library Instance":                           {PASS, ""},
		"Reload":                                     {PASS, ""},
		"Evaluate Options":                           {PASS, ""},
		"Evaluate Bad Module":                        {FAIL, "No module named 'nosuchmod'"},
		"Evaluate Empty":                             {FAIL, "Expression cannot be empty."},
		"Test Message Fails In Suite Teardown Check": {FAIL, "can only be used in test teardown"},
		"Timeout Occurred Outside Teardown":          {FAIL, "can only be used in test teardown"},
		"All Passed Outside Teardown":                {FAIL, "can only be used in suite teardown"},
		"Any Failed Outside Teardown":                {FAIL, "can only be used in suite teardown"},
		"Run Keyword Empty":                          {FAIL, "Keyword name cannot be empty."},
		"Run Keyword If Empty Branch":                {FAIL, "expected at least 2 arguments"},
		"Run Keyword If Empty Else":                  {FAIL, "ELSE requires keyword."},
		"Run Keyword If Empty True Branch":           {FAIL, "No keyword with name 'ELSE' found."},
		"Too Few For Unless":                         {FAIL, "expected at least 2 arguments"},
		"Too Few For Return If":                      {FAIL, "expected at least 2 arguments"},
		"Too Few For Repeat":                         {FAIL, "expected at least 2 arguments"},
		"Too Few For Wait":                           {FAIL, "expected at least 3 arguments"},
		"Too Few For Expect":                         {FAIL, "expected at least 2 arguments"},
		"Set Variable If Variants":                   {PASS, ""},
		"Set Variable If Too Few":                    {FAIL, "At least one value is required."},
		"Var Kw Arg Count":                           {FAIL, "expected 1 to 2 arguments"},
		"Var Kw Arg Count 2":                         {FAIL, "expected 1 to 2 arguments"},
		"Var Kw Arg Count 3":                         {FAIL, "expected 1 to 2 arguments"},
		"Set Test Variable No Args":                  {FAIL, "expected at least 1 argument"},
	})
	if got["Tags And Docs"].Doc != "doc more" || strings.Join(got["Tags And Docs"].Tags, ",") != "pass-tag" {
		t.Errorf("doc/tags: %q %v", got["Tags And Docs"].Doc, got["Tags And Docs"].Tags)
	}
}

func TestTimeHelpers(t *testing.T) {
	cases := map[string]time.Duration{
		"1": time.Second, "1.5": 1500 * time.Millisecond, "1 min 30 s": 90 * time.Second, "2h": 2 * time.Hour,
		"1 day": 24 * time.Hour, "100ms": 100 * time.Millisecond, "1:30": 90 * time.Second, "-1s": -time.Second,
		"-0:01": -time.Second, "10 seconds": 10 * time.Second, "1us": time.Microsecond, "5ns": 5,
	}
	for in, want := range cases {
		got, err := ParseTime(in)
		if err != nil || got != want {
			t.Errorf("%s: %v %v", in, got, err)
		}
	}
	for _, bad := range []string{"", "abc", "1 parsec", "1:x", "..s"} {
		if _, err := ParseTime(bad); err == nil {
			t.Errorf("%s accepted", bad)
		}
	}
	strs := map[time.Duration]string{0: "0 seconds", time.Second: "1 second", 90 * time.Second: "1 minute 30 seconds",
		-time.Second: "- 1 second", 25*time.Hour + 2*time.Millisecond: "1 day 1 hour 2 milliseconds"}
	for d, want := range strs {
		if SecsToTimestr(d) != want {
			t.Errorf("%v: %s", d, SecsToTimestr(d))
		}
	}
}
