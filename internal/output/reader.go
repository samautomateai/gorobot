package output

import (
	"encoding/xml"
	"fmt"
	"io"
	"strings"
	"time"

	"github.com/samautomateai/gorobot/internal/running"
)

type xnode struct {
	name     string
	attrs    map[string]string
	children []*xnode
	text     strings.Builder
}

func (n *xnode) child(name string) *xnode {
	for _, c := range n.children {
		if c.name == name {
			return c
		}
	}
	return nil
}

func parseTree(r io.Reader) (*xnode, error) {
	dec := xml.NewDecoder(r)
	root := &xnode{name: "#root"}
	stack := []*xnode{root}
	for {
		tok, err := dec.Token()
		if err == io.EOF {
			break
		}
		if err != nil {
			return nil, err
		}
		top := stack[len(stack)-1]
		switch t := tok.(type) {
		case xml.StartElement:
			n := &xnode{name: t.Name.Local, attrs: map[string]string{}}
			for _, a := range t.Attr {
				n.attrs[a.Name.Local] = a.Value
			}
			top.children = append(top.children, n)
			stack = append(stack, n)
		case xml.EndElement:
			stack = stack[:len(stack)-1]
		case xml.CharData:
			top.text.Write(t)
		}
	}
	return root, nil
}

func parseTimestamp(s string) time.Time {
	for _, layout := range []string{"2006-01-02T15:04:05.000000", "2006-01-02T15:04:05", "20060102 15:04:05.000"} {
		if t, err := time.ParseInLocation(layout, s, time.Local); err == nil {
			return t
		}
	}
	return time.Time{}
}

func readStatus(n *xnode) (string, string, time.Time, time.Duration) {
	st := n.child("status")
	if st == nil {
		return running.NOTRUN, "", time.Time{}, 0
	}
	start := parseTimestamp(st.attrs["start"])
	var elapsed time.Duration
	if e := st.attrs["elapsed"]; e != "" {
		var f float64
		fmt.Sscan(e, &f)
		elapsed = time.Duration(f * float64(time.Second))
	} else if end := parseTimestamp(st.attrs["endtime"]); !end.IsZero() {
		start = parseTimestamp(st.attrs["starttime"])
		elapsed = end.Sub(start)
	}
	return st.attrs["status"], st.text.String(), start, elapsed
}

func texts(n *xnode, name string) []string {
	var out []string
	for _, c := range n.children {
		if c.name == name {
			out = append(out, c.text.String())
		}
	}
	return out
}

func readMessage(n *xnode) running.Message {
	t := parseTimestamp(n.attrs["time"])
	if t.IsZero() {
		t = parseTimestamp(n.attrs["timestamp"])
	}
	return running.Message{Time: t, Level: n.attrs["level"], Text: n.text.String(), HTML: n.attrs["html"] == "true" || n.attrs["html"] == "yes"}
}

var resultTags = map[string]string{"kw": "KEYWORD", "for": "FOR", "iter": "ITERATION", "while": "WHILE", "if": "IF", "try": "TRY",
	"branch": "BRANCH", "return": "RETURN", "break": "BREAK", "continue": "CONTINUE", "variable": "VAR", "group": "GROUP", "error": "ERROR"}

func readResult(n *xnode) *running.Result {
	r := &running.Result{Type: resultTags[n.name]}
	r.Status, r.Message, r.Start, r.Elapsed = readStatus(n)
	switch n.name {
	case "kw":
		r.Name, r.Owner, r.SourceName = n.attrs["name"], n.attrs["owner"], n.attrs["source_name"]
		if r.Owner == "" {
			r.Owner = n.attrs["library"]
		}
		if t := n.attrs["type"]; t != "" && t != "KEYWORD" {
			r.Type = strings.ToUpper(t)
		}
		r.Args, r.Assign, r.Tags = texts(n, "arg"), texts(n, "var"), texts(n, "tag")
		if d := n.child("doc"); d != nil {
			r.Doc = d.text.String()
		}
		if t := n.child("timeout"); t != nil {
			r.Timeout = t.attrs["value"]
		}
	case "for":
		r.Flavor, r.Assign, r.Values = n.attrs["flavor"], texts(n, "var"), texts(n, "value")
		r.Start2, r.Mode, r.Fill = n.attrs["start"], n.attrs["mode"], n.attrs["fill"]
	case "iter":
		for _, c := range n.children {
			if c.name == "var" {
				r.IterVars = append(r.IterVars, [2]string{c.attrs["name"], c.text.String()})
			}
		}
	case "while":
		r.Condition, r.Limit, r.OnLimit, r.OnLimitMsg = n.attrs["condition"], n.attrs["limit"], n.attrs["on_limit"], n.attrs["on_limit_message"]
	case "branch":
		r.BranchType, r.Condition, r.PatternType, r.AssignVar = n.attrs["type"], n.attrs["condition"], n.attrs["pattern_type"], n.attrs["assign"]
		r.Patterns = texts(n, "pattern")
	case "return", "break", "continue", "error":
		r.Values = texts(n, "value")
	case "variable":
		r.Name, r.Scope, r.Separator, r.Values = n.attrs["name"], n.attrs["scope"], n.attrs["separator"], texts(n, "var")
	case "group":
		r.Name = n.attrs["name"]
	}
	for _, c := range n.children {
		if c.name == "msg" {
			m := readMessage(c)
			r.Items = append(r.Items, running.Item{Message: &m})
			continue
		}
		if _, ok := resultTags[c.name]; ok {
			r.Add(readResult(c))
		}
	}
	return r
}

