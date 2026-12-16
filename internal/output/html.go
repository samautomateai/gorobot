package output

import (
	"fmt"
	"html"
	"io"
	"strings"
	"time"

	"github.com/samautomateai/gorobot/internal/running"
)

const htmlStyle = `
:root{--pass:#2e7d32;--fail:#c62828;--skip:#b26a00;--notrun:#6b7280;--bg:#fafafa;--fg:#1f2328;--muted:#57606a;--line:#d0d7de}
*{box-sizing:border-box}body{font:14px/1.45 system-ui,-apple-system,Segoe UI,Roboto,sans-serif;color:var(--fg);background:var(--bg);margin:0}
header{padding:16px 24px;color:#fff}header h1{margin:0;font-size:22px}header p{margin:4px 0 0;opacity:.9}
.PASS-bg{background:var(--pass)}.FAIL-bg{background:var(--fail)}.SKIP-bg{background:var(--skip)}
main{padding:16px 24px;max-width:1400px}h2{font-size:17px;margin:24px 0 8px}
table{border-collapse:collapse;width:100%;background:#fff;border:1px solid var(--line)}
th,td{padding:6px 8px;border-bottom:1px solid var(--line);text-align:left;vertical-align:top}th{background:#f3f4f6;font-weight:600}
td.num{text-align:right;font-variant-numeric:tabular-nums}
.st{font-weight:700}.PASS{color:var(--pass)}.FAIL{color:var(--fail)}.SKIP{color:var(--skip)}.NOT_RUN{color:var(--notrun)}
.bar{display:flex;height:10px;min-width:120px;border-radius:3px;overflow:hidden;background:#eee}.bar span{display:block}
.bar .p{background:var(--pass)}.bar .f{background:var(--fail)}.bar .s{background:var(--skip)}
.msg{white-space:pre-wrap;font-family:ui-monospace,SFMono-Regular,Menlo,monospace;font-size:12.5px}
details{margin:2px 0 2px 14px;border-left:2px solid var(--line);padding-left:8px}details>summary{cursor:pointer;list-style:none;padding:2px 0}
details>summary::before{content:"\25B8  ";color:var(--muted)}details[open]>summary::before{content:"\25BE  "}
.kind{display:inline-block;min-width:74px;font-size:11px;font-weight:700;color:var(--muted);text-transform:uppercase}
.args{color:var(--muted)}.time{color:var(--muted);font-size:12px;margin-left:8px}
.logmsg{margin:2px 0 2px 14px;display:flex;gap:8px}.lvl{font-size:11px;font-weight:700;min-width:46px}
.WARN{color:var(--skip)}.ERROR{color:var(--fail)}.DEBUG,.TRACE{color:var(--muted)}
.meta td:first-child{width:180px;font-weight:600}a{color:#0969da;text-decoration:none}a:hover{text-decoration:underline}
footer{color:var(--muted);font-size:12px;padding:16px 24px}
`

func esc(s string) string { return html.EscapeString(s) }

func statusClass(s string) string { return strings.ReplaceAll(s, " ", "_") }

func fmtElapsed(d time.Duration) string {
	ms := d.Milliseconds()
	return fmt.Sprintf("%02d:%02d:%02d.%03d", ms/3600000, ms/60000%60, ms/1000%60, ms%1000)
}

func statRow(w io.Writer, name, link string, st running.Stats, elapsed string) {
	total := st.Total()
	pct := func(n int) float64 {
		if total == 0 {
			return 0
		}
		return 100 * float64(n) / float64(total)
	}
	label := esc(name)
	if link != "" {
		label = `<a href="` + link + `">` + label + `</a>`
	}
	fmt.Fprintf(w, `<tr><td>%s</td><td class="num">%d</td><td class="num PASS">%d</td><td class="num FAIL">%d</td><td class="num SKIP">%d</td><td class="num">%s</td><td><div class="bar"><span class="p" style="width:%.1f%%"></span><span class="f" style="width:%.1f%%"></span><span class="s" style="width:%.1f%%"></span></div></td></tr>`+"\n",
		label, total, st.Pass, st.Fail, st.Skip, elapsed, pct(st.Pass), pct(st.Fail), pct(st.Skip))
}

