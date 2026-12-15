*** Settings ***
Library           ListenerLib.py
Library           GlobalListenerLib.py
Suite Setup       Events Should Be    start suite Listeners    kw ListenerLib.Events Should Be

*** Test Cases ***
First
    Log    hello
    Events Should Be    start suite Listeners    kw ListenerLib.Events Should Be
    ...    start First    kw BuiltIn.Log    kw ListenerLib.Events Should Be

Second
    Events Should Be    start suite Listeners    kw ListenerLib.Events Should Be
    ...    start First    kw BuiltIn.Log    kw ListenerLib.Events Should Be    end First    close
    ...    start Second    kw ListenerLib.Events Should Be
    Names Should Be    Listeners    First    Second
