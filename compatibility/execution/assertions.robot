*** Test Cases ***
Equality Passes
    Should Be Equal    abc    abc
    Should Be Equal    ${1}    ${1}
    Should Be Equal    ABC    abc    ignore_case=True
    Should Be Equal    ${SPACE}a${SPACE}    a    strip_spaces=True
    Should Not Be Equal    a    b
    Should Be Equal As Integers    10    0xA
    Should Be Equal As Numbers    1.0000001    1.0
    Should Be Equal As Strings    ${1}    1
    Should Not Be Equal As Strings    1    2

Equality Fails
    Should Be Equal    foo    bar

Equality Fails With Types
    Should Be Equal    ${1}    1

Equality Fails With Custom Message
    Should Be Equal    foo    bar    msg=Custom

Equality Fails With Custom Message Without Values
    Should Be Equal    foo    bar    Custom    values=False

Not Equal Fails
    Should Not Be Equal    x    x

Integers Fail
    Should Be Equal As Integers    1    2

Numbers Fail
    Should Be Equal As Numbers    1.1    1.2

Bad Integer
    Should Be Equal As Integers    abc    1

Should Be True Passes
    Should Be True    1 < 2
    Should Be True    ${True}
    Should Not Be True    ${0}
    Should Be True    'a' in 'abc'

Should Be True Fails
    Should Be True    1 > 2

Should Not Be True Fails
    Should Not Be True    1 < 2

Contain Passes
    Should Contain    hello world    world
    Should Contain    HELLO    ell    ignore_case=True
    @{list}=    Create List    a    b
    Should Contain    ${list}    a
    Should Not Contain    ${list}    c
    Should Contain Any    abc    x    b
    Should Not Contain Any    abc    x    y
    Should Contain X Times    banana    a    3

String Contain Fails
    Should Contain    hello    xyz

List Contain Fails
    @{list}=    Create List    a    b
    Should Contain    ${list}    c

Not Contain Fails
    Should Not Contain    hello    ell

Contain X Times Fails
    Should Contain X Times    banana    a    2

Empty Checks
    Should Be Empty    ${EMPTY}
    @{empty}=    Create List
    Should Be Empty    ${empty}
    Should Not Be Empty    x
    Length Should Be    abc    3
    ${n}=    Get Length    abcd
    Should Be Equal    ${n}    ${4}

Should Be Empty Fails
    Should Be Empty    abc

Length Fails
    Length Should Be    abc    2

Start End Match
    Should Start With    robot    rob
    Should End With    robot    bot
    Should Not Start With    robot    x
    Should Not End With    robot    x
    Should Match    robot    r*t
    Should Not Match    robot    x*
    ${m}=    Should Match Regexp    abc123    \\d+
    Should Be Equal    ${m}    123
    Should Not Match Regexp    abc    \\d

Start Fails
    Should Start With    robot    bot

Match Fails
    Should Match    robot    x?

Regexp Fails
    Should Match Regexp    abc    ^\\d+$

Fail Keyword
    Fail    Explicit failure

Fail Without Message
    Fail

Conversions
    ${i}=    Convert To Integer    42
    Should Be Equal    ${i}    ${42}
    ${h}=    Convert To Integer    ff    16
    Should Be Equal    ${h}    ${255}
    ${f}=    Convert To Number    1.5
    Should Be Equal    ${f}    ${1.5}
    ${s}=    Convert To String    ${12}
    Should Be Equal    ${s}    12
    ${b}=    Convert To Boolean    false
    Should Be Equal    ${b}    ${False}
    ${x}=    Convert To Hex    255
    Should Be Equal    ${x}    FF
    ${bin}=    Convert To Binary    5
    Should Be Equal    ${bin}    101
    ${c}=    Catenate    SEPARATOR=-    a    b    c
    Should Be Equal    ${c}    a-b-c
    ${c2}=    Catenate    a    b
    Should Be Equal    ${c2}    a b
    ${count}=    Get Count    hello    l
    Should Be Equal    ${count}    ${2}

Evaluate Keyword
    ${v}=    Evaluate    [x * 2 for x in range(3)]
    Should Be Equal    ${v}    ${{[0, 2, 4]}}
    ${len}=    Evaluate    len('abc') + 1
    Should Be Equal    ${len}    ${4}

Evaluate Fails
    Evaluate    1 / 0
