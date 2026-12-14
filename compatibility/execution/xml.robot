*** Settings ***
Library           XML

*** Variables ***
${DOC}            <root id="r1"><first a="1">text</first><second>tail<child>c1</child>between<child x="y">c2</child>end</second><third/></root>

*** Test Cases ***
Parse And Inspect
    ${root}=    Parse XML    ${DOC}
    Should Be Equal    ${root.tag}    root
    Should Be Equal    ${root.attrib}[id]    r1
    ${first}=    Get Element    ${root}    first
    Should Be Equal    ${first.text}    text
    Should Be Equal    ${first.tail}    ${None}
    ${children}=    Get Elements    ${root}    second/child
    Length Should Be    ${children}    2
    ${count}=    Get Element Count    ${root}    .//child
    Should Be Equal    ${count}    ${2}
    ${kids}=    Get Child Elements    ${root}
    Length Should Be    ${kids}    3
    Element Should Exist    ${root}    second/child[@x='y']
    Element Should Not Exist    ${root}    missing

Texts
    ${t}=    Get Element Text    ${DOC}    second
    Should Be Equal    ${t}    tailc1betweenc2end
    @{texts}=    Get Elements Texts    ${DOC}    second/child
    Should Be Equal    ${texts}    ${{['c1', 'c2']}}
    Element Text Should Be    ${DOC}    c2    second/child[2]
    Element Text Should Match    ${DOC}    t*t    first
    ${n}=    Get Element Text    <p>${SPACE}${SPACE}a \n${SPACE}${SPACE}b${SPACE}</p>    normalize_whitespace=True
    Should Be Equal    ${n}    a b

Attributes
    ${a}=    Get Element Attribute    ${DOC}    a    first
    Should Be Equal    ${a}    1
    ${d}=    Get Element Attribute    ${DOC}    nope    first    default=x
    Should Be Equal    ${d}    x
    ${attrs}=    Get Element Attributes    ${DOC}    second/child[last()]
    Should Be Equal    ${attrs}    ${{{'x': 'y'}}}
    Element Attribute Should Be    ${DOC}    id    r1
    Element Attribute Should Match    ${DOC}    id    r?
    Element Should Not Have Attribute    ${DOC}    x    first

XPath Features
    ${e}=    Get Element    ${DOC}    *[@a]
    Should Be Equal    ${e.tag}    first
    ${e}=    Get Element    ${DOC}    second/child[1]
    Should Be Equal    ${e.text}    c1
    ${e}=    Get Element    ${DOC}    .//child[@x]/..
    Should Be Equal    ${e.tag}    second
    ${e}=    Get Element    ${DOC}    second[child='c1']
    Should Be Equal    ${e.tag}    second
    ${e}=    Get Element    ${DOC}    *[child]
    Should Be Equal    ${e.tag}    second

Modification And Serialization
    ${root}=    Parse XML    <root><a>1</a><b/></root>
    Set Element Text    ${root}    new    xpath=a
    Set Element Attribute    ${root}    k    v    xpath=b
    Set Element Tag    ${root}    renamed    xpath=b
    Add Element    ${root}    <c>3</c>
    Add Element    ${root}    <z/>    index=0
    ${s}=    Element To String    ${root}
    Should Be Equal    ${s}    <root><z /><a>new</a><renamed k="v" /><c>3</c></root>
    Remove Element    ${root}    z
    Remove Element Attribute    ${root}    k    renamed
    Clear Element    ${root}    xpath=a
    ${s}=    Element To String    ${root}
    Should Be Equal    ${s}    <root><a /><renamed /><c>3</c></root>
    ${copy}=    Copy Element    ${root}    c
    Set Element Text    ${copy}    changed
    Element Text Should Be    ${root}    3    c

Escaping
    ${root}=    Parse XML    <r a="x&amp;y">&lt;tag&gt; &amp; more</r>
    Element Text Should Be    ${root}    <tag> & more
    Element Attribute Should Be    ${root}    a    x&y
    ${s}=    Element To String    ${root}
    Should Be Equal    ${s}    <r a="x&amp;y">&lt;tag&gt; &amp; more</r>

Namespaces
    ${root}=    Parse XML    <root xmlns="urn:x"><child>v</child></root>
    Should Be Equal    ${root.tag}    root
    Element Attribute Should Be    ${root}    xmlns    urn:x
    Element Text Should Be    ${root}    v    child
    ${s}=    Parse XML    <root xmlns="urn:x"><child>v</child></root>    strip_namespaces=True
    Element Should Not Have Attribute    ${s}    xmlns

Elements Equal
    Elements Should Be Equal    <a x="1"><b>t</b></a>    <a x="1"><b>t</b></a>
    Elements Should Match    <a x="10"><b>text</b></a>    <a x="1*"><b>t*</b></a>
    Elements Should Be Equal    <a>${SPACE}x${SPACE}${SPACE}y${SPACE}</a>    <a>x y</a>    normalize_whitespace=True
    Elements Should Be Equal    <a><b/></a>    <a><c/></a>    exclude_children=True

Save And Read Back
    ${path}=    Set Variable    ${TEMPDIR}${/}gorobot_xml_fixture.xml
    Save XML    <a><b>1</b></a>    ${path}
    Element Text Should Be    ${path}    1    b

Multiple Matches Fails
    Get Element    ${DOC}    second/child

No Match Fails
    Get Element    ${DOC}    nothing

Should Not Exist Fails
    Element Should Not Exist    ${DOC}    first

Should Not Exist Multiple Fails
    Element Should Not Exist    ${DOC}    second/child

Text Mismatch Fails
    Element Text Should Be    ${DOC}    other    first

Attribute Mismatch Fails
    Element Attribute Should Be    ${DOC}    a    2    first

Missing Attribute Mismatch Fails
    Element Attribute Should Be    ${DOC}    zz    2    first

Should Not Have Attribute Fails
    Element Should Not Have Attribute    ${DOC}    a    first

Elements Differ In Text
    Elements Should Be Equal    <a><b>1</b><b>2</b></a>    <a><b>1</b><b>3</b></a>

Elements Differ In Tag
    Elements Should Be Equal    <a/>    <b/>

Elements Differ In Attribute
    Elements Should Be Equal    <a x="1"/>    <a x="2"/>

Elements Differ In Child Count
    Elements Should Be Equal    <a><b/></a>    <a/>

Elements Do Not Match
    Elements Should Match    <a>abc</a>    <a>x*</a>

Custom Message
    Element Text Should Be    ${DOC}    nope    first    message=Custom text failure

Invalid XML Fails
    Run Keyword And Expect Error    ParseError: *    Parse XML    <a><b></a>
