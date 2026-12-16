package output

import (
	"bufio"
	"fmt"
	"io"

	"github.com/samautomateai/gorobot/internal/running"
)

// WriteXUnit writes xUnit compatible XML (one testsuite element per suite).
func WriteXUnit(w io.Writer, s *running.SuiteResult) error {
	x := &xmlWriter{w: bufio.NewWriter(w)}
	x.write(`<?xml version="1.0" encoding="UTF-8"?>` + "\n")
	x.xunitSuite(s)
	if x.err != nil {
		return x.err
	}
	return x.w.Flush()
}

func (x *xmlWriter) xunitSuite(s *running.SuiteResult) {
	st := s.Stats()
	x.start("testsuite", "name", s.Name, "tests", fmt.Sprint(st.Total()), "errors", "0", "failures", fmt.Sprint(st.Fail),
		"skipped", fmt.Sprint(st.Skip), "time", fmt.Sprintf("%.3f", s.Elapsed.Seconds()), "timestamp", s.Start.Format("2006-01-02T15:04:05.000000"))
	for _, t := range s.Tests {
		x.start("testcase", "classname", s.LongName(), "name", t.Name, "time", fmt.Sprintf("%.3f", t.Elapsed.Seconds()))
		switch t.Status {
		case running.FAIL:
			x.element("failure", "", "message", t.Message, "type", "AssertionError")
		case running.SKIP:
			x.element("skipped", "", "message", t.Message, "type", "SkipExecution")
		}
		x.end("testcase")
	}
	for _, c := range s.Suites {
		x.xunitSuite(c)
	}
	if len(s.Metadata) > 0 {
		x.start("properties")
		for _, m := range s.Metadata {
			x.element("property", "", "name", m[0], "value", m[1])
		}
		x.end("properties")
	}
	x.end("testsuite")
}
