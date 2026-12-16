*** Test Cases ***
For In
    @{seen}=    Create List
    FOR    ${item}    IN    a    b    c
        Append To    ${seen}    ${item}
    END
    Should Be Equal    ${seen}    ${{['a', 'b', 'c']}}

For In Multiple Variables
    FOR    ${k}    ${v}    IN    a    1    b    2
        Log    ${k}=${v}
    END

For In Range
    ${sum}=    Set Variable    ${0}
    FOR    ${i}    IN RANGE    1    10    2
        ${sum}=    Evaluate    $sum + $i
    END
    Should Be Equal    ${sum}    ${25}

For In Range Float
    FOR    ${f}    IN RANGE    0    1    0.5
        Log    ${f}
    END

For In Enumerate
    FOR    ${i}    ${v}    IN ENUMERATE    x    y
        Should Be True    ${i} in (0, 1)
    END

For In Zip
    @{a}=    Create List    1    2
    @{b}=    Create List    x    y    z
    FOR    ${n}    ${l}    IN ZIP    ${a}    ${b}
        Log    ${n}${l}
    END

For Over Dictionary
    &{d}=    Create Dictionary    a=1    b=2
    FOR    ${key}    ${value}    IN    &{d}
        Should Be Equal    ${d}[${key}]    ${value}
    END

For Break And Continue
    ${count}=    Set Variable    ${0}
    FOR    ${i}    IN RANGE    100
        IF    ${i} == 5    BREAK
        IF    ${i} % 2    CONTINUE
        ${count}=    Evaluate    $count + 1
    END
    Should Be Equal    ${count}    ${3}

For Wrong Value Count
    FOR    ${a}    ${b}    IN    1    2    3
        Log    ${a}
    END

For Body Failure Stops
    FOR    ${i}    IN    1    2    3
        Should Be Equal    ${i}    1
    END

While Loop
    ${n}=    Set Variable    ${3}
    WHILE    ${n} > 0
        ${n}=    Evaluate    $n - 1
    END
    Should Be Equal    ${n}    ${0}

While Limit Exceeded
    WHILE    True    limit=3
        Log    forever
    END

While Limit Pass
    WHILE    True    limit=2    on_limit=pass
        Log    twice
    END

While Custom Limit Message
    WHILE    True    limit=1    on_limit_message=Too many rounds
        No Operation
    END

If Else
    ${x}=    Set Variable    ${2}
    IF    ${x} == 1
        Fail    wrong branch
    ELSE IF    ${x} == 2
        Log    right
    ELSE
        Fail    wrong branch
    END

If Not Run
    IF    False
        Fail    never
    END

Inline If With Assign
    ${r}=    IF    True    Set Variable    yes    ELSE    Set Variable    no
    Should Be Equal    ${r}    yes
    ${none}=    IF    False    Set Variable    x
    Should Be Equal    ${none}    ${None}

If Invalid Condition
    IF    nonexisting_name
        Log    x
    END

Try Except Glob
    TRY
        Fail    Error 42 happened
    EXCEPT    Error * happened    type=GLOB
        Log    caught
    END

Try Except Regexp As
    TRY
        Fail    code=500
    EXCEPT    code=\\d+    type=REGEXP    AS    ${e}
        Should Be Equal    ${e}    code=500
    END

Try Except Start
    TRY
        Fail    Prefix and more
    EXCEPT    Prefix    type=start
        No Operation
    END

Try Multiple Patterns And Else Finally
    TRY
        Log    no error
    EXCEPT    a    b
        Fail    not here
    ELSE
        Log    else ran
    FINALLY
        Log    finally ran
    END

Try Not Matching
    TRY
        Fail    original
    EXCEPT    other
        Log    nope
    FINALLY
        Log    cleanup
    END

Try Catch All
    TRY
        Should Be Equal    1    2
    EXCEPT
        Log    caught everything
    END

Nested Control
    FOR    ${i}    IN RANGE    2
        FOR    ${j}    IN RANGE    2
            IF    ${i} == ${j}
                Log    diag
            ELSE
                TRY
                    Fail    off
                EXCEPT    off
                    No Operation
                END
            END
        END
    END

Group Syntax
    GROUP    First group
        Log    inside
    END

Return From Keyword In Loop
    ${r}=    Find First Even    1    3    4    5
    Should Be Equal    ${r}    4

*** Keywords ***
Append To
    [Arguments]    ${list}    ${item}
    Evaluate    $list.append($item)

Find First Even
    [Arguments]    @{numbers}
    FOR    ${n}    IN    @{numbers}
        IF    int($n) % 2 == 0    RETURN    ${n}
    END
    RETURN    none
