*** Settings ***
Library           Collections
Library           String

*** Test Cases ***
List Keywords
    @{l}=    Create List    c    a    b
    Append To List    ${l}    d    e
    Insert Into List    ${l}    0    z
    Set List Value    ${l}    1    C
    ${v}=    Get From List    ${l}    -1
    Should Be Equal    ${v}    e
    ${i}=    Get Index From List    ${l}    a
    Should Be Equal    ${i}    ${2}
    ${n}=    Count Values In List    ${l}    a
    Should Be Equal    ${n}    ${1}
    ${s}=    Get Slice From List    ${l}    1    3
    Should Be Equal    ${s}    ${{['C', 'a']}}
    Remove Values From List    ${l}    z
    ${r}=    Remove From List    ${l}    0
    Should Be Equal    ${r}    C
    Sort List    ${l}
    Lists Should Be Equal    ${l}    ${{['a', 'b', 'd', 'e']}}
    Reverse List    ${l}
    List Should Contain Value    ${l}    d
    List Should Not Contain Value    ${l}    z
    ${c}=    Combine Lists    ${l}    ${{['x']}}
    Length Should Be    ${c}    5
    ${u}=    Remove Duplicates    ${{['a', 'a', 'b']}}
    Should Be Equal    ${u}    ${{['a', 'b']}}
    List Should Not Contain Duplicates    ${u}
    List Should Contain Sub List    ${c}    ${{['x', 'a']}}
    ${copy}=    Copy List    ${c}
    Should Be Equal    ${copy}    ${c}
    Log List    ${c}

Get From List Out Of Range
    @{l}=    Create List    a    b
    Get From List    ${l}    5

List Should Contain Value Fails
    @{l}=    Create List    a    b
    List Should Contain Value    ${l}    x

List Should Not Contain Value Fails
    @{l}=    Create List    a    b
    List Should Not Contain Value    ${l}    a

Lists Differ
    Lists Should Be Equal    ${{['a', 'b']}}    ${{['a', 'c']}}

Lists Differ In Length
    Lists Should Be Equal    ${{['a']}}    ${{['a', 'c']}}

Duplicates Found
    List Should Not Contain Duplicates    ${{['a', 'b', 'a']}}

Dictionary Keywords
    &{d}=    Create Dictionary    b=2    a=1
    Set To Dictionary    ${d}    c    3    d=4
    Dictionary Should Contain Key    ${d}    a
    Dictionary Should Not Contain Key    ${d}    z
    Dictionary Should Contain Value    ${d}    3
    Dictionary Should Not Contain Value    ${d}    9
    Dictionary Should Contain Item    ${d}    a    1
    ${keys}=    Get Dictionary Keys    ${d}
    Should Be Equal    ${keys}    ${{['a', 'b', 'c', 'd']}}
    ${keys2}=    Get Dictionary Keys    ${d}    sort_keys=False
    Should Be Equal    ${keys2}    ${{['b', 'a', 'c', 'd']}}
    ${values}=    Get Dictionary Values    ${d}
    Should Be Equal    ${values}    ${{['1', '2', '3', '4']}}
    ${v}=    Get From Dictionary    ${d}    a
    Should Be Equal    ${v}    1
    ${dflt}=    Get From Dictionary    ${d}    zz    default=none
    Should Be Equal    ${dflt}    none
    ${p}=    Pop From Dictionary    ${d}    d
    Should Be Equal    ${p}    4
    Remove From Dictionary    ${d}    c    missing
    ${copy}=    Copy Dictionary    ${d}
    Dictionaries Should Be Equal    ${d}    ${copy}
    Dictionary Should Contain Sub Dictionary    ${d}    ${{{'a': '1'}}}
    Keep In Dictionary    ${copy}    a
    Length Should Be    ${copy}    1
    Log Dictionary    ${d}

Get From Dictionary Missing
    &{d}=    Create Dictionary    a=1
    Get From Dictionary    ${d}    b

Dictionary Should Contain Key Fails
    &{d}=    Create Dictionary    a=1
    Dictionary Should Contain Key    ${d}    b

Dictionary Item Mismatch
    &{d}=    Create Dictionary    a=1
    Dictionary Should Contain Item    ${d}    a    2

