Language: Finnish

*** Asetukset ***
Dokumentaatio    Localised suite using Finnish headers, settings and BDD prefixes.
Testin Tunnisteet    suomi
Testin Tagit    duplicate deprecated alias
Kirjasto    Collections

*** Muuttujat ***
${NIMI}    maailma

*** Testit ***
Finnish Settings And BDD
    [Dokumentaatio]    Finnish test settings
    [Tunnisteet]    yksi
    Oletetaan tervehdys    ${NIMI}
    Niin tulos on    Hei maailma
    Ja tulos on    Hei maailma

English BDD Still Works
    Given tervehdys    x
    Then tulos on    Hei x

Deprecated Finnish Alias Accepted
    [Tagit]    vanha
    No Operation

Library Imported With Finnish Setting
    ${l}=    Create List    a
    Append To List    ${l}    b
    Length Should Be    ${l}    2

Localised Boolean Is Not Truthy Conversion
    Should Be True    ${TRUE}

*** Avainsanat ***
Tervehdys
    [Argumentit]    ${kuka}
    VAR    ${RESULT}    Hei ${kuka}    scope=TEST

Tulos On
    [Argumentit]    ${odotettu}
    Should Be Equal    ${RESULT}    ${odotettu}