func writeStatistics(w io.Writer, s *running.SuiteResult, linkPrefix string) {
	fmt.Fprint(w, `<h2>Test Statistics</h2><table><tr><th>Total Statistics</th><th>Total</th><th>Pass</th><th>Fail</th><th>Skip</th><th>Elapsed</th><th>Pass / Fail / Skip</th></tr>`)
	label := "All Tests"
	if s.RPA {
		label = "All Tasks"
	}
	statRow(w, label, "", s.Stats(), fmtElapsed(s.Elapsed))
	fmt.Fprint(w, `</table><br><table><tr><th>Statistics by Tag</th><th>Total</th><th>Pass</th><th>Fail</th><th>Skip</th><th>Elapsed</th><th>Pass / Fail / Skip</th></tr>`)
	tags := TagStats(s)
	if len(tags) == 0 {
		fmt.Fprint(w, `<tr><td colspan="7">No Tags</td></tr>`)
	}
	for _, t := range tags {
		statRow(w, t.name, "", t.Stats, "")
	}
	fmt.Fprint(w, `</table><br><table><tr><th>Statistics by Suite</th><th>Total</th><th>Pass</th><th>Fail</th><th>Skip</th><th>Elapsed</th><th>Pass / Fail / Skip</th></tr>`)
	var walk func(*running.SuiteResult)
	walk = func(c *running.SuiteResult) {
		statRow(w, c.LongName(), linkPrefix+"#"+c.ID, c.Stats(), fmtElapsed(c.Elapsed))
		for _, child := range c.Suites {
			walk(child)
		}
	}
	walk(s)
	fmt.Fprint(w, `</table>`)
}

func header(w io.Writer, s *running.SuiteResult, kind string, generated time.Time) {
	title := s.Name + " " + kind
	fmt.Fprintf(w, "<!DOCTYPE html>\n<html lang=\"en\"><head><meta charset=\"utf-8\"><meta name=\"viewport\" content=\"width=device-width,initial-scale=1\"><meta name=\"generator\" content=\"%s\"><title>%s</title><style>%s</style></head><body>\n",
		esc(Generator), esc(title), htmlStyle)
	st := s.Stats()
	fmt.Fprintf(w, `<header class="%s-bg"><h1>%s</h1><p>%d tests: %d passed, %d failed, %d skipped &middot; generated %s</p></header><main>`,
		statusClass(s.Status), esc(title), st.Total(), st.Pass, st.Fail, st.Skip, esc(generated.Format("2006-01-02 15:04:05")))
	fmt.Fprint(w, `<h2>Summary Information</h2><table class="meta">`)
	row := func(k, v string) { fmt.Fprintf(w, "<tr><td>%s</td><td>%s</td></tr>", esc(k), v) }
	row("Status", fmt.Sprintf(`<span class="st %s">%s</span>`, statusClass(s.Status), esc(s.Status)))
	if s.Doc != "" {
		row("Documentation", `<span class="msg">`+esc(s.Doc)+`</span>`)
	}
	for _, m := range s.Metadata {
		row(m[0], esc(m[1]))
	}
	if s.Source != "" {
		row("Source", esc(s.Source))
	}
	row("Start Time", esc(s.Start.Format("2006-01-02 15:04:05.000")))
	row("End Time", esc(s.Start.Add(s.Elapsed).Format("2006-01-02 15:04:05.000")))
	row("Elapsed Time", fmtElapsed(s.Elapsed))
	if s.Message != "" {
		row("Message", `<span class="msg">`+esc(s.Message)+`</span>`)
	}
	fmt.Fprint(w, `</table>`)
}

func footer(w io.Writer) {
	fmt.Fprintf(w, "</main><footer>Generated by %s</footer></body></html>\n", esc(Generator))
}

// WriteReport writes a self-contained report.html.
func WriteReport(w io.Writer, s *running.SuiteResult, logLink string, generated time.Time) error {
	ew := &errWriter{w: w}
	header(ew, s, "Report", generated)
	writeStatistics(ew, s, logLink)
	fmt.Fprint(ew, `<h2>Test Details</h2><table><tr><th>Name</th><th>Documentation</th><th>Tags</th><th>Status</th><th>Message</th><th>Elapsed</th></tr>`)
	for _, t := range s.AllTests() {
		name := esc(t.LongName())
		if logLink != "" {
			name = `<a href="` + esc(logLink) + "#" + esc(t.ID) + `">` + name + `</a>`
		}
		fmt.Fprintf(ew, `<tr><td>%s</td><td class="msg">%s</td><td>%s</td><td class="st %s">%s</td><td class="msg">%s</td><td class="num">%s</td></tr>`+"\n",
			name, esc(t.Doc), esc(strings.Join(t.Tags, ", ")), statusClass(t.Status), esc(t.Status), esc(t.Message), fmtElapsed(t.Elapsed))
	}
	fmt.Fprint(ew, `</table>`)
	footer(ew)
	return ew.err
}

// WriteLog writes a self-contained log.html with an expandable execution tree.
func WriteLog(w io.Writer, s *running.SuiteResult, errors running.Errors, generated time.Time) error {
	ew := &errWriter{w: w}
	header(ew, s, "Log", generated)
	writeStatistics(ew, s, "")
	if len(errors) > 0 {
		fmt.Fprint(ew, `<h2>Test Execution Errors</h2><table>`)
		for _, m := range errors {
			fmt.Fprintf(ew, `<tr><td class="time">%s</td><td class="lvl %s">%s</td><td class="msg">%s</td></tr>`, esc(m.Time.Format("15:04:05.000")), m.Level, m.Level, esc(m.Text))
		}
		fmt.Fprint(ew, `</table>`)
	}
	fmt.Fprint(ew, `<h2>Test Execution Log</h2>`)
	logSuite(ew, s)
	footer(ew)
	return ew.err
}

