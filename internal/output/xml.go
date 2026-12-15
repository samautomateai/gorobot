// Package output writes Robot Framework compatible output.xml and console output.
package output

import (
	"bufio"
	"fmt"
	"io"
	"runtime"
	"strings"
	"time"

	"github.com/samautomateai/gorobot/internal/running"
)

// Generator identifies the producer in output.xml.
var Generator = "GoRobot 0.0.1-dev (Go " + strings.TrimPrefix(runtime.Version(), "go") + " on " + runtime.GOOS + ")"

type xmlWriter struct {
	w   *bufio.Writer
	err error
}

func escapeText(s string) string {
	var b strings.Builder
	for _, r := range s {
		switch r {
		case '&':
			b.WriteString("&amp;")
		case '<':
			b.WriteString("&lt;")
		case '>':
			b.WriteString("&gt;")
		default:
			if r < 0x20 && r != '\n' && r != '\t' && r != '\r' || r == 0xFFFE || r == 0xFFFF {
				continue
			}
			b.WriteRune(r)
		}
	}
	return b.String()
}

func escapeAttr(s string) string {
	s = escapeText(s)
	s = strings.ReplaceAll(s, `"`, "&quot;")
	s = strings.ReplaceAll(s, "\n", "&#10;")
	s = strings.ReplaceAll(s, "\r", "&#13;")
	s = strings.ReplaceAll(s, "\t", "&#09;")
	return s
}

func (x *xmlWriter) start(tag string, attrs ...string) {
	var b strings.Builder
	b.WriteString("<" + tag)
	writeAttrs(&b, attrs)
	b.WriteString(">\n")
	x.write(b.String())
}

func (x *xmlWriter) end(tag string) { x.write("</" + tag + ">\n") }

func (x *xmlWriter) element(tag, text string, attrs ...string) {
	var b strings.Builder
	b.WriteString("<" + tag)
	writeAttrs(&b, attrs)
	if text == "" {
		b.WriteString("/>\n")
	} else {
		b.WriteString(">" + escapeText(text) + "</" + tag + ">\n")
	}
	x.write(b.String())
}

func (x *xmlWriter) write(s string) {
	if x.err == nil {
		_, x.err = x.w.WriteString(s)
	}
}

// Timestamp formats a time like Robot Framework 7.
func Timestamp(t time.Time) string {
	if t.IsZero() {
		return ""
	}
	return t.Format("2006-01-02T15:04:05.000000")
}

func elapsed(d time.Duration) string { return fmt.Sprintf("%.6f", d.Seconds()) }

func (x *xmlWriter) status(status, msg string, start time.Time, d time.Duration) {
	attrs := []string{"status", status}
	if !start.IsZero() {
		attrs = append(attrs, "start", Timestamp(start))
	}
	attrs = append(attrs, "elapsed", elapsed(d))
	x.element("status", msg, attrs...)
}

// WriteXML writes output.xml (schema version 5).
func WriteXML(w io.Writer, suite *running.SuiteResult, errors running.Errors, generated time.Time) error {
	x := &xmlWriter{w: bufio.NewWriter(w)}
	rpa := "false"
	if suite.RPA {
		rpa = "true"
	}
	x.write(`<?xml version="1.0" encoding="UTF-8"?>` + "\n")
	x.start("robot", "generator", Generator, "generated", Timestamp(generated), "rpa", rpa, "schemaversion", "5")
	x.suite(suite)
	x.statistics(suite)
	x.start("errors")
	for _, m := range errors {
		x.message(m)
	}
	x.end("errors")
	x.end("robot")
	if x.err != nil {
		return x.err
	}
	return x.w.Flush()
}

func (x *xmlWriter) suite(s *running.SuiteResult) {
	attrs := []string{"id", s.ID, "name", s.Name}
	if s.Source != "" {
		attrs = append(attrs, "source", s.Source)
	}
	x.start("suite", attrs...)
	if s.Setup != nil {
		x.result(s.Setup)
	}
	for _, c := range s.Suites {
		x.suite(c)
	}
	for _, t := range s.Tests {
		x.test(t)
	}
	if s.Teardown != nil {
		x.result(s.Teardown)
	}
	if s.Doc != "" {
		x.element("doc", s.Doc)
	}
	for _, m := range s.Metadata {
		x.element("meta", m[1], "name", m[0])
	}
	x.status(s.Status, s.Message, s.Start, s.Elapsed)
	x.end("suite")
}

