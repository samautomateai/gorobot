package main

import (
	"os"
	"path/filepath"
	"testing"
)

func TestCheck(t *testing.T) {
	root := t.TempDir()
	p := filepath.Join(root, "test.go")
	for _, tc := range []struct {
		source string
		pass   bool
	}{
		{"package example\n", true},
		{"package example\nfunc f(){ }\n", false},
		{"package", false},
	} {
		if err := os.WriteFile(p, []byte(tc.source), 0600); err != nil {
			t.Fatal(err)
		}
		if err := check(root); (err == nil) != tc.pass {
			t.Errorf("pass=%v: %v", tc.pass, err)
		}
	}
	if err := check(filepath.Join(root, "missing")); err == nil {
		t.Fatal("missing root accepted")
	}
}
