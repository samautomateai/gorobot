*** Settings ***
Library    libs/EmbeddedLib.py

*** Test Cases ***
User Keyword Embedded
    ${r}=    Add 1 and 2
    Should Be Equal    ${r}    ${3}

Embedded With Normal Arguments
    Number of cats should be    2

Embedded With Normal Arguments Missing
    Number of cats should be

Typed Embedded Conversion
    Buy 3 books

Typed Embedded Conversion Fails
    Buy 3 horses

Variable Matches Custom Pattern
    ${n}=    Set Variable    7
    Item ${n} is numeric

Custom Pattern Mismatch Is Not Found
    Item seven is numeric

More Specific Embedded Wins
    Select dog from list

Ambiguous Embedded Matches
    Ambiguous foo-bar+baz

Library Embedded
    ${r}=    Library adds 2 and 5
    Should Be Equal    ${r}    ${7}

Library Embedded With Optional Argument
    ${r}=    Library greets World    ?
    Should Be Equal    ${r}    Hello World?

Library Embedded Too Many Arguments
    Library adds 1 and 2    3

Library Keyword With Too Few Positional Is Not Created
    Library needs 1 and 2

Library Keyword With Typed Embedded Is Not Created
    Library typed 5

Plain Library Keyword Still Works
    ${r}=    Plain Keyword
    Should Be Equal    ${r}    plain

Auto Keywords Disabled
    Camel Case Name

Embedded Template
    [Template]    Add ${a} and ${b} should be ${c}
    1    2    3
    2    2    4

Duplicate User Keyword
    Duplicate

Embedded In Different Case And Spaces
    ADD 4 AND 5

*** Keywords ***
Add ${a} and ${b}
    RETURN    ${{int($a) + int($b)}}

Add ${a} and ${b} should be ${c}
    ${r}=    Add ${a} and ${b}
    Should Be Equal    ${r}    ${{int($c)}}

Number of ${animals} should be
    [Arguments]    ${count}
    Log    ${animals}: ${count}

Buy ${n: int} ${item: Literal['books', 'bottles']}
    Should Be Equal    ${n}    ${3}

Item ${x:\d+} is numeric
    Should Match Regexp    ${x}    ^\\d+$

Select ${animal} from list
    Fail    Too generic

Select ${animal:dog|cat} from list
    Log    ${animal}

Ambiguous ${a}-${b}
    No Operation

Ambiguous ${a}+${b}
    No Operation

Duplicate
    No Operation

Duplicate
    Fail    Never used
