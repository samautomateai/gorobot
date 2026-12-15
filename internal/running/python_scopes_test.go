package running

import (
	"testing"

	"github.com/samautomateai/gorobot/internal/pybridge"
)

const pythonScopesSuite = `*** Settings ***
Library           Scoped.py
Library           Scoped.py    WITH NAME    Other
Library           helpers.py

*** Test Cases ***
Scoped Instances
    ${first} =    Scoped.Number
    ${again} =    Scoped.Number
    Should Be Equal    ${first}    ${again}
    ${lib} =    Get Library Instance    Scoped
    Should Be Equal    ${lib.number()}    ${first}

Fresh Instance Per Test
    ${n} =    Scoped.Number
    Should Be True    ${n} > 1
    ${other} =    Other.Number
    Should Not Be Equal    ${n}    ${other}

Python Modules In Evaluate
    ${v} =    Evaluate    json.dumps([1])
    Should Be Equal    ${v}    [1]
    ${w} =    Evaluate    textwrap.dedent(' x')    modules=textwrap, xml.dom
    Should Be Equal    ${w}    x
    Run Keyword And Expect Error    *No module named 'no_such_mod_q'*    Evaluate    1    modules=no_such_mod_q
    Run Keyword And Expect Error    *NameError: name 'no_such_mod_q' is not defined nor importable as module    Evaluate    no_such_mod_q
    Run Keyword And Expect Error    *TypeError: This module cannot be imported!    Evaluate    badmod
    ${ns} =    Get User Dict    foo=value
    ${r} =    Evaluate    foo == 'value'    namespace=${ns}
    Should Be True    ${r}
    Run Keyword And Expect Error    *TypeError: globals must be a dict    Evaluate    1    namespace=${3}
    Should Be Equal    ${{os.sep}}    ${{os.path.sep}}
`

const scopedLib = `
class Scoped:
    created = 0
    def __init__(self):
        type(self).created += 1
        self.n = type(self).created
    def number(self):
        return self.n
`

const helpersLib = `
from collections import UserDict

def get_user_dict(**kwargs):
    return UserDict(kwargs)
`

func TestPythonLibraryScopes(t *testing.T) {
	if pybridge.Executable() == "" {
		t.Skip("no Python interpreter")
	}
	got := runSource(t, pythonScopesSuite, Options{}, map[string]string{
		"Scoped.py":  scopedLib,
		"helpers.py": helpersLib,
		"badmod.py":  "raise TypeError('This module cannot be imported!')\n",
	})
	for name, tr := range got {
		if tr.Status != PASS {
			t.Errorf("%s: %s %q", name, tr.Status, tr.Message)
		}
	}
	if len(got) != 3 {
		t.Errorf("got %d tests", len(got))
	}
}
