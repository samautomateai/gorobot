*** Settings ***
Documentation    First documentation wins.
Documentation    Second documentation is reported.
Test Tags    first
Test Tags    second
Test Timeout    1 minute    extra
Arguments    not valid in suite
Suite Setp    Log    typo
Metadata    One    1
Metadata    Two    2

*** Test Cases ***
Duplicate Test Setting Fails At Its Position
    [Setup]    Log    setup still runs
    [Tags]    a
    [Tags]    b
    Log    body before error is not reached

Non Existing Test Setting With Recommendation
    [Tagz]    x
    No Operation

Setting Not Allowed With Tests
    [Arguments]    ${x}
    No Operation

Single Value Setting With Many Values
    [Timeout]    1s    2s
    No Operation

Test Metadata
    [Metadata]    Owner    team
    [Documentation]    Has metadata
    No Operation

Error After Steps Runs Earlier Steps
    Log    runs
    [Unknown]    x

Keyword With Duplicate Setting
    Duplicate Documentation Keyword

Keyword With Invalid Setting
    Invalid Setting Keyword

Keyword With Test Only Setting
    Template Keyword

Set Test Metadata Works
    Set Test Metadata    Key    v1
    Set Test Metadata    Key    v2    append=True

*** Keywords ***
Duplicate Documentation Keyword
    [Documentation]    one
    [Documentation]    two
    No Operation

Invalid Setting Keyword
    [Argumnets]    ${x}
    No Operation

Template Keyword
    [Template]    Log
    No Operation
