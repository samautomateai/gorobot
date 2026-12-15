*** Variables ***
${INT: int}                  42
@{NUMS: int}                 1    ${2}    3
&{MAP: str=int}              a=1    b=${2}
${UNION: int | None}         ${EMPTY}
${BAD: int}                  not int
${BAD_TYPE: hahaa}           1

*** Test Cases ***
Variable Section
    Should Be Equal    ${INT}    ${42}
    Should Be Equal    ${NUMS}    ${{[1, 2, 3]}}
    Should Be Equal    ${MAP}    ${{{'a': 1, 'b': 2}}}
    Should Be Equal    ${UNION}    ${None}
    Variable Should Not Exist    ${BAD}
    Variable Should Not Exist    ${BAD_TYPE}

Assignment
    ${x: int} =    Set Variable    123
    Should Be Equal    ${x}    ${123}
    @{l: float} =    Create List    1    2.5
    Should Be Equal    ${l}    ${{[1.0, 2.5]}}
    ${t: tuple[int, str]} =    Create List    1    2
    Should Be Equal    ${t}    ${{(1, '2')}}

Assignment Fails
    ${x: list[int]} =    Set Variable    kala

Assignment Unknown Type
    ${x: not_a_type} =    Set Variable    1

VAR
    VAR    ${v: float}    1.5
    Should Be Equal    ${v}    ${1.5}
    VAR    &{d: int}    a=1
    Should Be Equal    ${d}    ${{{'a': 1}}}

VAR Fails
    VAR    ${v: int}    KALA

VAR Unknown Type
    VAR    ${v: hahaa}    x

FOR Typed
    FOR    ${i: str}    ${x: int}    IN ENUMERATE    5    6
        Should Be Equal    ${x}    ${{int($i) + 5}}
        Should Be Equal    ${i}    ${{str($i)}}
    END

FOR Conversion Fails
    FOR    ${x: int}    IN    1    0.5
        Log    ${x}
    END

FOR Unknown Type
    FOR    ${x: bad}    IN    1
        Log    ${x}
    END

Keyword Arguments
    ${r}=    Typed Args    1    2    3    4    k=5
    Should Be Equal    ${r}    ${{(1, 2.0, [3, 4], {'k': 5})}}

Keyword Argument Fails
    Typed Args    x    1

Keyword Default Fails
    Bad Default

Keyword Invalid Type
    Invalid Type Keyword    1

Should Be Equal With Types
    Should Be Equal    1    ${1}    types=int
    Should Be Equal    ${1}    1    type=int
    Should Be Equal    ${1}    1    type=AUTO

Should Be Equal Type Must Match First
    Should Be Equal    1    ${1}    type=int

Literal Conversion
    ${x: Literal['Yes', 'No']} =    Set Variable    yes
    Should Be Equal    ${x}    Yes

*** Keywords ***
Typed Args
    [Arguments]    ${a: int}    ${b: float}    @{rest: int}    &{kw: int}
    RETURN    ${{($a, $b, $rest, $kw)}}

Bad Default
    [Arguments]    ${arg: int}=invalid
    No Operation

Invalid Type Keyword
    [Arguments]    ${arg: bad}
    No Operation
