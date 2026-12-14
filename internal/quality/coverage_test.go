package quality

import (
	"strings"
	"testing"
)

func TestCoverage(t *testing.T) {
	p := "mode: atomic\ngithub.com/samautomateai/gorobot/internal/syntax/a.go:1.1,2.1 19 1\ngithub.com/samautomateai/gorobot/internal/syntax/a.go:3.1,4.1 1 0\nother.go:1.1,2.1 10 0\n"
	all, core, err := ReadCoverage(strings.NewReader(p))
	if err != nil || core.Percent() != 95 || all.Total != 30 || all.Covered != 19 {
		t.Fatalf("unexpected coverage: %v %v %v", all, core, err)
	}
}

func TestInvalidCoverage(t *testing.T) {
	for _, p := range []string{"", "mode: set\n", "mode: atomic\n", "mode: atomic\na.go:1.1,2.1 -1 1\n", "mode: atomic\na.go:1.1,2.1 1 1\na.go:1.1,2.1 1 1\n"} {
		if _, _, err := ReadCoverage(strings.NewReader(p)); err == nil {
			t.Errorf("accepted invalid profile %q", p)
		}
	}
}
