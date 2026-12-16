*** Settings ***
Documentation     Suite level documentation
...               spanning two rows.
Metadata          Owner    QA team

*** Variables ***
${VERSION}        7
${MULTILINE}      first\nsecond\nthird

*** Test Cases ***
Name With ${VERSION} Variable
    Should Be Equal    ${TEST NAME}    Name With 7 Variable

Documentation Rows
    [Documentation]    First row
    ...    second row
    Should Be Equal    ${TEST DOCUMENTATION}    First row\nsecond row

Suite Documentation Variable
    Should Be Equal    ${SUITE DOCUMENTATION}    Suite level documentation\nspanning two rows.
    Should Be Equal    ${SUITE METADATA}[Owner]    QA team

Nested Keyword Failure
    Outer Keyword

Multiline Mismatch
    Should Be Equal    ${MULTILINE}    first\nSECOND\nthird

Should Be True With Variable Object
    ${list}=    Create List    a
    Should Be True    $list

Should Be True Non String Falsy
    Should Be True    ${0}

Continue Then Hard Failure
    Run Keyword And Continue On Failure    Fail    soft
    Fail    hard
    Log    not reached

Evaluate Dict Access
    &{d}=    Create Dictionary    key=value
    ${v}=    Evaluate    $d['key'] + '!'
    Should Be Equal    ${v}    value!
    ${v2}=    Evaluate    $d.key
    Should Be Equal    ${v2}    value

Return Without Value
    ${r}=    Return Nothing
    Should Be Equal    ${r}    ${None}

Skip On Failure Tag
    [Tags]    robot:skip-on-failure
    Fail    expected failure

Unicode Ünïcödé Näme
    Should Be Equal    äö    äö
    ${len}=    Get Length    ünï
    Should Be Equal    ${len}    ${3}

Numbers In Strings
    Should Be Equal    ${1e3}    ${1000.0}
    Should Be Equal    ${0x10}    ${16}
    Variable Should Not Exist    ${-0x10}
    Should Be True    ${1_000} == 1000

Keyword With Dots In Name
    Keyword.With.Dots

List Variable In Scalar Context
    @{l}=    Create List    a    b
    Should Be Equal    Value: ${l}    Value: ['a', 'b']

Dict Variable In String
    &{d}=    Create Dictionary    a=1
    Should Be Equal    ${d}    ${{{'a': '1'}}}
    Should Be Equal    x${d}    x{'a': '1'}

Should Be Equal Bytes And Floats
    Should Be Equal    ${0.1}    ${0.1}
    ${f}=    Evaluate    0.1 + 0.2
    Should Be Equal As Numbers    ${f}    0.3

Float Mismatch Message
    ${f}=    Evaluate    0.1 + 0.2
    Should Be Equal    ${f}    ${0.3}

None Mismatch Message
    Should Be Equal    ${None}    None

Boolean Mismatch Message
    Should Be Equal    ${True}    True

List Mismatch Message
    ${a}=    Create List    1    2
    ${b}=    Create List    1    3
    Should Be Equal    ${a}    ${b}

Typed Variables
    VAR    ${number: int}    42
    Should Be Equal    ${number}    ${42}
    ${value: float}=    Set Variable    1.5
    Should Be Equal    ${value}    ${1.5}
    ${r}=    Typed Argument    5
    Should Be Equal    ${r}    ${10}

Typed Conversion Failure
    VAR    ${number: int}    not a number

Failure In Setup Keyword Of Keyword
    Keyword With Failing Setup

Test Message Variable In Teardown
    Fail    original message
    [Teardown]    Should Be Equal    ${TEST MESSAGE}    original message

Empty Fail Message In Keyword
    Fail    ${EMPTY}

*** Keywords ***
Outer Keyword
    Inner Keyword    x

Inner Keyword
    [Arguments]    ${arg}
    Should Be Equal    ${arg}    y

Return Nothing
    RETURN

Keyword.With.Dots
    Log    dotted

Typed Argument
    [Arguments]    ${n: int}
    RETURN    ${n * 2}

Keyword With Failing Setup
    [Setup]    Fail    kw setup
    Log    body
