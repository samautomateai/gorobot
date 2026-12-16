*** Settings ***
Test Setup        Log    default setup
Test Teardown     Log    default teardown
Test Timeout      1 minute

*** Variables ***
@{NUMBERS}        1    2    3
&{CONFIG}         host=localhost    port=${8080}

*** Test Cases ***
Override Setup With None
    [Setup]    NONE
    [Teardown]    NONE
    No Operation

Template With Named Arguments
    [Template]    Template Keyword
    first=a    second=b
    second=d    first=c

Template Failing Row Messages
    [Template]    Should Be True
    1 == 1
    1 == 2
    2 == 3

Embedded Regex Arguments
    Check value 123
    Check value abc

Embedded With Variable Argument
    ${v}=    Set Variable    42
    Check value ${v}

List And Dict Expansion In Calls
    ${r}=    Sum Three    @{NUMBERS}
    Should Be Equal    ${r}    ${6}
    ${r}=    Connect    &{CONFIG}
    Should Be Equal    ${r}    localhost:8080

Nested Teardown Failures
    Outer With Teardown

Expect Error With Continuable
    Run Keyword And Expect Error    soft*    Run Keyword And Continue On Failure    Fail    soft error

Set Suite Variable For Children
    Set Suite Variable    ${CHILD_VISIBLE}    yes    children=True
    Should Be Equal    ${CHILD_VISIBLE}    yes

Return Value From Try
    ${r}=    Keyword Returning From Try
    Should Be Equal    ${r}    from try

Return In Finally Not Reached
    ${r}=    Keyword With Finally
    Should Be Equal    ${r}    body

Should Be Equal Ignore Case Lists
    Should Be Equal    ${{['A', 'B']}}    ${{['a', 'b']}}    ignore_case=True

Get Length Of Dict
    ${len}=    Get Length    ${CONFIG}
    Should Be Equal    ${len}    ${2}

Catenate With Empty
    ${c}=    Catenate    a    ${EMPTY}    b
    Should Be Equal    ${c}    a  b

Convert To Integer Float String
    Convert To Integer    1.5

Variable In Keyword Name Error
    ${kw}=    Set Variable    Missing Dynamic Keyword
    Run Keyword    ${kw}

Fail In Test Setup Keyword Args
    [Setup]    Log    ${undefined setup var}
    No Operation

Pass Execution In Keyword Then Teardown
    Keyword Passing Execution
    Fail    not reached

Skip In Teardown After Pass
    No Operation
    [Teardown]    Skip    teardown skip

Long Error Message
    Fail    ${{'x' * 50}}

While With Break In Inline If
    ${i}=    Set Variable    ${0}
    WHILE    True
        ${i}=    Evaluate    $i + 1
        IF    $i >= 3    BREAK
    END
    Should Be Equal    ${i}    ${3}

Should Contain With Numbers
    ${l}=    Create List    ${1}    ${2}
    Should Contain    ${l}    ${1}
    Should Contain    ${l}    1

*** Keywords ***
Template Keyword
    [Arguments]    ${first}    ${second}
    Log    ${first}${second}

Check value ${value:\d+}
    Should Match Regexp    ${value}    ^\\d+$

Check value ${value}
    Should Be Equal    ${value}    abc

Sum Three
    [Arguments]    ${a}    ${b}    ${c}
    ${s}=    Evaluate    int($a) + int($b) + int($c)
    RETURN    ${s}

Connect
    [Arguments]    ${host}    ${port}
    RETURN    ${host}:${port}

Outer With Teardown
    Inner With Teardown
    [Teardown]    Fail    outer teardown

Inner With Teardown
    Fail    inner body
    [Teardown]    Fail    inner teardown

Keyword Returning From Try
    TRY
        RETURN    from try
    EXCEPT
        RETURN    from except
    END
    RETURN    after

Keyword With Finally
    TRY
        ${r}=    Set Variable    body
    FINALLY
        Log    finally
    END
    RETURN    ${r}

Keyword Passing Execution
    Pass Execution    passed in keyword
