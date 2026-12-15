package running

import (
	"strings"
	"testing"
)

const variablesParitySuite = `*** Settings ***
Suite Setup       Setup Vars
Suite Teardown    Check Suite Message

*** Variables ***
${SEP}            SEPARATOR=-    a    b
@{L}              1    2
${JOIN}           SEPARATOR=+    0    @{L}
&{BAD}            a=1    bad    worse
&{UNHASHABLE}     ${L}=x

*** Test Cases ***
Joined
    Should Be Equal    ${SEP}    a-b
    Should Be Equal    ${JOIN}    0+1+2
    Variable Should Not Exist    ${SUITE TEST}
    Variable Should Not Exist    ${BAD}
    Variable Should Not Exist    ${UNHASHABLE}
    Should Be Equal    ${OPTIONS.console_width}    ${78}
    Should Be Equal    ${PREV TEST NAME}    ${EMPTY}

Prev Test
    Should Be Equal    ${PREV TEST NAME}    Joined
    Should Be Equal    ${PREV TEST STATUS}    PASS

Var Options
    VAR    ${a}    x    y    separator=-    scope=TEST
    Should Be Equal    ${a}    x-y
    VAR    @{b}    x    separator=y
    Should Be Equal    ${b}    ${{['x', 'separator=y']}}

Var Bad Scope Variable
    VAR    ${a}    x    scope=${{'nope'}}

Var Bad Scope
    VAR    ${a}    x    scope=nope

Var Missing Name Variable
    VAR    ${a ${missing}}    x

Var Bad Dict
    VAR    &{d}    x    y

Var Empty Scalar In Suite Scope
    VAR    ${e}    scope=SUITE
    Should Be Equal    ${e}    ${EMPTY}

Keyword Status
    Status Keyword

Keyword Status Failing
    Failing Status Keyword

Unresolved Doc
    [Documentation]    Has ${missing} and ${SEP}
    Should Be Equal    ${TEST DOCUMENTATION}    Has \${missing} and a-b

*** Keywords ***
Setup Vars
    VAR    ${SUITE TEST}    x    scope=test
    Set Test Variable    ${SUITE TEST 2}    y
    Should Be Equal    ${SUITE TEST}    x

Check Suite Message
    Should Contain    ${SUITE MESSAGE}    tests, 

Status Keyword
    No Operation
    [Teardown]    Check Status    PASS    ${EMPTY}

Failing Status Keyword
    Fail    oops
    [Teardown]    Check Status    FAIL    oops

Check Status
    [Arguments]    ${status}    ${message}
    Should Be Equal    ${KEYWORD STATUS}    ${status}
    Should Be Equal    ${KEYWORD MESSAGE}    ${message}
`

func TestVariablesParity(t *testing.T) {
	got := runSource(t, variablesParitySuite, Options{}, nil)
	want := map[string]struct{ status, msg string }{
		"Joined":                          {PASS, ""},
		"Prev Test":                       {PASS, ""},
		"Var Options":                     {PASS, ""},
		"Var Bad Scope Variable":          {FAIL, "Invalid VAR scope: Value 'nope' is not accepted. Valid values are 'LOCAL', 'TEST', 'TASK', 'SUITE', 'SUITES' and 'GLOBAL'."},
		"Var Bad Scope":                   {FAIL, "VAR option 'scope' does not accept value 'nope'."},
		"Var Missing Name Variable":       {FAIL, "Setting variable '${a ${missing}}' failed: Variable '${missing}' not found."},
		"Var Bad Dict":                    {FAIL, "Multiple errors:\n- Invalid dictionary variable item 'x'."},
		"Var Empty Scalar In Suite Scope": {PASS, ""},
		"Keyword Status":                  {PASS, ""},
		"Keyword Status Failing":          {FAIL, "oops"},
		"Unresolved Doc":                  {PASS, ""},
	}
	for name, w := range want {
		tr := got[name]
		if tr == nil {
			t.Errorf("%s missing", name)
			continue
		}
		if tr.Status != w.status || !strings.HasPrefix(tr.Message, w.msg) {
			t.Errorf("%s: got %s %q, want %s %q", name, tr.Status, tr.Message, w.status, w.msg)
		}
	}
}
