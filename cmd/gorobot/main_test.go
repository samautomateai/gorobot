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

func TestRunCommand(t *testing.T) {
	dir := t.TempDir()
	suite := filepath.Join(dir, "s.robot")
	os.WriteFile(suite, []byte("*** Test Cases ***\nPass\n    [Tags]    a\n    Log    ${NAME}\nFail\n    [Tags]    b\n    Fail    boom\n"), 0o600)
	var out, errOut bytes.Buffer
	rc := run([]string{"run", "-d", dir, "-v", "NAME:x", "-L", "DEBUG", "-W", "60", "-C", "off", "--skiponfailure", "none", suite}, &out, &errOut)
	if rc != 1 {
		t.Fatalf("rc=%d out=%s err=%s", rc, out.String(), errOut.String())
	}
	for _, f := range []string{"output.xml", "log.html", "report.html"} {
		if _, err := os.Stat(filepath.Join(dir, f)); err != nil {
			t.Fatalf("%s not written", f)
		}
	}
	if rc := run([]string{"run", "-d", dir, "-l", "NONE", "-r", "custom.html", "-o", "o.xml", "-v", "NAME:x", suite}, &out, &errOut); rc != 1 {
		t.Fatalf("log NONE rc=%d", rc)
	}
	out.Reset()
	if rc := run([]string{"run", "--output", "NONE", "-l", "NONE", "-r", "NONE", "-v", "NAME:y", "--include", "a", "--exclude", "b", "-t", "*", "-s", "*", "-N", "Named", "--rpa", "-X", "--skip", "zz", "-F", "robot", "--", suite}, &out, &errOut); rc != 0 {
		t.Fatalf("filtered rc=%d %s", rc, errOut.String())
	}
	if !strings.Contains(out.String(), "Named") {
		t.Fatal("name override missing")
	}
	if rc := run([]string{"run", "--output", "NONE", "-i", "nomatch", suite}, &out, &errOut); rc != 252 {
		t.Fatalf("no match rc=%d", rc)
	}
	if rc := run([]string{"run", "--bogus", suite}, &out, &errOut); rc != 252 {
		t.Fatal("bogus option accepted")
	}
	if rc := run([]string{"run", "-v", "novalue", suite}, &out, &errOut); rc != 252 {
		t.Fatal("bad variable accepted")
	}
	if rc := run([]string{"run", "-W", "x", suite}, &out, &errOut); rc != 252 {
		t.Fatal("bad width accepted")
	}
	if rc := run([]string{"run", "-d"}, &out, &errOut); rc != 252 {
		t.Fatal("missing option value accepted")
	}
	if rc := run([]string{"run"}, &out, &errOut); rc != 252 {
		t.Fatal("missing paths accepted")
	}
	if rc := run([]string{"run", filepath.Join(dir, "missing.robot")}, &out, &errOut); rc != 252 {
		t.Fatal("missing suite accepted")
	}
	blocker := filepath.Join(dir, "blocker")
	os.WriteFile(blocker, []byte("x"), 0o600)
	if rc := run([]string{"run", "-d", dir, "--output", filepath.Join(blocker, "sub", "o.xml"), suite}, &out, &errOut); rc != 252 {
		t.Fatalf("unwritable output accepted: %d", rc)
	}
	if rc := run([]string{"run", "-d", dir, "-v", "NAME:z", "--norpa", "--output=" + filepath.Join(dir, "o2.xml"), suite}, &out, &errOut); rc != 1 {
		t.Fatalf("inline option rc=%d", rc)
	}
	td := filepath.Join(dir, "td.robot")
	os.WriteFile(td, []byte("*** Settings ***\nSuite Teardown    Fail    x\n*** Test Cases ***\nT\n    No Operation\n"), 0o600)
	if rc := run([]string{"run", "--output", "NONE", "--log", "NONE", "--report", "NONE", td}, &out, &errOut); rc != 1 {
		t.Fatalf("suite teardown failure must count in rc, got %d", rc)
	}
}
