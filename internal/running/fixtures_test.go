package running

import (
	"bytes"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"github.com/samautomateai/gorobot/internal/pybridge"
)

func fixturesDir() string {
	_, file, _, _ := runtime.Caller(0)
	return filepath.Join(filepath.Dir(file), "..", "..", "compatibility", "execution")
}

func runPath(t *testing.T, opts Options, paths ...string) (*SuiteResult, *Runner) {
	t.Helper()
	s, err := Build(paths, BuildOptions{})
	if err != nil {
		t.Fatal(err)
	}
	var buf bytes.Buffer
	opts.Console = &buf
	r := NewRunner(opts)
	return r.Run(s), r
}

func statuses(res *SuiteResult) map[string]string {
	out := map[string]string{}
	for _, t := range res.AllTests() {
		out[t.Name] = t.Status
	}
	return out
}

// TestExecutionFixtures pins the native outcome of the differential fixtures.
// The CI execution-parity job verifies the same fixtures against Robot Framework.
func TestExecutionFixtures(t *testing.T) {
	dir := fixturesDir()
	want := map[string]map[string]string{
		"assertions.robot": {
			"Equality Passes": PASS, "Equality Fails": FAIL, "Should Be True Passes": PASS, "Contain Passes": PASS,
			"Empty Checks": PASS, "Start End Match": PASS, "Conversions": PASS, "Evaluate Keyword": PASS, "Evaluate Fails": FAIL,
		},
		"variables.robot": {
			"Scalars": PASS, "Lists And Dicts": PASS, "Built In Variables": PASS, "Missing Variable": FAIL,
			"Test Scope Variables": PASS, "Suite Variables Persist": PASS, "Local Scope Isolation": PASS,
			"Assignments": PASS, "Assignment Count Mismatch": FAIL, "VAR Syntax": PASS, "Inline Python": PASS,
			"Get Variable Value": PASS, "Escaping": PASS,
		},
		"control_flow.robot": {
			"For In": PASS, "For In Range": PASS, "For In Range Float": PASS, "For In Enumerate": PASS, "For In Zip": PASS,
			"For Over Dictionary": PASS, "For Break And Continue": PASS, "For Wrong Value Count": FAIL,
			"While Loop": PASS, "While Limit Exceeded": FAIL, "While Limit Pass": PASS, "If Else": PASS,
			"Inline If With Assign": PASS, "Try Except Glob": PASS, "Try Except Regexp As": PASS, "Try Not Matching": FAIL,
			"Nested Control": PASS, "Group Syntax": PASS, "Return From Keyword In Loop": PASS,
		},
		"keywords.robot": {
			"Positional And Defaults": PASS, "Varargs And Kwargs": PASS, "Named Only": PASS, "Missing Named Only": FAIL,
			"Embedded Arguments": PASS, "BDD Prefixes": PASS, "Run Keyword Variants": PASS, "Continue On Failure": FAIL,
			"Recursion Limit": FAIL, "Keyword Without Body": FAIL, "Full Name Call": PASS,
		},
		"fixtures_status.robot": {
			"Setup Fails": FAIL, "Teardown Fails": FAIL, "Skip In Body": SKIP, "Skip In Setup": SKIP, "Pass Execution": PASS,
			"Robot Skip Tag": SKIP, "Empty Test": FAIL, "Templated Test": FAIL, "Test Timeout": FAIL, "Keyword Timeout": FAIL,
			"Sleep Passes": PASS, "Set Tags And Message": PASS,
		},
		"tree": {
			"Uses Resource": PASS, "Sees Init Global": PASS, "Own Tags": PASS, "Not Run Due To Setup": FAIL,
			"Passes Before Teardown": PASS, "Fails Before Teardown": FAIL,
		},
	}
	for file, tests := range want {
		res, _ := runPath(t, Options{}, filepath.Join(dir, file))
		got := statuses(res)
		for name, status := range tests {
			if got[name] != status {
				msg := ""
				for _, tr := range res.AllTests() {
					if tr.Name == name {
						msg = tr.Message
					}
				}
				t.Errorf("%s / %s: got %s want %s (%s)", file, name, got[name], status, msg)
			}
		}
	}
}

