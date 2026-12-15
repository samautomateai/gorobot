*** Settings ***
Documentation     Variable finders: numbers, EMPTY, inline Python, extended syntax and recommendations.

*** Variables ***
${STRING}         value
@{LIST}           a    b
&{DICTIONARY}     key=value
${SIMILAR VAR 1}    1
${SIMILAR VAR 2}    2

*** Test Cases ***
Number Variables
    Should Be Equal    ${ - 2 }    ${-2}
    Should Be Equal    ${0 X A}    ${10}
    Should Be Equal    ${1_000}    ${1000}
    Should Be Equal    ${0b1_0}    ${2}
    Should Be Equal    ${1e3}    ${1000.0}
    Should Be True    ${inf} > 10**100
    Should Be True    ${-INF} < 0
    Should Be True    $nan != $nan

Empty Variables
    Should Be Equal    ${EMPTY}    ${{''}}
    Should Be Equal    ${{len(@{EMPTY})}}    ${0}
    Should Be Equal    ${{len(&{EMPTY})}}    ${0}
    ${d} =    Create Dictionary    &{EMPTY}
    Should Be Equal    ${{len($d)}}    ${0}

Recommendations
    [Documentation]    FAIL Several failures occurred:
    ...
    ...    1) Variable '${STRENG}' not found. Did you mean:\n    ${STRING}
    ...
    ...    2) Variable '@{GIST}' not found. Did you mean:\n    @{LIST}
    ...
    ...    3) Variable '&{DICTIONRY}' not found. Did you mean:\n    &{DICTIONARY}
    ...
    ...    4) Variable '${SIMILAR VAR}' not found. Did you mean: ...
    Run Keyword And Continue On Failure    Log    ${STRENG}
    Run Keyword And Continue On Failure    Log    @{GIST}
    Run Keyword And Continue On Failure    Log    &{DICTIONRY}
    Run Keyword And Continue On Failure    Log    ${SIMILAR VAR}
    Run Keyword And Continue On Failure    Log    ${nothing like this at all}

Extended Variable Errors
    [Documentation]    FAIL Several failures occurred: ...
    Run Keyword And Continue On Failure    Log    ${STRINGG.upper()}
    Run Keyword And Continue On Failure    Log    ${SPACVE * 5}
    Run Keyword And Continue On Failure    Log    ${STRING.nope}
    Should Be Equal    ${STRING.upper()}    VALUE
    Should Be Equal    ${SPACE * 3}    ${{'   '}}

Inline Python Errors
    [Documentation]    FAIL Several failures occurred: ...
    Run Keyword And Continue On Failure    Log    ${{$STRENG}}
    Run Keyword And Continue On Failure    Log    ${{nope_name}}
    Run Keyword And Continue On Failure    Log    ${{ 1/0 }}
    Run Keyword And Continue On Failure    Log    ${{}}
    Run Keyword And Continue On Failure    Evaluate    'a' + 1

Environment Variable Not Found
    [Documentation]    FAIL Environment variable '%{GOROBOT_SURELY_UNSET_VARIABLE_X}' not found.
    Log    %{GOROBOT_SURELY_UNSET_VARIABLE_X}

Dictionaries Are Dot Accessible Only As DotDicts
    [Documentation]    FAIL Resolving variable '${plain.key}' failed: AttributeError: 'dict' object has no attribute 'key'
    &{dot} =    Evaluate    {'key': {'nested': 'value'}}
    Should Be Equal    ${dot.key.nested}    value
    ${created} =    Create Dictionary    a=1
    Should Be Equal    ${created.a}    1
    ${plain} =    Evaluate    {'key': 'value'}
    Log    ${plain.key}

Assignment Errors
    [Documentation]    FAIL Several failures occurred: ...
    ${tuple} =    Evaluate    (1, 2)
    ${list} =    Create List    1    2
    Run Keyword And Continue On Failure    Assign To Tuple    ${tuple}
    Run Keyword And Continue On Failure    Assign Out Of Range    ${list}
    Run Keyword And Continue On Failure    Assign Bad Index    ${list}
    Run Keyword And Continue On Failure    Assign Non List
    Run Keyword And Continue On Failure    Assign Non Dict
    Run Keyword And Continue On Failure    Assign Many From String
    @{none} =    No Operation
    Should Be Equal    ${none}    ${{[]}}
    &{none} =    No Operation
    Should Be Equal    ${none}    ${{{}}}
    ${a}    ${b} =    No Operation
    Should Be Equal    ${a}-${b}    None-None

Invalid Assignments
    [Documentation]    FAIL Multiple errors:
    ...    - Assign mark '=' can be used only with the last variable.
    ...    - Assignment can contain only one list variable.
    @{a} =    ${b}    @{c} =    Fail    Not executed

*** Keywords ***
Assign To Tuple
    [Arguments]    ${tuple}
    ${tuple}[0] =    Set Variable    x

Assign Out Of Range
    [Arguments]    ${list}
    ${list}[5] =    Set Variable    x

Assign Bad Index
    [Arguments]    ${list}
    ${list}[x] =    Set Variable    x

Assign Non List
    @{x} =    Set Variable    ${42}

Assign Non Dict
    &{x} =    Set Variable    text

Assign Many From String
    ${a}    ${b} =    Set Variable    ab
