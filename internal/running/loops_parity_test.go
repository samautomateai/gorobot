package running

import (
	"strings"
	"testing"
)

const loopsParitySuite = `*** Variables ***
${LIMIT}          3

*** Test Cases ***
While Count Limit
    WHILE    True    limit=${LIMIT}
        No Operation
    END

While Limit Pass
    WHILE    True    limit=2 times    on_limit=pass
        No Operation
    END

While Limit Message
    WHILE    True    limit=1x    on_limit_message=Custom ${LIMIT}
        No Operation
    END

While Time Limit
    WHILE    True    limit=0.05s
        No Operation
    END

While No Limit Break
    ${i} =    Set Variable    ${0}
    WHILE    limit=NONE
        ${i} =    Evaluate    $i + 1
        IF    $i > 3    BREAK
    END

While Invalid Limit
    WHILE    True    limit=-1
        No Operation
    END

While Invalid Limit Variable
    WHILE    True    limit=${nope}
        No Operation
    END

While Invalid On Limit
    WHILE    True    limit=1    on_limit=${{'maybe'}}
        No Operation
    END

While Invalid On Limit Message
    WHILE    True    on_limit_message=${nope}
        No Operation
    END

While Invalid Time
    WHILE    True    limit=forever
        No Operation
    END

While Condition Error
    WHILE    ${nope} > 0
        No Operation
    END

While Condition Hint
    ${x} =    Set Variable    x
    WHILE    ${x} == 'x'
        No Operation
    END

While Templated
    [Template]    Log
    WHILE    True
        1
    END

Try Templated
    [Template]    Log
    TRY
        1
    EXCEPT
        2
    END

Except Type Option
    TRY
        Fail    type=glob x
    EXCEPT    type=glob x    type=start
        No Operation
    END

Except Bad Type
    TRY
        Fail    x
    EXCEPT    x    type=${{'Bad'}}
        No Operation
    END

Else If Condition Error
    IF    False
        No Operation
    ELSE IF    1/0
        No Operation
    END

Frange
    @{v} =    Create List
    FOR    ${i}    IN RANGE    0.1    0.3    0.1
        VAR    @{v}    @{v}    ${i}
    END
    Should Be True    $v == [0.1, 0.2]
`

func TestLoopsParity(t *testing.T) {
	got := runSource(t, loopsParitySuite, Options{}, nil)
	want := map[string]struct{ status, msg string }{
		"While Count Limit":              {FAIL, "WHILE loop was aborted because it did not finish within the limit of 3 iterations."},
		"While Limit Pass":               {PASS, ""},
		"While Limit Message":            {FAIL, "Custom 3"},
		"While Time Limit":               {FAIL, "WHILE loop was aborted because it did not finish within the limit of 50 milliseconds."},
		"While No Limit Break":           {PASS, ""},
		"While Invalid Limit":            {FAIL, "Invalid WHILE loop limit: Iteration count must be a positive integer, got '-1'."},
		"While Invalid Limit Variable":   {FAIL, "Invalid WHILE loop limit: Variable '${nope}' not found."},
		"While Invalid On Limit":         {FAIL, "Invalid WHILE loop 'on_limit': Value 'maybe' is not accepted."},
		"While Invalid On Limit Message": {FAIL, "Invalid WHILE loop 'on_limit_message': 'Variable '${nope}' not found."},
		"While Invalid Time":             {FAIL, "Invalid WHILE loop limit: Invalid time string 'forever'."},
		"While Condition Error":          {FAIL, "Invalid WHILE loop condition: Evaluating expression '${nope} > 0' failed: Variable '${nope}' not found."},
		"While Condition Hint":           {FAIL, "Invalid WHILE loop condition: Evaluating expression \"x == 'x'\" failed: NameError"},
		"While Templated":                {FAIL, "WHILE does not support templates."},
		"Try Templated":                  {FAIL, "TRY does not support templates."},
		"Except Type Option":             {PASS, ""},
		"Except Bad Type":                {FAIL, "Invalid EXCEPT pattern type 'Bad'."},
		"Else If Condition Error":        {FAIL, "Invalid ELSE IF condition: Evaluating expression '1/0' failed: ZeroDivisionError"},
		"Frange":                         {PASS, ""},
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
