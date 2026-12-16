*** Settings ***
Library    libs/ArgsLib.py
Library    libs/DynamicArgs.py    AS    Dyn

*** Variables ***
&{DICT}    key=value    arg=${2}    ==

*** Test Cases ***
User Keyword Named
    ${r}=    Uk    1    c=3
    Should Be Equal    ${r}    1-b-3

User Keyword Named Variable Name
    ${name}=    Set Variable    c
    ${r}=    Uk    1    ${name}=X
    Should Be Equal    ${r}    1-b-X

User Keyword Positional After Named
    Uk    a=1    2

User Keyword Multiple Values
    Uk    1    a=2

User Keyword Too Few
    Uk    c=1

User Keyword Unexpected Named
    Uk    1    nope=2    other=3

Named Only Missing
    Named Only Uk

Named Only Given
    ${r}=    Named Only Uk    kwo=1
    Should Be Equal    ${r}    1-d

Kwargs With Dict Variable
    ${r}=    Kwargs Uk    &{DICT}    extra=1
    Should Be Equal    ${r}    ${{{"key": "value", "arg": 2, "": "=", "extra": "1"}}}

Escaped Equals Is Positional
    ${r}=    Uk    a\\=b
    Should Be Equal    ${r}    a=b-b-c

Invalid Spec
    Bad Spec

Default Resolution Fails
    Bad Default

Library Positional Only Keeps Equals
    ${r}=    Positional Only    a=1
    Should Be Equal    ${r}    a=1, x

Library Named Only
    ${r}=    Named Only    kwo=1
    Should Be Equal    ${r}    kwo:1, other:default

Library Named Only Missing
    Named Only

Library Default Conversion
    ${r}=    Defaults Convert    1    b=5
    Should Be Equal    ${r}    1, 5 (int)

Library All Kinds
    ${r}=    All Kinds    1    2    3    c=C    z=Z
    Should Be Equal    ${r}    1, 2, 3, c:C, d:d, z:Z

Library Count Message
    All Kinds

Dynamic With Kwargs
    ${r}=    Dynamic Keyword    1    b=2    z=3
    Should Be Equal    ${r}    dynamic keyword: 1, b:2, z:3

Dynamic Positional Only
    ${r}=    Dynamic Positional Only    y=1
    Should Be Equal    ${r}    dynamic positional only: y=1

Return List Variable
    @{r}=    Return List
    Length Should Be    ${r}    0

Return Error Is Wrapped
    Return Missing

Extended Assign
    &{d}=    Create Dictionary    a=1
    ${d.b}=    Set Variable    2
    Should Be Equal    ${d}[b]    2
    @{d.nums: int}=    Create List    1    2
    Should Be Equal    ${d.nums}    ${{[1, 2]}}
    &{d.fail}=    Set Variable    x

List Slice Assign
    @{l}=    Create List    a    b    c    d
    ${l}[1:3]=    Create List    X
    Should Be Equal    ${l}    ${{['a', 'X', 'd']}}

Create Dictionary Keeps Types
    &{d}=    Create Dictionary    ${1}=${2.5}    a=b
    Should Be Equal    ${d}[${1}]    ${2.5}

*** Keywords ***
Uk
    [Arguments]    ${a}    ${b}=b    ${c}=c
    RETURN    ${a}-${b}-${c}

Named Only Uk
    [Arguments]    @{}    ${kwo}    ${d}=d
    RETURN    ${kwo}-${d}

Kwargs Uk
    [Arguments]    &{kwargs}
    RETURN    ${kwargs}

Bad Spec
    [Arguments]    ${a}=1    ${b}    @{c}=x    &{d}    ${e}
    No Operation

Bad Default
    [Arguments]    ${a}=${MISSING}
    No Operation

Return List
    RETURN    @{EMPTY}

Return Missing
    RETURN    ${missing}
