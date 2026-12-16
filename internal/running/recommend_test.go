package running

import (
	"reflect"
	"testing"
)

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
}
