package syntax

import (
    "reflect"
    "testing"
)

func TestM2SettingsVariablesContinuations(t *testing.T) {
    source := "*** Settings ***\nDocumentation    First line\n...    Second line\nLibrary    Collections\nResource    shared.resource\nMetadata    owner    qa\n*** Variables ***\n${GREETING}    hello\n@{COLOURS}    red    green\n...    blue\n&{FLAGS}    enabled=True\n...    active=False\n"
    doc, err := Parse(source)
    if err != nil { t.Fatal(err) }
    model, err := BuildModel(doc)
    if err != nil { t.Fatal(err) }
    if len(model.Settings) != 4 || len(model.Variables) != 3 {
        t.Fatalf("unexpected declaration counts: %d settings, %d variables", len(model.Settings), len(model.Variables))
    }
    cases := []struct {
        got Instruction
        name string
        arguments []string
        line int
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
    if err != nil { t.Fatal(err) }
    model, err := BuildModel(doc)
    if err != nil { t.Fatal(err) }
    if len(model.Variables) != 1 || model.Variables[0].Name != "@{EMPTY}" || len(model.Variables[0].Arguments) != 0 {
        t.Fatalf("empty list declaration lost: %#v", model.Variables)
    }
}
