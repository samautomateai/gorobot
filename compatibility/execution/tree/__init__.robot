*** Settings ***
Documentation     Top level init
Suite Setup       Set Global Variable    ${FROM_INIT}    init value
Test Tags         from-init
Resource          shared.resource
