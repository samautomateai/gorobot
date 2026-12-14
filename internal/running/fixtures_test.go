package running

import (
	"bytes"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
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
	if res.Stats().Total() != 3 {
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
