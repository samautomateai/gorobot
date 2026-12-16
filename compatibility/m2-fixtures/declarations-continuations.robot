*** Settings ***
Documentation    First line
...    Second line
Library    Collections
Resource    shared.resource
Metadata    owner    qa
*** Variables ***
${GREETING}    hello
@{COLOURS}    red    green
...    blue
&{FLAGS}    enabled=True
...    active=False
