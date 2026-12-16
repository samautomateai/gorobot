*** Settings ***
Test Teardown     Run Keyword If Test Failed    Log    cleanup after failure

*** Test Cases ***
Setup Fails
    [Setup]    Fail    setup boom
    Log    never

Teardown Fails
    Log    body ok
    [Teardown]    Fail    teardown boom

Body And Teardown Fail
    Fail    body boom
    [Teardown]    Fail    teardown boom

Teardown Continues On Failure
    No Operation
    [Teardown]    Run Keywords    Fail    td1    AND    Fail    td2

Skip In Body
    Skip    skipping now
    Fail    not reached

Skip If True
    Skip If    True    conditional skip

Skip If False
    Skip If    False
    Log    ran

Skip In Setup
    [Setup]    Skip    setup skip
    Fail    never

Pass Execution
    Pass Execution    passing early
    Fail    not reached

Pass Execution If
    Pass Execution If    1 == 1    conditional pass

Robot Skip Tag
    [Tags]    robot:skip
    Fail    never

Empty Test

Set Tags And Message
    Set Tags    added
    Remove Tags    removable
    Set Test Message    custom message
    Set Test Message    more    append=True

Fail With Tags
    [Tags]    removable
    Fail    with tags    new-tag    -removable

Templated Test
    [Template]    Should Be Equal
    a    a
    b    c
    d    d
    e    f

Template With For
    [Template]    Should Be True
    FOR    ${i}    IN RANGE    3
        ${i} < 2
    END

Test Timeout
    [Timeout]    50 milliseconds
    Sleep    1s

Keyword Timeout
    Slow Keyword

Sleep Passes
    Sleep    10ms

*** Keywords ***
Slow Keyword
    [Timeout]    20ms
    Sleep    500ms
