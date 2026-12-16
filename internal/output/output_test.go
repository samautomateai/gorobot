package output

import (
	"bytes"
	"encoding/xml"
	"errors"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"

	"github.com/samautomateai/gorobot/internal/running"
)

func fixture(name string) string {
	_, file, _, _ := runtime.Caller(0)
	return filepath.Join(filepath.Dir(file), "..", "..", "compatibility", "execution", name)
}

func execute(t *testing.T, path string) (*running.SuiteResult, running.Errors, string) {
	t.Helper()
	s, err := running.Build([]string{path}, running.BuildOptions{})
	if err != nil {
		t.Fatal(err)
	}
	var out, errw bytes.Buffer
	c := NewConsole(&out, &errw, 0)
	c.Colors = true
	r := running.NewRunner(running.Options{Console: &out, Listener: c})
	res := r.Run(s)
	return res, r.Errors(), out.String()
}

func TestWriteXMLIsWellFormedAndComplete(t *testing.T) {
	for _, name := range []string{"control_flow.robot", "keywords.robot", "fixtures_status.robot", "variables.robot", "tree"} {
		res, errs, console := execute(t, fixture(name))
		errs = append(errs, running.Message{Time: time.Now(), Level: "WARN", Text: "a <b> & \"c\"\x01"})
		var buf bytes.Buffer
		if err := WriteXML(&buf, res, errs, time.Now()); err != nil {
			t.Fatal(err)
		}
		dec := xml.NewDecoder(&buf)
		tags := map[string]int{}
		for {
			tok, err := dec.Token()
			if err != nil {
				if err.Error() != "EOF" {
					t.Fatalf("%s: invalid XML: %v", name, err)
				}
				break
			}
			if se, ok := tok.(xml.StartElement); ok {
				tags[se.Name.Local]++
			}
		}
		if tags["robot"] != 1 || tags["statistics"] != 1 || tags["test"] == 0 {
			t.Fatalf("%s: missing structure %v", name, tags)
		}
		if name == "control_flow.robot" {
			for _, want := range []string{"for", "iter", "while", "if", "branch", "try", "pattern", "return", "break", "continue", "group"} {
				if tags[want] == 0 {
					t.Errorf("control_flow: missing <%s>", want)
				}
			}
		}
		if !strings.Contains(console, "=====") {
			t.Fatal("console output missing")
		}
	}
}

func TestConsoleFormatting(t *testing.T) {
	var out, errw bytes.Buffer
	c := NewConsole(&out, &errw, 40)
	long := strings.Repeat("x", 60)
	if l := c.line(long, "doc\nmore", "PASS"); len([]rune(l)) != 40 || !strings.Contains(l, "...") {
		t.Fatalf("truncation: %q", l)
	}
	if l := c.line("n", "", ""); l != "n" {
		t.Fatalf("plain line %q", l)
	}
	c.Colors = true
	if !strings.Contains(c.color("| FAIL |", "FAIL"), "\x1b[31m") || c.color("x", "NOT RUN") != "x" {
		t.Fatal("colors")
	}
	c.Message(running.Message{Level: "WARN", Text: "w"})
	if errw.String() != "[ WARN ] w\n" {
		t.Fatalf("stderr %q", errw.String())
	}
	if plural(1) != "" || plural(2) != "s" {
		t.Fatal("plural")
	}
	if Timestamp(time.Time{}) != "" {
		t.Fatal("zero timestamp")
	}
}

type failingWriter struct{}

func (failingWriter) Write([]byte) (int, error) { return 0, errors.New("disk full") }

func TestWriteXMLErrorsAndRPA(t *testing.T) {
	dir := t.TempDir()
	p := filepath.Join(dir, "tasks.robot")
	os.WriteFile(p, []byte("*** Tasks ***\nTask\n    [Tags]    t1\n    [Documentation]    d\n    [Timeout]    1 minute\n    Log    x\n"), 0o600)
	res, errs, _ := execute(t, p)
	var buf bytes.Buffer
	if err := WriteXML(&buf, res, errs, time.Now()); err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{`rpa="true"`, "All Tasks", `<timeout value="1 minute"/>`, "<tag>t1</tag>", "<doc>d</doc>"} {
		if !strings.Contains(buf.String(), want) {
			t.Errorf("missing %s", want)
		}
	}
	big := strings.Repeat("x", 10000)
	res.Doc = big
	if err := WriteXML(failingWriter{}, res, errs, time.Now()); err == nil {
		t.Fatal("expected write error")
	}
	if escapeAttr("a\n\"\t\r") != "a&#10;&quot;&#09;&#13;" {
		t.Fatalf("escapeAttr %q", escapeAttr("a\n\"\t\r"))
	}
}

