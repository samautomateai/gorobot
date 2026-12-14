package main

import (
	"os"
	"path/filepath"
	"testing"
)

func TestRun(t *testing.T) {
	p := filepath.Join(t.TempDir(), "coverage.out")
	for _, args := range [][]string{nil, {p}} {
		if err := run(args); err == nil {
			t.Errorf("accepted %v", args)
		}
	}
	for _, tc := range []struct {
		profile string
		pass    bool
	}{
		{"invalid", false},
		{"mode: atomic\ngithub.com/samautomateai/gorobot/internal/syntax/a.go:1.1,2.1 20 1\n", true},
		{"mode: atomic\ngithub.com/samautomateai/gorobot/internal/syntax/a.go:1.1,2.1 20 0\n", false},
	} {
		if err := os.WriteFile(p, []byte(tc.profile), 0600); err != nil {
			t.Fatal(err)
		}
		if err := run([]string{p}); (err == nil) != tc.pass {
			t.Errorf("pass=%v: %v", tc.pass, err)
		}
	}
}
