*** Settings ***
Library           DateTime

*** Test Cases ***
Convert Date Formats
    ${d}=    Convert Date    2014-06-11 10:07:42.123
    Should Be Equal    ${d}    2014-06-11 10:07:42.123
    ${d}=    Convert Date    2014-06-11
    Should Be Equal    ${d}    2014-06-11 00:00:00.000
    ${d}=    Convert Date    20140611 100742
    Should Be Equal    ${d}    2014-06-11 10:07:42.000
    ${d}=    Convert Date    2014-06-11 10:07:42.500    exclude_millis=True
    Should Be Equal    ${d}    2014-06-11 10:07:42
    ${d}=    Convert Date    2014-06-11 10:07:42    result_format=%d.%m.%Y %H:%M
    Should Be Equal    ${d}    11.06.2014 10:07
    ${d}=    Convert Date    11.06.2014    date_format=%d.%m.%Y
    Should Be Equal    ${d}    2014-06-11 00:00:00.000

Convert Time Formats
    ${t}=    Convert Time    1 minute 30 seconds
    Should Be Equal    ${t}    ${90.0}
    ${t}=    Convert Time    90    verbose
    Should Be Equal    ${t}    1 minute 30 seconds
    ${t}=    Convert Time    1h 2min 3.5s    compact
    Should Be Equal    ${t}    1h 2min 3s 500ms
    ${t}=    Convert Time    3723.5    timer
    Should Be Equal    ${t}    01:02:03.500
    ${t}=    Convert Time    3723.5    timer    exclude_millis=True
    Should Be Equal    ${t}    01:02:04
    ${t}=    Convert Time    01:00:00
    Should Be Equal    ${t}    ${3600.0}
    ${t}=    Convert Time    1.5s    exclude_millis=True
    Should Be Equal    ${t}    ${2}

Arithmetic
    ${d}=    Add Time To Date    2014-05-28 12:05:03.111    7 days
    Should Be Equal    ${d}    2014-06-04 12:05:03.111
    ${d}=    Subtract Time From Date    2014-06-04 12:05:03.111    7 days
    Should Be Equal    ${d}    2014-05-28 12:05:03.111
    ${t}=    Subtract Date From Date    2014-05-28 12:05:52    2014-05-28 12:05:10
    Should Be Equal    ${t}    ${42.0}
    ${t}=    Subtract Date From Date    2014-05-28 12:05:52    2014-05-27 12:05:10    verbose
    Should Be Equal    ${t}    1 day 42 seconds
    ${t}=    Add Time To Time    1 minute    42
    Should Be Equal    ${t}    ${102.0}
    ${t}=    Subtract Time From Time    00:02:30    100    timer
    Should Be Equal    ${t}    00:00:50.000

Current Date
    ${d}=    Get Current Date    result_format=%Y
    Should Match Regexp    ${d}    ^\\d{4}$
    ${e}=    Get Current Date    UTC    result_format=epoch
    Should Be True    ${e} > 1500000000

Invalid Date
    Convert Date    not a date

Invalid Time
    Convert Time    forever
