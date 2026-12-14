package syntax

import "testing"

func controls(names ...string) []Instruction {
	var out []Instruction
	for i, n := range names {
		out = append(out, Instruction{Kind: "control", Name: n, Line: i + 1})
	}
	return out
}

func TestBuildTree(t *testing.T) {
	tree, err := BuildTree(controls("FOR", "IF", "CONTINUE", "ELSE IF", "RETURN", "ELSE", "BREAK", "END", "END", "TRY", "EXCEPT", "ELSE", "FINALLY", "END"))
	if err != nil {
		t.Fatal(err)
	}
	if len(tree) != 2 || tree[0].EndLine != 9 || len(tree[0].Body) != 1 || len(tree[0].Body[0].Branches) != 2 || len(tree[1].Branches) != 3 {
		t.Fatalf("unexpected tree: %#v", tree)
	}
}

func TestInvalidTree(t *testing.T) {
	for _, names := range [][]string{{"END"}, {"IF"}, {"ELSE"}, {"IF", "ELSE", "ELSE", "END"}, {"TRY", "END"}, {"TRY", "FINALLY", "EXCEPT", "END"}, {"BREAK"}, {"WHILE", "EXCEPT", "END"}} {
		if _, err := BuildTree(controls(names...)); err == nil {
			t.Fatalf("accepted %v", names)
		}
	}
}
