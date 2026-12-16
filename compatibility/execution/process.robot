*** Settings ***
Library           Process

*** Test Cases ***
Run Process Shell
    ${result}=    Run Process    echo hello    shell=True
    Should Be Equal As Integers    ${result.rc}    0
    Should Be Equal    ${result.stdout}    hello
    Should Be Empty    ${result.stderr}

Run Process Return Code
    ${result}=    Run Process    exit 7    shell=True
    Should Be Equal As Integers    ${result.rc}    7

Run Process Stderr To Stdout
    ${result}=    Run Process    echo err 1>&2    shell=True    stderr=STDOUT
    Should Be Equal    ${result.stdout}    err

Start And Wait
    Start Process    echo background    shell=True    alias=bg
    ${result}=    Wait For Process    bg
    Should Be Equal    ${result.stdout}    background
    Process Should Be Stopped    bg

Split And Join
    @{args}=    Split Command Line    one "two three" 'four'
    Should Be Equal    ${args}    ${{['one', 'two three', 'four']}}
    ${line}=    Join Command Line    a    b c
    Should Be Equal    ${line}    a "b c"

Missing Command
    Run Process    gorobot-surely-missing-command
