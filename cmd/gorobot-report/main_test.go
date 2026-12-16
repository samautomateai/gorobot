package main

import (
	"encoding/json"
	"fmt"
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

func TestGenerateFailures(t *testing.T) {
	root := t.TempDir()
	if err := generate(root, false); err == nil {
		t.Fatal("missing catalogue accepted")
	}
	path := filepath.Join(root, "engineering/data/progress.json")
	if err := os.MkdirAll(filepath.Dir(path), 0755); err != nil {
		t.Fatal(err)
	}
	write := func(path string, raw []byte) {
		t.Helper()
		if err := os.WriteFile(path, raw, 0600); err != nil {
			t.Fatal(err)
		}
	}
	write(path, []byte("{"))
	if err := generate(root, false); err == nil {
		t.Fatal("invalid JSON accepted")
	}
	d := progress{Ledger: []string{"test"}}
	for i := 0; i < milestoneCount; i++ {
		d.Milestones = append(d.Milestones, milestone{fmt.Sprintf("M%d", i), "Test", "Planned"})
	}
	save := func() {
		raw, err := json.Marshal(d)
		if err != nil {
			t.Fatal(err)
		}
		write(path, raw)
	}
	d.Milestones[0].ID = "wrong"
	save()
	if err := generate(root, false); err == nil {
		t.Fatal("invalid ID accepted")
	}
	d.Milestones[0].ID = "M0"
	d.Milestones[0].Status = "invalid"
	save()
	if err := generate(root, false); err == nil {
		t.Fatal("invalid status accepted")
	}
	d.Milestones[0].Status = "Closed"
	save()
	if err := generate(root, false); err == nil {
		t.Fatal("missing template accepted")
	}
	tpl := filepath.Join(root, "engineering/templates/report.html")
	if err := os.MkdirAll(filepath.Dir(tpl), 0755); err != nil {
		t.Fatal(err)
	}
	write(tpl, []byte("{{.UnknownField}}"))
	if err := generate(root, false); err == nil {
		t.Fatal("invalid template execution accepted")
	}
	write(tpl, []byte("{{.Closed}}"))
	if err := generate(root, false); err == nil {
		t.Fatal("missing output directory accepted")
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
}
