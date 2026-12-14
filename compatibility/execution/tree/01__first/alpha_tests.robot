*** Settings ***
Resource          ../shared.resource
Default Tags      default-tag

*** Test Cases ***
Uses Resource
    ${r}=    Shared Keyword    x
    Should Be Equal    ${r}    shared:x
    Should Be Equal    ${RESOURCE_VAR}    resource value

Sees Init Global
    Should Be Equal    ${FROM_INIT}    init value

Own Tags
    [Tags]    own
    Should Be Equal    ${TEST TAGS}    ${{['from-init', 'own']}}
