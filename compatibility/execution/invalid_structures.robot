*** Test Cases ***
Unclosed IF Swallows Rest
    Log    before
    IF    True
        Log    inside

Steps Before Error Run
    Log    runs
    IF    True
    END

ELSE IF After ELSE
    IF    True
        Log    a
    ELSE
        Log    b
    ELSE IF    True
        Log    c
    END

Two ELSE Branches
    IF    False
        Log    a
    ELSE
        Log    b
    ELSE
        Log    c
    END

IF Without Condition
    IF
        Log    x
    END

IF With Two Conditions
    IF    1    2    3
        Log    x
    END

ELSE With Argument
    IF    False
        Log    x
    ELSE    extra
        Log    y
    END

Empty ELSE Branch
    IF    False
        Log    x
    ELSE
    END

Lonely END
    Log    x
    END

Lonely ELSE
    ELSE
    Log    x

Lonely ELSE IF
    ELSE IF    True
    Log    x

END With Argument
    IF    True
        Log    x
    END    extra

Unclosed FOR
    FOR    ${x}    IN    a    b
        Log    ${x}

Empty FOR
    FOR    ${x}    IN    a
    END

FOR Without Values
    FOR    ${x}    IN
        Log    ${x}
    END

FOR Without IN
    FOR    ${x}
        Log    ${x}
    END

FOR Invalid Variable
    FOR    x    IN    a
        Log    x
    END

FOR No Variables
    FOR    IN    a
        Log    x
    END

Unclosed WHILE
    WHILE    False
        Log    x

Empty WHILE
    WHILE    False
    END

WHILE Without Condition
    WHILE
        Log    x
    END

Unclosed TRY
    TRY
        Log    x
    EXCEPT
        Log    y

TRY Without EXCEPT
    TRY
        Log    x
    END

EXCEPT After FINALLY
    TRY
        Fail    x
    FINALLY
        Log    f
    EXCEPT
        Log    e
    END

Two FINALLY
    TRY
        Log    x
    FINALLY
        Log    f
    FINALLY
        Log    g
    END

Empty Pattern EXCEPT Not Last
    TRY
        Fail    x
    EXCEPT
        Log    a
    EXCEPT    x
        Log    b
    END

Lonely EXCEPT
    EXCEPT
    Log    x

Lonely FINALLY
    FINALLY
    Log    x

BREAK Outside Loop
    Log    a
    BREAK

CONTINUE Outside Loop
    CONTINUE

RETURN In Test
    RETURN

Unclosed GROUP
    GROUP    g
        Log    x

Empty GROUP
    GROUP    g
    END

Multiple Errors
    IF
    END

Nested Unclosed
    FOR    ${x}    IN    a
        IF    True
            Log    x
    END

Error In Keyword
    Keyword With Unclosed IF

Keyword With BREAK
    Break Keyword

Empty Test

Nested Inline IF
    IF    True    IF    True    Log    x

Inline IF Assign With Non Keyword
    ${x} =    IF    True    RETURN    ELSE    Log    y

*** Keywords ***
Keyword With Unclosed IF
    IF    True
        Log    x

Break Keyword
    BREAK
