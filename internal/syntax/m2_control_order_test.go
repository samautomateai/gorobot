package syntax

import "testing"

func TestTryBranchOrdering(t *testing.T) {
    valid := [][]string{
        {"TRY", "EXCEPT", "END"},
        {"TRY", "FINALLY", "END"},
        {"TRY", "EXCEPT", "EXCEPT", "END"},
        {"TRY", "EXCEPT", "ELSE", "END"},
        {"TRY", "EXCEPT", "ELSE", "FINALLY", "END"},
        {"TRY", "EXCEPT", "FINALLY", "END"},
        {"IF", "ELSE IF", "ELSE IF", "ELSE", "END"},
    }
    for _, sequence := range valid {
        if _, err := BuildTree(controls(sequence...)); err != nil {
            t.Errorf("rejected valid branch sequence %v: %v", sequence, err)
        }
    }
    invalid := [][]string{
        {"TRY", "ELSE", "END"},
        {"TRY", "FINALLY", "EXCEPT", "END"},
        {"TRY", "FINALLY", "ELSE", "END"},
        {"TRY", "EXCEPT", "ELSE", "EXCEPT", "END"},
        {"TRY", "EXCEPT", "ELSE", "ELSE", "END"},
        {"TRY", "EXCEPT", "FINALLY", "FINALLY", "END"},
        {"IF", "ELSE", "ELSE IF", "END"},
        {"IF", "ELSE", "ELSE", "END"},
    }
    for _, sequence := range invalid {
        if _, err := BuildTree(controls(sequence...)); err == nil {
            t.Errorf("accepted invalid branch sequence %v", sequence)
        }
    }
}

func TestNestedTryAndIfBranchOwnership(t *testing.T) {
    tree, err := BuildTree(controls(
        "TRY", "IF", "ELSE", "END", "EXCEPT", "IF", "END", "FINALLY", "END",
    ))
    if err != nil {
        t.Fatal(err)
    }
    if len(tree) != 1 || len(tree[0].Body) != 1 ||
        len(tree[0].Branches) != 2 || len(tree[0].Branches[0].Body) != 1 ||
        tree[0].EndLine != 9 {
        t.Fatalf("nested control flow lost branch ownership: %#v", tree)
    }
}
