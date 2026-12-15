*** Settings ***
Library           GlobalListenerLib.py

*** Test Cases ***
Global library listener follows suites where it is imported
    Names Should Be    Listeners    First    Second    Other    Global library listener follows suites where it is imported
