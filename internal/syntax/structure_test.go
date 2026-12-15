package syntax

import (
	"reflect"
	"strings"
	"testing"
)

func lenientTree(t *testing.T, body string, keyword bool) []Node {
	t.Helper()
	section := "*** Test Cases ***\nT\n"
	if keyword {
		section = "*** Keywords ***\nK\n"
	}
	doc, err := Parse(section + body)
	if err != nil {
		t.Fatal(err)
	}
	m, err := BuildModelLenient(doc)
	if err != nil {
		t.Fatal(err)
	}
	if keyword {
		return m.Keywords[0].Tree
	}
	return m.Tests[0].Tree
}

func firstErrors(nodes []Node) []string {
	for _, n := range nodes {
		if len(n.Errors) > 0 {
			return n.Errors
		}
		if e := firstErrors(n.Body); e != nil {
			return e
		}
		for _, b := range n.Branches {
			if e := firstErrors(b.Body); e != nil {
				return e
			}
		}
	}
	return nil
}

func TestLenientStructureErrors(t *testing.T) {
	cases := []struct {
		body    string
		keyword bool
		want    []string
	}{
		{"    IF    True\n        Log    x\n", false, []string{"IF must have closing END."}},
		{"    IF\n    END\n", false, []string{"IF must have a condition.", "IF branch cannot be empty."}},
		{"    IF    a\n        Log    x\n    ELSE\n        Log    y\n    ELSE IF    b\n        Log    z\n    ELSE\n        Log    w\n    END\n", false, []string{"ELSE IF not allowed after ELSE.", "Only one ELSE allowed."}},
		{"    IF    a\n        Log    x\n    ELSE IF    b    c\n        Log    y\n    ELSE    extra\n    END    end\n", false, []string{"ELSE IF cannot have more than one condition, got 'b' and 'c'.", "ELSE does not accept arguments, got 'extra'.", "ELSE branch cannot be empty.", "END does not accept arguments, got 'end'."}},
		{"    END\n", false, []string{"END is not allowed in this context."}},
		{"    ELSE\n", false, []string{"ELSE is not allowed in this context."}},
		{"    BREAK\n", false, []string{"BREAK is not allowed in this context."}},
		{"    RETURN\n", false, []string{"RETURN is not allowed in this context."}},
		{"    IF    True\n        RETURN\n    END\n", false, []string{"RETURN can only be used inside a user keyword."}},
		{"    IF    True\n        BREAK    x\n    END\n", false, []string{"BREAK does not accept arguments, got 'x'.", "BREAK can only be used inside a loop."}},
		{"    FOR    ${x}    IN    a\n        TRY\n            Log    x\n        FINALLY\n            CONTINUE\n        END\n    END\n", false, []string{"CONTINUE cannot be used in FINALLY branch."}},
		{"    TRY\n        Log    x\n    FINALLY\n        RETURN\n    END\n", true, []string{"RETURN cannot be used in FINALLY branch."}},
		{"    FOR    ${x}\n    END\n", false, []string{"FOR loop has no 'IN' or other valid separator.", "FOR loop cannot be empty."}},
		{"    FOR    IN    \n        Log    x\n", false, []string{"FOR loop has no variables.", "FOR loop has no values.", "FOR loop must have closing END."}},
		{"    FOR    x    IN ZIP    a    mode=bad    fill=1\n        Log    x\n    END\n", false, []string{"Invalid FOR loop variable 'x'.", "FOR option 'mode' does not accept value 'bad'. Valid values are 'STRICT', 'SHORTEST' and 'LONGEST'."}},
		{"    FOR    ${i}    IN ENUMERATE    a    start=1\n        Log    x\n    END\n", false, nil},
		{"    WHILE    a    b    on_limit=bad\n    END\n", false, []string{"WHILE accepts only one condition, got 2 conditions 'a' and 'b'.", "WHILE option 'on_limit' cannot be used without 'limit'.", "WHILE option 'on_limit' does not accept value 'bad'. Valid values are 'PASS' and 'FAIL'.", "WHILE loop cannot be empty."}},
		{"    WHILE    True    limit=1    on_limit=${x}\n        Log    x\n    END\n", false, nil},
		{"    GROUP    a    b\n", false, []string{"GROUP accepts only one argument as name, got 2 arguments 'a' and 'b'.", "GROUP cannot be empty.", "GROUP must have closing END."}},
		{"    TRY    x\n    END\n", false, []string{"TRY does not accept arguments, got 'x'.", "TRY branch cannot be empty.", "TRY structure must have EXCEPT or FINALLY branch."}},
		{"    TRY\n        Log    x\n    EXCEPT\n        Log    a\n    EXCEPT    p\n        Log    b\n    EXCEPT\n        Log    c\n    ELSE\n        Log    d\n    FINALLY\n        Log    e\n    EXCEPT    q\n        Log    f\n    ELSE\n        Log    g\n    FINALLY    z\n    END\n", false, []string{"EXCEPT without patterns must be last.", "EXCEPT not allowed after ELSE.", "EXCEPT not allowed after FINALLY.", "EXCEPT without patterns must be last.", "ELSE not allowed after FINALLY.", "Only one FINALLY allowed.", "Only one ELSE allowed.", "Only one EXCEPT without patterns allowed.", "FINALLY does not accept arguments, got 'z'.", "FINALLY branch cannot be empty."}},
		{"    TRY\n        Log    x\n    EXCEPT    AS\n        Log    a\n    EXCEPT    p    AS    ${a}    ${b}\n        Log    b\n    EXCEPT    p    AS    bad\n        Log    c\n    EXCEPT    p    type=bad\n        Log    d\n    END\n", false, []string{"EXCEPT without patterns must be last.", "EXCEPT without patterns must be last.", "EXCEPT without patterns must be last.", "EXCEPT AS requires a value.", "EXCEPT AS accepts only one value.", "EXCEPT AS variable 'bad' is invalid.", "EXCEPT option 'type' does not accept value 'bad'. Valid values are 'GLOB', 'REGEXP', 'START' and 'LITERAL'."}},
		{"    EXCEPT\n", false, []string{"EXCEPT is not allowed in this context."}},
		{"    IF    True\n        EXCEPT\n    END\n", false, []string{"EXCEPT is not allowed in this context."}},
		{"    IF    True    Log    x\n    RETURN\n", true, nil},
		{"    VAR    ${x}    1\n    IF    True\n        [Tags]    x\n    END\n", false, []string{"IF branch cannot be empty."}},
	}
	for _, c := range cases {
		got := firstErrors(lenientTree(t, c.body, c.keyword))
		if !reflect.DeepEqual(got, c.want) {
			t.Errorf("%q:\n got %q\nwant %q", c.body, got, c.want)
		}
	}
}

func TestLenientStructureShape(t *testing.T) {
	tree := lenientTree(t, "    IF    a\n        Log    x\n    ELSE\n        Log    y\n    END\n    Log    after\n", false)
	if len(tree) != 2 || len(tree[0].Branches) != 1 || tree[0].EndLine == 0 || tree[0].Errors != nil {
		t.Fatalf("tree %+v", tree)
	}
	if !strings.Contains(seq2str([]string{"a"}), "'a'") || seq2str(nil) != "" {
		t.Fatal("seq2str")
	}
}
