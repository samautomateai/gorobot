package main

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/samautomateai/gorobot/internal/syntax"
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

func TestRebotRerunAndVariableFile(t *testing.T) {
	dir := t.TempDir()
	suite := filepath.Join(dir, "s.robot")
	os.WriteFile(suite, []byte("*** Test Cases ***\nPass [x]\n    Should Be Equal    ${FROM_FILE}    json\nFail\n    Fail    boom\n"), 0o600)
	vf := filepath.Join(dir, "v.json")
	os.WriteFile(vf, []byte(`{"FROM_FILE": "json"}`), 0o600)
	var out, errOut bytes.Buffer
	if rc := run([]string{"run", "-d", dir, "--variablefile", vf, suite}, &out, &errOut); rc != 1 {
		t.Fatalf("run rc=%d %s", rc, errOut.String())
	}
	xmlPath := filepath.Join(dir, "output.xml")
	out.Reset()
	if rc := run([]string{"run", "-d", filepath.Join(dir, "r"), "--variablefile", vf, "-R", xmlPath, suite}, &out, &errOut); rc != 1 || !strings.Contains(out.String(), "1 test, 0 passed, 1 failed") {
		t.Fatalf("rerun rc=%d %s", rc, out.String())
	}
	if rc := run([]string{"rebot", "-d", filepath.Join(dir, "rb"), "-N", "Renamed", xmlPath}, &out, &errOut); rc != 1 {
		t.Fatalf("rebot rc=%d %s", rc, errOut.String())
	}
	if rc := run([]string{"rebot", "-d", filepath.Join(dir, "rb2"), "-o", "merged.xml", xmlPath, xmlPath}, &out, &errOut); rc != 2 {
		t.Fatalf("rebot combine rc=%d", rc)
	}
	if _, err := os.Stat(filepath.Join(dir, "rb2", "merged.xml")); err != nil {
		t.Fatal("combined output missing")
	}
	if rc := run([]string{"rebot", filepath.Join(dir, "missing.xml")}, &out, &errOut); rc != 252 {
		t.Fatal("missing rebot input accepted")
	}
	bad := filepath.Join(dir, "bad.xml")
	os.WriteFile(bad, []byte("<x/>"), 0o600)
	if rc := run([]string{"rebot", bad}, &out, &errOut); rc != 252 {
		t.Fatal("bad rebot input accepted")
	}
	if rc := run([]string{"rebot", "--bogus"}, &out, &errOut); rc != 252 {
		t.Fatal("bad rebot option accepted")
	}
	if rc := run([]string{"run", "-R", bad, suite}, &out, &errOut); rc != 252 {
		t.Fatal("bad rerun source accepted")
	}
	if rc := run([]string{"run", "-R", filepath.Join(dir, "none.xml"), suite}, &out, &errOut); rc != 252 {
		t.Fatal("missing rerun source accepted")
	}
	passing := filepath.Join(dir, "p.robot")
	os.WriteFile(passing, []byte("*** Test Cases ***\nP\n    No Operation\n"), 0o600)
	run([]string{"run", "-d", filepath.Join(dir, "p"), passing}, &out, &errOut)
	if rc := run([]string{"run", "-R", filepath.Join(dir, "p", "output.xml"), passing}, &out, &errOut); rc != 252 {
		t.Fatal("rerun with all passed accepted")
	}
	if rc := run([]string{"run", "--variablefile", filepath.Join(dir, "none.json"), suite}, &out, &errOut); rc != 252 {
		t.Fatal("missing variable file accepted")
	}
	if rc := run([]string{"run", "--dryrun", "-o", "NONE", "-l", "NONE", "-r", "NONE", suite}, &out, &errOut); rc != 0 {
		t.Fatalf("dryrun rc=%d", rc)
	}
	if rc := run([]string{"rebot", "-d", dir, "-l", "NONE", "-r", filepath.Join(dir, "blocker2", "x", "r.html"), xmlPath}, &out, &errOut); rc != 1 {
		t.Fatalf("rebot no-log rc=%d", rc)
	}
	os.WriteFile(filepath.Join(dir, "blocker3"), []byte("x"), 0o600)
	if rc := run([]string{"rebot", "-d", dir, "-r", filepath.Join(dir, "blocker3", "r.html"), xmlPath}, &out, &errOut); rc != 252 {
		t.Fatalf("rebot unwritable rc=%d", rc)
	}
	if escapeGlob("a*b?[c]") != "a[*]b[?][[]c[]]" {
		t.Fatal(escapeGlob("a*b?[c]"))
	}
}

