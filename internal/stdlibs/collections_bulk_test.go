package stdlibs

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/samautomateai/gorobot/internal/running"
)

func TestCollectionsBulkCalls(t *testing.T) {
	dir := t.TempDir()
	p := filepath.Join(dir, "bulk.robot")
	if err := os.WriteFile(p, []byte(collectionsBulkSuite), 0o600); err != nil {
		t.Fatal(err)
	}
	got := run(t, p)
	if tr := got["Bulk Collections Calls"]; tr == nil || tr.Status != running.PASS {
		t.Fatalf("bulk calls: %+v", tr)
	}
}

const collectionsBulkSuite = `*** Settings ***
Library    Collections

*** Test Cases ***
Bulk Collections Calls
    Run Keyword And Ignore Error    Append To List    ${1}
    Run Keyword And Ignore Error    Append To List    ${{[1, 2]}}
    No Operation
    No Operation
    Run Keyword And Ignore Error    Insert Into List    ${1}    x    v
    Run Keyword And Ignore Error    Insert Into List    ${{[1, 2]}}    x    v
    No Operation
    No Operation
    Run Keyword And Ignore Error    Set List Value    ${1}    x    v
    Run Keyword And Ignore Error    Set List Value    ${{[1, 2]}}    x    v
    No Operation
    No Operation
    Run Keyword And Ignore Error    Remove Values From List    ${1}
    Run Keyword And Ignore Error    Remove Values From List    ${{[1, 2]}}
    No Operation
    No Operation
    Run Keyword And Ignore Error    Remove From List    ${1}    x
    Run Keyword And Ignore Error    Remove From List    ${{[1, 2]}}    x
    No Operation
    No Operation
    Run Keyword And Ignore Error    Remove Duplicates    ${1}
    Run Keyword And Ignore Error    Remove Duplicates    ${{[1, 2]}}
    No Operation
    No Operation
    Run Keyword And Ignore Error    Get From List    ${1}    x
    Run Keyword And Ignore Error    Get From List    ${{[1, 2]}}    x
    No Operation
    No Operation
    Run Keyword And Ignore Error    Get Slice From List    ${1}
    Run Keyword And Ignore Error    Get Slice From List    ${{[1, 2]}}
    No Operation
    No Operation
    Run Keyword And Ignore Error    Count Values In List    ${1}    v
    Run Keyword And Ignore Error    Count Values In List    ${{[1, 2]}}    v
    No Operation
    No Operation
    Run Keyword And Ignore Error    Get Index From List    ${1}    v
    Run Keyword And Ignore Error    Get Index From List    ${{[1, 2]}}    v
    No Operation
    No Operation
    Run Keyword And Ignore Error    Copy List    ${1}
    Run Keyword And Ignore Error    Copy List    ${{[1, 2]}}
    No Operation
    No Operation
    Run Keyword And Ignore Error    Reverse List    ${1}
    Run Keyword And Ignore Error    Reverse List    ${{[1, 2]}}
    No Operation
    No Operation
    Run Keyword And Ignore Error    Sort List    ${1}
    Run Keyword And Ignore Error    Sort List    ${{[1, 2]}}
    No Operation
    No Operation
    Run Keyword And Ignore Error    List Should Contain Value    ${1}    v
    Run Keyword And Ignore Error    List Should Contain Value    ${{[1, 2]}}    v
    Run Keyword And Ignore Error    List Should Contain Value    ${{[1, 2]}}    v    ignore_case=yes
    Run Keyword And Ignore Error    List Should Contain Value    ${{[1, 2]}}    v    msg=custom
    Run Keyword And Ignore Error    List Should Not Contain Value    ${1}    v
    Run Keyword And Ignore Error    List Should Not Contain Value    ${{[1, 2]}}    v
    Run Keyword And Ignore Error    List Should Not Contain Value    ${{[1, 2]}}    v    ignore_case=yes
    Run Keyword And Ignore Error    List Should Not Contain Value    ${{[1, 2]}}    v    msg=custom
    Run Keyword And Ignore Error    List Should Not Contain Duplicates    ${1}
    Run Keyword And Ignore Error    List Should Not Contain Duplicates    ${{[1, 2]}}
    Run Keyword And Ignore Error    List Should Not Contain Duplicates    ${{[1, 2]}}    ignore_case=yes
    Run Keyword And Ignore Error    List Should Not Contain Duplicates    ${{[1, 2]}}    msg=custom
    Run Keyword And Ignore Error    Lists Should Be Equal    ${1}    ${{[1, 2]}}
    Run Keyword And Ignore Error    Lists Should Be Equal    ${{[1, 2]}}    ${{[1, 2]}}
    Run Keyword And Ignore Error    Lists Should Be Equal    ${{[1, 2]}}    ${{[1, 2]}}    ignore_case=yes
    Run Keyword And Ignore Error    Lists Should Be Equal    ${{[1, 2]}}    ${{[1, 2]}}    msg=custom
    Run Keyword And Ignore Error    List Should Contain Sub List    ${1}    ${{[1, 2]}}
    Run Keyword And Ignore Error    List Should Contain Sub List    ${{[1, 2]}}    ${{[1, 2]}}
    Run Keyword And Ignore Error    List Should Contain Sub List    ${{[1, 2]}}    ${{[1, 2]}}    ignore_case=yes
    Run Keyword And Ignore Error    List Should Contain Sub List    ${{[1, 2]}}    ${{[1, 2]}}    msg=custom
    Run Keyword And Ignore Error    Log List    ${1}
    Run Keyword And Ignore Error    Log List    ${{[1, 2]}}
    No Operation
    No Operation
    Run Keyword And Ignore Error    Convert To List    ${1}
    Run Keyword And Ignore Error    Convert To List    v
    No Operation
    No Operation
    Run Keyword And Ignore Error    Convert To Dictionary    ${1}
    Run Keyword And Ignore Error    Convert To Dictionary    v
    No Operation
    No Operation
    Run Keyword And Ignore Error    Set To Dictionary    ${1}
    Run Keyword And Ignore Error    Set To Dictionary    ${{{"a": 1}}}
    No Operation
    No Operation
    Run Keyword And Ignore Error    Remove From Dictionary    ${1}
    Run Keyword And Ignore Error    Remove From Dictionary    ${{{"a": 1}}}
    No Operation
    No Operation
    Run Keyword And Ignore Error    Pop From Dictionary    ${1}    nokey
    Run Keyword And Ignore Error    Pop From Dictionary    ${{{"a": 1}}}    nokey
    No Operation
    No Operation
    Run Keyword And Ignore Error    Keep In Dictionary    ${1}
    Run Keyword And Ignore Error    Keep In Dictionary    ${{{"a": 1}}}
    No Operation
    No Operation
    Run Keyword And Ignore Error    Copy Dictionary    ${1}
    Run Keyword And Ignore Error    Copy Dictionary    ${{{"a": 1}}}
    No Operation
    No Operation
    Run Keyword And Ignore Error    Get Dictionary Keys    ${1}
    Run Keyword And Ignore Error    Get Dictionary Keys    ${{{"a": 1}}}
    No Operation
    No Operation
    Run Keyword And Ignore Error    Get Dictionary Values    ${1}
    Run Keyword And Ignore Error    Get Dictionary Values    ${{{"a": 1}}}
    No Operation
    No Operation
    Run Keyword And Ignore Error    Get Dictionary Items    ${1}
    Run Keyword And Ignore Error    Get Dictionary Items    ${{{"a": 1}}}
    No Operation
    No Operation
    Run Keyword And Ignore Error    Get From Dictionary    ${1}    nokey
    Run Keyword And Ignore Error    Get From Dictionary    ${{{"a": 1}}}    nokey
    No Operation
    No Operation
    Run Keyword And Ignore Error    Dictionary Should Contain Key    ${1}    nokey
    Run Keyword And Ignore Error    Dictionary Should Contain Key    ${{{"a": 1}}}    nokey
    Run Keyword And Ignore Error    Dictionary Should Contain Key    ${{{"a": 1}}}    nokey    ignore_case=yes
    Run Keyword And Ignore Error    Dictionary Should Contain Key    ${{{"a": 1}}}    nokey    msg=custom
    Run Keyword And Ignore Error    Dictionary Should Not Contain Key    ${1}    nokey
    Run Keyword And Ignore Error    Dictionary Should Not Contain Key    ${{{"a": 1}}}    nokey
    Run Keyword And Ignore Error    Dictionary Should Not Contain Key    ${{{"a": 1}}}    nokey    ignore_case=yes
    Run Keyword And Ignore Error    Dictionary Should Not Contain Key    ${{{"a": 1}}}    nokey    msg=custom
    Run Keyword And Ignore Error    Dictionary Should Contain Value    ${1}    v
    Run Keyword And Ignore Error    Dictionary Should Contain Value    ${{{"a": 1}}}    v
    Run Keyword And Ignore Error    Dictionary Should Contain Value    ${{{"a": 1}}}    v    ignore_case=yes
    Run Keyword And Ignore Error    Dictionary Should Contain Value    ${{{"a": 1}}}    v    msg=custom
    Run Keyword And Ignore Error    Dictionary Should Not Contain Value    ${1}    v
    Run Keyword And Ignore Error    Dictionary Should Not Contain Value    ${{{"a": 1}}}    v
    Run Keyword And Ignore Error    Dictionary Should Not Contain Value    ${{{"a": 1}}}    v    ignore_case=yes
    Run Keyword And Ignore Error    Dictionary Should Not Contain Value    ${{{"a": 1}}}    v    msg=custom
    Run Keyword And Ignore Error    Dictionary Should Contain Item    ${1}    nokey    v
    Run Keyword And Ignore Error    Dictionary Should Contain Item    ${{{"a": 1}}}    nokey    v
    Run Keyword And Ignore Error    Dictionary Should Contain Item    ${{{"a": 1}}}    nokey    v    ignore_case=yes
    Run Keyword And Ignore Error    Dictionary Should Contain Item    ${{{"a": 1}}}    nokey    v    msg=custom
    Run Keyword And Ignore Error    Dictionaries Should Be Equal    ${1}    ${{{"a": 1}}}
    Run Keyword And Ignore Error    Dictionaries Should Be Equal    ${{{"a": 1}}}    ${{{"a": 1}}}
    Run Keyword And Ignore Error    Dictionaries Should Be Equal    ${{{"a": 1}}}    ${{{"a": 1}}}    ignore_case=yes
    Run Keyword And Ignore Error    Dictionaries Should Be Equal    ${{{"a": 1}}}    ${{{"a": 1}}}    msg=custom
    Run Keyword And Ignore Error    Dictionary Should Contain Sub Dictionary    ${1}    ${{{"a": 1}}}
    Run Keyword And Ignore Error    Dictionary Should Contain Sub Dictionary    ${{{"a": 1}}}    ${{{"a": 1}}}
    Run Keyword And Ignore Error    Dictionary Should Contain Sub Dictionary    ${{{"a": 1}}}    ${{{"a": 1}}}    ignore_case=yes
    Run Keyword And Ignore Error    Dictionary Should Contain Sub Dictionary    ${{{"a": 1}}}    ${{{"a": 1}}}    msg=custom
    Run Keyword And Ignore Error    Log Dictionary    ${1}
    Run Keyword And Ignore Error    Log Dictionary    ${{{"a": 1}}}
    No Operation
    No Operation
    Run Keyword And Ignore Error    Should Contain Match    ${1}    v
    Run Keyword And Ignore Error    Should Contain Match    ${{[1, 2]}}    v
    No Operation
    Run Keyword And Ignore Error    Should Contain Match    ${{[1, 2]}}    v    msg=custom
    Run Keyword And Ignore Error    Should Not Contain Match    ${1}    v
    Run Keyword And Ignore Error    Should Not Contain Match    ${{[1, 2]}}    v
    No Operation
    Run Keyword And Ignore Error    Should Not Contain Match    ${{[1, 2]}}    v    msg=custom
    Run Keyword And Ignore Error    Get Matches    ${1}    v
    Run Keyword And Ignore Error    Get Matches    ${{[1, 2]}}    v
    No Operation
    No Operation
    Run Keyword And Ignore Error    Get Match Count    ${1}    v
    Run Keyword And Ignore Error    Get Match Count    ${{[1, 2]}}    v
    No Operation
    No Operation
`

