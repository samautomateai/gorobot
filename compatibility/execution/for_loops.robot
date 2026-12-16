*** Settings ***
Documentation     FOR loop flavors ported from ForInRunner and its variants.

*** Variables ***
&{DICT}           a=1    b=2

*** Test Cases ***
Range Errors
    [Documentation]    FAIL Several failures occurred: ...
    Run Keyword And Continue On Failure    Range Loop    0    3    0
    Run Keyword And Continue On Failure    Range Loop    abc
    Run Keyword And Continue On Failure    Range Loop    ${None}

Float Range
    @{values} =    Create List
    FOR    ${i}    IN RANGE    3.14    -1    -2
        Append To List    ${values}    ${i}
    END
    Should Be True    $values == [3.14, 1.14, -0.86]
    FOR    ${i}    IN RANGE    0.1    0.35    0.05
        Append To List    ${values}    ${i}
    END
    Should Be True    $values[3:] == [0.1, 0.15, 0.2, 0.25, 0.3]

Enumerate
    FOR    ${i}    ${x}    IN ENUMERATE    a    b    start=10
        Should Be Equal    ${i}    ${{10 + ['a', 'b'].index($x)}}
    END
    FOR    ${item}    IN ENUMERATE    a    b
        Should Be True    isinstance($item, tuple) and len($item) == 2
    END
    FOR    ${i}    ${pair}    IN ENUMERATE    &{DICT}
        Should Be True    isinstance($pair, tuple)
    END
    FOR    ${i}    ${k}    ${v}    IN ENUMERATE    &{DICT}
        Should Be Equal    ${DICT}[${k}]    ${v}
    END

Enumerate Errors
    [Documentation]    FAIL Several failures occurred: ...
    Run Keyword And Continue On Failure    Enumerate Loop    x
    Run Keyword And Continue On Failure    Enumerate Loop    ${bad}

Dict Iteration
    FOR    ${k}    ${v}    IN    &{DICT}    c=3
        Should Be Equal    ${{dict(a='1', b='2', c='3')}}[${k}]    ${v}
    END
    FOR    ${pair}    IN    &{DICT}
        Should Be True    isinstance($pair, tuple)
    END

Dict Iteration Errors
    [Documentation]    FAIL Several failures occurred: ...
    Run Keyword And Continue On Failure    Dict Loop With Three Variables
    Run Keyword And Continue On Failure    Dict Range Loop
    Run Keyword And Continue On Failure    Dict Loop With Invalid Item

Zip
    FOR    ${a}    ${b}    IN ZIP    ${{[1, 2]}}    ${{['x', 'y', 'z']}}    mode=LONGEST    fill=-
        Log    ${a}${b}
    END
    FOR    ${t}    IN ZIP    ${{[1, 2]}}    ${{[3, 4]}}
        Should Be True    isinstance($t, tuple)
    END
    FOR    ${a}    ${b}    IN ZIP    ${{[1, 2]}}    ${{[1, 2, 3]}}
        Log    ${a}
    END

Zip Errors
    [Documentation]    FAIL Several failures occurred: ...
    Run Keyword And Continue On Failure    Zip Loop    ${1}
    Run Keyword And Continue On Failure    Zip Loop    abc
    Run Keyword And Continue On Failure    Zip Strict
    Run Keyword And Continue On Failure    Zip Bad Mode

Loop Control Keywords Outside Loops
    [Documentation]    FAIL Several failures occurred: ...
    Run Keyword And Continue On Failure    Exit For Loop
    Run Keyword And Continue On Failure    Continue For Loop
    FOR    ${i}    IN    1    2
        Run Keyword And Continue On Failure    Keyword Using Exit For Loop
    END

Exit For Loop Keeps Earlier Failures
    [Documentation]    FAIL Several failures occurred: ...
    FOR    ${i}    IN    one    two    three
        Run Keyword And Continue On Failure    Fail    ${i}
        Run Keyword If    '${i}' == 'two'    Exit For Loop
    END
    Fail    after

*** Keywords ***
Range Loop
    [Arguments]    @{args}
    FOR    ${i}    IN RANGE    @{args}
        Log    ${i}
    END

Enumerate Loop
    [Arguments]    ${start}
    FOR    ${i}    ${x}    IN ENUMERATE    a    start=${start}
        Log    ${i}
    END

Dict Loop With Three Variables
    FOR    ${a}    ${b}    ${c}    IN    &{DICT}
        Log    ${a}
    END

Dict Range Loop
    FOR    ${a}    IN RANGE    &{DICT}
        Log    ${a}
    END

Dict Loop With Invalid Item
    FOR    ${a}    ${b}    IN    &{DICT}    invalid
        Log    ${a}
    END

Zip Loop
    [Arguments]    ${item}
    FOR    ${a}    IN ZIP    ${{[1]}}    ${item}
        Log    ${a}
    END

Zip Strict
    FOR    ${a}    ${b}    IN ZIP    ${{[1]}}    ${{[1, 2]}}    mode=strict
        Log    ${a}
    END

Zip Bad Mode
    FOR    ${a}    IN ZIP    ${{[1]}}    mode=${{'bad'}}
        Log    ${a}
    END

Keyword Using Exit For Loop
    Exit For Loop
