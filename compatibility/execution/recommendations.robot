*** Settings ***
Library    Collections
Library    String    AS    Str
Resource    tree/shared.resource

*** Test Cases ***
Typo In BuiltIn Keyword
    Shuold Be Equal    1    1

Typo With Case And Spaces
    log  many    a

Typo In Library Keyword
    Apend To List    ${{[]}}    x

Full Name With Typo
    Collections.Apend To List    ${{[]}}    x

Alias Full Name With Typo
    Str.Convert To Uper Case    x

Typo In Suite Keyword
    My Local Keywrd

Invalid Log Levels
    Run Keyword And Expect Error    *cannot be converted*    Log    x    level=NONE
    Run Keyword And Expect Error    *cannot be converted*    Set Log Level    bogus
    Log    x    level=debugg

Missing Argument Separator
    Log message

Missing Separator With Several Matches
    Should Be Equal As Strings1    1

Nothing Similar
    Completely Unrelated Thing Xyz

Old FOR Syntax
    :FOR    ${x}    IN    a

Escaped Backslash
    \\    Log    x

Run Keyword With Typo
    Run Keyword    Shuold Be True    ${True}

Keyword Should Exist Has No Recommendations
    Keyword Should Exist    Shuold Be Equal

Typo In Resource Keyword
    Shared Keywrd

Embedded Candidate
    Log Value Of 5 Times

*** Keywords ***
My Local Keyword
    No Operation

Log ${what} Times
    Log    ${what}
