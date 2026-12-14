package output

import (
	"fmt"
	"io"
	"strings"
	"unicode/utf8"

	"github.com/samautomateai/gorobot/internal/running"
)

// Console renders Robot Framework's verbose console output.
type Console struct {
	Out    io.Writer
	Err    io.Writer
	Width  int
	Colors bool
	depth  int
}

// NewConsole creates a verbose console reporter.
func NewConsole(out, errw io.Writer, width int) *Console {
	if width <= 0 {
		width = 78
	}
	return &Console{Out: out, Err: errw, Width: width}
}

func (c *Console) sep(ch string) { fmt.Fprintln(c.Out, strings.Repeat(ch, c.Width)) }

func (c *Console) line(name, doc, status string) string {
	info := name
	if doc != "" {
		first, _, _ := strings.Cut(doc, "\n")
		info += " :: " + first
	}
	width := c.Width
	statusPart := ""
	if status != "" {
		statusPart = "| " + status + " |"
		width -= len(statusPart) + 1
	}
	if utf8.RuneCountInString(info) > width {
		r := []rune(info)
		info = string(r[:width-3]) + "..."
	}
	pad := width - utf8.RuneCountInString(info)
	if pad < 0 {
		pad = 0
	}
	if status == "" {
		return info
	}
	return info + strings.Repeat(" ", pad) + " " + c.color(statusPart, status)
}

func (c *Console) color(s, status string) string {
	if !c.Colors {
		return s
	}
	code := map[string]string{running.PASS: "32", running.FAIL: "31", running.SKIP: "33"}[status]
	if code == "" {
		return s
	}
	return strings.Replace(s, status, "\x1b["+code+"m"+status+"\x1b[0m", 1)
}

// StartSuite prints a suite header.
func (c *Console) StartSuite(s *running.Suite, r *running.SuiteResult) {
	if c.depth == 0 {
		c.sep("=")
	}
	fmt.Fprintln(c.Out, c.line(r.LongName(), r.Doc, ""))
	c.sep("=")
	c.depth++
}

// EndSuite prints suite status and statistics.
func (c *Console) EndSuite(s *running.Suite, r *running.SuiteResult) {
	c.depth--
	fmt.Fprintln(c.Out, c.line(r.LongName(), r.Doc, r.Status))
	st := r.Stats()
	what := "test"
	if r.RPA {
		what = "task"
	}
	fmt.Fprintf(c.Out, "%d %s%s, %d passed, %d failed, %d skipped\n", st.Total(), what, plural(st.Total()), st.Pass, st.Fail, st.Skip)
	if r.Message != "" {
		fmt.Fprintln(c.Out, r.Message)
	}
	c.sep("=")
}

func plural(n int) string {
	if n == 1 {
		return ""
	}
	return "s"
}

// StartTest is a no-op; the full line is written when the test ends.
func (c *Console) StartTest(t *running.Test, r *running.TestResult) {}

// EndTest prints the test status line and failure message.
func (c *Console) EndTest(t *running.Test, r *running.TestResult) {
	fmt.Fprintln(c.Out, c.line(r.Name, r.Doc, r.Status))
	if r.Message != "" {
		fmt.Fprintln(c.Out, r.Message)
	}
	c.sep("-")
}

// Message prints warnings and errors to stderr.
func (c *Console) Message(m running.Message) {
	fmt.Fprintf(c.Err, "[ %s ] %s\n", m.Level, m.Text)
}
