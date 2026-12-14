package syntax

import "testing"

func TestBuildModel(t *testing.T) {
	doc, err := Parse("*** Settings ***\nLibrary    Example\n*** Variables ***\n${x}    1\n*** Test Cases ***\nDemo\n    ${result}=    Add    1    2\n    [Tags]    smoke\n*** Keywords ***\nAdd\n    [Arguments]    ${a}    ${b}\n    RETURN    ${a}")
	if err != nil {
		t.Fatal(err)
	}
	m, err := BuildModel(doc)
	if err != nil {
		t.Fatal(err)
	}
	if len(m.Settings) != 1 || len(m.Variables) != 1 || len(m.Tests) != 1 || len(m.Keywords) != 1 {
		t.Fatalf("unexpected model: %#v", m)
	}
	call := m.Tests[0].Body[0]
	if call.Name != "Add" || len(call.Assignments) != 1 || len(call.Arguments) != 2 {
		t.Fatalf("unexpected call: %#v", call)
	}
	if m.Tests[0].Body[1].Kind != "setting" || m.Keywords[0].Body[1].Kind != "control" {
		t.Fatal("incorrect instruction classification")
	}
}

func TestBodyWithoutDeclaration(t *testing.T) {
	doc, err := Parse("*** Test Cases ***\n    Log    hello")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := BuildModel(doc); err == nil {
		t.Fatal("accepted orphan body")
	}
}
