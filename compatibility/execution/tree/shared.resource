*** Variables ***
${RESOURCE_VAR}    resource value

*** Keywords ***
Shared Keyword
    [Arguments]    ${arg}
    RETURN    shared:${arg}