Dictionaries Differ
    Dictionaries Should Be Equal    ${{{'a': 1, 'b': 2}}}    ${{{'a': 1, 'c': 2}}}

Dictionaries Differ In Values
    Dictionaries Should Be Equal    ${{{'a': 1}}}    ${{{'a': 2}}}

Match Keywords
    @{l}=    Create List    apple    banana    cherry
    Should Contain Match    ${l}    b*
    Should Not Contain Match    ${l}    x*
    ${m}=    Get Matches    ${l}    regexp=.*an.*
    Should Be Equal    ${m}    ${{['banana']}}
    ${c}=    Get Match Count    ${l}    *e*
    Should Be Equal    ${c}    ${2}

Should Contain Match Fails
    @{l}=    Create List    apple
    Should Contain Match    ${l}    z*

String Keywords
    ${s}=    Convert To Upper Case    hello
    Should Be Equal    ${s}    HELLO
    ${s}=    Convert To Lower Case    HeLLo
    Should Be Equal    ${s}    hello
    ${t}=    Replace String    a-b-c    -    +
    Should Be Equal    ${t}    a+b+c
    ${t}=    Replace String    a-b-c    -    +    count=1
    Should Be Equal    ${t}    a+b-c
    ${t}=    Replace String Using Regexp    a1b22    \\d+    N
    Should Be Equal    ${t}    aNbN
    ${parts}=    Split String    a,b,c    ,
    Should Be Equal    ${parts}    ${{['a', 'b', 'c']}}
    ${parts}=    Split String    a b${SPACE}${SPACE}c
    Length Should Be    ${parts}    3
    ${parts}=    Split String From Right    a,b,c    ,    1
    Should Be Equal    ${parts}    ${{['a,b', 'c']}}
    ${left}=    Fetch From Left    key=value    =
    Should Be Equal    ${left}    key
    ${right}=    Fetch From Right    key=value    =
    Should Be Equal    ${right}    value
    ${sub}=    Get Substring    abcdef    1    3
    Should Be Equal    ${sub}    bc
    ${strip}=    Strip String    ${SPACE}x${SPACE}
    Should Be Equal    ${strip}    x
    ${strip}=    Strip String    xxaxx    mode=left    characters=x
    Should Be Equal    ${strip}    axx
    ${n}=    Get Line Count    a\nb\nc
    Should Be Equal    ${n}    ${3}
    ${line}=    Get Line    a\nb\nc    1
    Should Be Equal    ${line}    b
    ${lines}=    Get Lines Containing String    foo\nbar\nfood    foo
    Should Be Equal    ${lines}    foo\nfood
    ${lines}=    Get Lines Matching Pattern    foo\nbar    b*
    Should Be Equal    ${lines}    bar
    ${lines}=    Get Lines Matching Regexp    foo\nbar    ba.
    Should Be Equal    ${lines}    bar
    ${matches}=    Get Regexp Matches    a1b2    \\d
    Should Be Equal    ${matches}    ${{['1', '2']}}
    ${matches}=    Get Regexp Matches    k1=v1 k2=v2    (\\w+)=(\\w+)    1
    Should Be Equal    ${matches}    ${{['k1', 'k2']}}
    ${rm}=    Remove String    hello world    o    l
    Should Be Equal    ${rm}    he wrd
    ${chars}=    Split String To Characters    abc
    Length Should Be    ${chars}    3
    ${f}=    Format String    {} and {name}    one    name=two
    Should Be Equal    ${f}    one and two
    ${rnd}=    Generate Random String    12    [NUMBERS]
    Length Should Be    ${rnd}    12
    Should Match Regexp    ${rnd}    ^\\d{12}$
    ${lines}=    Split To Lines    a\nb\nc    1
    Should Be Equal    ${lines}    ${{['b', 'c']}}
    Should Be String    abc
    Should Not Be String    ${1}
    Should Be Lower Case    abc
    Should Be Upper Case    ABC
    ${title}=    Convert To Title Case    hello world
    Should Be Equal    ${title}    Hello World

Should Be Lower Case Fails
    Should Be Lower Case    Abc

Should Be String Fails
    Should Be String    ${1}
