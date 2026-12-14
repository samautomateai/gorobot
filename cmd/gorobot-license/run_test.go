package main

import (
	"os"
	"path/filepath"
	"testing"
)

func TestRun(t *testing.T) {
	if err := run("../../LICENSE"); err != nil {
		t.Fatal(err)
	}
	p := filepath.Join(t.TempDir(), "LICENSE")
	if err := run(p); err == nil {
		t.Fatal("missing licence accepted")
	}
	if err := os.WriteFile(p, []byte("invalid"), 0600); err != nil {
		t.Fatal(err)
	}
	if err := run(p); err == nil {
		t.Fatal("invalid licence accepted")
	}
}
