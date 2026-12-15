package running

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/samautomateai/gorobot/internal/pyexpr"
)

const edgeSuite = `*** Settings ***
Resource    a.resource
Resource    b.resource
Library     UnitTestLib
Library     DupLib
Suite Setup    Log    ${SUITE NAME}
Metadata    Version    ${VERSION}
Bogus Setting    x
Test Template

*** Variables ***
${VERSION}    1.0
${BROKEN}     ${NOPE_MISSING}
Invalid Name    x
&{BAD DICT}    novalue

*** Test Cases ***
Zip Modes
    FOR    ${a}    ${b}    IN ZIP    ${{[1, 2]}}    ${{['x']}}    mode=LONGEST    fill=-
        Log    ${a}${b}
    END
    FOR    ${pair}    IN ZIP    ${{[1]}}    ${{[2]}}
        Should Be Equal    ${pair}    ${{(1, 2)}}
    END
Zip Strict Fails
    FOR    ${a}    ${b}    IN ZIP    ${{[1, 2]}}    ${{['x']}}    mode=STRICT
        Log    ${a}
    END
Zip Bad Mode
    FOR    ${a}    IN ZIP    ${{[1]}}    mode=bad
        Log    ${a}
    END
Zip Not List
    FOR    ${a}    IN ZIP    ${1}
        Log    ${a}
    END
Zip Var Count
    FOR    ${a}    ${b}    IN ZIP    ${{[1]}}    ${{[1]}}    ${{[1]}}
        Log    ${a}
    END
Enumerate Variants
    FOR    ${item}    IN ENUMERATE    a    b
        Log    ${item}
    END
    FOR    ${i}    ${k}    ${v}    IN ENUMERATE    &{{{'a': 1}}}
        Should Be Equal    ${k}    a
    END
    FOR    ${i}    ${a}    ${b}    IN ENUMERATE    1    2    3    4    start=${5}
        Log    ${i}
    END
Enumerate Bad Start
    FOR    ${i}    ${x}    IN ENUMERATE    a    start=x
        Log    ${x}
    END
Enumerate Bad Count
    FOR    ${i}    ${a}    ${b}    IN ENUMERATE    1    2    3
        Log    ${a}
    END
Range Variants
    FOR    ${i}    IN RANGE    3    0    -1
        Log    ${i}
    END
    FOR    ${i}    IN RANGE    1+1
        Log    ${i}
    END
    FOR    ${f}    IN RANGE    1.0    0    -0.5
        Log    ${f}
    END
    FOR    ${i}    IN RANGE    ${True}
        Log    ${i}
    END
Range Zero Step
    FOR    ${i}    IN RANGE    0    3    0
        Log    ${i}
    END
Range Zero Float Step
    FOR    ${i}    IN RANGE    0    3    0.0
        Log    ${i}
    END
Range Bad Count
    FOR    ${i}    IN RANGE    1    2    3    4
        Log    ${i}
    END
Range Not Number
    FOR    ${i}    IN RANGE    abc
        Log    ${i}
    END
Range Not Number Type
    FOR    ${i}    IN RANGE    'a'
        Log    ${i}
    END
For Empty Values
    FOR    ${i}    IN    @{EMPTY}
        Fail    never
    END
For Without In
    FOR    ${i}
        Log    x
    END
For Without Variables
    FOR    IN    a
        Log    x
    END
For Empty Body
    FOR    ${i}    IN    a
    END
For Bad Variable
    FOR    i    IN    a
        Log    x
    END
For Dict Single Var
    FOR    ${item}    IN    &{{{'a': 1}}}
        Should Be Equal    ${item}    ${{('a', 1)}}
    END
For Dict Too Many Vars
    FOR    ${a}    ${b}    ${c}    IN    &{{{'a': 1}}}
        Log    x
    END
For Dict Bad Item
    FOR    ${k}    ${v}    IN    &{{{'a': 1}}}    k=v    &{{{}}}
        Log    ${k}
    END
For Unpack Mismatch
    FOR    ${k}    ${v}    IN ZIP    ${{[(1, 2, 3)]}}
        Log    ${k}
    END
For Continue On Failure Tag
    [Tags]    robot:continue-on-failure
    FOR    ${i}    IN    1    2
        Fail    loop ${i}
    END
While Variants
    ${i}=    Set Variable    ${0}
    WHILE    True    limit=NONE
        ${i}=    Evaluate    $i + 1
        IF    $i == 3    BREAK
        IF    $i == 1    CONTINUE
    END
    WHILE    limit=1
        BREAK
    END
    WHILE    False
        Fail    never
    END
    WHILE    True    limit=10ms    on_limit=PASS
        No Operation
    END
While Time Limit
    WHILE    True    limit=0.01 s
        No Operation
    END
While Bad Limit
    WHILE    True    limit=-1
        No Operation
    END
While Bad Limit String
    WHILE    True    limit=abc
        No Operation
    END
While Bad On Limit
    WHILE    True    limit=1    on_limit=maybe
        No Operation
    END
While Extra Condition
    WHILE    True    extra
        No Operation
    END
While Empty
    WHILE    True
    END
While Bad Condition
    WHILE    $nonexisting
        No Operation
    END
While Continue On Failure
    [Tags]    robot:continue-on-failure
    WHILE    True    limit=2
        Fail    w
    END
Try Variants
    TRY
        Fail    x
    EXCEPT    ${{'x'}}    type=${{'literal'}}
        No Operation
    END
    TRY
        No Operation
    FINALLY
        No Operation
    END
Try Bad Pattern Type
    TRY
        Fail    x
    EXCEPT    x    type=bogus
        No Operation
    END
Try Bad Regexp
    TRY
        Fail    x
    EXCEPT    (    type=regexp
        No Operation
    END
Try Except Fails
    TRY
        Fail    first
    EXCEPT    first
        Fail    second
    END
Try Else Fails
    TRY
        No Operation
    EXCEPT
        No Operation
    ELSE
        Fail    else failed
    END
Try Finally Fails
    TRY
        No Operation
    FINALLY
        Fail    finally failed
    END
Try Skip Not Caught
    TRY
        Skip    skipping
    EXCEPT
        No Operation
    END
If Missing Condition
    IF
        Log    x
    END
Inline If Errors
    IF    True    ELSE
Inline If Nested
    IF    True    IF    True    Log    x
Inline If Missing Else Condition
    IF    False    Log    x    ELSE IF
Inline If Empty Else
    IF    False    Log    x    ELSE
Inline If Flow
    FOR    ${i}    IN    1    2
        IF    ${i} == 1    CONTINUE    ELSE    BREAK
    END
Inline If Assign List
    @{l}=    IF    False    Create List
    &{d}=    IF    False    Create Dictionary
    Should Be Equal    ${l}    ${{[]}}
Group Name Variable
    GROUP    ${VERSION}
        No Operation
    END
    GROUP
        No Operation
    END
Group Bad Name
    GROUP    ${missing}
        No Operation
    END
Var Errors
    VAR    ${x}    1    scope=bogus
Var Test Scope
    VAR    ${t}    1    scope=TEST
    VAR    ${s}    1    scope=SUITES
    VAR    ${g}    1    scope=GLOBAL
    VAR    ${e}
    Should Be Equal    ${e}    ${EMPTY}
Var Bad Name
    VAR    bad    1
Var No Name
    VAR
Var Bad Value
    VAR    ${x}    ${missing}
Return Outside
    RETURN    x
Break Args
    FOR    ${i}    IN    1
        BREAK    x
    END
Continue Args
    FOR    ${i}    IN    1
        CONTINUE    x
    END
Unknown Setting In Test
    [Bogus]    x
    Log    x
Setting In Body
    Log    x
    [Unknown]    y
Invalid Assign
    ${a}    @{b}    @{c}=    Create List    1
Invalid Assign Dict
    ${a}    &{b}=    Create List    1
Invalid Assign Name
    ${a=    Create List    1
Assign List To Scalar Items
    ${a}    @{b}    ${c}=    Create List    1    2    3    4
    Should Be Equal    ${b}    ${{['2', '3']}}
Assign Too Few For List
    ${a}    ${b}    @{c}=    Create List    1
Assign Non List
    ${a}    ${b}=    Set Variable    ${1}
Assign Bad List
    @{a}=    Set Variable    ${1}
Assign Bad Dict
    &{a}=    Set Variable    ${1}
Assign Dict To List
    @{a}=    Create Dictionary    k=v
    Should Be Equal    ${a}    ${{['k']}}
Item Assign Errors
    ${l}=    Create List    1
    ${l}[0]=    Set Variable    x
    ${l}[-1]=    Set Variable    y
    Should Be Equal    ${l}[0]    y
Item Assign Out Of Range
    ${l}=    Create List    1
    ${l}[5]=    Set Variable    x
Item Assign Bad Index
    ${l}=    Create List    1
    ${l}[x]=    Set Variable    x
Item Assign Not Container
    ${s}=    Set Variable    ${1}
    ${s}[0]=    Set Variable    x
Item Assign Missing
    ${missing}[0]=    Set Variable    x
Search Order
    Set Library Search Order    b
    ${r}=    Same Name
    Should Be Equal    ${r}    b
    Set Library Search Order    DupLib
    ${r}=    Echo    x
Conflict
    Same Name
Library Conflict
    Echo    x
Resource Full Name
    ${r}=    a.Same Name
    Should Be Equal    ${r}    a
Named Arguments
    ${r}=    UnitTestLib.Echo    value=v
    Should Be Equal    ${r}    v
    ${r}=    Echo Kw    b\=2    a=1
    Should Be Equal    ${r}    {'a': '1'}|['b=2']
    ${r}=    Echo Kw    &{{{'x': 'y'}}}
    ${r}=    Run Keyword    Echo Kw    z=1
Named Duplicate
    Echo Kw    a=1    a=2
Named Then Positional
    Two Args    a=1    2
Named Unknown
    Two Args    1    c=3
Named Conflict With Positional
    Two Args    1    a=2
Missing Value For Arg
    Two Args    b=1
Varargs Errors
    Bad Args Kw
Embedded With Args
    Embedded ${1} Thing    extra
Embedded Conflict
    Ambiguous x y
Keyword Settings
    ${r}=    Keyword With Settings    x
    Should Be Equal    ${r}    x
Keyword Timeout Not Exceeded
    Quick Timeout
Keyword Bad Timeout
    Bad Timeout Kw
Keyword Setup Fails
    Kw Setup Fails
Keyword Teardown Only Fails
    Kw Teardown Only Fails
Stop On Failure Tag
    [Tags]    robot:recursive-continue-on-failure
    Stopper
Recursive Continue
    [Tags]    robot:recursive-continue-on-failure
    Two Fails
Keyword Template Embedded
    [Template]    Embedded ${x} Thing
    1
    2
Templated Empty Row
    [Template]    Log
    \
Bad Timeout
    [Timeout]    nonsense
    Log    x
Timeout None
    [Timeout]    NONE
    Log    x
Setup None
    [Setup]    NONE
    Log    x
Variable Keyword Name
    ${name}=    Set Variable    Log
    ${name}    via variable
Return Value Of None Keyword
    ${r}=    No Operation
    Should Be Equal    ${r}    ${None}
Old Return Setting
    ${r}=    Old Return
    Should Be Equal    ${r}    ${{['a', 'b']}}
Old Return Bad
    Old Return Bad
Teardown Pass Execution
    Log    x
    [Teardown]    Pass Execution    td pass
Teardown Skip
    Log    x
    [Teardown]    Skip    td skip
Failure Then Teardown Skip
    Fail    body
    [Teardown]    Skip    td skip
Skip Then Teardown Fail
    Skip    skipped
    [Teardown]    Fail    td fail
Teardown Variables
    No Operation
    [Teardown]    Should Be Equal    ${TEST STATUS}    PASS
Prev Test
    Should Be Equal    ${PREV TEST NAME}    Teardown Variables
Run Keyword If Timeout Teardown
    [Timeout]    10ms
    Sleep    1s
    [Teardown]    Run Keyword If Timeout Occurred    Log    timed out
Run Keyword If Test Passed Teardown
    No Operation
    [Teardown]    Run Keyword If Test Passed    Log    passed
Continue In Teardown Keyword
    No Operation
    [Teardown]    Two Fails
Exit Fail
    Fail    x    robot:exit

*** Keywords ***
Echo Kw
    [Arguments]    @{args}    &{kw}
    RETURN    ${kw}|${args}
Two Args
    [Arguments]    ${a}    ${b}
    No Operation
Bad Args Kw
    [Arguments]    @{a}    @{b}
    No Operation
Embedded ${x} Thing
    Log    ${x}
Ambiguous ${a} ${b}
    No Operation
Ambiguous ${a}
    No Operation
Keyword With Settings
    [Arguments]    ${v}
    [Documentation]    Doc line
    [Tags]    kw-tag
    [Setup]    Log    kw setup
    [Timeout]    1 minute
    RETURN    ${v}
Quick Timeout
    [Timeout]    1 minute
    No Operation
Bad Timeout Kw
    [Timeout]    nonsense
    No Operation
Kw Setup Fails
    [Setup]    Fail    kw setup failed
    No Operation
Kw Teardown Only Fails
    No Operation
    [Teardown]    Fail    kw td
Stopper
    [Tags]    robot:stop-on-failure
    Fail    stop here
    Fail    not reached
Two Fails
    Fail    one
    Fail    two
Old Return
    No Operation
    [Return]    a    b
Old Return Bad
    No Operation
    [Return]    ${missing}
`

