*** Settings ***
Documentation     Secret typed variables (RF 7.4+).

*** Variables ***
${ENVSEC: Secret}       %{GOROBOT_UNSET_SECRET=hidden}
${JOINED: Secret}       a\=${ENVSEC}-${1}
${PLAIN: Secret}        no secret here
${AS_STR: str}          ${ENVSEC}
@{LIST: Secret}         ${ENVSEC}    =%{GOROBOT_UNSET_SECRET=x}=    @{EMPTY}
@{BADLIST: Secret}      ${ENVSEC}    plain
&{DICT: Secret=Secret}  %{GOROBOT_UNSET_SECRET=k}=${ENVSEC}    k\=%{GOROBOT_UNSET_SECRET=k}=v${ENVSEC}
&{DICT2: Secret}        a=${ENVSEC}    &{EMPTY}
&{BADDICT: Secret}      a=plain

*** Test Cases ***
Scalars
    Should Be Equal    ${ENVSEC.value}    hidden
    Should Be Equal    ${JOINED.value}    a=hidden-1
    Should Be Equal    ${ENVSEC}    ${ENVSEC}
    Variable Should Not Exist    ${PLAIN}
    Variable Should Not Exist    ${AS_STR}
    Log    ${ENVSEC}

Collections
    Length Should Be    ${LIST}    2
    Should Be Equal    ${{$LIST[1].value}}    =x=
    Length Should Be    ${DICT}    2
    Should Be Equal    ${{$DICT2["a"].value}}    hidden
    Variable Should Not Exist    ${BADLIST}
    Variable Should Not Exist    ${BADDICT}

VAR joined
    VAR    ${x: Secret}    pre%{GOROBOT_UNSET_SECRET=val}
    Should Be Equal    ${x.value}    preval
    VAR    ${y: Secret | int}    ${42}
    Should Be Equal    ${y}    ${42}
    VAR    @{l: secret}    ${x}    ${ENVSEC}
    Length Should Be    ${l}    2
    VAR    &{d: secret}    k=${x}
    Should Be Equal    ${{$d["k"].value}}    preval

VAR to string fails
    VAR    ${s: str}    ${ENVSEC}

VAR non-secret fails
    VAR    ${bad: Secret}    ${1}

VAR plain string fails
    VAR    ${bad: Secret}    plain ${1}

VAR broken
    VAR    ${b: Secret}    ${broken

User keyword argument
    Takes Secret    ${ENVSEC}
    Takes Secret    not secret

*** Keywords ***
Takes Secret
    [Arguments]    ${s: Secret}
    Log    ${s}
