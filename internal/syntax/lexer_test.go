package syntax

import "testing"

func TestLex(t *testing.T) {
	rows, err := Lex("\ufeff*** Test Cases ***\r\nExample\r\n    Log  hello world\tsecond")
	if err != nil {
		t.Fatal(err)
	}
	if len(rows) != 3 || len(rows[2].Cells) != 4 {
		t.Fatalf("unexpected rows: %#v", rows)
	}
	for i, want := range []string{"", "Log", "hello world", "second"} {
		if rows[2].Cells[i].Text != want {
			t.Fatalf("cell %d: %#v", i, rows[2].Cells[i])
		}
	}
	if rows[2].Cells[1].Column != 5 {
		t.Fatal("incorrect source column")
	}
}

func TestUnsupported(t *testing.T) {
	for _, source := range []string{string([]byte{255})} {
		if _, err := Lex(source); err == nil {
			t.Fatal("accepted unsupported input")
		}
	}
}

func FuzzLex(f *testing.F) {
	f.Add("    Log  hello")
	f.Add("*** Settings ***\nLibrary\tExample")
	f.Fuzz(func(t *testing.T, source string) { _, _ = Lex(source) })
}