func TestExtendedOptions(t *testing.T) {
	dir := t.TempDir()
	suite := filepath.Join(dir, "s.robot")
	os.WriteFile(suite, []byte("*** Test Cases ***\nA\n    Should Be Equal    ${TEST TAGS}    ${{['extra']}}\nB\n    Fail    boom\nC\n    Skip    later\n"), 0o600)
	argfile := filepath.Join(dir, "args.txt")
	os.WriteFile(argfile, []byte("# comment\n--settag extra\n--doc Top doc\n--metadata Key:Value\n-o NONE\n--log=NONE\n"), 0o600)
	var out, errOut bytes.Buffer
	rc := run([]string{"run", "-A", argfile, "-d", dir, "-r", "NONE", "-x", "xunit.xml", "--randomize", "tests:42", "--console", "dotted", "-P", dir, suite}, &out, &errOut)
	if rc != 1 {
		t.Fatalf("rc=%d out=%s err=%s", rc, out.String(), errOut.String())
	}
	if !strings.Contains(out.String(), "Run suite 'S' with 3 tests") {
		t.Fatalf("dotted output: %q", out.String())
	}
	data, err := os.ReadFile(filepath.Join(dir, "xunit.xml"))
	if err != nil || !strings.Contains(string(data), `<failure message="boom"`) || !strings.Contains(string(data), "<skipped") || !strings.Contains(string(data), `name="Key"`) {
		t.Fatalf("xunit: %v %s", err, data)
	}
	out.Reset()
	if rc := run([]string{"run", "--quiet", "--nostatusrc", "-G", "extra", "-o", "NONE", "-l", "NONE", "-r", "NONE", suite}, &out, &errOut); rc != 0 {
		t.Fatalf("nostatusrc rc=%d", rc)
	}
	if strings.Contains(out.String(), "| FAIL |") {
		t.Fatal("quiet mode printed tests")
	}
	if rc := run([]string{"run", "--console", "none", "--argumentfile=" + filepath.Join(dir, "missing.txt"), suite}, &out, &errOut); rc != 252 {
		t.Fatal("missing argument file accepted")
	}
	if rc := run([]string{"run", "--dotted", "--randomize", "all", "-G", "extra", "-o", "NONE", "-l", "NONE", "-r", "NONE", suite}, &out, &errOut); rc != 1 {
		t.Fatalf("randomize all rc=%d", rc)
	}
	if rc := run([]string{"run", "--randomize", "none", "--console", "none", "-G", "extra", "-o", "NONE", "-l", "NONE", "-r", "NONE", suite}, &out, &errOut); rc != 1 {
		t.Fatalf("randomize none rc=%d", rc)
	}
}

func TestProcessesOption(t *testing.T) {
	var out, errOut bytes.Buffer
	if rc := run([]string{"run", "--processes", "0", "x.robot"}, &out, &errOut); rc != 252 {
		t.Fatal("invalid processes accepted")
	}
	dir := t.TempDir()
	for _, n := range []string{"a", "b"} {
		os.WriteFile(filepath.Join(dir, n+".robot"), []byte("*** Test Cases ***\nT "+n+"\n    No Operation\n"), 0o600)
	}
	if rc := run([]string{"run", "--processes", "2", "-o", "NONE", "-l", "NONE", "-r", "NONE", dir}, &out, &errOut); rc != 0 {
		t.Fatalf("parallel rc=%d", rc)
	}
	if !strings.Contains(out.String(), "T a") || !strings.Contains(out.String(), "T b") {
		t.Fatal("parallel console output missing")
	}
}

