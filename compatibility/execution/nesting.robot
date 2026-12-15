*** Test Cases ***
ELSE Inside FOR Inside IF
    IF    True
        FOR    ${x}    IN    a
            Log    ${x}
        ELSE
            Log    b
        END
    END

EXCEPT Inside IF Inside TRY
    TRY
        IF    True
            Fail    x
        EXCEPT
            Log    e
        END
    EXCEPT
        Log    outer
    END

BREAK Inside IF Without Loop
    IF    True
        BREAK
    END

BREAK In FINALLY In Loop
    FOR    ${x}    IN    a
        TRY
            Log    x
        FINALLY
            BREAK
        END
    END

Lonely END After Block
    IF    True
        Log    x
    END
    END

Inline IF Inside Block
    FOR    ${x}    IN    a
        IF    True    Log    x
    END

ELSE After Closed IF
    IF    True
        Log    x
    END
    ELSE
        Log    y

Unclosed IF Then Keyword Section Item
    IF    True
        Log    x
    Log    y

Error Then Unclosed
    BREAK
    IF    True
        Log    x

WHILE Bad Option
    WHILE    True    limit=2    on_limit=bad
        Log    x
    END

WHILE Two Conditions
    WHILE    a    b
        Log    x
    END

ELSE IF Two Conditions
    IF    False
        Log    x
    ELSE IF    a    b
        Log    y
    END

GROUP Two Names
    GROUP    a    b
        Log    x
    END

EXCEPT AS Without Value
    TRY
        Fail    x
    EXCEPT    AS
        Log    y
    END

FOR Bad Mode
    FOR    ${a}    ${b}    IN ZIP    ${{[1]}}    ${{[2]}}    mode=bad
        Log    ${a}
    END

TRY Empty Branches
    TRY
    EXCEPT
    END

*** Keywords ***
Return In Finally
    TRY
        Log    x
    FINALLY
        RETURN
    END

*** Test Cases ***
RETURN In FINALLY In Keyword
    Return In Finally
