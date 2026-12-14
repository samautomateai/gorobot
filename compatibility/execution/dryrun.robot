*** Test Cases ***
Valid
    Log    hello
    ${x}=    My Keyword    1
    FOR    ${i}    IN RANGE    10
        Should Be Equal    ${i}    ${i}
    END
    IF    False
        Fail    not run in dry run
    ELSE
        Log    x
    END
    Run Keyword    Log    nested
    Sleep    10 hours
Missing Keyword
    No Such Keyword
Wrong Arg Count
    Log
Bad In Nested
    Run Keyword    Missing Nested
Bad In User Keyword
    Calls Missing
Too Many Args To User Keyword
    My Keyword    1    2
Variables Not Resolved
    Log    ${not_defined_at_dry_run}
    Should Be Equal    ${x}    ${y}
*** Keywords ***
My Keyword
    [Arguments]    ${a}
    RETURN    ${a}
Calls Missing
    Not There
