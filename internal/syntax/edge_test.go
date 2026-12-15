package syntax

import "testing"

func TestSectionVariants(t *testing.T) {
	for name, want := range map[string]string{
		"*** Setting ***": "settings", "*** Variable ***": "variables",
		"*** Task ***": "tasks", "*** Keyword ***": "keywords",
		"*** Comment ***": "comments", "*** Unknown ***": "invalid", "*Settings": "settings",
		"not a header": "",
	} {
		if got := sectionKind(name); got != want {
			t.Errorf("%s: got %q want %q", name, got, want)
		}
	}
}

func TestParserEdges(t *testing.T) {
	doc, err := Parse("preamble\n*** Comments ***\ncomment\n*** Test Cases ***\nExample\n    Log    first    # ignored\n    ...    second\n    \n")
	if err != nil {
		t.Fatal(err)
	}
	if len(doc.Preamble) != 1 || len(doc.Sections[0].Statements) != 1 {
		t.Fatal(doc)
	}
	m, err := BuildModel(doc)
	if err != nil {
		t.Fatal(err)
	}
	args := m.Tests[0].Body[0].Arguments
	if len(args) != 2 || args[0] != "first" || args[1] != "second" {
		t.Fatal(args)
	}
	if _, err := Parse("\xff"); err == nil {
		t.Error("accepted invalid UTF-8")
	}
	// Unknown sections are reported by the runner and their content ignored.
	doc, err = Parse("*** Unknown ***\nignored    row\n*** Test Cases ***\nT\n    Log    x\n")
	if err != nil || doc.Sections[0].Kind != "invalid" || len(doc.Sections[1].Statements) != 2 {
		t.Fatalf("unknown section: %v %+v", err, doc.Sections)
	}
}

func TestLexEscapes(t *testing.T) {
	rows, err := Lex("| | Log | a\\|b | x|y | tail\n    Log    a\\ b")
	if err != nil {
		t.Fatal(err)
	}
	if len(rows[0].Cells) != 5 || rows[0].Cells[2].Text != "a\\|b" || rows[0].Cells[4].Text != "tail" {
		t.Fatal(rows)
	}
	if rows[1].Cells[2].Text != "a\\ b" {
		t.Fatal(rows)
	}
}

func TestModelInvalidInstruction(t *testing.T) {
	doc, err := Parse("*** Test Cases ***\nExample\n    ${x}=\n")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := BuildModel(doc); err == nil {
		t.Fatal("accepted assignment without keyword")
	}
}
