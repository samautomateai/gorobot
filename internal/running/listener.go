package running

import (
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/samautomateai/gorobot/internal/pybridge"
	"github.com/samautomateai/gorobot/internal/pyexpr"
)

// KeywordListener optionally receives keyword level events.
type KeywordListener interface {
	StartKeyword(r *Result)
	EndKeyword(r *Result)
}

// FileListener optionally receives output file notifications.
type FileListener interface {
	OutputFile(kind, path string)
	Close()
}

type pyListener struct {
	r *Runner
	l *pybridge.Listener
	// library is the handle of the library this is a library listener of.
	library string
}

func v2time(t time.Time) string {
	if t.IsZero() {
		return ""
	}
	return t.Format("20060102 15:04:05.000")
}

func strList(items []string) *pyexpr.List {
	out := make([]any, len(items))
	for i, s := range items {
		out[i] = s
	}
	return pyexpr.NewList(out...)
}

func dict(kv ...any) *pyexpr.Dict {
	d := pyexpr.NewDict()
	for i := 0; i+1 < len(kv); i += 2 {
		d.Set(kv[i], kv[i+1])
	}
	return d
}

func (p *pyListener) send(event string, payload any) {
	logs, err := p.r.python.Event(p.l, event, payload, p.r.pythonCallback)
	for _, l := range logs {
		p.r.Log(l.Level, l.Message, l.HTML)
	}
	if err != nil {
		p.r.reportError("Calling method '" + event + "' of listener failed: " + err.Error())
	}
}

func (p *pyListener) StartSuite(s *Suite, res *SuiteResult) {
	md := pyexpr.NewDict()
	for _, m := range res.Metadata {
		md.Set(m[0], m[1])
	}
	var suites, tests []string
	for _, c := range s.Suites {
		suites = append(suites, c.Name)
	}
	for _, t := range s.Tests {
		tests = append(tests, t.Name)
	}
	p.send("start_suite", dict("name", res.Name, "id", res.ID, "longname", res.LongName(), "full_name", res.LongName(), "doc", res.Doc,
		"metadata", md, "source", res.Source, "suites", strList(suites), "tests", strList(tests), "totaltests", int64(s.TestCount()),
		"starttime", v2time(res.Start)))
}

func (p *pyListener) EndSuite(s *Suite, res *SuiteResult) {
	st := res.Stats()
	p.send("end_suite", dict("name", res.Name, "id", res.ID, "longname", res.LongName(), "full_name", res.LongName(), "doc", res.Doc,
		"source", res.Source, "starttime", v2time(res.Start), "endtime", v2time(res.Start.Add(res.Elapsed)),
		"elapsedtime", res.Elapsed.Milliseconds(), "status", res.Status, "message", res.Message,
		"statistics", "", "totaltests", int64(st.Total())))
}

func (p *pyListener) StartTest(t *Test, res *TestResult) {
	p.send("start_test", dict("name", res.Name, "id", res.ID, "longname", res.LongName(), "full_name", res.LongName(), "originalname", t.Name,
		"doc", res.Doc, "tags", strList(res.Tags), "template", t.Template, "source", res.Parent.Source, "lineno", int64(t.Line),
		"starttime", v2time(res.Start)))
}

func (p *pyListener) EndTest(t *Test, res *TestResult) {
	p.send("end_test", dict("name", res.Name, "id", res.ID, "longname", res.LongName(), "full_name", res.LongName(), "originalname", t.Name,
		"doc", res.Doc, "tags", strList(res.Tags), "template", t.Template, "source", res.Parent.Source, "lineno", int64(t.Line),
		"starttime", v2time(res.Start), "endtime", v2time(res.Start.Add(res.Elapsed)), "elapsedtime", res.Elapsed.Milliseconds(),
		"status", res.Status, "message", res.Message))
}

func (p *pyListener) keywordPayload(r *Result) *pyexpr.Dict {
	name := r.Name
	if r.Owner != "" {
		name = r.Owner + "." + r.Name
	}
	return dict("name", name, "kwname", r.Name, "libname", r.Owner, "owner", r.Owner, "type", r.Type, "doc", r.Doc,
		"args", strList(r.Args), "assign", strList(r.Assign), "tags", strList(r.Tags), "status", r.Status,
		"starttime", v2time(r.Start), "endtime", v2time(r.Start.Add(r.Elapsed)), "elapsedtime", r.Elapsed.Milliseconds(),
		"message", r.Message)
}

func (p *pyListener) StartKeyword(r *Result) { p.send("start_keyword", p.keywordPayload(r)) }
func (p *pyListener) EndKeyword(r *Result)   { p.send("end_keyword", p.keywordPayload(r)) }

func (p *pyListener) Message(m Message) {
	p.send("message", dict("message", m.Text, "level", m.Level, "timestamp", v2time(m.Time), "html", boolStr(m.HTML)))
}

func (p *pyListener) LogMessage(m Message) {
	p.send("log_message", dict("message", m.Text, "level", m.Level, "timestamp", v2time(m.Time), "html", boolStr(m.HTML)))
}

func (p *pyListener) OutputFile(kind, path string) { p.send(kind+"_file", path) }
func (p *pyListener) Close()                       { p.send("close", nil) }

func boolStr(b bool) string {
	if b {
		return "yes"
	}
	return "no"
}

// loadListeners imports Python listeners given as NAME[:arg[:arg]] or path.
func (r *Runner) loadListeners() {
	for _, spec := range r.opts.Listeners {
		name, args := splitListenerSpec(spec)
		if err := r.ensurePython(); err != nil {
			r.reportError("Taking listener '" + name + "' into use failed: " + err.Error())
			continue
		}
		var paths []string
		paths = append(paths, r.opts.PythonPath...)
		if wd, err := os.Getwd(); err == nil {
			paths = append(paths, wd)
		}
		if strings.HasSuffix(strings.ToLower(name), ".py") {
			if abs, err := filepath.Abs(name); err == nil {
				name = abs
			}
		}
		vals := make([]any, len(args))
		for i, a := range args {
			vals[i] = a
		}
		l, err := r.python.ImportListener(name, vals, paths)
		if err != nil {
			r.reportError("Taking listener '" + name + "' into use failed: " + err.Error())
			continue
		}
		r.extraListeners = append(r.extraListeners, &pyListener{r: r, l: l})
	}
}

func splitListenerSpec(spec string) (string, []string) {
	sep := ":"
	if strings.Contains(spec, ";") {
		sep = ";"
	}
	// Keep Windows drive letters such as C:\path\listener.py intact.
	if len(spec) > 2 && spec[1] == ':' && (spec[2] == '\\' || spec[2] == '/') && sep == ":" {
		rest := strings.Split(spec[2:], sep)
		return spec[:2] + rest[0], rest[1:]
	}
	parts := strings.Split(spec, sep)
	return parts[0], parts[1:]
}

// OutputWritten notifies listeners about a written output file.
func (r *Runner) OutputWritten(kind, path string) {
	for _, l := range r.extraListeners {
		if fl, ok := l.(FileListener); ok {
			fl.OutputFile(kind, path)
		}
	}
}

// CloseListeners sends close events to listeners.
func (r *Runner) CloseListeners() {
	for _, l := range r.extraListeners {
		if fl, ok := l.(FileListener); ok {
			fl.Close()
		}
	}
	r.extraListeners = nil
}
