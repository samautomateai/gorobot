package running

import (
	"encoding/json"
	"os"
	"reflect"
	"testing"
)

// testdata/difflib.json holds results of CPython's difflib.get_close_matches.
func TestCloseMatchesMatchesCPython(t *testing.T) {
	raw, err := os.ReadFile("testdata/difflib.json")
	if err != nil {
		t.Fatal(err)
	}
	var cases []struct {
		W string   `json:"w"`
		P []string `json:"p"`
		C float64  `json:"c"`
		R []string `json:"r"`
	}
	if err := json.Unmarshal(raw, &cases); err != nil {
		t.Fatal(err)
	}
	for _, c := range cases {
		n := 5
		if len(c.P) > 13 {
			n = 10
		}
		got := closeMatches(c.W, c.P, n, c.C)
		if len(got) == 0 && len(c.R) == 0 {
			continue
		}
		if !reflect.DeepEqual(got, c.R) {
			t.Errorf("closeMatches(%q, %q, %v) = %q, want %q", c.W, c.P, c.C, got, c.R)
		}
	}
}

func TestRecommendationHelpers(t *testing.T) {
	if recommendations("", []string{"a"}, nil, 10) != nil || recommendations("a", nil, nil, 10) != nil {
		t.Fatal("expected no recommendations")
	}
	if got := recommendations("Tagz", []string{"Tags", "Timeout"}, nil, 10); !reflect.DeepEqual(got, []string{"Tags"}) {
		t.Fatalf("got %q", got)
	}
	if formatRecommendations("m", nil) != "m" {
		t.Fatal("format")
	}
	if seq2strSep([]string{"a"}, " or ") != "'a'" || seq2strSep([]string{"a", "b", "c"}, " or ") != "'a', 'b' or 'c'" {
		t.Fatal("seq2strSep")
	}
	abc := func(n int) string {
		s := ""
		for i := 0; i < n; i++ {
			s += "abc"
		}
		return s
	}
	// Expected values from CPython's SequenceMatcher (autojunk active).
	if r := newSeqMatcher(abc(100), abc(100)).ratio(); r != 1 {
		t.Fatalf("autojunk ratio %v", r)
	}
	if r := newSeqMatcher(abc(100), abc(90)+"x"+abc(9)).ratio(); r != 0.903010033444816 {
		t.Fatalf("autojunk ratio %v", r)
	}
}
