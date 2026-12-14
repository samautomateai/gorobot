*** Settings ***
Documentation     Top level init
Suite Setup       Init Setup
Test Tags         from-init
Resource          shared.resource

*** Keywords ***
Init Setup
    Set Global Variable    ${FROM_INIT}    init value
    Set Suite Variable    ${FOR_CHILDREN}    inherited    children=True
    Set Suite Variable    ${NOT_FOR_CHILDREN}    hidden
    VAR    ${SUITES_SCOPE}    suites    scope=SUITES
