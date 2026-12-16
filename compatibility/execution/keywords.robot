*** Settings ***
Test Setup        Log    test setup
Test Teardown     Log    test teardown

*** Variables ***
${DEFAULT}        dflt

*** Test Cases ***
Positional And Defaults
    ${r}=    Join Args    a
    Should Be Equal    ${r}    a-dflt
    ${r}=    Join Args    a    b
    Should Be Equal    ${r}    a-b
    ${r}=    Join Args    second=x    first=y
    Should Be Equal    ${r}    y-x

Varargs And Kwargs
    ${r}=    Collect    1    2    3    k=v
    Should Be Equal    ${r}    1|['2', '3']|{'k': 'v'}

Named Only
    ${r}=    Named Only Kw    pos    named=n
    Should Be Equal    ${r}    pos:n

Missing Named Only
    Named Only Kw    pos

Too Many Arguments
    Join Args    a    b    c

Too Few Arguments
    Join Args

Unknown Keyword
    This Keyword Does Not Exist

Case And Space Insensitive
    join_args    x
    JOIN ARGS    x
    joinargs    x

Embedded Arguments
    I add 2 and 3
    Number 42 is even

BDD Prefixes
    Given I add 1 and 1
    When I add 1 and 1
    Then I add 1 and 1
    And I add 1 and 1

Keyword Return Multiple
    ${a}    ${b}=    Two Values
    Should Be Equal    ${a}${b}    xy

Keyword Teardown Runs
    Keyword With Teardown

Keyword Failing With Teardown
    Failing Keyword With Teardown

Run Keyword Variants
    Run Keyword    Log    via run keyword
    Run Keywords    Log    one    AND    Log    two
    Run Keyword If    True    Log    yes    ELSE    Fail    no
    Run Keyword If    False    Fail    no    ELSE IF    True    Log    elseif
    Run Keyword Unless    False    Log    unless
    ${status}=    Run Keyword And Return Status    Fail    x
    Should Be Equal    ${status}    ${False}
    ${status}    ${msg}=    Run Keyword And Ignore Error    Fail    ignored
    Should Be Equal    ${status}:${msg}    FAIL:ignored
    ${err}=    Run Keyword And Expect Error    *boom*    Fail    big boom here
    Should Be Equal    ${err}    big boom here
    Run Keyword And Expect Error    EQUALS:exact    Fail    exact
    Run Keyword And Expect Error    STARTS:Sta    Fail    Start of it
    Repeat Keyword    2 times    Log    repeated
    Wait Until Keyword Succeeds    3x    10ms    Log    ok

Expect Error Mismatch
    Run Keyword And Expect Error    foo    Fail    bar

Expect Error Not Raised
    Run Keyword And Expect Error    foo    Log    fine

Continue On Failure
    Run Keyword And Continue On Failure    Fail    first
    Run Keyword And Continue On Failure    Fail    second
    Log    still running

Continue On Failure Tag
    [Tags]    robot:continue-on-failure
    Fail    one
    Fail    two

Recursion Limit
    Recurse Forever

Keyword Without Body
    Empty Keyword

Set Variable Variants
    ${a}=    Set Variable    single
    ${b}=    Set Variable
    @{c}=    Set Variable    1    2
    Should Be Equal    ${a}    single
    Should Be Equal    ${b}    ${EMPTY}
    Length Should Be    ${c}    2

Keyword Should Exist
    Keyword Should Exist    Join Args
    Keyword Should Exist    BuiltIn.Log

Keyword Should Exist Fails
    Keyword Should Exist    Nope Nope

Full Name Call
    BuiltIn.Log    full name

*** Keywords ***
Join Args
    [Arguments]    ${first}    ${second}=${DEFAULT}
    RETURN    ${first}-${second}

Collect
    [Arguments]    ${a}    @{rest}    &{kw}
    RETURN    ${a}|${rest}|${kw}

Named Only Kw
    [Arguments]    ${p}    @{}    ${named}
    RETURN    ${p}:${named}

I add ${x} and ${y}
    ${r}=    Evaluate    ${x} + ${y}
    Log    ${r}

Number ${n:\d+} is even
    Should Be True    ${n} % 2 == 0

Two Values
    RETURN    x    y

Keyword With Teardown
    Log    body
    [Teardown]    Log    kw teardown

Failing Keyword With Teardown
    Fail    body failed
    [Teardown]    Fail    teardown failed too

Recurse Forever
    Recurse Forever

Empty Keyword
    [Documentation]    nothing
