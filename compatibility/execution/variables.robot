*** Variables ***
${SCALAR}         value
${NUMBER}         ${42}
@{LIST}           one    two    three
&{DICT}           first=1    second=2
${NESTED}         ${SCALAR}-${NUMBER}
${MULTI}          part1    part2
@{EMPTY LIST}
${LATER}          ${DEFINED_AFTER}
${DEFINED_AFTER}  after

*** Test Cases ***
Scalars
    Should Be Equal    ${SCALAR}    value
    Should Be Equal    ${scalar}    value
    Should Be Equal    ${S C A L A R}    value
    Should Be Equal    ${NESTED}    value-42
    Should Be Equal    ${MULTI}    part1 part2
    Should Be Equal    ${LATER}    after
    Should Be Equal    ${NUMBER + 1}    ${43}

Lists And Dicts
    Should Be Equal    ${LIST}[0]    one
    Should Be Equal    ${LIST}[-1]    three
    Should Be Equal    ${LIST}[1:]    ${{['two', 'three']}}
    Should Be Equal    ${DICT}[first]    1
    Should Be Equal    ${DICT.second}    2
    Length Should Be    ${EMPTY LIST}    0
    ${len}=    Get Length    ${DICT}
    Should Be Equal    ${len}    ${2}
    Log Many    @{LIST}
    Log Many    &{DICT}

Built In Variables
    Should Be Equal    ${TEST NAME}    Built In Variables
    Should Be Equal    ${SUITE NAME}    Variables
    Should Be Equal    ${EMPTY}    ${{''}}
    Should Be Equal    ${SPACE}    ${{' '}}
    Should Be Equal    ${True}    ${{True}}
    Should Be Equal    ${None}    ${{None}}
    Should Be Equal    ${0x10}    ${16}
    Should Be Equal    ${1.5}    ${{1.5}}
    Should Be True    len($LIST) == 3

Missing Variable
    Log    ${does not exist}

Missing Index
    Log    ${LIST}[10]

Missing Key
    Log    ${DICT}[missing]

Test Scope Variables
    Set Test Variable    ${TEST VAR}    test
    Check Test Var
    Set Suite Variable    ${SUITE VAR}    suite
    Set Global Variable    ${GLOBAL VAR}    global
    VAR    ${local}    local

Suite Variables Persist
    Should Be Equal    ${SUITE VAR}    suite
    Should Be Equal    ${GLOBAL VAR}    global
    Variable Should Not Exist    ${TEST VAR}
    Variable Should Not Exist    ${local}

Local Scope Isolation
    ${outer}=    Set Variable    outer
    Keyword Cannot See Outer

Assignments
    ${a}    ${b}=    Create List    1    2
    Should Be Equal    ${a}-${b}    1-2
    ${first}    @{rest}=    Create List    1    2    3
    Should Be Equal    ${rest}    ${{['2', '3']}}
    &{d}=    Create Dictionary    k=v
    Should Be Equal    ${d.k}    v
    ${d}[new]=    Set Variable    added
    Should Be Equal    ${d}[new]    added

Assignment Count Mismatch
    ${a}    ${b}=    Create List    1    2    3

VAR Syntax
    VAR    ${x}    value
    VAR    @{l}    a    b
    VAR    &{m}    k=v
    VAR    ${joined}    a    b    separator=-
    Should Be Equal    ${x}    value
    Should Be Equal    ${l}    ${{['a', 'b']}}
    Should Be Equal    ${m}[k]    v
    Should Be Equal    ${joined}    a-b
    VAR    ${suite_level}    s    scope=SUITE

Inline Python
    Should Be Equal    ${{1 + 2}}    ${3}
    Should Be Equal    ${{ $SCALAR.upper() }}    VALUE
    ${result}=    Set Variable If    ${NUMBER} > 40    big    small
    Should Be Equal    ${result}    big

Get Variable Value
    ${v}=    Get Variable Value    ${NOPE}    default
    Should Be Equal    ${v}    default
    ${v}=    Get Variable Value    ${SCALAR}
    Should Be Equal    ${v}    value
    Variable Should Exist    ${SCALAR}

Escaping
    Should Be Equal    \${SCALAR}    ${{'$' + '{SCALAR}'}}
    Should Be Equal    a\\b    ${{'a' + chr(92) + 'b'}}
    Should Be Equal    tab\there    ${{'tab' + chr(9) + 'here'}}

*** Keywords ***
Check Test Var
    Should Be Equal    ${TEST VAR}    test

Keyword Cannot See Outer
    Variable Should Not Exist    ${outer}