func TestStringBulkCalls(t *testing.T) {
	dir := t.TempDir()
	p := filepath.Join(dir, "bulk.robot")
	if err := os.WriteFile(p, []byte(stringBulkSuite), 0o600); err != nil {
		t.Fatal(err)
	}
	got := run(t, p)
	if tr := got["Bulk String Calls"]; tr == nil || tr.Status != running.PASS {
		t.Fatalf("bulk calls: %+v", tr)
	}
}

const stringBulkSuite = `*** Settings ***
Library    String

*** Test Cases ***
Bulk String Calls
    Run Keyword And Ignore Error    Convert To Lower Case    ${1}
    Run Keyword And Ignore Error    Convert To Lower Case    v
    Run Keyword And Ignore Error    Convert To Upper Case    ${1}
    Run Keyword And Ignore Error    Convert To Upper Case    v
    Run Keyword And Ignore Error    Convert To Title Case    ${1}
    Run Keyword And Ignore Error    Convert To Title Case    v
    Run Keyword And Ignore Error    Convert To Title Case    v    exclude=x
    Run Keyword And Ignore Error    Encode String To Bytes    ${1}    nope
    Run Keyword And Ignore Error    Encode String To Bytes    v    nope
    Run Keyword And Ignore Error    Encode String To Bytes    v    nope    errors=x
    Run Keyword And Ignore Error    Decode Bytes To String    ${1}    nope
    Run Keyword And Ignore Error    Decode Bytes To String    v    nope
    Run Keyword And Ignore Error    Decode Bytes To String    v    nope    errors=x
    Run Keyword And Ignore Error    Format String    ${1}
    Run Keyword And Ignore Error    Format String    v
    Run Keyword And Ignore Error    Get Line Count    ${1}
    Run Keyword And Ignore Error    Get Line Count    v
    Run Keyword And Ignore Error    Split To Lines    ${1}
    Run Keyword And Ignore Error    Split To Lines    v
    Run Keyword And Ignore Error    Split To Lines    v    start=x
    Run Keyword And Ignore Error    Split To Lines    v    end=x
    Run Keyword And Ignore Error    Get Line    ${1}    x
    Run Keyword And Ignore Error    Get Line    v    x
    Run Keyword And Ignore Error    Get Lines Containing String    ${1}    a(
    Run Keyword And Ignore Error    Get Lines Containing String    v    a(
    Run Keyword And Ignore Error    Get Lines Containing String    v    a(    case_insensitive=x
    Run Keyword And Ignore Error    Get Lines Matching Pattern    ${1}    a(
    Run Keyword And Ignore Error    Get Lines Matching Pattern    v    a(
    Run Keyword And Ignore Error    Get Lines Matching Pattern    v    a(    case_insensitive=x
    Run Keyword And Ignore Error    Get Lines Matching Regexp    ${1}    a(
    Run Keyword And Ignore Error    Get Lines Matching Regexp    v    a(
    Run Keyword And Ignore Error    Get Lines Matching Regexp    v    a(    partial_match=x
    Run Keyword And Ignore Error    Get Lines Matching Regexp    v    a(    flags=x
    Run Keyword And Ignore Error    Get Regexp Matches    ${1}    a(
    Run Keyword And Ignore Error    Get Regexp Matches    v    a(
    Run Keyword And Ignore Error    Get Regexp Matches    v    a(    flags=x
    Run Keyword And Ignore Error    Replace String    ${1}    v    v
    Run Keyword And Ignore Error    Replace String    v    v    v
    Run Keyword And Ignore Error    Replace String    v    v    v    count=x
    Run Keyword And Ignore Error    Replace String Using Regexp    ${1}    a(    v
    Run Keyword And Ignore Error    Replace String Using Regexp    v    a(    v
    Run Keyword And Ignore Error    Replace String Using Regexp    v    a(    v    count=x
    Run Keyword And Ignore Error    Replace String Using Regexp    v    a(    v    flags=x
    Run Keyword And Ignore Error    Remove String    ${1}
    Run Keyword And Ignore Error    Remove String    v
    Run Keyword And Ignore Error    Remove String Using Regexp    ${1}
    Run Keyword And Ignore Error    Remove String Using Regexp    v
    Run Keyword And Ignore Error    Remove String Using Regexp    v    flags=x
    Run Keyword And Ignore Error    Split String    ${1}
    Run Keyword And Ignore Error    Split String    v
    Run Keyword And Ignore Error    Split String    v    separator=x
    Run Keyword And Ignore Error    Split String    v    max_split=x
    Run Keyword And Ignore Error    Split String From Right    ${1}
    Run Keyword And Ignore Error    Split String From Right    v
    Run Keyword And Ignore Error    Split String From Right    v    separator=x
    Run Keyword And Ignore Error    Split String From Right    v    max_split=x
    Run Keyword And Ignore Error    Split String To Characters    ${1}
    Run Keyword And Ignore Error    Split String To Characters    v
    Run Keyword And Ignore Error    Fetch From Left    ${1}    v
    Run Keyword And Ignore Error    Fetch From Left    v    v
    Run Keyword And Ignore Error    Fetch From Right    ${1}    v
    Run Keyword And Ignore Error    Fetch From Right    v    v
    Run Keyword And Ignore Error    Generate Random String    
    Run Keyword And Ignore Error    Generate Random String    
    Run Keyword And Ignore Error    Generate Random String    length=x
    Run Keyword And Ignore Error    Generate Random String    chars=x
    Run Keyword And Ignore Error    Get Substring    ${1}    x
    Run Keyword And Ignore Error    Get Substring    v    x
    Run Keyword And Ignore Error    Get Substring    v    x    end=x
    Run Keyword And Ignore Error    Strip String    ${1}
    Run Keyword And Ignore Error    Strip String    v
    Run Keyword And Ignore Error    Strip String    v    mode=x
    Run Keyword And Ignore Error    Strip String    v    characters=x
    Run Keyword And Ignore Error    Should Be String    ${1}
    Run Keyword And Ignore Error    Should Be String    v
    Run Keyword And Ignore Error    Should Be String    v    msg=x
    Run Keyword And Ignore Error    Should Not Be String    ${1}
    Run Keyword And Ignore Error    Should Not Be String    v
    Run Keyword And Ignore Error    Should Not Be String    v    msg=x
    Run Keyword And Ignore Error    Should Be Unicode String    ${1}
    Run Keyword And Ignore Error    Should Be Unicode String    v
    Run Keyword And Ignore Error    Should Be Unicode String    v    msg=x
    Run Keyword And Ignore Error    Should Be Byte String    ${1}
    Run Keyword And Ignore Error    Should Be Byte String    v
    Run Keyword And Ignore Error    Should Be Byte String    v    msg=x
    Run Keyword And Ignore Error    Should Be Lower Case    ${1}
    Run Keyword And Ignore Error    Should Be Lower Case    v
    Run Keyword And Ignore Error    Should Be Lower Case    v    msg=x
    Run Keyword And Ignore Error    Should Be Upper Case    ${1}
    Run Keyword And Ignore Error    Should Be Upper Case    v
    Run Keyword And Ignore Error    Should Be Upper Case    v    msg=x
    Run Keyword And Ignore Error    Should Be Title Case    ${1}
    Run Keyword And Ignore Error    Should Be Title Case    v
    Run Keyword And Ignore Error    Should Be Title Case    v    msg=x
    Run Keyword And Ignore Error    Should Be Title Case    v    exclude=x
`

