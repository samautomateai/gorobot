*** Settings ***
Variables         libs/pyvars.py
Variables         libs/dynvars.py    custom

*** Test Cases ***
Python Variable File
    Should Be Equal    ${SCALAR_FROM_PY}    python scalar
    Should Be Equal    ${NUMBER_FROM_PY}    ${42}
    Should Be Equal    ${ITEMS_FROM_PY}    ${{['a', 'b']}}
    Should Be Equal    ${MAP_FROM_PY.k}    v
    Variable Should Not Exist    ${_private}

Dynamic Variable File With Arguments
    Should Be Equal    ${DYNAMIC}    custom-value
    Length Should Be    ${DYN_LIST}    2

Import Variables Keyword
    Import Variables    ${CURDIR}/libs/dynvars.py    runtime
    Should Be Equal    ${DYNAMIC}    runtime-value
