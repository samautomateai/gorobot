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
	// Mode is verbose (default), dotted, quiet or none.
	Mode  string
	depth int
	dots  int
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
	if c.Mode != "" && c.Mode != "verbose" {
		c.depth++
		return
	}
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
	if c.Mode != "" && c.Mode != "verbose" {
		if c.depth == 0 && c.Mode == "dotted" {
			st := r.Stats()
			fmt.Fprintf(c.Out, "\nRun suite '%s' with %d test%s in %s.\n\n%s\n%s\n\n",
				r.Name, st.Total(), plural(st.Total()), fmtElapsed(r.Elapsed), r.Status, statsMessage(st, "test"))
		}
		return
	}
	fmt.Fprintln(c.Out, c.line(r.LongName(), r.Doc, r.Status))
	st := r.Stats()
	what := "test"
	if r.RPA {
		what = "task"
	}
	fmt.Fprintln(c.Out, statsMessage(st, what))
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
	if c.Mode == "dotted" {
		mark := map[string]string{running.PASS: ".", running.FAIL: "F", running.SKIP: "s"}[r.Status]
		fmt.Fprint(c.Out, mark)
		c.dots++
		if c.dots%c.Width == 0 {
			fmt.Fprintln(c.Out)
		}
		return
	}
	if c.Mode != "" && c.Mode != "verbose" {
		return
	}
	fmt.Fprintln(c.Out, c.line(r.Name, r.Doc, r.Status))
	if r.Message != "" {
		fmt.Fprintln(c.Out, r.Message)
	}
	c.sep("-")
}

// Message prints warnings and errors to stderr.
func (c *Console) Message(m running.Message) {
	if c.Mode == "none" {
		return
	}
	fmt.Fprintf(c.Err, "[ %s ] %s\n", m.Level, m.Text)
}

// statsMessage mirrors TotalStatistics.message: skipped is shown only when
// some tests were skipped.
func statsMessage(st running.Stats, what string) string {
	msg := fmt.Sprintf("%d %s%s, %d passed, %d failed", st.Total(), what, plural(st.Total()), st.Pass, st.Fail)
	if st.Skip > 0 {
		msg += fmt.Sprintf(", %d skipped", st.Skip)
	}
	return msg
}
