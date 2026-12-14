package main

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestRun(t *testing.T) {
	var out, errOut bytes.Buffer
	if run([]string{"--version"}, &out, &errOut) != 0 || !strings.Contains(out.String(), "7.5.1") {
		t.Fatal("version failed")
	}
	p := filepath.Join(t.TempDir(), "test.robot")
	if err := os.WriteFile(p, []byte("*** Test Cases ***\nExample\n    Log    hello"), 0600); err != nil {
		t.Fatal(err)
	}
	out.Reset()
	if run([]string{"parse", p}, &out, &errOut) != 0 || !strings.Contains(out.String(), "\"name\": \"Example\"") {
		t.Fatalf("parse failed: %s", errOut.String())
	}
	if run([]string{"parse", p + ".missing"}, &out, &errOut) != 1 {
		t.Fatal("missing file accepted")
	}
	if run(nil, &out, &errOut) != 2 {
		t.Fatal("invalid invocation accepted")
	}
}