func TestXMLBulkCalls(t *testing.T) {
	dir := t.TempDir()
	p := filepath.Join(dir, "bulk.robot")
	if err := os.WriteFile(p, []byte(xmlBulkSuite), 0o600); err != nil {
		t.Fatal(err)
	}
	got := run(t, p)
	if tr := got["Bulk XML Calls"]; tr == nil || tr.Status != running.PASS {
		t.Fatalf("bulk calls: %+v", tr)
	}
}

const xmlBulkSuite = `*** Settings ***
Library    XML

*** Test Cases ***
Bulk XML Calls
    Run Keyword And Ignore Error    Parse Xml    ${1}
    Run Keyword And Ignore Error    Parse Xml    <r a="1"><c>t</c></r>
    Run Keyword And Ignore Error    Parse Xml    <r a="1"><c>t</c></r>    keep_clark_notation=x
    Run Keyword And Ignore Error    Parse Xml    <r a="1"><c>t</c></r>    strip_namespaces=x
    Run Keyword And Ignore Error    Evaluate Xpath    ${1}    v
    Run Keyword And Ignore Error    Evaluate Xpath    <r a="1"><c>t</c></r>    v
    Run Keyword And Ignore Error    Evaluate Xpath    <r a="1"><c>t</c></r>    v    context=x
    Run Keyword And Ignore Error    Get Element    ${1}
    Run Keyword And Ignore Error    Get Element    <r a="1"><c>t</c></r>
    Run Keyword And Ignore Error    Get Element    <r a="1"><c>t</c></r>    xpath=x
    Run Keyword And Ignore Error    Get Elements    ${1}    c
    Run Keyword And Ignore Error    Get Elements    <r a="1"><c>t</c></r>    c
    Run Keyword And Ignore Error    Get Child Elements    ${1}
    Run Keyword And Ignore Error    Get Child Elements    <r a="1"><c>t</c></r>
    Run Keyword And Ignore Error    Get Child Elements    <r a="1"><c>t</c></r>    xpath=x
    Run Keyword And Ignore Error    Get Element Count    ${1}
    Run Keyword And Ignore Error    Get Element Count    <r a="1"><c>t</c></r>
    Run Keyword And Ignore Error    Get Element Count    <r a="1"><c>t</c></r>    xpath=x
    Run Keyword And Ignore Error    Element Should Exist    ${1}
    Run Keyword And Ignore Error    Element Should Exist    <r a="1"><c>t</c></r>
    Run Keyword And Ignore Error    Element Should Exist    <r a="1"><c>t</c></r>    xpath=x
    Run Keyword And Ignore Error    Element Should Exist    <r a="1"><c>t</c></r>    message=x
    Run Keyword And Ignore Error    Element Should Not Exist    ${1}
    Run Keyword And Ignore Error    Element Should Not Exist    <r a="1"><c>t</c></r>
    Run Keyword And Ignore Error    Element Should Not Exist    <r a="1"><c>t</c></r>    xpath=x
    Run Keyword And Ignore Error    Element Should Not Exist    <r a="1"><c>t</c></r>    message=x
    Run Keyword And Ignore Error    Get Element Text    ${1}
    Run Keyword And Ignore Error    Get Element Text    <r a="1"><c>t</c></r>
    Run Keyword And Ignore Error    Get Element Text    <r a="1"><c>t</c></r>    xpath=x
    Run Keyword And Ignore Error    Get Element Text    <r a="1"><c>t</c></r>    normalize_whitespace=x
    Run Keyword And Ignore Error    Get Elements Texts    ${1}    c
    Run Keyword And Ignore Error    Get Elements Texts    <r a="1"><c>t</c></r>    c
    Run Keyword And Ignore Error    Get Elements Texts    <r a="1"><c>t</c></r>    c    normalize_whitespace=x
    Run Keyword And Ignore Error    Element Text Should Be    ${1}    v
    Run Keyword And Ignore Error    Element Text Should Be    <r a="1"><c>t</c></r>    v
    Run Keyword And Ignore Error    Element Text Should Be    <r a="1"><c>t</c></r>    v    xpath=x
    Run Keyword And Ignore Error    Element Text Should Be    <r a="1"><c>t</c></r>    v    normalize_whitespace=x
    Run Keyword And Ignore Error    Element Text Should Be    <r a="1"><c>t</c></r>    v    message=x
    Run Keyword And Ignore Error    Element Text Should Match    ${1}    a(
    Run Keyword And Ignore Error    Element Text Should Match    <r a="1"><c>t</c></r>    a(
    Run Keyword And Ignore Error    Element Text Should Match    <r a="1"><c>t</c></r>    a(    xpath=x
    Run Keyword And Ignore Error    Element Text Should Match    <r a="1"><c>t</c></r>    a(    normalize_whitespace=x
    Run Keyword And Ignore Error    Element Text Should Match    <r a="1"><c>t</c></r>    a(    message=x
    Run Keyword And Ignore Error    Get Element Attribute    ${1}    v
    Run Keyword And Ignore Error    Get Element Attribute    <r a="1"><c>t</c></r>    v
    Run Keyword And Ignore Error    Get Element Attribute    <r a="1"><c>t</c></r>    v    xpath=x
    Run Keyword And Ignore Error    Get Element Attribute    <r a="1"><c>t</c></r>    v    default=x
    Run Keyword And Ignore Error    Get Element Attributes    ${1}
    Run Keyword And Ignore Error    Get Element Attributes    <r a="1"><c>t</c></r>
    Run Keyword And Ignore Error    Get Element Attributes    <r a="1"><c>t</c></r>    xpath=x
    Run Keyword And Ignore Error    Element Attribute Should Be    ${1}    v    v
    Run Keyword And Ignore Error    Element Attribute Should Be    <r a="1"><c>t</c></r>    v    v
    Run Keyword And Ignore Error    Element Attribute Should Be    <r a="1"><c>t</c></r>    v    v    xpath=x
    Run Keyword And Ignore Error    Element Attribute Should Be    <r a="1"><c>t</c></r>    v    v    message=x
    Run Keyword And Ignore Error    Element Attribute Should Match    ${1}    v    a(
    Run Keyword And Ignore Error    Element Attribute Should Match    <r a="1"><c>t</c></r>    v    a(
    Run Keyword And Ignore Error    Element Attribute Should Match    <r a="1"><c>t</c></r>    v    a(    xpath=x
    Run Keyword And Ignore Error    Element Attribute Should Match    <r a="1"><c>t</c></r>    v    a(    message=x
    Run Keyword And Ignore Error    Element Should Not Have Attribute    ${1}    v
    Run Keyword And Ignore Error    Element Should Not Have Attribute    <r a="1"><c>t</c></r>    v
    Run Keyword And Ignore Error    Element Should Not Have Attribute    <r a="1"><c>t</c></r>    v    xpath=x
    Run Keyword And Ignore Error    Element Should Not Have Attribute    <r a="1"><c>t</c></r>    v    message=x
    Run Keyword And Ignore Error    Elements Should Be Equal    ${1}    v
    Run Keyword And Ignore Error    Elements Should Be Equal    <r a="1"><c>t</c></r>    v
    Run Keyword And Ignore Error    Elements Should Be Equal    <r a="1"><c>t</c></r>    v    exclude_children=x
    Run Keyword And Ignore Error    Elements Should Be Equal    <r a="1"><c>t</c></r>    v    normalize_whitespace=x
    Run Keyword And Ignore Error    Elements Should Match    ${1}    v
    Run Keyword And Ignore Error    Elements Should Match    <r a="1"><c>t</c></r>    v
    Run Keyword And Ignore Error    Elements Should Match    <r a="1"><c>t</c></r>    v    exclude_children=x
    Run Keyword And Ignore Error    Elements Should Match    <r a="1"><c>t</c></r>    v    normalize_whitespace=x
    Run Keyword And Ignore Error    Set Element Tag    ${1}    v
    Run Keyword And Ignore Error    Set Element Tag    <r a="1"><c>t</c></r>    v
    Run Keyword And Ignore Error    Set Element Tag    <r a="1"><c>t</c></r>    v    xpath=x
    Run Keyword And Ignore Error    Set Elements Tag    ${1}    v
    Run Keyword And Ignore Error    Set Elements Tag    <r a="1"><c>t</c></r>    v
    Run Keyword And Ignore Error    Set Elements Tag    <r a="1"><c>t</c></r>    v    xpath=x
    Run Keyword And Ignore Error    Set Element Text    ${1}
    Run Keyword And Ignore Error    Set Element Text    <r a="1"><c>t</c></r>
    Run Keyword And Ignore Error    Set Element Text    <r a="1"><c>t</c></r>    text=x
    Run Keyword And Ignore Error    Set Element Text    <r a="1"><c>t</c></r>    tail=x
    Run Keyword And Ignore Error    Set Element Text    <r a="1"><c>t</c></r>    xpath=x
    Run Keyword And Ignore Error    Set Elements Text    ${1}
    Run Keyword And Ignore Error    Set Elements Text    <r a="1"><c>t</c></r>
    Run Keyword And Ignore Error    Set Elements Text    <r a="1"><c>t</c></r>    text=x
    Run Keyword And Ignore Error    Set Elements Text    <r a="1"><c>t</c></r>    tail=x
    Run Keyword And Ignore Error    Set Elements Text    <r a="1"><c>t</c></r>    xpath=x
    Run Keyword And Ignore Error    Set Element Attribute    ${1}    v    v
    Run Keyword And Ignore Error    Set Element Attribute    <r a="1"><c>t</c></r>    v    v
    Run Keyword And Ignore Error    Set Element Attribute    <r a="1"><c>t</c></r>    v    v    xpath=x
    Run Keyword And Ignore Error    Set Elements Attribute    ${1}    v    v
    Run Keyword And Ignore Error    Set Elements Attribute    <r a="1"><c>t</c></r>    v    v
    Run Keyword And Ignore Error    Set Elements Attribute    <r a="1"><c>t</c></r>    v    v    xpath=x
    Run Keyword And Ignore Error    Remove Element Attribute    ${1}    v
    Run Keyword And Ignore Error    Remove Element Attribute    <r a="1"><c>t</c></r>    v
    Run Keyword And Ignore Error    Remove Element Attribute    <r a="1"><c>t</c></r>    v    xpath=x
    Run Keyword And Ignore Error    Remove Elements Attribute    ${1}    v
    Run Keyword And Ignore Error    Remove Elements Attribute    <r a="1"><c>t</c></r>    v
    Run Keyword And Ignore Error    Remove Elements Attribute    <r a="1"><c>t</c></r>    v    xpath=x
    Run Keyword And Ignore Error    Remove Element Attributes    ${1}
    Run Keyword And Ignore Error    Remove Element Attributes    <r a="1"><c>t</c></r>
    Run Keyword And Ignore Error    Remove Element Attributes    <r a="1"><c>t</c></r>    xpath=x
    Run Keyword And Ignore Error    Remove Elements Attributes    ${1}
    Run Keyword And Ignore Error    Remove Elements Attributes    <r a="1"><c>t</c></r>
    Run Keyword And Ignore Error    Remove Elements Attributes    <r a="1"><c>t</c></r>    xpath=x
    Run Keyword And Ignore Error    Add Element    ${1}    <r a="1"><c>t</c></r>
    Run Keyword And Ignore Error    Add Element    <r a="1"><c>t</c></r>    <r a="1"><c>t</c></r>
    Run Keyword And Ignore Error    Add Element    <r a="1"><c>t</c></r>    <r a="1"><c>t</c></r>    index=x
    Run Keyword And Ignore Error    Add Element    <r a="1"><c>t</c></r>    <r a="1"><c>t</c></r>    xpath=x
    Run Keyword And Ignore Error    Remove Element    ${1}
    Run Keyword And Ignore Error    Remove Element    <r a="1"><c>t</c></r>
    Run Keyword And Ignore Error    Remove Element    <r a="1"><c>t</c></r>    xpath=x
    Run Keyword And Ignore Error    Remove Element    <r a="1"><c>t</c></r>    remove_tail=x
    Run Keyword And Ignore Error    Remove Elements    ${1}
    Run Keyword And Ignore Error    Remove Elements    <r a="1"><c>t</c></r>
    Run Keyword And Ignore Error    Remove Elements    <r a="1"><c>t</c></r>    xpath=x
    Run Keyword And Ignore Error    Remove Elements    <r a="1"><c>t</c></r>    remove_tail=x
    Run Keyword And Ignore Error    Clear Element    ${1}
    Run Keyword And Ignore Error    Clear Element    <r a="1"><c>t</c></r>
    Run Keyword And Ignore Error    Clear Element    <r a="1"><c>t</c></r>    xpath=x
    Run Keyword And Ignore Error    Clear Element    <r a="1"><c>t</c></r>    clear_tail=x
    Run Keyword And Ignore Error    Copy Element    ${1}
    Run Keyword And Ignore Error    Copy Element    <r a="1"><c>t</c></r>
    Run Keyword And Ignore Error    Copy Element    <r a="1"><c>t</c></r>    xpath=x
    Run Keyword And Ignore Error    Element To String    ${1}
    Run Keyword And Ignore Error    Element To String    <r a="1"><c>t</c></r>
    Run Keyword And Ignore Error    Element To String    <r a="1"><c>t</c></r>    xpath=x
    Run Keyword And Ignore Error    Element To String    <r a="1"><c>t</c></r>    encoding=x
    Run Keyword And Ignore Error    Log Element    ${1}
    Run Keyword And Ignore Error    Log Element    <r a="1"><c>t</c></r>
    Run Keyword And Ignore Error    Log Element    <r a="1"><c>t</c></r>    level=x
    Run Keyword And Ignore Error    Log Element    <r a="1"><c>t</c></r>    xpath=x
`
