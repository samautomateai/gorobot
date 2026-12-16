package syntax

import (
	"reflect"
	"testing"
)

func TestM2SettingsVariablesContinuations(t *testing.T) {
	source := "*** Settings ***\nDocumentation    First line\n...    Second line\nLibrary    Collections\nResource    shared.resource\nMetadata    owner    qa\n*** Variables ***\n${GREETING}    hello\n@{COLOURS}    red    green\n...    blue\n&{FLAGS}    enabled=True\n...    active=False\n"
	doc, err := Parse(source)
	if err != nil {
		t.Fatal(err)
	}
	model, err := BuildModel(doc)
	if err != nil {
		t.Fatal(err)
	}
	if len(model.Settings) != 4 || len(model.Variables) != 3 {
		t.Fatalf("unexpected declaration counts: %d settings, %d variables", len(model.Settings), len(model.Variables))
	}
	cases := []struct {
		got       Instruction
		name      string
		arguments []string
		line      int
	}{
		{model.Settings[0], "Documentation", []string{"First line", "Second line"}, 2},
		{model.Settings[3], "Metadata", []string{"owner", "qa"}, 6},
		{model.Variables[1], "@{COLOURS}", []string{"red", "green", "blue"}, 9},
		{model.Variables[2], "&{FLAGS}", []string{"enabled=True", "active=False"}, 11},
	}
	for _, tc := range cases {
		if tc.got.Name != tc.name || tc.got.Line != tc.line || !reflect.DeepEqual(tc.got.Arguments, tc.arguments) {
			t.Errorf("%s: got %#v, want line %d args %#v", tc.name, tc.got, tc.line, tc.arguments)
		}
	}
}

func TestM2EmptyVariableListIsPreserved(t *testing.T) {
	doc, err := Parse("*** Variables ***\n@{EMPTY}\n")
	if err != nil {
		t.Fatal(err)
	}
	model, err := BuildModel(doc)
	if err != nil {
		t.Fatal(err)
	}
	if len(model.Variables) != 1 || model.Variables[0].Name != "@{EMPTY}" || len(model.Variables[0].Arguments) != 0 {
		t.Fatalf("empty list declaration lost: %#v", model.Variables)
	}
}

func TestRowBreaksAndItemAssignment(t *testing.T) {
	src := "*** Settings ***\nDocumentation    a    b\n...    c\n*** Test Cases ***\nT\n    [Documentation]    x\n    ...    y    z\n    ${d}[key] =    Set Variable    1\n    ${v}=    Log    a\n    ...    b\n"
	doc, err := Parse(src)
	if err != nil {
		t.Fatal(err)
	}
	m, err := BuildModel(doc)
	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(m.Settings[0].RowBreaks, []int{2}) {
		t.Fatalf("settings breaks: %v", m.Settings[0].RowBreaks)
	}
	body := m.Tests[0].Body
	if !reflect.DeepEqual(body[0].RowBreaks, []int{1}) {
		t.Fatalf("doc breaks: %v", body[0].RowBreaks)
	}
	if len(body[1].Assignments) != 1 || body[1].Name != "Set Variable" {
		t.Fatalf("item assignment not recognised: %#v", body[1])
	}
	if !reflect.DeepEqual(body[2].RowBreaks, []int{1}) {
		t.Fatalf("call breaks: %v", body[2].RowBreaks)
	}
	// Expected values from Robot Framework's is_assign(allow_assign_mark=True,
	// allow_nested=True, allow_items=True).
	for cell, want := range map[string]bool{"${x}[": false, "@{x}[0]": true, "${x}[0]": true, "&{x}[k]": true,
		"${x}[0] =": true, "${x${y}}": true, "${a}x": false, "%{X}": false, "${1} + ${2} = ${3}": false} {
		if assignment(cell) != want {
			t.Errorf("assignment(%q) != %v", cell, want)
		}
	}
}