func TestMessagesForKnownFailures(t *testing.T) {
	res, _ := runPath(t, Options{}, filepath.Join(fixturesDir(), "fixtures_status.robot"))
	msgs := map[string]string{}
	for _, tr := range res.AllTests() {
		msgs[tr.Name] = tr.Message
	}
	checks := map[string]string{
		"Setup Fails":                   "Setup failed:\nsetup boom",
		"Teardown Fails":                "Teardown failed:\nteardown boom",
		"Body And Teardown Fail":        "body boom\n\nAlso teardown failed:\nteardown boom",
		"Teardown Continues On Failure": "Teardown failed:\nSeveral failures occurred:\n\n1) td1\n\n2) td2",
		"Templated Test":                "Several failures occurred:\n\n1) b != c\n\n2) e != f",
		"Test Timeout":                  "Test timeout 50 milliseconds exceeded.",
		"Set Tags And Message":          "custom message more",
	}
	for name, want := range checks {
		if msgs[name] != want {
			t.Errorf("%s: got %q want %q", name, msgs[name], want)
		}
	}
	for _, tr := range res.AllTests() {
		if tr.Name == "Fail With Tags" && strings.Join(tr.Tags, ",") != "new-tag" {
			t.Errorf("tags not altered by Fail: %v", tr.Tags)
		}
	}
}

func TestSelectionOptions(t *testing.T) {
	dir := fixturesDir()
	res, _ := runPath(t, Options{Include: []string{"own OR default-tag"}}, filepath.Join(dir, "tree"))
	if res.Stats().Total() != 4 {
		t.Fatalf("include selected %d tests", res.Stats().Total())
	}
	res, _ = runPath(t, Options{Exclude: []string{"own"}, Tests: []string{"*Resource*", "Own*"}}, filepath.Join(dir, "tree"))
	if res.Stats().Total() != 1 {
		t.Fatalf("exclude/test selected %d tests", res.Stats().Total())
	}
	res, _ = runPath(t, Options{Suites: []string{"Gamma"}}, filepath.Join(dir, "tree"))
	if res.Stats().Total() != 2 {
		t.Fatalf("suite selected %d tests", res.Stats().Total())
	}
	res, _ = runPath(t, Options{Skip: []string{"own"}, SkipOnFailure: []string{"from-init"}}, filepath.Join(dir, "tree"))
	st := statuses(res)
	if st["Own Tags"] != SKIP || st["Not Run Due To Setup"] != SKIP {
		t.Fatalf("skip options not applied: %v", st)
	}
	res, _ = runPath(t, Options{ExitOnFailure: true}, filepath.Join(dir, "assertions.robot"))
	for _, tr := range res.AllTests()[2:] {
		if tr.Message != "Test execution stopped due to a fatal error." {
			t.Fatalf("exit on failure not applied: %s %s", tr.Name, tr.Message)
		}
	}
	res, _ = runPath(t, Options{Variables: []string{"SCALAR:override"}}, filepath.Join(dir, "variables.robot"))
	if statuses(res)["Scalars"] != FAIL {
		t.Fatal("command line variable must override variable table")
	}
}

func TestTagPatterns(t *testing.T) {
	tags := []string{"smoke", "Regression Tag", "owner-x"}
	cases := map[string]bool{
		"smoke": true, "SMOKE": true, "regressiontag": true, "regression_tag": true, "own*": true, "own?r-x": true,
		"smokeANDowner-x": true, "smokeANDmissing": false, "missingORsmoke": true, "smokeNOTowner-x": false,
		"smokeNOTmissing": true, "NOTmissing": true, "NOTsmoke": false, "[sx]moke": true, "[!s]moke": false, "nope": false,
	}
	for p, want := range cases {
		if MatchTagPattern(p, tags) != want {
			t.Errorf("%s: want %v", p, want)
		}
	}
}

