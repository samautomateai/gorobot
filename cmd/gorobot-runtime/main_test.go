package main

import (
	"os"
	"path/filepath"
	"testing"
)

func TestRun(t *testing.T) {
	p := filepath.Join(t.TempDir(), "artifact")
	if err := os.WriteFile(p, []byte("abc"), 0600); err != nil {
		t.Fatal(err)
	}
	digest := "ba7816bf8f01cfea414140de5dae2223b00361a396177a9cb410ff61f20015ad"
	if err := run([]string{"-file", p, "-sha256", digest}); err != nil {
		t.Fatal(err)
	}
	for _, args := range [][]string{nil, {"-unknown"}, {"extra"}, {"-file", p, "-sha256", "bad"}, {"-file", p + "missing", "-sha256", digest}, {"-manifest", p, "-file", p}, {"-manifest", p}, {"-manifest", p + "missing"}, {"-release", "-file", p, "-sha256", digest}} {
		if err := run(args); err == nil {
			t.Errorf("accepted %v", args)
		}
	}
	manifest := filepath.Join("..", "..", "toolchains", "runtimes.lock.json")
	if err := run([]string{"-manifest", manifest}); err != nil {
		t.Fatal(err)
	}
	if err := run([]string{"-manifest", manifest, "-release"}); err == nil {
		t.Fatal("unresolved release accepted")
	}
}
