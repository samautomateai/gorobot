*** Settings ***
Library           OperatingSystem
Suite Setup       Create Directory    ${BASE}
Suite Teardown    Remove Directory    ${BASE}    recursive=True

*** Variables ***
${BASE}           ${TEMPDIR}${/}gorobot_os_fixture

*** Test Cases ***
Files
    Create File    ${BASE}${/}a.txt    hello\nworld
    Append To File    ${BASE}${/}a.txt    \nmore
    ${c}=    Get File    ${BASE}${/}a.txt
    Should Be Equal    ${c}    hello\nworld\nmore
    File Should Exist    ${BASE}${/}a.txt
    File Should Not Exist    ${BASE}${/}missing.txt
    Should Exist    ${BASE}${/}*.txt
    ${size}=    Get File Size    ${BASE}${/}a.txt
    Should Be Equal    ${size}    ${16}
    ${g}=    Grep File    ${BASE}${/}a.txt    wor
    Should Be Equal    ${g}    world
    Copy File    ${BASE}${/}a.txt    ${BASE}${/}b.txt
    Move File    ${BASE}${/}b.txt    ${BASE}${/}c.txt
    File Should Not Exist    ${BASE}${/}b.txt
    @{files}=    List Files In Directory    ${BASE}    *.txt
    Should Be Equal    ${files}    ${{['a.txt', 'c.txt']}}
    ${count}=    Count Files In Directory    ${BASE}
    Should Be Equal    ${count}    ${2}
    Remove File    ${BASE}${/}c.txt
    Touch    ${BASE}${/}empty.txt
    File Should Be Empty    ${BASE}${/}empty.txt
    File Should Not Be Empty    ${BASE}${/}a.txt

Directories
    Create Directory    ${BASE}${/}sub${/}deeper
    Directory Should Exist    ${BASE}${/}sub
    Directory Should Not Exist    ${BASE}${/}nope
    Directory Should Be Empty    ${BASE}${/}sub${/}deeper
    Directory Should Not Be Empty    ${BASE}${/}sub
    @{dirs}=    List Directories In Directory    ${BASE}
    Should Contain    ${dirs}    sub
    Copy Directory    ${BASE}${/}sub    ${BASE}${/}sub2
    Directory Should Exist    ${BASE}${/}sub2${/}deeper
    Remove Directory    ${BASE}${/}sub2    recursive=True
    Directory Should Not Exist    ${BASE}${/}sub2

Paths
    ${p}=    Join Path    a    b    c.txt
    Should Be Equal    ${p}    a${/}b${/}c.txt
    ${n}=    Normalize Path    a/./b/../c
    Should Be Equal    ${n}    a${/}c
    ${dir}    ${file}=    Split Path    a/b/c.txt
    Should Be Equal    ${file}    c.txt
    ${base}    ${ext}=    Split Extension    file.tar.gz
    Should Be Equal    ${base}.${ext}    file.tar.gz
    Should Be Equal    ${ext}    gz

Environment
    Set Environment Variable    GOROBOT_FIXTURE    value
    ${v}=    Get Environment Variable    GOROBOT_FIXTURE
    Should Be Equal    ${v}    value
    Environment Variable Should Be Set    GOROBOT_FIXTURE
    Should Be Equal    %{GOROBOT_FIXTURE}    value
    Remove Environment Variable    GOROBOT_FIXTURE
    Environment Variable Should Not Be Set    GOROBOT_FIXTURE
    ${d}=    Get Environment Variable    GOROBOT_FIXTURE    default
    Should Be Equal    ${d}    default

Run Commands
    ${rc}=    Run And Return Rc    exit 3
    Should Be Equal    ${rc}    ${3}
    ${out}=    Run    echo hi
    Should Be Equal    ${out}    hi
    ${rc}    ${out}=    Run And Return Rc And Output    echo out
    Should Be Equal    ${rc}:${out}    0:out

Missing File Fails
    File Should Exist    ${BASE}${/}nope.txt

Missing Directory Fails
    Directory Should Exist    ${BASE}${/}nodir

Get Missing File Fails
    Get File    ${BASE}${/}nope.txt

Missing Env Fails
    Get Environment Variable    GOROBOT_SURELY_UNSET
