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

func TestHeaderContinuationIgnored(t *testing.T) {
	// Like Robot Framework, "..." right after a header continues the header.
	doc, err := Parse("*** Settings ***\n...    value\nDocumentation    x\n")
	if err != nil || len(doc.Sections[0].Statements) != 1 {
		t.Fatalf("%v %+v", err, doc.Sections)
	}
}

// M2: preserve the source positions of UTF-8 cells and reject malformed input.
func TestParseUTF8SourcePosition(t *testing.T) {
	doc, err := Parse("*** Test Cases ***\nExample\n    Log    café")
	if err != nil {
		t.Fatal(err)
	}
	rows := doc.Sections[0].Statements
	if len(rows) != 2 {
		t.Fatalf("unexpected statements: %#v", rows)
	}
	cell := rows[1].Rows[0].Cells[2]
	if cell.Text != "café" || cell.Column != 12 || rows[1].Rows[0].Line != 3 {
		t.Fatalf("lost UTF-8 source location: %#v", cell)
	}
}

func TestParseRejectsInvalidUTF8(t *testing.T) {
	if _, err := Parse("*** Test Cases ***\\n" + string([]byte{0xff})); err == nil {
		t.Fatal("invalid UTF-8 accepted")
	}
}

// M2 regression adapted from Robot Framework v7.5.1
// atest/testdata/tags/test_tags.robot (upstream Apache-2.0).
// Verifies that test-level [Tags] and suite-level Test Tags remain separate rows.
func TestUpstreamTestTagsStructure(t *testing.T) {
	source := `*** Settings ***
Test Tags       test    tags

*** Test Cases ***
No own tags
	No Operation

Own tags
	[Tags]    own    tags
	No Operation
`
	doc, err := Parse(source)
	if err != nil {
		t.Fatal(err)
	}
	if len(doc.Sections) != 2 || doc.Sections[0].Kind != "settings" || doc.Sections[1].Kind != "tests" {
		t.Fatalf("unexpected sections: %#v", doc.Sections)
	}
	settings := doc.Sections[0].Statements
	if len(settings) != 1 || settings[0].Rows[0].Cells[0].Text != "Test Tags" {
		t.Fatalf("lost suite-level tags: %#v", settings)
	}
	tests := doc.Sections[1].Statements
	if len(tests) != 5 || tests[3].Rows[0].Cells[1].Text != "[Tags]" || tests[3].Rows[0].Cells[2].Text != "own" {
		t.Fatalf("lost test-level tags: %#v", tests)
	}
}
