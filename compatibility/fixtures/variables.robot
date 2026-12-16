*** Variables ***
${VALUE}    hello
@{ITEMS}    a    b
&{MAP}    key=value
*** Test Cases ***
Variables
    Should Be Equal    ${VALUE}    hello
    Length Should Be    ${ITEMS}    2
    Should Be Equal    ${MAP}[key]    value
User Keyword
    ${result}=    Echo Value    hello
    Should Be Equal    ${result}    hello
*** Keywords ***
Echo Value
    [Arguments]    ${value}
    RETURN    ${value}
