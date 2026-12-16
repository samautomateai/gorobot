package running

import "testing"

const runKeywordSuite = `*** Variables ***
@{KW AND ARGS}       Log Many    a=1    \${not var}
@{RUN KWS}           Run Keywords    Logging    AND    Not Run
@{EMPTY LIST}
@{IF ARGS}           \${FALSE}    Fail    no    ELSE    Log    else
@{VALUES}            first    second
@{NOT LIST}          x
${NAME}              Log
${OBJ}               ${{[1]}}

*** Test Cases ***
Name From List
    Run Keyword    @{KW AND ARGS}

Escaped And From List
    Run Keyword    @{RUN KWS}

Empty Name List
    Run Keyword    @{EMPTY LIST}

Non String Name
    Run Keyword    ${42}

Name From Variable
    Run Keyword    ${NAME}    hello

Missing Variable In Name
    Run Keyword    ${nonexisting}

Missing Variable In Teardown Name
    No Operation
    [Teardown]    Run Keywords    ${bad}    AND    Log    after

Embedded Object
    Run Keyword    Embedded ${OBJ} here

Run Keyword If Branches
    ${a} =    Run Keyword If    False    Set Variable    1    ELSE IF    True    Set Variable    2    ELSE    Set Variable    3
    Should Be Equal    ${a}    2
    ${b} =    Run Keyword If    False    Set Variable    1    ELSE    Set Variable    3
    Should Be Equal    ${b}    3
    ${c} =    Run Keyword If    False    Set Variable    1
    Should Be Equal    ${c}    ${None}
    Run Keyword If    False    Fail    x    ELSE IF    True

Run Keyword If List Args
    Run Keyword If    True    @{IF ARGS}

Unless
    Run Keyword Unless    False    Log    x
    Run Keyword Unless    True    Fail    x
    Run Keyword Unless    @{EMPTY LIST}

Run Keywords Lists
    Run Keywords    @{EMPTY LIST}    No Operation    @{NOT LIST}

Run Keywords Pass Execution
    Run Keyword And Continue On Failure    Fail    cf
    Run Keywords    Pass Execution    done    AND    Fail    not run

Set Variable If Lists
    ${v} =    Set Variable If    False    @{VALUES}
    Should Be Equal    ${v}    second
    ${w} =    Set Variable If    $VALUES[0] == 'first'    yes    no
    ${x} =    Set Variable If    False    a    True    b
    Should Be Equal    ${x}    b
    ${y} =    Set Variable If    False    a    False    b
    Should Be Equal    ${y}    ${None}
    Set Variable If    True    @{EMPTY LIST}

Set Variable If Not List
    Set Variable If    True    @{NAME}

Repeat Keyword Timed
    Repeat Keyword    10 ms    No Operation
    Repeat Keyword    0 s    No Operation
    Repeat Keyword    0 times    No Operation
    Run Keyword And Continue On Failure    Repeat Keyword    2x    Fail    rep

Repeat Keyword Passes
    Repeat Keyword    3    Pass Execution    stop

*** Keywords ***
Logging
    Log    logging

Embedded ${obj} here
    Should Not Be Equal    ${obj}    ${None}
`

func TestRunKeywordVariants(t *testing.T) {
	got := runSource(t, runKeywordSuite, Options{}, nil)
	want := map[string]outcome{
		"Name From List":                    {PASS, ""},
		"Escaped And From List":             {FAIL, "No keyword with name 'AND' found."},
		"Empty Name List":                   {FAIL, "Keyword name missing: Given arguments ['@{EMPTY LIST}'] resolved to an empty list."},
		"Non String Name":                   {FAIL, "Keyword name must be a string."},
		"Name From Variable":                {PASS, ""},
		"Missing Variable In Name":          {FAIL, "Variable '${nonexisting}' not found."},
		"Missing Variable In Teardown Name": {FAIL, "No keyword with name '${bad}' found."},
		"Embedded Object":                   {PASS, ""},
		"Run Keyword If Branches":           {FAIL, "ELSE IF requires condition and keyword."},
		"Run Keyword If List Args":          {FAIL, "No keyword with name '${FALSE}' found."},
		"Unless":                            {FAIL, "expected at least 2 arguments, got 0."},
		"Run Keywords Lists":                {FAIL, "No keyword with name 'x' found."},
		"Run Keywords Pass Execution":       {FAIL, "cf"},
		"Set Variable If Lists":             {FAIL, "At least one value is required."},
		"Set Variable If Not List":          {PASS, ""},
		"Repeat Keyword Timed":              {FAIL, "rep"},
		"Repeat Keyword Passes":             {PASS, "stop"},
	}
	check(t, got, want)
	if escapeItem("ELSE") != `\ELSE` || escapeItem("a=${b}") != `a\=\${b}` {
		t.Errorf("escapeItem %q %q", escapeItem("ELSE"), escapeItem("a=${b}"))
	}
	if compactTimestr(0) != "0s" || compactTimestr(-90061001000000) != "- 1d 1h 1min 1s 1ms" {
		t.Errorf("compactTimestr %q %q", compactTimestr(0), compactTimestr(-90061001000000))
	}
}
