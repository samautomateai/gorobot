package syntax

import (
    "os"
    "path/filepath"
    "reflect"
    "testing"
)

// M2 fixture contract tests exercise the exact source files used by Python
// reference AST parity rather than maintaining a separate copied Go fixture.
func TestM2DeclarationFixtureContracts(t *testing.T) {
    cases := []struct {
        file string
        settings []string
        variables []string
    }{
        {"declarations-basic.robot", []string{"Documentation", "Test Tags"}, []string{"${URL}", "@{EMPTY}", "&{SETTINGS}"}},
        {"declarations-continuations.robot", []string{"Documentation", "Library", "Resource", "Metadata"}, []string{"${GREETING}", "@{COLOURS}", "&{FLAGS}"}},
    }
    for _, tc := range cases {
        t.Run(tc.file, func(t *testing.T) {
            path := filepath.Join("..", "..", "compatibility", "m2-fixtures", tc.file)
            source, err := os.ReadFile(path)
            if err != nil { t.Fatal(err) }
            doc, err := Parse(string(source))
            if err != nil { t.Fatal(err) }
            model, err := BuildModel(doc)
            if err != nil { t.Fatal(err) }
            settings := make([]string, 0, len(model.Settings))
            for _, item := range model.Settings { settings = append(settings, item.Name) }
            variables := make([]string, 0, len(model.Variables))
            for _, item := range model.Variables { variables = append(variables, item.Name) }
            if !reflect.DeepEqual(settings, tc.settings) {
                t.Errorf("settings = %v, want %v", settings, tc.settings)
            }
            if !reflect.DeepEqual(variables, tc.variables) {
                t.Errorf("variables = %v, want %v", variables, tc.variables)
            }
            for _, item := range append(model.Settings, model.Variables...) {
                if item.Line < 1 { t.Errorf("missing source position: %#v", item) }
            }
        })
    }
}
