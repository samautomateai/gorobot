*** Settings ***
Documentation     HTML failure messages, Return From Keyword, keyword timeouts and
...               structure errors in teardowns.

*** Test Cases ***
Html Continuable
    Run Keyword And Continue On Failure    Fail    *HTML* <b>bold</b>
    Fail    <i>plain</i>

Html Teardown
    Fail    plain <x>
    [Teardown]    Fail    *HTML* <b>td</b>

Html Setup
    [Setup]    Fail    *HTML* <b>setup</b>
    No Operation

Html Body Plain Teardown
    Fail    *HTML* <b>body</b>
    [Teardown]    Fail    <td>

Return From Keyword Values
    ${a} =    Rfk Single
    Should Be Equal    ${a}    value
    ${none} =    Rfk Empty
    Should Be Equal    ${none}    ${None}
    @{list} =    Rfk List
    Should Be Equal    ${list}    ${{['x', 'y']}}
    ${b} =    Rfk If
    Should Be Equal    ${b}    yes

Return From Keyword Bad Variable
    Rfk Bad

Return Outside Keyword
    Return From Keyword    x

Return With Earlier Failure In Loop
    ${r} =    Rfk Loop
    Log    ${r}

Keyword Timeout In Teardown Continues
    No Operation
    [Teardown]    Outer Timeout

Structure Error Stops Teardown
    No Operation
    [Teardown]    Broken Keyword

Missing Keywords Are Normal Failures
    [Documentation]    FAIL Several failures occurred: ...
    Run Keyword And Ignore Error    Missing keyword
    Run Keyword And Expect Error    No keyword with name 'Missing keyword' found.    Missing keyword
    TRY
        Missing keyword
    EXCEPT    No keyword*    type=glob
        No Operation
    END
    Run Keyword And Continue On Failure    Missing keyword
    Fail    after

*** Keywords ***
Rfk Single
    Return From Keyword    value
    Fail    not here

Rfk Empty
    Return From Keyword

Rfk List
    @{l} =    Create List    x    y
    Return From Keyword    @{l}

Rfk If
    Return From Keyword If    False    ${not resolved}
    Return From Keyword If    True    yes

Rfk Bad
    Return From Keyword    ${missing}

Rfk Loop
    FOR    ${i}    IN    1    2
        Run Keyword And Continue On Failure    Fail    earlier
        Return From Keyword    done
    END

Outer Timeout
    Inner Timeout
    Fail    after timeout

Inner Timeout
    [Timeout]    10ms
    Sleep    1s

Broken Keyword
    IF    True
        No Operation
    Fail    not executed
