package running

import "testing"

func init() {
	RegisterLibrary("UnitCustomLib", func(r *Runner, args []any) (*Library, error) {
		return NewLibrary("UnitCustomLib", false, []*LibKeyword{
			{Name: "Should Be Empty", Spec: ParseLibSpec("item"), Run: func(r *Runner, a *Bound) (any, error) { return "custom", nil }},
			{Name: "Custom ${what} thing", Spec: ParseLibSpec("what, extra=x"), Run: func(r *Runner, a *Bound) (any, error) { return a.Str("what") + a.Str("extra"), nil }},
			{Name: "Dupe", Spec: ParseLibSpec(""), Run: func(r *Runner, a *Bound) (any, error) { return nil, nil }},
			{Name: "dupe", Spec: ParseLibSpec(""), Run: func(r *Runner, a *Bound) (any, error) { return nil, nil }},
			{Name: "Too ${a} ${b}", Spec: ParseLibSpec("a"), Run: func(r *Runner, a *Bound) (any, error) { return nil, nil }},
		}), nil
	})
}

// Mirrors KeywordStore resolution rules (see namespace.go).
func TestKeywordResolutionOrder(t *testing.T) {
	src := `*** Settings ***
Library    UnitCustomLib
Library    UnitCustomLib    AS    Str
Resource    one.resource
Resource    two.resource

*** Test Cases ***
Custom Library Wins Over Standard
    ${r}=    Should Be Empty    x
    Should Be Equal    ${r}    custom
Explicit Standard Name
    BuiltIn.Should Be Empty    ${EMPTY}
Explicit Alias Name
    ${r}=    Str.Custom alias thing
    Should Be Equal    ${r}    aliasx
Library Embedded
    ${r}=    UnitCustomLib.Custom big thing    !
    Should Be Equal    ${r}    big!
Library Embedded Too Many
    UnitCustomLib.Custom big thing    1    2
Duplicate Library Keyword
    UnitCustomLib.Dupe
Resources Conflict
    Shared
Explicit Resource
    one.Shared
Public Wins Over Private
    Maybe Private
Same File Wins
    Calls Same File
Suite File Wins
    Everywhere
Embedded In Resources Conflict
    Emb x-y
Explicit Embedded Conflict
    one.Emb x-y
BDD Prefix
    Given Everywhere
    And one.Shared
Missing Owner
    nope.Shared
Search Order Persists For The Suite
    Set Library Search Order    two
    Shared
    Emb x-y

*** Keywords ***
Everywhere
    No Operation
`
	files := map[string]string{
		"one.resource": "*** Keywords ***\nShared\n    Fail    one\nMaybe Private\n    [Tags]    robot:private\n    Fail    private\nCalls Same File\n    Helper\nHelper\n    No Operation\nEverywhere\n    Fail    resource\nEmb ${a}-${b}\n    No Operation\n",
		"two.resource": "*** Keywords ***\nShared\n    No Operation\nMaybe Private\n    No Operation\nHelper\n    Fail    other file\nEmb ${a}-${b}\n    No Operation\n",
	}
	got := runSource(t, src, Options{}, files)
	check(t, got, map[string]outcome{
		"Custom Library Wins Over Standard":   {FAIL, "Multiple keywords with name 'Should Be Empty' found. Give the full name of the keyword you want to use:\n    BuiltIn.Should Be Empty\n    Str.Should Be Empty\n    UnitCustomLib.Should Be Empty"},
		"Explicit Standard Name":              {PASS, ""},
		"Explicit Alias Name":                 {PASS, ""},
		"Library Embedded":                    {PASS, ""},
		"Library Embedded Too Many":           {FAIL, "Keyword 'UnitCustomLib.Custom ${what} thing' expected 0 to 1 arguments, got 2."},
		"Duplicate Library Keyword":           {FAIL, "Keyword with same name defined multiple times."},
		"Resources Conflict":                  {FAIL, "Multiple keywords with name 'Shared' found. Give the full name of the keyword you want to use:\n    one.Shared\n    two.Shared"},
		"Explicit Resource":                   {FAIL, "one"},
		"Search Order Persists For The Suite": {PASS, ""},
		"Public Wins Over Private":            {PASS, ""},
		"Same File Wins":                      {PASS, ""},
		"Suite File Wins":                     {PASS, ""},
		"Embedded In Resources Conflict":      {FAIL, "Multiple keywords matching name 'Emb x-y' found:\n    one.Emb ${a}-${b}\n    two.Emb ${a}-${b}"},
		"Explicit Embedded Conflict":          {PASS, ""},
		"BDD Prefix":                          {FAIL, "one"},
		"Missing Owner":                       {FAIL, "No keyword with name 'nope.Shared' found."},
	})
}
