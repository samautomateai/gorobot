package running

import "testing"

// Expected values come from Robot Framework's EmbeddedArgumentParser.
func TestEmbeddedRegexpFormatting(t *testing.T) {
	for in, want := range map[string]string{
		"(a|b)":      "(?:a|b)",
		"((a))":      "(?:(a))",
		`\(lit\)(g)`: `\(lit\)(?:g)`,
		"(unclosed":  "(unclosed",
		"plain":      "plain",
	} {
		if got := makeGroupsNonCapturing(in); got != want {
			t.Errorf("makeGroupsNonCapturing(%q) = %q, want %q", in, got, want)
		}
	}
	if got := formatCustomRegexp(`(?i)a\{b\\c`); got != `a{b\\\\c|=`+variablePlaceholder+`-\d+=` {
		t.Errorf("formatCustomRegexp = %q", got)
	}
	name, typ, pattern, has := parseEmbeddedArg("x: int:\\d+")
	if name != "x" || typ != "int" || pattern != `\d+` || !has {
		t.Errorf("typed pattern: %q %q %q %v", name, typ, pattern, has)
	}
	if _, err := ParseEmbedded("Bad ${x:(} regexp"); err == nil {
		t.Error("invalid regexp accepted")
	}
	if e, err := ParseEmbedded("No args here"); e != nil || err != nil {
		t.Error("plain name parsed as embedded")
	}
	e, err := ParseEmbedded("Item ${x:\\d+} and more")
	if err != nil || e == nil {
		t.Fatal(err)
	}
	if args, ok := e.Parse("Item ${var} and more"); !ok || args[0] != "${var}" {
		t.Errorf("placeholder parse: %v %v", args, ok)
	}
	if e.Matches("Item x and more") {
		t.Error("custom pattern ignored")
	}
	if name, args := formatTemplate("Add ${a} and ${b}", []string{"1"}); name != "Add ${a} and ${b}" || len(args) != 1 {
		t.Error("template with argument count mismatch changed")
	}
}
