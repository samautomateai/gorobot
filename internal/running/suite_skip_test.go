package running

import (
	"bytes"
	"os"
	"path/filepath"
	"testing"
)

func runTree(t *testing.T, files map[string]string) *SuiteResult {
	t.Helper()
	dir := t.TempDir()
	root := filepath.Join(dir, "root")
	for name, content := range files {
		p := filepath.Join(root, name)
		os.MkdirAll(filepath.Dir(p), 0o755)
		if err := os.WriteFile(p, []byte(content), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	s, err := Build([]string{root}, BuildOptions{})
	if err != nil {
		t.Fatal(err)
	}
	var buf bytes.Buffer
	return NewRunner(Options{Console: &buf}).Run(s)
}

func TestSuiteSkipMessages(t *testing.T) {
	res := runTree(t, map[string]string{
		"__init__.robot": "*** Settings ***\nSuite Setup    Skip    all children\n",
		"child/a.robot":  "*** Test Cases ***\nT\n    Fail    not run\n",
		"td.robot":       "*** Settings ***\nSuite Setup    Fail    setup\nSuite Teardown    Skip    td\n*** Test Cases ***\nT2\n    No Operation\n",
	})
	if res.Message != "Skipped in suite setup:\nall children" {
		t.Errorf("root message %q", res.Message)
	}
	child := res.Suites[0]
	if child.Message != "Skipped in parent suite setup:\nall children" {
		t.Errorf("child message %q", child.Message)
	}
	tr := child.Suites[0].Tests[0]
	if tr.Status != SKIP || tr.Message != "Skipped in parent suite setup:\nall children" {
		t.Errorf("test %s %q", tr.Status, tr.Message)
	}
	if res.FailedAfterTeardowns() != 0 {
		t.Errorf("failed %d", res.FailedAfterTeardowns())
	}

	res = runTree(t, map[string]string{
		"td.robot": "*** Settings ***\nSuite Setup    Fail    setup\nSuite Teardown    Skip    td\n*** Test Cases ***\nT2\n    No Operation\n",
		"ok.robot": "*** Settings ***\nSuite Teardown    Fail    *HTML* <b>td</b>\n*** Test Cases ***\nT3\n    Fail    x\n",
	})
	var td, ok *SuiteResult
	for _, c := range res.Suites {
		if c.Name == "Td" {
			td = c
		} else {
			ok = c
		}
	}
	if td.Message != "Skipped in suite teardown:\ntd\n\nEarlier message:\nSuite setup failed:\nsetup" || td.Status != SKIP {
		t.Errorf("td suite %s %q", td.Status, td.Message)
	}
	if ok.Message != "Suite teardown failed:\n*HTML* <b>td</b>" && ok.Message != "*HTML* Suite teardown failed:\n<b>td</b>" {
		t.Errorf("ok suite %q", ok.Message)
	}
	if res.FailedAfterTeardowns() != 1 {
		t.Errorf("failed after teardowns %d", res.FailedAfterTeardowns())
	}
	if got := skippedInTeardown("*HTML* <i>m</i>", "", "P:\n", "a<b"); got != "P:\na&lt;b\n\nEarlier message:\n*HTML* <i>m</i>" {
		t.Errorf("html skip message %q", got)
	}
	if got := skippedInTeardown("m<", "", "P:\n", "*HTML* <b>x</b>"); got != "P:\n<b>x</b>\n\nEarlier message:\n*HTML* m&lt;" {
		t.Errorf("html teardown %q", got)
	}
}