func TestEdgeCases(t *testing.T) {
	extra := map[string]string{
		"a.resource": "*** Keywords ***\nSame Name\n    RETURN    a\n",
		"b.resource": "*** Variables ***\n${VERSION}    2.0\n*** Keywords ***\nSame Name\n    RETURN    b\n",
	}
	RegisterLibrary("DupLib", func(r *Runner, args []any) (*Library, error) {
		return NewLibrary("DupLib", false, []*LibKeyword{NewKeyword("Echo", "value", "", func(r *Runner, a *Bound) (any, error) {
			return a.Get("value"), nil
		})}), nil
	})
	got := runSource(t, edgeSuite, Options{LogLevel: "TRACE"}, extra)
	pass := []string{"Zip Modes", "Enumerate Variants", "Range Variants", "For Empty Values", "For Dict Single Var", "While Variants",
		"Try Variants", "Inline If Flow", "Inline If Assign List", "Group Name Variable", "Var Test Scope", "Assign List To Scalar Items",
		"Assign Dict To List", "Item Assign Errors", "Search Order", "Resource Full Name", "Named Arguments", "Keyword Settings",
		"Keyword Timeout Not Exceeded", "Templated Empty Row", "Timeout None", "Setup None", "Return Value Of None Keyword", "Old Return Setting", "Keyword Template Embedded", "Teardown Variables", "Prev Test",
		"Run Keyword If Test Passed Teardown"}
	for _, name := range pass {
		if tr := got[name]; tr == nil || tr.Status != PASS {
			if tr == nil {
				t.Errorf("%s missing", name)
				continue
			}
			t.Errorf("%s: %s %q", name, tr.Status, tr.Message)
		}
	}
	check(t, got, map[string]outcome{
		"Zip Strict Fails":                 {FAIL, "FOR IN ZIP items must have equal lengths in the STRICT mode, but lengths are 2 and 1."},
		"Zip Bad Mode":                     {FAIL, "FOR option 'mode' does not accept value 'bad'. Valid values are 'STRICT', 'SHORTEST' and 'LONGEST'."},
		"Zip Not List":                     {FAIL, "FOR IN ZIP items must be list-like, but item 1 is integer."},
		"Zip Var Count":                    {FAIL, "Number of FOR loop values should be multiple of its variables. Got 2 variables but 3 values."},
		"Enumerate Bad Start":              {FAIL, "Invalid FOR IN ENUMERATE start value: Value must be an integer, got 'x'."},
		"Enumerate Bad Count":              {FAIL, "Number of FOR IN ENUMERATE loop values should be multiple of its variables (excluding the index)."},
		"Range Zero Step":                  {FAIL, "ValueError: range() arg 3 must not be zero"},
		"Range Zero Float Step":            {FAIL, "ValueError: range() arg 3 must not be zero"},
		"Range Bad Count":                  {FAIL, "FOR IN RANGE expected 1-3 values, got 4."},
		"Range Not Number":                 {FAIL, "Converting FOR IN RANGE values failed: NameError: name 'abc' is not defined."},
		"Range Not Number Type":            {FAIL, "Converting FOR IN RANGE value"},
		"For Without In":                   {FAIL, "FOR loop has no 'IN' or other valid separator."},
		"For Without Variables":            {FAIL, "FOR loop has no variables."},
		"For Empty Body":                   {FAIL, "FOR loop cannot be empty."},
		"For Bad Variable":                 {FAIL, "Invalid FOR loop variable 'i'."},
		"For Dict Too Many Vars":           {FAIL, "Number of FOR loop variables must be 1 or 2 when iterating over dictionaries, got 3."},
		"For Unpack Mismatch":              {FAIL, "Number of FOR loop values should be multiple of its variables. Got 2 variables but 1 value."},
		"For Continue On Failure Tag":      {FAIL, "Several failures occurred:\n\n1) loop 1\n\n2) loop 2"},
		"While Time Limit":                 {FAIL, "did not finish within the limit of 10 milliseconds"},
		"While Bad Limit":                  {FAIL, "Invalid WHILE loop limit: Iteration count must be a positive integer, got '-1'."},
		"While Bad Limit String":           {FAIL, "Invalid WHILE loop limit: Invalid time string 'abc'."},
		"While Bad On Limit":               {FAIL, "WHILE option 'on_limit' does not accept value 'maybe'. Valid values are 'PASS' and 'FAIL'."},
		"While Extra Condition":            {FAIL, "WHILE accepts only one condition, got 2 conditions 'True' and 'extra'."},
		"While Empty":                      {FAIL, "WHILE loop cannot be empty."},
		"While Bad Condition":              {FAIL, "Invalid WHILE loop condition: Evaluating expression '$nonexisting' failed"},
		"While Continue On Failure":        {FAIL, "Several failures occurred:\n\n1) w\n\n2) w\n\n3) WHILE loop was aborted"},
		"Try Bad Pattern Type":             {FAIL, "EXCEPT option 'type' does not accept value 'bogus'. Valid values are 'GLOB', 'REGEXP', 'START' and 'LITERAL'."},
		"Try Bad Regexp":                   {FAIL, "Invalid regular expression '('"},
		"Try Except Fails":                 {FAIL, "second"},
		"Try Else Fails":                   {FAIL, "else failed"},
		"Try Finally Fails":                {FAIL, "finally failed"},
		"Try Skip Not Caught":              {SKIP, "skipping"},
		"If Missing Condition":             {FAIL, "IF must have a condition."},
		"Inline If Errors":                 {FAIL, "IF branch cannot be empty."},
		"Inline If Nested":                 {FAIL, "Inline IF cannot be nested."},
		"Inline If Missing Else Condition": {FAIL, "ELSE IF must have a condition."},
		"Inline If Empty Else":             {FAIL, "ELSE branch cannot be empty."},
		"Group Bad Name":                   {FAIL, "Variable '${missing}' not found."},
		"Var Errors":                       {FAIL, "VAR option 'scope' does not accept value 'bogus'. Valid values are 'LOCAL', 'TEST', 'TASK', 'SUITE', 'SUITES' and 'GLOBAL'."},
		"Var Bad Name":                     {FAIL, "Invalid variable name 'bad'."},
		"Var No Name":                      {FAIL, "Invalid variable name ''."},
		"Var Bad Value":                    {FAIL, "Variable '${missing}' not found."},
		"Return Outside":                   {FAIL, "RETURN is not allowed in this context."},
		"Break Args":                       {FAIL, "BREAK does not accept arguments, got 'x'."},
		"Continue Args":                    {FAIL, "CONTINUE does not accept arguments, got 'x'."},
		"Unknown Setting In Test":          {FAIL, "Non-existing setting 'Bogus'."},
		"Setting In Body":                  {FAIL, "Non-existing setting 'Unknown'."},
		"Invalid Assign":                   {FAIL, "Assignment can contain only one list variable."},
		"Invalid Assign Dict":              {FAIL, "Dictionary variable cannot be assigned with other variables."},
		"Assign Too Few For List":          {FAIL, "Cannot set variables: Expected 2 or more return values, got 1."},
		"Assign Non List":                  {FAIL, "Cannot set variables: Expected list-like value, got integer."},
		"Assign Bad List":                  {FAIL, "Setting variable '@{a}' failed: Expected list-like value, got integer."},
		"Assign Bad Dict":                  {FAIL, "Setting variable '&{a}' failed: Expected dictionary-like value, got integer."},
		"Item Assign Out Of Range":         {FAIL, "Setting value to list variable '${l}' at index [5] failed: IndexError: list assignment index out of range"},
		"Item Assign Bad Index":            {FAIL, "Setting value to list variable '${l}' at index [x] failed: TypeError: list indices must be integers or slices, not str"},
		"Item Assign Not Container":        {FAIL, "Variable '${s}' is integer and does not support item assignment."},
		"Item Assign Missing":              {FAIL, "Variable '${missing}' not found."},
		"Conflict":                         {FAIL, "Multiple keywords with name 'Same Name' found."},
		"Library Conflict":                 {PASS, ""},
		"Named Duplicate":                  {PASS, ""},
		"Named Then Positional":            {FAIL, "Keyword 'Two Args' got positional argument after named arguments."},
		"Named Unknown":                    {PASS, ""},
		"Named Conflict With Positional":   {FAIL, "Keyword 'Two Args' got multiple values for argument 'a'."},
		"Missing Value For Arg":            {FAIL, "Keyword 'Two Args' expected 2 arguments, got 1."},
		"Varargs Errors":                   {FAIL, "Cannot have multiple varargs."},
		"Embedded With Args":               {FAIL, "Keyword 'Embedded ${x} Thing' expected 0 arguments, got 1."},
		"Embedded Conflict":                {PASS, ""},
		"Keyword Bad Timeout":              {FAIL, "Setting keyword timeout failed: Invalid time string 'nonsense'."},
		"Keyword Setup Fails":              {FAIL, "kw setup failed"},
		"Keyword Teardown Only Fails":      {FAIL, "Keyword teardown failed:\nkw td"},
		"Stop On Failure Tag":              {FAIL, "stop here"},
		"Recursive Continue":               {FAIL, "Several failures occurred:\n\n1) one\n\n2) two"},
		"Bad Timeout":                      {FAIL, "Setting test timeout failed: Invalid time string 'nonsense'."},
		"Old Return Bad":                   {FAIL, "Variable '${missing}' not found."},
		"Teardown Pass Execution":          {PASS, ""},
		"Teardown Skip":                    {SKIP, "td skip"},
		"Failure Then Teardown Skip":       {SKIP, "Skipped in teardown:\ntd skip\n\nEarlier message:\nbody"},
		"Skip Then Teardown Fail":          {SKIP, "skipped\n\nAlso teardown failed:\ntd fail"},
		"Run Keyword If Timeout Teardown":  {FAIL, "Test timeout 10 milliseconds exceeded."},
		"Continue In Teardown Keyword":     {FAIL, "Teardown failed:\nSeveral failures occurred:\n\n1) one\n\n2) two"},
		"Variable Keyword Name":            {FAIL, "No keyword with name 'via variable' found."},
		"Exit Fail":                        {FAIL, "x"},
	})
}