func TestDryRun(t *testing.T) {
	res, _ := runPath(t, Options{DryRun: true}, filepath.Join(fixturesDir(), "dryrun.robot"))
	got := statuses(res)
	want := map[string]string{"Valid": PASS, "Missing Keyword": FAIL, "Wrong Arg Count": FAIL, "Bad In Nested": FAIL,
		"Bad In User Keyword": FAIL, "Too Many Args To User Keyword": FAIL, "Variables Not Resolved": PASS}
	for name, st := range want {
		if got[name] != st {
			t.Errorf("%s: %s", name, got[name])
		}
	}
	src := `*** Settings ***
Library    NoSuchLibraryForDryRun

*** Test Cases ***
Structures
    WHILE    True
        TRY
            Log    x
        EXCEPT    y
            BREAK
        FINALLY
            Log    f
        END
        CONTINUE
    END
    GROUP    g
        VAR    ${x}    1
    END
    ${v}=    Recursive
    ${name}=    Set Variable    Log
    Run Keyword    ${name}    x
    Embedded 5 Thing
    Log Many    @{list}
    Run Keyword If    True    Log    x
    Import Library    UnitTestLib
    Echo    x
Templated
    [Template]    Log
    a
    b
Empty Loop
    FOR    ${i}    IN    1
    END
Bad Assign
    ${a}    @{b}    @{c}=    Log    x
Error Step
    [Bogus]    x
Empty Kw
    Empty
Bad Spec
    Bad Spec Kw    1
Defined Error
    Error Kw
Library Conflict Kw
    Same

*** Keywords ***
Recursive
    Recursive
    RETURN    x
Embedded ${n} Thing
    Log    ${n}
Empty
    [Documentation]    d
Bad Spec Kw
    [Arguments]    bad
    No Operation
Error Kw
    [Bogus]    x
    No Operation
Same
    No Operation
Same
    No Operation
`
	got2 := runSource(t, src, Options{DryRun: true}, nil)
	check(t, got2, map[string]outcome{
		"Structures":          {PASS, ""},
		"Templated":           {PASS, ""},
		"Empty Loop":          {FAIL, "FOR loop cannot be empty."},
		"Bad Assign":          {FAIL, "Assignment can contain only one list variable."},
		"Error Step":          {FAIL, "Non-existing setting 'Bogus'."},
		"Empty Kw":            {FAIL, "User keyword cannot be empty."},
		"Bad Spec":            {FAIL, "Invalid argument syntax 'bad'."},
		"Defined Error":       {FAIL, "Non-existing setting 'Bogus'."},
		"Library Conflict Kw": {FAIL, "Keyword with same name defined multiple times."},
	})
}

func TestPythonLibraries(t *testing.T) {
	if pybridge.Executable() == "" {
		t.Skip("no Python interpreter")
	}
	res, r := runPath(t, Options{}, filepath.Join(fixturesDir(), "python_libraries.robot"))
	got := statuses(res)
	for _, name := range []string{"Arguments And Conversion", "Library State And Init Arguments", "Return Values", "Logging", "Custom Names And Modules", "Callback Into BuiltIn"} {
		if got[name] != PASS {
			t.Errorf("%s: %s", name, got[name])
		}
	}
	for _, name := range []string{"Not Exposed", "Assertion Failure", "Other Exception", "Conversion Failure"} {
		if got[name] != FAIL {
			t.Errorf("%s should fail", name)
		}
	}
	if len(r.Errors()) == 0 {
		t.Fatal("python warning not collected")
	}
	vres, _ := runPath(t, Options{VariableFiles: []string{filepath.Join(fixturesDir(), "libs", "pyvars.py")}}, filepath.Join(fixturesDir(), "variable_files.robot"))
	for _, tr := range vres.AllTests() {
		if tr.Status != PASS {
			t.Errorf("%s: %s", tr.Name, tr.Message)
		}
	}
	src := "*** Settings ***\nLibrary    no_such_python_module_gr\n*** Test Cases ***\nT\n    No Operation\n"
	got2 := runSource(t, src, Options{}, nil)
	if got2["T"].Status != PASS {
		t.Fatal("missing python module must not fail tests")
	}
	t.Setenv("GOROBOT_PYTHON", filepath.Join(t.TempDir(), "missing-python"))
	got3 := runSource(t, "*** Settings ***\nLibrary    whatever_mod\n*** Test Cases ***\nT\n    Whatever\n", Options{}, nil)
	if got3["T"].Status != FAIL {
		t.Fatal("expected failure without interpreter")
	}
}

