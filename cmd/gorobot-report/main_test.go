package main

import (
	"os"
	"path/filepath"
	"testing"
)

func TestGenerate(t *testing.T) {
	root := t.TempDir()
	for _, name := range []string{"engineering/data/progress.json", "engineering/templates/report.html"} {
		raw, err := os.ReadFile(filepath.Join("..", "..", name))
		if err != nil {
			t.Fatal(err)
		}
		dst := filepath.Join(root, name)
		if err := os.MkdirAll(filepath.Dir(dst), 0755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(dst, raw, 0644); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.MkdirAll(filepath.Join(root, "reports"), 0755); err != nil {
		t.Fatal(err)
	}
	if err := generate(root, false); err != nil {
		t.Fatal(err)
	}
	if err := generate(root, true); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(root, "reports", "ledger.html"), []byte("stale"), 0644); err != nil {
		t.Fatal(err)
	}
	if err := generate(root, true); err == nil {
		t.Fatal("expected stale report rejection")
	}
	if err := os.WriteFile(filepath.Join(root, "engineering", "data", "progress.json"), []byte("{}"), 0644); err != nil {
		t.Fatal(err)
	}
	if err := generate(root, false); err == nil {
		t.Fatal("expected invalid catalogue rejection")
	}
}
