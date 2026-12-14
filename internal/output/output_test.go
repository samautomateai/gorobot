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
