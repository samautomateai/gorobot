*** Settings ***
Suite Teardown    Fail    gamma teardown failed

*** Test Cases ***
Passes Before Teardown
    Log    fine

Fails Before Teardown
    Fail    own failure
