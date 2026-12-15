package running

import (
	"strings"
	"testing"
)

const failuresParitySuite = `*** Test Cases ***
Html Continuable
    Run Keyword And Continue On Failure    Fail    *HTML* <b>bold</b>
    Fail    <i>plain</i>

Html Teardown
    Fail    plain <x>
    [Teardown]    Fail    *HTML* <b>td</b>

Html Setup
    [Setup]    Fail    *HTML* <b>setup</b>
    No Operation

Html Body Plain Teardown
    Fail    *HTML* <b>body</b>
    [Teardown]    Fail    <td>

Return From Keyword Values
    ${a} =    Rfk Single
    Should Be Equal    ${a}    value
    ${none} =    Rfk Empty
    Should Be Equal    ${none}    ${None}
    @{list} =    Rfk List
    Should Be Equal    ${list}    ${{['x', 'y']}}
    ${b} =    Rfk If
    Should Be Equal    ${b}    yes

Return From Keyword Bad Variable
    Rfk Bad

Return Outside Keyword
    Return From Keyword    x

Return With Earlier Failure In Loop
    ${r} =    Rfk Loop
    Log    ${r}

Keyword Timeout In Teardown Continues
    No Operation
    [Teardown]    Outer Timeout

Structure Error Stops Teardown
    No Operation
    [Teardown]    Broken Keyword

*** Keywords ***
Rfk Single
    Return From Keyword    value
    Fail    not here

Rfk Empty
    Return From Keyword

Rfk List
    @{l} =    Create List    x    y
    Return From Keyword    @{l}

Rfk If
    Return From Keyword If    False    ${not resolved}
    Return From Keyword If    True    yes

Rfk Bad
    Return From Keyword    ${missing}

Rfk Loop
    FOR    ${i}    IN    1    2
        Run Keyword And Continue On Failure    Fail    earlier
        Return From Keyword    done
    END

Outer Timeout
    Inner Timeout
    Fail    after timeout

Inner Timeout
    [Timeout]    10ms
    Sleep    1s

Broken Keyword
    IF    True
        No Operation
    Fail    not executed
`

func TestFailuresParity(t *testing.T) {
	got := runSource(t, failuresParitySuite, Options{}, nil)
	want := map[string]struct{ status, msg string }{
		"Html Continuable":                      {FAIL, "*HTML* Several failures occurred:\n\n1) <b>bold</b>\n\n2) &lt;i&gt;plain&lt;/i&gt;"},
		"Html Teardown":                         {FAIL, "*HTML* plain &lt;x&gt;\n\nAlso teardown failed:\n<b>td</b>"},
		"Html Setup":                            {FAIL, "*HTML* Setup failed:\n<b>setup</b>"},
		"Html Body Plain Teardown":              {FAIL, "*HTML* <b>body</b>\n\nAlso teardown failed:\n&lt;td&gt;"},
		"Return From Keyword Values":            {PASS, ""},
		"Return From Keyword Bad Variable":      {FAIL, "Replacing variables from keyword return value failed: Variable '${missing}' not found."},
		"Return Outside Keyword":                {FAIL, "Invalid 'RETURN' usage."},
		"Return With Earlier Failure In Loop":   {FAIL, "earlier"},
		"Keyword Timeout In Teardown Continues": {FAIL, "Teardown failed:\nSeveral failures occurred:\n\n1) Keyword timeout 10 milliseconds exceeded.\n\n2) after timeout"},
		"Structure Error Stops Teardown":        {FAIL, "Teardown failed:\nIF must have closing END."},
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