func TestBuildErrorsAndOptions(t *testing.T) {
	dir := t.TempDir()
	write := func(name, content string) string {
		p := filepath.Join(dir, name)
		os.MkdirAll(filepath.Dir(p), 0o755)
		os.WriteFile(p, []byte(content), 0o600)
		return p
	}
	if _, err := Build([]string{filepath.Join(dir, "missing.robot")}, BuildOptions{}); err == nil || !strings.Contains(err.Error(), "does not exist") {
		t.Fatalf("missing path: %v", err)
	}
	empty := write("empty.robot", "*** Keywords ***\nK\n    No Operation\n")
	if _, err := Build([]string{empty}, BuildOptions{}); err == nil || !strings.Contains(err.Error(), "contains no tests") {
		t.Fatalf("empty suite: %v", err)
	}
	bad := write("bad.robot", "*** Bogus ***\n")
	if _, err := Build([]string{bad}, BuildOptions{}); err == nil {
		t.Fatal("bad section accepted")
	}
	// Like Robot Framework, structural errors fail the test, not the build.
	unclosed := write("unclosed.robot", "*** Test Cases ***\nT\n    IF    True\n        Log    x\n")
	if s, err := Build([]string{unclosed}, BuildOptions{}); err != nil || s.Tests[0].Body[0].Error != "IF must have closing END." {
		t.Fatalf("unclosed IF: %v", err)
	}
	a := write("multi/a_tests.robot", "*** Tasks ***\nTask A\n    No Operation\n")
	b := write("multi/b.txt", "*** Test Cases ***\nT\n    No Operation\n")
	rpa := false
	s, err := Build([]string{a, b}, BuildOptions{Extensions: []string{".robot", "txt"}, Name: "Custom", RPA: &rpa})
	if err != nil {
		t.Fatal(err)
	}
	if s.Name != "Custom" || len(s.Suites) != 2 || s.Suites[0].RPA {
		t.Fatalf("multi build: %s %d", s.Name, len(s.Suites))
	}
	s, err = Build([]string{a, b}, BuildOptions{})
	if err != nil || s.Name != "A Tests & B" {
		t.Fatalf("combined name: %v %v", s, err)
	}
	write("init/__init__.robot", "*** Test Cases ***\nT\n    Log    x\n")
	write("init/x.robot", "*** Test Cases ***\nT\n    Log    x\n")
	if _, err := Build([]string{filepath.Join(dir, "init")}, BuildOptions{}); err == nil || !strings.Contains(err.Error(), "Initialization file") {
		t.Fatalf("init with tests: %v", err)
	}
	if _, err := ParseResource("r.resource", "*** Test Cases ***\nT\n    Log    x\n"); err == nil {
		t.Fatal("resource with tests accepted")
	}
	if rf, err := ParseResource("r.resource", "*** Keywords ***\nK\n    IF    True\n"); err != nil || rf.Keywords[0].Body[0].Error != "Multiple errors:\n- IF branch cannot be empty.\n- IF must have closing END." {
		t.Fatalf("resource keyword with unclosed IF: %v", err)
	}
	s2, err := ParseSuite("x_y.robot", "*** Test Cases ***\nT\n    No Operation\n")
	if err != nil || s2.Name != "X Y" {
		t.Fatalf("ParseSuite: %v %v", s2, err)
	}
	for in, want := range map[string]string{"01__my_tests.robot": "My Tests", "Mixed_Case.robot": "Mixed Case", "__x.robot": "X", "test2a.robot": "Test2A"} {
		if got := NameFromPath(in); got != want {
			t.Errorf("NameFromPath(%s)=%s", in, got)
		}
	}
	write("skipdir/.hidden.robot", "*** Test Cases ***\nT\n    No Operation\n")
	write("skipdir/_private.robot", "*** Test Cases ***\nT\n    No Operation\n")
	write("skipdir/sub/empty.robot", "*** Keywords ***\nK\n    No Operation\n")
	write("skipdir/real.robot", "*** Test Cases ***\nT\n    No Operation\n")
	s3, err := Build([]string{filepath.Join(dir, "skipdir")}, BuildOptions{})
	if err != nil || s3.TestCount() != 1 {
		t.Fatalf("dir filtering: %v", err)
	}
	if !IsAssignTarget("${x}=") || IsAssignTarget("x") {
		t.Fatal("IsAssignTarget")
	}
}