func TestHTMLLogAndReport(t *testing.T) {
	for _, name := range []string{"control_flow.robot", "keywords.robot", "variables.robot", "tree"} {
		res, errs, _ := execute(t, fixture(name))
		errs = append(errs, running.Message{Time: time.Now(), Level: "ERROR", Text: "<e>"})
		var logBuf, repBuf bytes.Buffer
		if err := WriteLog(&logBuf, res, errs, time.Now()); err != nil {
			t.Fatal(err)
		}
		if err := WriteReport(&repBuf, res, "log.html", time.Now()); err != nil {
			t.Fatal(err)
		}
		for _, want := range []string{"<!DOCTYPE html>", "Test Statistics", "Test Execution Log", "&lt;e&gt;"} {
			if !strings.Contains(logBuf.String(), want) {
				t.Errorf("%s log missing %q", name, want)
			}
		}
		if !strings.Contains(repBuf.String(), `href="log.html#s1`) || !strings.Contains(repBuf.String(), "Test Details") {
			t.Errorf("%s report missing links", name)
		}
	}
	empty := &running.SuiteResult{ID: "s1", Name: "E", Status: running.PASS, RPA: true, Doc: "d", Metadata: [][2]string{{"k", "v"}}, Message: "m"}
	var buf bytes.Buffer
	if err := WriteReport(&buf, empty, "", time.Now()); err != nil || !strings.Contains(buf.String(), "No Tags") || !strings.Contains(buf.String(), "All Tasks") {
		t.Fatal("empty report")
	}
	if err := WriteLog(failingWriter{}, empty, nil, time.Now()); err == nil {
		t.Fatal("write error not reported")
	}
	r := &running.Result{Type: "ERROR", Values: []string{"x"}, Status: running.FAIL, Message: "bad"}
	if k, n, _ := resultLabel(r); k != "error" || n != "x" {
		t.Fatal("label")
	}
	for _, typ := range []string{"GROUP", "VAR", "WHILE", "BRANCH", "ITERATION", "FOR", "TEARDOWN"} {
		resultLabel(&running.Result{Type: typ, Patterns: []string{"p"}, IterVars: [][2]string{{"a", "b"}}, Owner: "o", Assign: []string{"${x}"}})
	}
	buf.Reset()
	logResult(&buf, &running.Result{Type: "KEYWORD", Name: "K", Items: []running.Item{{Message: &running.Message{Level: "INFO", Text: "<b>x</b>", HTML: true}}}, Status: running.PASS})
	if !strings.Contains(buf.String(), "<b>x</b>") {
		t.Fatal("html message not raw")
	}
}

func TestReadXMLRoundTripAndCombine(t *testing.T) {
	res, errs, _ := execute(t, fixture("control_flow.robot"))
	errs = append(errs, running.Message{Time: time.Now(), Level: "WARN", Text: "w"})
	var buf bytes.Buffer
	if err := WriteXML(&buf, res, errs, time.Now()); err != nil {
		t.Fatal(err)
	}
	first := buf.String()
	back, backErrs, err := ReadXML(strings.NewReader(first))
	if err != nil {
		t.Fatal(err)
	}
	if back.Stats() != res.Stats() || len(backErrs) != len(errs) || back.Name != res.Name {
		t.Fatalf("round trip mismatch: %+v vs %+v", back.Stats(), res.Stats())
	}
	var again bytes.Buffer
	if err := WriteXML(&again, back, backErrs, time.Time{}); err != nil {
		t.Fatal(err)
	}
	strip := func(s string) string { return s[strings.Index(s, "<suite"):] }
	if strip(again.String()) != strip(first) {
		a, b := strip(again.String()), strip(first)
		for i := range a {
			if i >= len(b) || a[i] != b[i] {
				t.Fatalf("round trip differs at %d: %q vs %q", i, a[max(0, i-80):min(len(a), i+80)], b[max(0, i-80):min(len(b), i+80)])
			}
		}
	}
	other, _, _ := execute(t, fixture("tree"))
	combined := Combine("", []*running.SuiteResult{back, other})
	if combined.Name != "Control Flow & Tree" || combined.Status != running.FAIL || combined.Suites[1].ID != "s1-s2" {
		t.Fatalf("combine: %s %s", combined.Name, combined.Status)
	}
	if len(FailedTests(combined)) == 0 {
		t.Fatal("failed tests missing")
	}
	skipOnly := Combine("Named", []*running.SuiteResult{{Name: "A", Tests: []*running.TestResult{{Status: running.SKIP}}}})
	if skipOnly.Status != running.SKIP || skipOnly.Name != "Named" {
		t.Fatal("skip combine")
	}
	if _, _, err := ReadXML(strings.NewReader("<notrobot/>")); err == nil {
		t.Fatal("non-robot xml accepted")
	}
	if _, _, err := ReadXML(strings.NewReader("<robot><suite")); err == nil {
		t.Fatal("broken xml accepted")
	}
	legacy := `<robot><suite name="L"><test name="T"><kw name="K" library="Lib"><msg timestamp="20240101 10:00:00.000" level="INFO">m</msg><status status="PASS" starttime="20240101 10:00:00.000" endtime="20240101 10:00:01.000"/></kw><status status="PASS" starttime="20240101 10:00:00.000" endtime="20240101 10:00:01.000"/></test><status status="PASS"/></suite></robot>`
	l, _, err := ReadXML(strings.NewReader(legacy))
	if err != nil || l.Tests[0].Body[0].Owner != "Lib" || l.Tests[0].Elapsed != time.Second {
		t.Fatalf("legacy parse: %v", err)
	}
}

func TestWriteXUnit(t *testing.T) {
	res, _, _ := execute(t, fixture("tree"))
	var buf bytes.Buffer
	if err := WriteXUnit(&buf, res); err != nil {
		t.Fatal(err)
	}
	dec := xml.NewDecoder(&buf)
	suites, cases := 0, 0
	for {
		tok, err := dec.Token()
		if err != nil {
			if err.Error() != "EOF" {
				t.Fatalf("invalid xUnit XML: %v", err)
			}
			break
		}
		if se, ok := tok.(xml.StartElement); ok {
			switch se.Name.Local {
			case "testsuite":
				suites++
			case "testcase":
				cases++
			}
		}
	}
	if suites == 0 || cases != len(res.AllTests()) {
		t.Errorf("suites %d cases %d (tests %d)", suites, cases, len(res.AllTests()))
	}
}