func (x *xmlWriter) test(t *running.TestResult) {
	x.start("test", "id", t.ID, "name", t.Name, "line", fmt.Sprint(t.Line))
	if t.Setup != nil {
		x.result(t.Setup)
	}
	for _, b := range t.Body {
		x.result(b)
	}
	if t.Teardown != nil {
		x.result(t.Teardown)
	}
	if t.Doc != "" {
		x.element("doc", t.Doc)
	}
	for _, m := range t.Metadata {
		x.element("meta", m[1], "name", m[0])
	}
	for _, tag := range t.Tags {
		x.element("tag", tag)
	}
	if t.Timeout != "" {
		x.element("timeout", "", "value", t.Timeout)
	}
	x.status(t.Status, t.Message, t.Start, t.Elapsed)
	x.end("test")
}

func (x *xmlWriter) message(m running.Message) {
	attrs := []string{"time", Timestamp(m.Time), "level", m.Level}
	if m.HTML {
		attrs = append(attrs, "html", "true")
	}
	x.element("msg", m.Text, attrs...)
}

func (x *xmlWriter) items(r *running.Result) {
	for _, it := range r.Items {
		if it.Message != nil {
			x.message(*it.Message)
		} else {
			x.result(it.Result)
		}
	}
}

func (x *xmlWriter) result(r *running.Result) {
	switch r.Type {
	case "KEYWORD", "SETUP", "TEARDOWN":
		attrs := []string{"name", r.Name}
		if r.Owner != "" {
			attrs = append(attrs, "owner", r.Owner)
		}
		if r.SourceName != "" {
			attrs = append(attrs, "source_name", r.SourceName)
		}
		if r.Type != "KEYWORD" {
			attrs = append(attrs, "type", r.Type)
		}
		x.start("kw", attrs...)
		x.items(r)
		for _, a := range r.Assign {
			x.element("var", a)
		}
		for _, a := range r.Args {
			x.element("arg", a)
		}
		for _, t := range r.Tags {
			x.element("tag", t)
		}
		if r.Doc != "" {
			x.element("doc", r.Doc)
		}
		if r.Timeout != "" {
			x.element("timeout", "", "value", r.Timeout)
		}
		x.status(r.Status, r.Message, r.Start, r.Elapsed)
		x.end("kw")
	case "FOR":
		attrs := []string{"flavor", r.Flavor}
		if r.Start2 != "" {
			attrs = append(attrs, "start", r.Start2)
		}
		if r.Mode != "" {
			attrs = append(attrs, "mode", r.Mode)
		}
		if r.Fill != "" {
			attrs = append(attrs, "fill", r.Fill)
		}
		x.start("for", attrs...)
		x.items(r)
		for _, a := range r.Assign {
			x.element("var", a)
		}
		for _, v := range r.Values {
			x.element("value", v)
		}
		x.status(r.Status, r.Message, r.Start, r.Elapsed)
		x.end("for")
	case "ITERATION":
		x.start("iter")
		x.items(r)
		for _, v := range r.IterVars {
			x.element("var", v[1], "name", v[0])
		}
		x.status(r.Status, r.Message, r.Start, r.Elapsed)
		x.end("iter")
	case "WHILE":
		var attrs []string
		if r.Condition != "" {
			attrs = append(attrs, "condition", r.Condition)
		}
		if r.Limit != "" {
			attrs = append(attrs, "limit", r.Limit)
		}
		if r.OnLimit != "" {
			attrs = append(attrs, "on_limit", r.OnLimit)
		}
		if r.OnLimitMsg != "" {
			attrs = append(attrs, "on_limit_message", r.OnLimitMsg)
		}
		x.start("while", attrs...)
		x.items(r)
		x.status(r.Status, r.Message, r.Start, r.Elapsed)
		x.end("while")
	case "IF", "TRY":
		tag := strings.ToLower(r.Type)
		x.start(tag)
		x.items(r)
		x.status(r.Status, r.Message, r.Start, r.Elapsed)
		x.end(tag)
	case "BRANCH":
		attrs := []string{"type", r.BranchType}
		if r.Condition != "" {
			attrs = append(attrs, "condition", r.Condition)
		}
		if r.PatternType != "" {
			attrs = append(attrs, "pattern_type", r.PatternType)
		}
		if r.AssignVar != "" {
			attrs = append(attrs, "assign", r.AssignVar)
		}
		x.start("branch", attrs...)
		for _, p := range r.Patterns {
			x.element("pattern", p)
		}
		x.items(r)
		x.status(r.Status, r.Message, r.Start, r.Elapsed)
		x.end("branch")
	case "RETURN", "BREAK", "CONTINUE", "ERROR":
		tag := strings.ToLower(r.Type)
		x.start(tag)
		x.items(r)
		for _, v := range r.Values {
			x.element("value", v)
		}
		x.status(r.Status, r.Message, r.Start, r.Elapsed)
		x.end(tag)
	case "VAR":
		attrs := []string{"name", r.Name}
		if r.Scope != "" {
			attrs = append(attrs, "scope", r.Scope)
		}
		if r.Separator != "" {
			attrs = append(attrs, "separator", r.Separator)
		}
		x.start("variable", attrs...)
		x.items(r)
		for _, v := range r.Values {
			x.element("var", v)
		}
		x.status(r.Status, r.Message, r.Start, r.Elapsed)
		x.end("variable")
	case "GROUP":
		x.start("group", "name", r.Name)
		x.items(r)
		x.status(r.Status, r.Message, r.Start, r.Elapsed)
		x.end("group")
	default:
		x.items(r)
	}
}