func TestRunnerAPIs(t *testing.T) {
	s, err := ParseSuite("api.robot", "*** Test Cases ***\nT\n    No Operation\n")
	if err != nil {
		t.Fatal(err)
	}
	s.ID = "s1"
	var buf bytes.Buffer
	r := NewRunner(Options{Console: &buf, LogLevel: "DEBUG:INFO"})
	res := r.Run(s)
	if res.Status != PASS || r.Errors() != nil || r.Resolver() == nil || r.Scopes() == nil {
		t.Fatal("api run failed")
	}
	if res.Tests[0].LongName() != "Api.T" {
		t.Fatalf("long name %s", res.Tests[0].LongName())
	}
	if v, err := r.RunKeyword("BuiltIn.Set Variable", []any{"x"}); err != nil || v != "x" {
		t.Fatalf("RunKeyword: %v %v", v, err)
	}
	if v, err := r.RunKeywordRaw("Catenate", []string{"a", "b"}); err != nil || v != "a b" {
		t.Fatalf("RunKeywordRaw: %v %v", v, err)
	}
	if _, err := r.RunKeyword("Nope", nil); err == nil {
		t.Fatal("unknown keyword")
	}
	b := &Bound{Values: map[string]any{"a": nil, "b": int64(1)}, given: map[string]bool{"b": true}}
	if _, ok := b.OptStr("a"); ok {
		t.Fatal("OptStr nil")
	}
	if v, ok := b.OptStr("b"); !ok || v != "1" || !b.Given("b") || b.Str("a") != "" {
		t.Fatal("bound helpers")
	}
	if FormatAssigned('@', pyexpr.NewList("a", "b")) != "[ a | b ]" || !GlobMatch("a*", "abc") {
		t.Fatal("helpers")
	}
	if Fail("x %d", 1).Error() != "x 1" {
		t.Fatal("Fail")
	}
	if lengths([][]any{{1}}) != "1" || lengths(nil) != "" {
		t.Fatal("lengths")
	}
	e := &ExecError{Message: "m"}
	if asExec(e) != e || asExec(nil) != nil || asExec(os.ErrNotExist).Message == "" {
		t.Fatal("asExec")
	}
	for _, v := range []any{"x", int64(1), 1.5, true, nil, pyexpr.NewDict(), []byte("x"), pyexpr.NewList()} {
		if typeName(v) == "" {
			t.Fatal("typeName")
		}
	}
	if !IsTruthy("yes") || IsTruthy("off") || IsTruthy(int64(0)) {
		t.Fatal("IsTruthy")
	}
	for spec, want := range map[string]int{"a, b='x', *c, d=None, **e": 2} {
		s := ParseLibSpec(spec)
		if len(s.Positional) != want || s.Defaults["b"] != "x" || s.VarArgs != "c" || s.KwArgs != "e" || len(s.NamedOnly) != 1 {
			t.Fatalf("spec %+v", s)
		}
	}
	if _, err := UserSpec([]string{"bad"}); err == nil {
		t.Fatal("bad user spec")
	}
	if _, err := UserSpec([]string{"${a}=1", "${b}"}); err == nil {
		t.Fatal("non-default after default")
	}
	if _, err := UserSpec([]string{"%{a}"}); err == nil {
		t.Fatal("env var argument")
	}
	if _, err := UserSpec([]string{"&{kw}", "@{v}"}); err == nil {
		t.Fatal("varargs after kwargs")
	}
	if _, err := ToInteger("x", int64(5)); err == nil {
		t.Fatal("bad int with base")
	}
	if n, _ := ToInteger("+0b101", nil); n != 5 {
		t.Fatal("binary prefix")
	}
	if _, err := ToNumber("1.5", "x"); err == nil {
		t.Fatal("bad precision")
	}
	if v, _ := ToNumber(true, nil); v != 1 {
		t.Fatal("bool number")
	}
	for _, c := range [][3]string{{"1", "int", ""}, {"1", "float", ""}, {"x", "str", ""}, {"[1]", "list", ""}, {"{}", "dict", ""}} {
		if _, _, err := typeConvertCompare(c[0], c[0], "", c[1], false, true); err != nil {
			t.Errorf("types=%s: %v", c[1], err)
		}
	}
	if _, _, err := typeConvertCompare("1", "1", "int", "", true, false); err == nil {
		t.Error("type=int accepted a string first value")
	}
	if _, _, err := typeConvertCompare(int64(1), "1", "AUTO", "", true, false); err != nil {
		t.Error(err)
	}
	if _, _, err := typeConvertCompare(1, 1, "int", "int", true, true); err == nil {
		t.Error("both type and types accepted")
	}
	if _, _, err := typeConvertCompare(1, 1, "bad", "", true, false); err == nil {
		t.Error("bad type accepted")
	}
	if !includeValues(true) || includeValues("no values") {
		t.Fatal("includeValues")
	}
	if splitLinesKeep("") != nil || rangeStr(0) != "0,0" || rangeStr(1) != "1" {
		t.Fatal("diff helpers")
	}
}
