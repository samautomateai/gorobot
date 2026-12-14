package stdlibs

import (
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"github.com/samautomateai/gorobot/internal/pyexpr"
	"github.com/samautomateai/gorobot/internal/running"
)

func TestXMLFixture(t *testing.T) {
	_, file, _, _ := runtime.Caller(0)
	got := run(t, filepath.Join(filepath.Dir(file), "..", "..", "compatibility", "execution", "xml.robot"))
	for _, name := range []string{"Parse And Inspect", "Texts", "Attributes", "XPath Features", "Modification And Serialization",
		"Escaping", "Namespaces", "Elements Equal", "Save And Read Back", "Invalid XML Fails"} {
		if got[name].Status != running.PASS {
			t.Errorf("%s: %s", name, got[name].Message)
		}
	}
	if got["Elements Differ In Text"].Message != "Different text at 'a/b[2]': 2 != 3" {
		t.Errorf("location message: %q", got["Elements Differ In Text"].Message)
	}
}

func TestXMLExtras(t *testing.T) {
	dir := t.TempDir()
	src := `*** Settings ***
Library    XML

*** Test Cases ***
Extras
    ${root}=    Parse XML    <r><a i="1">x<b/>t1</a><a i="2"/><a i="3"/></r>
    Set Elements Tag    ${root}    z    xpath=a[@i='3']
    Set Elements Text    ${root}    v    tail=T    xpath=a[@i!='1']
    Set Elements Attribute    ${root}    k    v    xpath=a
    Remove Elements Attribute    ${root}    k    xpath=a
    Remove Elements Attributes    ${root}    xpath=a
    Remove Element Attributes    ${root}    xpath=z
    ${l}=    Get Element    ${root}    a[last()]
    ${l2}=    Get Element    ${root}    a[last()-1]
    Remove Elements    ${root}    a/b
    Remove Element    ${root}    a[1]    remove_tail=True
    ${s}=    Log Element    ${root}
    ${b}=    Element To String    ${root}    encoding=UTF-8
    Add Element    ${root}    <n/>    index=-100
    Add Element    ${root}    <n/>    index=100
    Clear Element    ${root}    xpath=z    clear_tail=True
    Run Keyword And Expect Error    *    Get Element    ${root}    .//n
    ${g}=    Evaluate    $root.get('missing', 'dflt')
    Should Be Equal    ${g}    dflt
    ${tail}=    Get Element    <r><a/>tail</r>    a
    Should Be Equal    ${tail.tail}    tail
    ${p}=    Parse XML    ${CURDIR}${/}doc.xml
    ${bytes}=    Convert To Bytes    <q/>
    ${e}=    Parse XML    ${bytes}
    Element Should Exist    ${bytes}
    Run Keyword And Expect Error    Source 'nofile.xml' does not exist.    Get Element    nofile.xml
    Run Keyword And Expect Error    Source 'nofile.xml' does not exist.    Parse XML    nofile.xml
    Run Keyword And Expect Error    *Cannot remove root*    Remove Element    <a/>    .
    Run Keyword And Expect Error    *Cannot remove root*    Remove Elements    <a/>    .
    Run Keyword And Expect Error    Attribute name can not be empty.    Set Element Attribute    <a/>    ${EMPTY}    v
    Run Keyword And Expect Error    Attribute name can not be empty.    Set Elements Attribute    <a/>    ${EMPTY}    v
    Run Keyword And Expect Error    *SyntaxError*    Get Elements    <a/>    /abs
    Run Keyword And Expect Error    *SyntaxError*    Get Elements    <a/>    b[
    Run Keyword And Expect Error    *SyntaxError*    Get Elements    <a/>    b/
    Run Keyword And Expect Error    *SyntaxError*    Get Elements    <a/>    b[0]
    Run Keyword And Expect Error    *SyntaxError*    Get Elements    <a/>    b[last()-x]
    Run Keyword And Expect Error    custom    Element Should Exist    <a/>    b    message=custom
    Run Keyword And Expect Error    custom    Element Should Not Exist    <a/>    .    message=custom
    Run Keyword And Expect Error    *does not exist*    Element Attribute Should Match    <a/>    x    y
    Run Keyword And Expect Error    *does not match*    Element Text Should Match    <a>t</a>    x
    Run Keyword And Expect Error    *attribute names*    Elements Should Be Equal    <a x="1"/>    <a y="1"/>
    Run Keyword And Expect Error    *tail text*    Elements Should Be Equal    <a><b/>x</a>    <a><b/>y</a>
    Run Keyword And Expect Error    ParseError*    Parse XML    <a/><b/>
    Run Keyword And Expect Error    ParseError*    Get Element    <a><b></a>
    Run Keyword And Expect Error    ParseError*    Parse XML    ${CURDIR}${/}bad.xml
    Run Keyword And Expect Error    ParseError*    Get Element    ${CURDIR}${/}bad.xml
    ${ns}=    Parse XML    <r xmlns:p="urn:p" p:at="1" xml:lang="en"><p:c/></r>
    Save XML    <a/>    ${CURDIR}${/}missing_dir${/}x.xml
`
	writeTestFile(filepath.Join(dir, "doc.xml"), "<doc/>")
	writeTestFile(filepath.Join(dir, "bad.xml"), "<doc>")
	p := filepath.Join(dir, "x.robot")
	if err := writeTestFile(p, src); err != nil {
		t.Fatal(err)
	}
	for name, tr := range run(t, p) {
		if tr.Status != running.FAIL || !strings.Contains(tr.Message, "missing_dir") {
			t.Errorf("%s: %s %s", name, tr.Status, tr.Message)
		}
	}
	e := &Element{Tag: "t", Attrib: pyexpr.NewDict()}
	if e.String() != "<Element 't'>" || e.TypeName() != "Element" {
		t.Fatal("repr")
	}
	if _, err := e.GetAttr("nope"); err == nil {
		t.Fatal("bad attr")
	}
	if _, err := e.Call(nil, nil); err == nil {
		t.Fatal("call")
	}
	get, _ := e.GetAttr("get")
	if _, err := pyexpr.Call(get, nil, nil); err == nil {
		t.Fatal("get without args")
	}
	if v, _ := pyexpr.Call(get, []any{"x"}, nil); v != nil {
		t.Fatal("get default")
	}
	if _, err := parseXML(strings.NewReader(""), false); err == nil {
		t.Fatal("empty xml")
	}
}