type tagStat struct {
	name string
	running.Stats
}

func (x *xmlWriter) statistics(s *running.SuiteResult) {
	x.start("statistics")
	x.start("total")
	st := s.Stats()
	label := "All Tests"
	if s.RPA {
		label = "All Tasks"
	}
	x.element("stat", label, "pass", fmt.Sprint(st.Pass), "fail", fmt.Sprint(st.Fail), "skip", fmt.Sprint(st.Skip))
	x.end("total")
	x.start("tag")
	for _, t := range TagStats(s) {
		x.element("stat", t.name, "pass", fmt.Sprint(t.Pass), "fail", fmt.Sprint(t.Fail), "skip", fmt.Sprint(t.Skip))
	}
	x.end("tag")
	x.start("suite")
	var walk func(*running.SuiteResult)
	walk = func(c *running.SuiteResult) {
		cs := c.Stats()
		x.element("stat", c.LongName(), "pass", fmt.Sprint(cs.Pass), "fail", fmt.Sprint(cs.Fail), "skip", fmt.Sprint(cs.Skip), "id", c.ID, "name", c.Name)
		for _, child := range c.Suites {
			walk(child)
		}
	}
	walk(s)
	x.end("suite")
	x.end("statistics")
}

// TagStats aggregates statistics per tag, sorted by tag name.
func TagStats(s *running.SuiteResult) []tagStat {
	byKey := map[string]*tagStat{}
	var order []string
	for _, t := range s.AllTests() {
		for _, tag := range t.Tags {
			key := strings.ToLower(strings.ReplaceAll(strings.ReplaceAll(tag, " ", ""), "_", ""))
			st, ok := byKey[key]
			if !ok {
				st = &tagStat{name: tag}
				byKey[key] = st
				order = append(order, key)
			}
			st.Add(t.Status)
		}
	}
	sortStrings(order)
	out := make([]tagStat, len(order))
	for i, k := range order {
		out[i] = *byKey[k]
	}
	return out
}

func sortStrings(s []string) {
	for i := 1; i < len(s); i++ {
		for j := i; j > 0 && s[j] < s[j-1]; j-- {
			s[j], s[j-1] = s[j-1], s[j]
		}
	}
}

// writeAttrs writes attributes like Robot Framework's XmlWriter with
// write_empty=False: attributes with empty values are omitted.
func writeAttrs(b *strings.Builder, attrs []string) {
	for i := 0; i+1 < len(attrs); i += 2 {
		if attrs[i+1] == "" {
			continue
		}
		b.WriteString(" " + attrs[i] + "=\"" + escapeAttr(attrs[i+1]) + "\"")
	}
}
