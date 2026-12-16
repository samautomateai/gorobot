*** Settings ***
Documentation     Unicode normalization, case folding and bytes handling in BuiltIn comparisons.

*** Test Cases ***
Strings Are NFC Normalized In Messages
    [Documentation]    FAIL Several failures occurred:
    ...
    ...    1) \xc4 (string) != \xc4 (string)
    ...
    ...    2) '\\xc4' != 'A\\u0308'
    ...
    ...    3) \xc4 == \xc4
    Run Keyword And Continue On Failure    Should Be Equal    \xc4    A\u0308
    Run Keyword And Continue On Failure    Should Be Equal    \xc4    A\u0308    formatter=ascii
    Run Keyword And Continue On Failure    Should Not Be Equal    A\u0308    A\u0308
    Should Be Equal As Strings    \xc4    A\u0308

Unnormalized Literals Are Preserved
    ${value} =    Set Variable    A\u0308
    Length Should Be    ${value}    2
    ${joined} =    Set Variable    x${value}
    Length Should Be    ${joined}    2

Case Folding
    Should Be Equal    Stra\xdfe    STRASSE    ignore_case=True
    Should Contain    ${{['Stra\xdfe']}}    strasse    ignore_case=True

Invalid Formatter
    [Documentation]    FAIL ValueError: Argument 'formatter' got value 'len' that cannot be converted to 'str', 'repr' or 'ascii'.
    Should Be Equal    a    b    formatter=len

Log Formatter Len Fails For Integers
    [Documentation]    FAIL TypeError: object of type 'int' has no len()
    Log    ab    formatter=LEN
    Log    ${42}    formatter=len

Bytes Comparisons
    [Documentation]    FAIL Several failures occurred:
    ...
    ...    1) ValueError: Argument '666' (integer) cannot be converted to bytes: 666 is not in range 0-255.
    ...
    ...    2) r f == r f
    ...
    ...    3) 'abc' does not contain 'x'
    ...
    ...    4) b'abc' contains 'b'b'' 1 time, not 2 times.
    Should Be Equal    ${{b'abc'}}    abc
    Should Be Equal    ${{b' ABC \t D'}}    abc d    ignore_case=True    strip_spaces=True    collapse_spaces=True
    Run Keyword And Continue On Failure    Should Be Equal    ${{b'a'}}    ${666}
    Run Keyword And Continue On Failure    Should Not Be Equal    ${{b' R \n F '}}    r f    ignore_case=True    strip_spaces=True    collapse_spaces=True
    Should Contain    ${{b'abc'}}    b
    Run Keyword And Continue On Failure    Should Contain    ${{b'abc'}}    x
    Should Contain X Times    ${{b'abca'}}    a    2
    Run Keyword And Continue On Failure    Should Contain X Times    ${{b'abc'}}    b    2

Contain Normalizes Dictionary Keys
    [Documentation]    FAIL Several failures occurred:
    ...
    ...    1) '{' a': 1}' does not contain 'b'
    ...
    ...    2) 'abc' does not contain any of 'x' or 'y'
    ...
    ...    3) One or more item required.
    Should Contain    ${{{' A': 1}}}    a    ignore_case=True    strip_spaces=True
    Run Keyword And Continue On Failure    Should Contain    ${{{' a': 1}}}    b    strip_spaces=LEADING
    Run Keyword And Continue On Failure    Should Contain Any    abc    x    y
    Run Keyword And Continue On Failure    Should Contain Any    abc
    Should Not Contain Any    abc    X    Y    ignore_case=yes

Multiline Diff Keeps Line Endings
    [Documentation]    FAIL Multiline strings are different:
    ...    --- first
    ...    +++ second
    ...    @@ -1,3 +1,3 @@
    ...    ${SPACE}'a\\r\\n'
    ...    -'b\\n'
    ...    +'B\\n'
    ...    ${SPACE}'c'
    Should Be Equal    a\r\nb\nc    a\r\nB\nc    formatter=repr

Unclosed Variables
    [Documentation]    FAIL Several failures occurred:
    ...
    ...    1) Variable '${foo y' was not closed properly.
    ...
    ...    2) Variable item '${list}[0' was not closed properly.
    ...
    ...    3) Variable '${x${y}' was not closed properly.
    ...
    ...    4) Variable '%{HOME' was not closed properly.
    ${list} =    Create List    a
    Log    \${foo
    Run Keyword And Continue On Failure    Log    x ${foo y
    Run Keyword And Continue On Failure    Log    ${list}[0
    Run Keyword And Continue On Failure    Log    ${x${y}
    Run Keyword And Continue On Failure    Log    %{HOME