func readTest(n *xnode, parent *running.SuiteResult) *running.TestResult {
	t := &running.TestResult{ID: n.attrs["id"], Name: n.attrs["name"], Parent: parent, Tags: texts(n, "tag")}
	fmt.Sscan(n.attrs["line"], &t.Line)
	t.Status, t.Message, t.Start, t.Elapsed = readStatus(n)
	if d := n.child("doc"); d != nil {
		t.Doc = d.text.String()
	}
	if to := n.child("timeout"); to != nil {
		t.Timeout = to.attrs["value"]
	}
	for _, c := range n.children {
		if c.name == "meta" {
			t.Metadata = append(t.Metadata, [2]string{c.attrs["name"], c.text.String()})
		}
		if _, ok := resultTags[c.name]; !ok {
			continue
		}
		res := readResult(c)
		switch res.Type {
		case "SETUP":
			t.Setup = res
		case "TEARDOWN":
			t.Teardown = res
		default:
			t.Body = append(t.Body, res)
		}
	}
	return t
}

func readSuite(n *xnode, parent *running.SuiteResult, rpa bool) *running.SuiteResult {
	s := &running.SuiteResult{ID: n.attrs["id"], Name: n.attrs["name"], Source: n.attrs["source"], Parent: parent, RPA: rpa}
	s.Status, s.Message, s.Start, s.Elapsed = readStatus(n)
	if d := n.child("doc"); d != nil {
		s.Doc = d.text.String()
	}
	for _, c := range n.children {
		switch c.name {
		case "suite":
			s.Suites = append(s.Suites, readSuite(c, s, rpa))
		case "test":
			s.Tests = append(s.Tests, readTest(c, s))
		case "kw":
			res := readResult(c)
			if res.Type == "SETUP" {
				s.Setup = res
			} else {
				s.Teardown = res
			}
		case "meta":
			s.Metadata = append(s.Metadata, [2]string{c.attrs["name"], c.text.String()})
		}
	}
	return s
}

// ReadXML parses a Robot Framework output.xml into results.
func ReadXML(r io.Reader) (*running.SuiteResult, running.Errors, error) {
	root, err := parseTree(r)
	if err != nil {
		return nil, nil, readError("Reading XML source failed: " + err.Error())
	}
	robot := root.child("robot")
	if robot == nil || robot.child("suite") == nil {
		return nil, nil, readError("Reading XML source failed: not a Robot Framework output file")
	}
	suite := readSuite(robot.child("suite"), nil, robot.attrs["rpa"] == "true")
	var errs running.Errors
	if e := robot.child("errors"); e != nil {
		for _, m := range e.children {
			errs = append(errs, readMessage(m))
		}
	}
	return suite, errs, nil
}

// Combine places several results under a new top-level suite (rebot without --merge).
func Combine(name string, suites []*running.SuiteResult) *running.SuiteResult {
	top := &running.SuiteResult{ID: "s1", Name: name}
	var names []string
	for i, s := range suites {
		s.Parent = top
		reID(s, fmt.Sprintf("s1-s%d", i+1))
		top.Suites = append(top.Suites, s)
		names = append(names, s.Name)
		top.RPA = top.RPA || s.RPA
		if top.Start.IsZero() || s.Start.Before(top.Start) && !s.Start.IsZero() {
			top.Start = s.Start
		}
		if end := s.Start.Add(s.Elapsed); end.After(top.Start.Add(top.Elapsed)) {
			top.Elapsed = end.Sub(top.Start)
		}
	}
	if top.Name == "" {
		top.Name = strings.Join(names, " & ")
	}
	st := top.Stats()
	top.Status = running.PASS
	if st.Fail > 0 {
		top.Status = running.FAIL
	} else if st.Pass == 0 && st.Skip > 0 {
		top.Status = running.SKIP
	}
	return top
}

func reID(s *running.SuiteResult, id string) {
	s.ID = id
	for i, c := range s.Suites {
		reID(c, fmt.Sprintf("%s-s%d", id, i+1))
	}
	for i, t := range s.Tests {
		t.ID = fmt.Sprintf("%s-t%d", id, i+1)
	}
}

// FailedTests returns long names of failed tests (for --rerunfailed).
func FailedTests(s *running.SuiteResult) []string {
	var out []string
	for _, t := range s.AllTests() {
		if t.Status == running.FAIL {
			out = append(out, t.LongName())
		}
	}
	return out
}

type readError string

func (e readError) Error() string { return string(e) }
