*** Settings ***
Library           libs/PyFixtureLib.py    prefix=P-
Library           libs/module_keywords.py

*** Variables ***
${FROM_SUITE}     suite

*** Test Cases ***
Arguments And Conversion
    ${r}=    Add Numbers    1
    Should Be Equal    ${r}    ${3}
    ${r}=    Add Numbers    1    b=5
    Should Be Equal    ${r}    ${6}
    ${r}=    Join Values    a    b    c
    Should Be Equal    ${r}    a-b-c
    ${r}=    Join Values    a    b    sep=+
    Should Be Equal    ${r}    a+b
    ${r}=    Describe    n    x=1    y=2
    Should Be Equal    ${r}    n:x=1,y=2
    ${r}=    Is True    yes
    Should Be Equal    ${r}    ${True}

Library State And Init Arguments
    ${r}=    With Prefix    text
    Should Be Equal    ${r}    P-text
    ${n}=    Remember    a
    ${n}=    Remember    b
    Should Be Equal    ${n}    ${2}

Return Values
    ${s}=    Return Structures
    Should Be Equal    ${s}[list][2]    ${{(3, 4)}}
    Should Be Equal    ${s}[none]    ${None}
    Should Be True    ${s}[flag]
    Should Be Equal    ${s}[float]    ${1.5}
    ${obj}=    Make Object
    Should Be Equal    ${obj.__class__.__name__}    Thing
    ${name}=    Use Object    ${obj}
    Should Be Equal    ${name}    x

Logging
    Log Things

Custom Names And Modules
    ${r}=    Custom Named Keyword    v
    Should Be Equal    ${r}    custom:v
    ${r}=    Module Keyword    m
    Should Be Equal    ${r}    module:m
    ${r}=    PyFixtureLib.With Prefix    full
    Should Be Equal    ${r}    P-full

Not Exposed
    Helper

Assertion Failure
    Fail With    custom failure

Other Exception
    Raise Value Error

Conversion Failure
    Add Numbers    not-a-number

Callback Into BuiltIn
    ${r}=    Call Builtin    !
    Should Be Equal    ${r}    suite!

Nested Python Keyword Through BuiltIn
    ${r}=    Call Other Python Keyword
    Should Be Equal    ${r}    ${42}
