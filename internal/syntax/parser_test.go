package syntax

import "testing"

func TestParse(t *testing.T) {
	doc, err := Parse("*** Settings ***\nLibrary    Example\n*** Test Cases ***\nDemo\n    Log    hello\n    ...    world\n    # comment\n| | Log | pipe value |")
	if err != nil {
		t.Fatal(err)
	}
	if len(doc.Sections) != 2 || doc.Sections[1].Kind != "tests" {
		t.Fatalf("sections: %#v", doc)
	}
	st := doc.Sections[1].Statements
	if len(st) != 3 || len(st[1].Rows) != 2 || st[2].Rows[0].Cells[1].Text != "Log" {
		t.Fatalf("statements: %#v", st)
	}
}

func TestOrphanContinuation(t *testing.T) {
	if _, err := Parse("*** Settings ***\n...    value"); err == nil {
		t.Fatal("accepted orphan continuation")
	}
}
