*** Settings ***
Suite Setup       Suite Setup Vars
Suite Teardown    Suite Teardown Vars

*** Variables ***
${SEPARATED}      SEPARATOR=-    a    b    c
${JOINED}         a    b
@{LIST}           ${1}    ${2}
${WITH LIST}      SEPARATOR=+    0    @{LIST}    3
${ESCAPED}        trail \
&{SPACES}         \ lead=    =trail \    k=v\

*** Test Cases ***
Test Variables Set In Suite Setup Are Not Visible In Tests
    Variable Should Not Exist    ${SUITE TEST}
    Variable Should Not Exist    ${ROOT TEST}

Separators In Variables Section
    Should Be Equal    ${SEPARATED}    a-b-c
    Should Be Equal    ${JOINED}    a b
    Should Be Equal    ${WITH LIST}    0+1+2+3
    Should Be Equal    ${ESCAPED}    trail${SPACE}
    Should Be Equal    ${SPACES}    ${{{' lead': '', '': 'trail ', 'k': 'v'}}}

VAR Options
    VAR    ${a}    ${1}    2    3    separator=\n
    VAR    ${b}    separator=NO    separator=NO    separator=--YES--
    VAR    ${c}    x    y    scope=local    separator=${EMPTY}
    VAR    @{d}    v1    separator=v2
    VAR    ${e}=    value
    Should Be Equal    ${a}    1\n2\n3
    Should Be Equal    ${b}    separator=NO--YES--separator=NO
    Should Be Equal    ${c}    xy
    Should Be Equal    ${d}    ${{['v1', 'separator=v2']}}
    Should Be Equal    ${e}    value
    IF    True    VAR    ${f}    inline
    Should Be Equal    ${f}    inline

VAR Errors
    [Documentation]    FAIL Several failures occurred: ...
    Run Keyword And Continue On Failure    Invalid Scope
    Run Keyword And Continue On Failure    Invalid Scope From Variable
    Run Keyword And Continue On Failure    Missing Variable In Name
    Run Keyword And Continue On Failure    Missing Variable In Value
    Run Keyword And Continue On Failure    Bad Dict Items

*** Keywords ***
Suite Setup Vars
    VAR    ${SUITE TEST}    in setup    scope=TEST
    Should Be Equal    ${SUITE TEST}    in setup

Suite Teardown Vars
    Should Be Equal    ${SUITE TEST}    in setup

Invalid Scope
    VAR    ${x}    value    scope=invalid

Invalid Scope From Variable
    VAR    ${x}    value    scope=${{'bad'}}

Missing Variable In Name
    VAR    ${this ${bad}}    value

Missing Variable In Value
    VAR    ${x}    ${bad}

Bad Dict Items
    VAR    &{x}    a=1    bad    @{list}
