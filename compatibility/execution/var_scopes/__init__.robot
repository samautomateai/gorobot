*** Settings ***
Suite Setup       Set Suite Level Variables

*** Keywords ***
Set Suite Level Variables
    VAR    ${ROOT TEST}    root    scope=test
    Should Be Equal    ${ROOT TEST}    root
    Set Test Variable    ${ROOT TEST 2}    root 2
