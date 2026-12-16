package running

import (
	"reflect"
	"testing"

	"github.com/samautomateai/gorobot/internal/syntax"
)

func TestInlineIfValidation(t *testing.T) {
	cases := map[string]struct {
		args   []string
		assign []string
		want   string
	}{
		"else if after else": {[]string{"True", "A", "ELSE", "B", "ELSE IF", "True", "C"}, nil, "ELSE IF not allowed after ELSE."},
		"multiple else":      {[]string{"True", "A", "ELSE", "B", "ELSE", "C", "ELSE", "D"}, nil, "Only one ELSE allowed."},
		"empty else if":      {[]string{"False", "A", "ELSE IF"}, nil, "Multiple errors:\n- ELSE IF must have a condition.\n- ELSE IF branch cannot be empty."},
		"nested":             {[]string{"True", "IF", "True", "A", "ELSE IF", "True", "IF", "True", "B"}, nil, "Inline IF cannot be nested."},
		"assign in branch":   {[]string{"True", "${x}=", "A"}, nil, "Inline IF branches cannot contain assignments."},
		"assign control":     {[]string{"True", "RETURN"}, []string{"${x}"}, "Inline IF with assignment can only contain keyword calls."},
		"empty else":         {[]string{"True", "A", "ELSE"}, nil, "ELSE branch cannot be empty."},
	}
	for name, c := range cases {
		st := inlineIf(syntax.Instruction{Name: "IF", Arguments: c.args, Assignments: c.assign})
		if st.Kind != "ERROR" || st.Error != c.want {
			t.Errorf("%s: got %s %q", name, st.Kind, st.Error)
		}
	}
	st := inlineIf(syntax.Instruction{Name: "IF", Arguments: []string{"True", "FOR", "x", "ELSE", "VAR", "${a}", "1"}})
	if st.Kind != "IF" || len(st.Branches) != 2 || st.Branches[0].Body[0].Name != "FOR" || st.Branches[1].Body[0].Kind != "VAR" {
		t.Fatalf("got %+v", st)
	}
	if got := splitInlineIf([]string{"c", "a", "ELSE  IF", "d", "b"}); !reflect.DeepEqual(got[1].cond, []string{"d"}) {
		t.Fatalf("split %+v", got)
	}
}
