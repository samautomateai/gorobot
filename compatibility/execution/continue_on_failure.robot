*** Settings ***
Documentation     robot:*-on-failure tags, continuable failures with return values
...               and teardown continuation.
Suite Teardown    Fail    Suite teardown fails

*** Variables ***
${FAILURE}        failure

*** Test Cases ***
Continue Tag With Variable In Keyword Tags
    Keyword With Continue Tag From Variable

Stop Tag In Keyword Teardown
    Keyword With Stop Tag And Teardown

Recursive Continue Through Nested Keywords
    [Tags]    robot:recursive-continue-on-failure
    Outer Keyword
    Fail    test level

Recursive Stop Beats Test Continue
    [Tags]    robot:continue-on-failure
    Keyword With Recursive Stop
    Fail    second

Set Tags Enables Continue
    Set Tags    robot:continue-on-failure
    Fail    one
    Fail    two

Continuable Failure Still Assigns Return Value
    ${ret} =    Keyword Returning After Continuable Failure
    Should Be Equal    ${ret}    value
    ${none} =    Keyword Failing Continuably Without Return
    Should Be Equal    ${none}    ${None}

Teardown Continues By Default
    No Operation
    [Teardown]    Teardown Keyword

Template Stop On Failure
    [Tags]    robot:stop-on-failure
    [Template]    Should Be Equal
    1    2
    3    4

Pass Execution After Continuable Failure In Keyword
    Keyword With Failure Then Pass
    Fail    not executed

Pass Execution In Setup Sets Message
    [Setup]    Pass Execution    From setup
    No Operation

Pass Execution In Teardown Overrides Message
    Fail    original
    [Teardown]    Pass Execution    From teardown

Pass Execution If Resolves Lazily
    Pass Execution If    False    ${not resolved}
    Pass Execution If    True    Passed    tag1    -tag?

Excluded Tests Do Not Run Setups
    [Tags]    robot:skip
    Fail    not run

*** Keywords ***
Keyword With Continue Tag From Variable
    [Tags]    ROBOT:continue-on-${FAILURE}
    Fail    kw a
    Fail    kw b

Keyword With Stop Tag And Teardown
    [Tags]    robot:stop-on-${FAILURE}
    No Operation
    [Teardown]    Run Keywords    Fail    td a    AND    Fail    td b

Outer Keyword
    Fail    outer a
    Inner Keyword
    Fail    outer b

Inner Keyword
    Fail    inner a
    Fail    inner b

Keyword With Recursive Stop
    [Tags]    robot:recursive-stop-on-failure
    Fail    first
    Fail    not executed

Keyword Returning After Continuable Failure
    Run Keyword And Continue On Failure    Fail    continuable
    RETURN    value

Keyword Failing Continuably Without Return
    Run Keyword And Continue On Failure    Fail    continuable 2

Keyword With Failure Then Pass
    Run Keyword And Continue On Failure    Fail    earlier
    Pass Execution    ignored
    Fail    not executed either

Teardown Keyword
    Fail    td 1
    Nested Teardown Keyword
    Fail    td 3

Nested Teardown Keyword
    Fail    td 2a
    Fail    td 2b