func TestPythonListeners(t *testing.T) {
	if pybridge.Executable() == "" {
		t.Skip("no Python interpreter")
	}
	dir := t.TempDir()
	out := filepath.Join(dir, "events.txt")
	listener := filepath.Join(dir, "Lst.py")
	os.WriteFile(listener, []byte(`
from robot.libraries.BuiltIn import BuiltIn
ROBOT_LISTENER_API_VERSION = 2
events = []
def start_suite(name, attrs): events.append("ss " + name)
def end_suite(name, attrs): events.append("es " + attrs["status"])
def start_test(name, attrs): events.append("st " + name)
def end_test(name, attrs):
    events.append("et " + attrs["status"])
    BuiltIn().log("from listener")
def start_keyword(name, attrs): events.append("sk " + name)
def end_keyword(name, attrs): events.append("ek " + attrs["status"])
def log_message(m): events.append("log " + m["message"])
def message(m): events.append("msg " + m["level"])
def output_file(p): events.append("out")
def close():
    open(r"`+out+`", "w").write("\n".join(events))
`), 0o600)
	broken := filepath.Join(dir, "Broken.py")
	os.WriteFile(broken, []byte("ROBOT_LISTENER_API_VERSION = 2\ndef start_test(name, attrs):\n    raise RuntimeError('listener bug')\n"), 0o600)
	src := "*** Test Cases ***\nT\n    Log    hello\n    Log    warn    WARN\n"
	p := filepath.Join(dir, "s.robot")
	os.WriteFile(p, []byte(src), 0o600)
	s, err := Build([]string{p}, BuildOptions{})
	if err != nil {
		t.Fatal(err)
	}
	var buf bytes.Buffer
	r := NewRunner(Options{Console: &buf, Listeners: []string{listener, broken, "no_such_listener_mod:arg"}})
	res := r.Run(s)
	r.OutputWritten("output", filepath.Join(dir, "output.xml"))
	r.Finish()
	if res.Status != PASS {
		t.Fatalf("status %s", res.Status)
	}
	data, err := os.ReadFile(out)
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{"ss S", "st T", "sk BuiltIn.Log", "log hello", "msg WARN", "et PASS", "es PASS", "out"} {
		if !strings.Contains(string(data), want) {
			t.Errorf("missing event %q in %s", want, data)
		}
	}
	var sawBug, sawMissing bool
	for _, e := range r.Errors() {
		sawBug = sawBug || strings.Contains(e.Text, "listener bug")
		sawMissing = sawMissing || strings.Contains(e.Text, "no_such_listener_mod")
	}
	if !sawBug || !sawMissing {
		t.Fatalf("listener errors not reported: %v", r.Errors())
	}
	if n, a := pybridge.SplitArgsFromNameOrPath(`C:\x\l.py:arg`); n != `C:\x\l.py` || len(a) != 1 {
		t.Fatalf("windows spec: %s %v", n, a)
	}
	if n, a := pybridge.SplitArgsFromNameOrPath("mod;a;b"); n != "mod" || len(a) != 2 {
		t.Fatalf("semicolon spec: %s %v", n, a)
	}
}

func TestParallelChildSuites(t *testing.T) {
	seq, _ := runPath(t, Options{}, filepath.Join(fixturesDir(), "tree"))
	par, r := runPath(t, Options{Processes: 3}, filepath.Join(fixturesDir(), "tree"))
	if seq.Stats() != par.Stats() {
		t.Fatalf("parallel stats differ: %+v vs %+v", par.Stats(), seq.Stats())
	}
	for i, tr := range par.AllTests() {
		want := seq.AllTests()[i]
		if tr.Name != want.Name || tr.Status != want.Status || tr.Message != want.Message || tr.LongName() != want.LongName() {
			t.Errorf("test %d differs: %s %s vs %s %s", i, tr.LongName(), tr.Status, want.LongName(), want.Status)
		}
	}
	if !r.parallelEnabled(&Suite{Suites: []*Suite{{}, {}}}) {
		t.Fatal("parallel should be enabled")
	}
	rec := &recorder{}
	rec.Message(Message{Text: "m"})
	rec.replay(nil)
	if len(rec.events) != 1 {
		t.Fatal("recorder")
	}
}