func TestLibdocCommand(t *testing.T) {
	dir := t.TempDir()
	res := filepath.Join(dir, "r.resource")
	os.WriteFile(res, []byte("*** Settings ***\nDocumentation    Res doc\n*** Keywords ***\nKw\n    [Arguments]    ${a}    ${b}=1    @{c}    ${d}    &{e}\n    [Documentation]    First line.\n    ...\n    ...    More.\n    [Tags]    t\n    No Operation\nNamed Only\n    [Arguments]    @{}    ${x: int}=3\n    No Operation\n"), 0o600)
	var out, errOut bytes.Buffer
	for _, target := range []string{"r.json", "r.html"} {
		if rc := run([]string{"libdoc", res, filepath.Join(dir, target)}, &out, &errOut); rc != 0 {
			t.Fatalf("%s rc=%d %s", target, rc, errOut.String())
		}
	}
	data, _ := os.ReadFile(filepath.Join(dir, "r.json"))
	for _, want := range []string{`"type": "RESOURCE"`, `"repr": "b=1"`, `"repr": "*c"`, `"repr": "**e"`, `"shortdoc": "First line."`, `"repr": "x: int = 3"`} {
		if !strings.Contains(string(data), want) {
			t.Errorf("libdoc json missing %s", want)
		}
	}
	out.Reset()
	if rc := run([]string{"libdoc", "BuiltIn", "list", "should be eq*"}, &out, &errOut); rc != 0 || !strings.Contains(out.String(), "Should Be Equal As Strings") {
		t.Fatalf("list: %d %s", rc, out.String())
	}
	if rc := run([]string{"libdoc", "Collections", "show", "Get From List"}, &out, &errOut); rc != 0 || !strings.Contains(out.String(), "Arguments: [list_, index]") {
		t.Fatalf("show: %s", out.String())
	}
	if rc := run([]string{"libdoc", "--format", "json", "-P", dir, "Process", filepath.Join(dir, "p.out")}, &out, &errOut); rc != 0 {
		t.Fatal("format option")
	}
	if rc := run([]string{"libdoc", "Remote::http://127.0.0.1:1", filepath.Join(dir, "x.json")}, &out, &errOut); rc != 252 {
		t.Fatal("unreachable remote accepted")
	}
	if rc := run([]string{"libdoc", "BuiltIn", filepath.Join(dir, "x.txt")}, &out, &errOut); rc != 252 {
		t.Fatal("bad format accepted")
	}
	if rc := run([]string{"libdoc", "--bogus", "x", "y"}, &out, &errOut); rc != 252 {
		t.Fatal("bad option accepted")
	}
	if rc := run([]string{"libdoc", "x"}, &out, &errOut); rc != 252 {
		t.Fatal("missing output accepted")
	}
	if rc := run([]string{"libdoc", filepath.Join(dir, "missing.resource"), filepath.Join(dir, "m.json")}, &out, &errOut); rc != 252 {
		t.Fatal("missing resource accepted")
	}
	if rc := run([]string{"libdoc", "BuiltIn", filepath.Join(dir, "nodir", "x.json")}, &out, &errOut); rc != 252 {
		t.Fatal("unwritable output accepted")
	}
	bad := filepath.Join(dir, "bad.resource")
	os.WriteFile(bad, []byte("*** Test Cases ***\nT\n    No Operation\n"), 0o600)
	if rc := run([]string{"libdoc", bad, filepath.Join(dir, "b.json")}, &out, &errOut); rc != 252 {
		t.Fatal("invalid resource accepted")
	}
}

func TestLanguageOption(t *testing.T) {
	dir := t.TempDir()
	suite := filepath.Join(dir, "de.robot")
	if err := os.WriteFile(suite, []byte("*** Testfälle ***\nT\n    Angenommen Log    x\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	var out, errOut bytes.Buffer
	defer func() { _ = syntax.Active.Reset() }()
	if rc := run([]string{"run", "--language", "de", "-o", "NONE", "-l", "NONE", "-r", "NONE", suite}, &out, &errOut); rc != 0 {
		t.Fatalf("rc=%d out=%s err=%s", rc, out.String(), errOut.String())
	}
	if !strings.Contains(out.String(), "1 test, 1 passed, 0 failed") || strings.Contains(out.String(), "skipped") {
		t.Fatalf("summary: %s", out.String())
	}
	errOut.Reset()
	if rc := run([]string{"run", "--language", "xx", suite}, &out, &errOut); rc != 252 || !strings.Contains(errOut.String(), "Invalid value for option '--language'") {
		t.Fatalf("rc=%d err=%s", rc, errOut.String())
	}
}
