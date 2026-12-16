package running

import (
	"reflect"
	"testing"
)

func TestTagPatternsLikeRobotFramework(t *testing.T) {
	tags := []string{"tag1", "tag2", "Tag 3", "${TAG}", "-in-settings"}
	cases := map[string][]string{
		"NOT tag1 OR t*3":   {"tag1", "Tag 3"},
		"NOTTAG1ORT*3":      {"tag1", "Tag 3"},
		"tag1 AND NOT tag2": {"tag1", "tag2", "Tag 3", "${TAG}", "-in-settings"},
		"t*&*2":             {"tag1", "Tag 3", "${TAG}", "-in-settings"},
		"tag_3":             {"tag1", "tag2", "${TAG}", "-in-settings"},
		"tag[12]":           {"Tag 3", "${TAG}", "-in-settings"},
		"${tag}":            {"tag1", "tag2", "Tag 3", "-in-settings"},
	}
	for pattern, want := range cases {
		var kept []string
		for _, tag := range tags {
			if !MatchTagPattern(pattern, []string{tag}) {
				kept = append(kept, tag)
			}
		}
		if !reflect.DeepEqual(kept, want) {
			t.Errorf("%q kept %v, want %v", pattern, kept, want)
		}
	}
	if !MatchTagPattern("NOT x", []string{"y"}) || MatchTagPattern("NOT y", []string{"y"}) {
		t.Error("leading NOT")
	}
}

func TestAddAndNormalizeTags(t *testing.T) {
	if got := normalizeTags([]string{"b", "", "NONE", "a", "A", "x_y", "X Y"}); !reflect.DeepEqual(got, []string{"a", "b", "x_y"}) {
		t.Errorf("normalize: %v", got)
	}
	base := normalizeTags([]string{"-in-settings", "tag1", "tag2", `\-escaped`})
	got := addTags(base, []string{"-tag2", "own", "--in-settings", `-\-escaped`, "-own"}, true)
	if !reflect.DeepEqual(got, []string{"own", "tag1"}) {
		t.Errorf("remove negated: %v", got)
	}
	if got := addTags(base, []string{"-x"}, false); len(got) != 5 {
		t.Errorf("no removal: %v", got)
	}
}

func TestDocTags(t *testing.T) {
	warned := 0
	warn := func() { warned++ }
	cases := []struct {
		doc  string
		want []string
		warn int
	}{
		{"No tags here.", nil, 0},
		{"Doc.\n\nTags: a, b,\n  c", []string{"a", "b", "c"}, 0},
		{"Doc.\nTags: x", []string{"x"}, 1},
		{"Tags: first\n\nArgs:\n    a: doc\n\nTAGS: second, , third", []string{"first", "second", "third"}, 0},
		{"Doc\n\nTags:\n    one,\n    two\nafter", []string{"one", "two"}, 0},
		{"Doc mentioning\nArgs: not a header here\n\ntags: lower", []string{"lower"}, 0},
	}
	for _, c := range cases {
		warned = 0
		got := docTags(c.doc, warn)
		if !reflect.DeepEqual(got, c.want) || warned != c.warn {
			t.Errorf("%q: %v (warned %d), want %v (%d)", c.doc, got, warned, c.want, c.warn)
		}
	}
	if docTags("Doc.\nTags: x", nil)[0] != "x" {
		t.Error("nil warn")
	}
	if got := shortDocParagraph("a\nb\n\nc"); got != "a\nb" {
		t.Errorf("short doc %q", got)
	}
	if firstRunes("äbc", 2) != "äb" || firstRunes("a", 2) != "a" {
		t.Error("firstRunes")
	}
}
