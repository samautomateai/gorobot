...    Continuation in implicit comment section is ignored

*** Invalid Header ***
Content of invalid sections is ignored.

*Settings
...    Continues the header and is ignored
Documentation    Single-asterisk headers work.

*** Test Cases ***
    [Documentation]    A test without a name.
    Log    not executed

Assignment Only Row
    ${x}=

Variable Only Row
    ${TEST NAME}

Cells Looking Like Assignments In Template
    [Template]    Should Be Equal
    ${1}    ${1}
    ${x}=    ${x}=

Embedded Text Is Not An Assignment
    ${1} + ${2} = ${3}

Empty Test

Empty Keyword
    Empty

*** Not Valid Either ***
Ignored

*** Keywords ***
    No Operation

${a} + ${b} = ${c}
    Should Be True    ${a} + ${b} == ${c}

Empty
    [Documentation]    Only settings
