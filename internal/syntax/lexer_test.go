package syntax

import (
	"strings"
	"testing"
)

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

func TestPipeRowsLikeRobotFramework(t *testing.T) {
	for line, want := range map[string][]string{
		"| a | b |":                   {"a", "b"},
		"|  Log  |  x \\| y  |  |  |": {"Log", "x \\| y"},
		"| | | x":                     {"", "", "x"},
		"| a | b":                     {"a", "b"},
		"|a|":                         nil,
	} {
		if !isPipeRow(line) {
			if want != nil {
				t.Errorf("%q not a pipe row", line)
			}
			continue
		}
		row, _ := lexPipe(line, 1)
		var got []string
		for _, c := range row.Cells {
			got = append(got, c.Text)
		}
		if strings.Join(got, "|") != strings.Join(want, "|") || len(got) != len(want) {
			t.Errorf("%q: got %q want %q", line, got, want)
		}
	}
}
