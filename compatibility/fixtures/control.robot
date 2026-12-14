*** Test Cases ***
Loop And Branch
    FOR    ${i}    IN RANGE    3
        IF    $i == 1
            Log    middle
        ELSE
            Log    other
        END
    END
Exception Handling
    TRY
        Fail    expected
    EXCEPT    expected
        Log    handled
    END