func open(status string) string {
	if status == running.FAIL {
		return " open"
	}
	return ""
}

func summary(w io.Writer, kind, name, extra, status string, elapsed time.Duration) {
	fmt.Fprintf(w, `<summary><span class="kind">%s</span> <span class="st %s">%s</span> <b>%s</b> <span class="args">%s</span><span class="time">%s</span></summary>`,
		esc(kind), statusClass(status), esc(status), esc(name), esc(extra), fmtElapsed(elapsed))
}

func logSuite(w io.Writer, s *running.SuiteResult) {
	fmt.Fprintf(w, `<details id="%s" open>`, esc(s.ID))
	summary(w, "Suite", s.LongName(), "", s.Status, s.Elapsed)
	if s.Message != "" {
		fmt.Fprintf(w, `<div class="logmsg msg %s">%s</div>`, statusClass(s.Status), esc(s.Message))
	}
	if s.Setup != nil {
		logResult(w, s.Setup)
	}
	for _, c := range s.Suites {
		logSuite(w, c)
	}
	for _, t := range s.Tests {
		fmt.Fprintf(w, `<details id="%s"%s>`, esc(t.ID), open(t.Status))
		extra := ""
		if len(t.Tags) > 0 {
			extra = "[" + strings.Join(t.Tags, ", ") + "]"
		}
		summary(w, "Test", t.Name, extra, t.Status, t.Elapsed)
		if t.Doc != "" {
			fmt.Fprintf(w, `<div class="logmsg msg">%s</div>`, esc(t.Doc))
		}
		if t.Message != "" {
			fmt.Fprintf(w, `<div class="logmsg msg %s">%s</div>`, statusClass(t.Status), esc(t.Message))
		}
		if t.Setup != nil {
			logResult(w, t.Setup)
		}
		for _, b := range t.Body {
			logResult(w, b)
		}
		if t.Teardown != nil {
			logResult(w, t.Teardown)
		}
		fmt.Fprint(w, `</details>`)
	}
	if s.Teardown != nil {
		logResult(w, s.Teardown)
	}
	fmt.Fprint(w, `</details>`)
}

func resultLabel(r *running.Result) (string, string, string) {
	switch r.Type {
	case "KEYWORD", "SETUP", "TEARDOWN":
		name := r.Name
		if r.Owner != "" {
			name = r.Owner + "." + r.Name
		}
		extra := strings.Join(r.Args, ", ")
		if len(r.Assign) > 0 {
			name = strings.Join(r.Assign, ", ") + " = " + name
		}
		return strings.ToLower(r.Type), name, extra
	case "FOR":
		return "for", strings.Join(r.Assign, ", ") + " " + r.Flavor + " " + strings.Join(r.Values, ", "), ""
	case "ITERATION":
		var parts []string
		for _, v := range r.IterVars {
			parts = append(parts, v[0]+" = "+v[1])
		}
		return "iteration", strings.Join(parts, ", "), ""
	case "BRANCH":
		name := r.Condition
		if len(r.Patterns) > 0 {
			name = strings.Join(r.Patterns, ", ")
		}
		return strings.ToLower(r.BranchType), name, ""
	case "WHILE":
		return "while", r.Condition, ""
	case "VAR":
		return "var", r.Name, strings.Join(r.Values, ", ")
	case "RETURN", "ERROR":
		return strings.ToLower(r.Type), strings.Join(r.Values, ", "), ""
	}
	return strings.ToLower(r.Type), r.Name, ""
}

func logResult(w io.Writer, r *running.Result) {
	kind, name, extra := resultLabel(r)
	fmt.Fprintf(w, `<details%s>`, open(r.Status))
	summary(w, kind, name, extra, r.Status, r.Elapsed)
	if r.Doc != "" {
		fmt.Fprintf(w, `<div class="logmsg msg args">%s</div>`, esc(r.Doc))
	}
	for _, it := range r.Items {
		if it.Message != nil {
			m := it.Message
			text := esc(m.Text)
			if m.HTML {
				text = m.Text
			}
			fmt.Fprintf(w, `<div class="logmsg"><span class="time">%s</span><span class="lvl %s">%s</span><span class="msg">%s</span></div>`, esc(m.Time.Format("15:04:05.000")), m.Level, m.Level, text)
			continue
		}
		logResult(w, it.Result)
	}
	if r.Message != "" && r.Status != running.PASS {
		fmt.Fprintf(w, `<div class="logmsg msg %s">%s</div>`, statusClass(r.Status), esc(r.Message))
	}
	fmt.Fprint(w, `</details>`)
}

type errWriter struct {
	w   io.Writer
	err error
}

func (e *errWriter) Write(p []byte) (int, error) {
	if e.err != nil {
		return 0, e.err
	}
	n, err := e.w.Write(p)
	e.err = err
	return n, err
}
