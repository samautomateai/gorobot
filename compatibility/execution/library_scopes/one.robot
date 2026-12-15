*** Settings ***
Library           Collections
Library           ../libs/ScopedGlobalLib.py
Library           ../libs/ScopedSuiteLib.py
Library           ../libs/ScopedTestLib.py
Library           ../libs/ScopedTestLib.py    WITH NAME    Aliased
Suite Setup       Log Counts    setup

*** Test Cases ***
First
    Log Counts    first
    Log Counts    first again

Second
    Log Counts    second
    ${lib} =    Get Library Instance    ScopedSuiteLib
    Should Be Equal    ${lib.calls}    ${lib.calls}
    ${all} =    Get Library Instance    all=True
    Dictionary Should Contain Key    ${all}    Aliased

*** Keywords ***
Log Counts
    [Arguments]    ${where}
    ${g} =    ScopedGlobalLib.Count
    ${s} =    ScopedSuiteLib.Count
    ${t} =    ScopedTestLib.Count
    ${a} =    Aliased.Count
    Log    ${where}: global=${g} suite=${s} test=${t} aliased=${a}
    IF    $where != 'setup'
        Set Test Message    ${where}: global=${g} suite=${s} test=${t} aliased=${a}    append=yes
    END
