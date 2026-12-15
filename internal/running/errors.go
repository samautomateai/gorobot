package running

import (
	"fmt"
	"strings"
)

// Error kinds raised during execution.
const (
	KindFail = iota
	KindSkip
	KindPassExecution
	KindFatal
	KindBreak
	KindContinue
	KindReturn
	KindTimeout
)

// ExecError carries a failure or a control-flow signal.
type ExecError struct {
	Message     string
	Kind        int
	Continuable bool
	Syntax      bool
	Returns     []any
	// ListReturn is set when a list variable was returned.
	ListReturn bool
	Errors     []*ExecError
	HTML       bool
	// Exit marks an error raised with ROBOT_EXIT_ON_FAILURE semantics.
	Exit bool
	// ResolveReturns marks Return From Keyword values whose variables are
	// replaced by the user keyword (UserKeywordRunner._handle_return_value).
	ResolveReturns bool
	// Structure marks invalid data such as a missing END (RF syntax=True):
	// execution never continues after it, not even in teardowns.
	Structure bool
	// Returned marks continuable failures of a body that also executed
	// RETURN; Returns and ListReturn then hold the returned values.
	Returned bool
	// ReturnValue is ExecutionFailed.return_value: the value a failing
	// user keyword returned, assigned when execution continues.
	ReturnValue any
	// KeywordTimeout marks a user keyword's own timeout seen outside the
	// keyword: it cannot be caught and stops execution, except in templated
	// tests and teardowns (where it becomes a normal failure).
	KeywordTimeout bool
}

func (e *ExecError) Error() string { return e.Message }

func failf(format string, args ...any) *ExecError {
	return &ExecError{Message: fmt.Sprintf(format, args...)}
}

func asExec(err error) *ExecError {
	if err == nil {
		return nil
	}
	if e, ok := err.(*ExecError); ok {
		return e
	}
	return &ExecError{Message: err.Error()}
}

// isFlow reports whether the error is a loop/return signal rather than a failure.
func (e *ExecError) isFlow() bool {
	return e.Kind == KindBreak || e.Kind == KindContinue || e.Kind == KindReturn
}

// canContinue reports whether execution may proceed past this error.
func (e *ExecError) canContinue(mode bool) bool {
	if e.Kind != KindFail || e.Exit || e.Syntax || e.Structure || e.KeywordTimeout {
		return false
	}
	return mode || e.Continuable
}

// canContinueTemplated is ExecutionFailed.can_continue(templated=...):
// in templated bodies the continue-on-failure mode alone decides for
// keyword timeouts.
func (e *ExecError) canContinueTemplated(mode, templated bool) bool {
	if templated && (e.Kind == KindFail || e.Kind == KindSkip) && !e.Exit && !e.Syntax && !e.Structure {
		return mode
	}
	return e.canContinue(mode)
}

func combine(errs []*ExecError) *ExecError {
	// ExecutionFailed.get_errors: combined failures contribute their parts.
	errs = flatErrors(errs)
	if len(errs) == 1 {
		return errs[0]
	}
	// ExecutionFailures._format_message: HTML messages make the whole
	// message HTML and other messages are escaped.
	messages := make([]string, len(errs))
	html := ""
	for _, e := range errs {
		if strings.HasPrefix(e.Message, "*HTML*") {
			html = "*HTML* "
		}
	}
	cont, structure, exit, kwTimeout := true, false, false, false
	skipIdx := -1
	for i, e := range errs {
		messages[i] = e.Message
		if html != "" {
			messages[i] = htmlFormat(e.Message)
		}
		cont = cont && e.Continuable
		structure = structure || e.Structure
		exit = exit || e.Exit
		kwTimeout = kwTimeout || e.KeywordTimeout
		if e.Kind == KindSkip && skipIdx < 0 {
			skipIdx = i
		}
	}
	kind := KindFail
	prefix := "Several failures occurred:"
	if skipIdx >= 0 {
		// ExecutionFailures with a skip: the skip message comes first.
		kind = KindSkip
		skipMsg := messages[skipIdx]
		messages = append(append([]string{}, messages[:skipIdx]...), messages[skipIdx+1:]...)
		if len(messages) == 1 {
			msg := fmt.Sprintf("%s%s\n\nAlso failure occurred:\n%s", html, skipMsg, messages[0])
			return &ExecError{Message: cutLongMessage(msg), Kind: kind, Errors: errs, Continuable: cont, Structure: structure, Exit: exit, KeywordTimeout: kwTimeout}
		}
		prefix = skipMsg + "\n\nAlso failures occurred:"
	}
	var b strings.Builder
	b.WriteString(html + prefix)
	for i, m := range messages {
		fmt.Fprintf(&b, "\n\n%d) %s", i+1, m)
	}
	return &ExecError{Message: cutLongMessage(b.String()), Kind: kind, Errors: errs, Continuable: cont, Structure: structure, Exit: exit, KeywordTimeout: kwTimeout}
}

// dataErrorf creates an error carrying a Robot Framework style message
// (capitalised and punctuated, as users see it).
// dataErrorf is a DataError raised during execution: a normal failure that
// can be caught (TRY, Run Keyword And Ignore Error) and continued after.
func dataErrorf(format string, args ...any) error {
	return &ExecError{Message: fmt.Sprintf(format, args...)}
}

// syntaxErrorf is DataError(syntax=True): invalid data that is never
// continued after or caught.
func syntaxErrorf(format string, args ...any) error {
	return &ExecError{Message: fmt.Sprintf(format, args...), Syntax: true}
}

func htmlFormat(msg string) string {
	if strings.HasPrefix(msg, "*HTML*") {
		return strings.TrimLeft(msg[6:], " \t\n\r\f\v")
	}
	return htmlEscape(msg)
}

// htmlEscape is robot.utils.html_escape.
func htmlEscape(s string) string {
	return strings.NewReplacer("&", "&amp;", "<", "&lt;", ">", "&gt;").Replace(s)
}

// MaxErrorLines is robot.utils.text.MAX_ERROR_LINES (--maxerrorlines);
// zero or negative disables cutting.
var MaxErrorLines = 40

const (
	maxErrorLineLength  = 78
	errorCutExplanation = "    [ Message content over the limit has been removed. ]"
)

// cutLongMessage is robot.utils.cut_long_message, applied to failure
// messages like ExecutionFailed does.
func cutLongMessage(msg string) string {
	msg = strings.ReplaceAll(msg, "\r\n", "\n")
	if MaxErrorLines <= 0 {
		return msg
	}
	lines := splitLinesPy(msg)
	lengths := make([]int, len(lines))
	total := 0
	for i, l := range lines {
		lengths[i] = virtualLineLength(l)
		total += lengths[i]
	}
	if total <= MaxErrorLines {
		return msg
	}
	start := pruneExcessLines(lines, lengths, false)
	rl := make([]string, len(lines))
	rlen := make([]int, len(lines))
	for i := range lines {
		rl[i], rlen[i] = lines[len(lines)-1-i], lengths[len(lines)-1-i]
	}
	end := pruneExcessLines(rl, rlen, true)
	for i, j := 0, len(end)-1; i < j; i, j = i+1, j-1 {
		end[i], end[j] = end[j], end[i]
	}
	return strings.Join(append(append(start, errorCutExplanation), end...), "\n")
}

func pruneExcessLines(lines []string, lengths []int, fromEnd bool) []string {
	var out []string
	total := 0
	limit := MaxErrorLines / 2
	for i := 0; i < len(lines) && i < limit; i++ {
		if total+lengths[i] >= limit {
			out = append(out, cutLongLine(lines[i], total, fromEnd))
			break
		}
		total += lengths[i]
		out = append(out, lines[i])
	}
	return out
}

func cutLongLine(line string, used int, fromEnd bool) string {
	available := (MaxErrorLines/2-used)*maxErrorLineLength - 3
	rs := []rune(line)
	if len(rs) > available {
		if available < 0 {
			available = 0
		}
		if fromEnd {
			return "..." + string(rs[len(rs)-available:])
		}
		return string(rs[:available]) + "..."
	}
	return line
}

func virtualLineLength(line string) int {
	n := len([]rune(line))
	if n == 0 {
		return 1
	}
	return (n + maxErrorLineLength - 1) / maxErrorLineLength
}

// splitLinesPy is str.splitlines().
func splitLinesPy(s string) []string {
	var out []string
	start := 0
	rs := []rune(s)
	for i := 0; i < len(rs); i++ {
		switch rs[i] {
		case '\r':
			out = append(out, string(rs[start:i]))
			if i+1 < len(rs) && rs[i+1] == '\n' {
				i++
			}
			start = i + 1
		case '\n', '\v', '\f', 0x1c, 0x1d, 0x1e, 0x85, 0x2028, 0x2029:
			out = append(out, string(rs[start:i]))
			start = i + 1
		}
	}
	if start < len(rs) {
		out = append(out, string(rs[start:]))
	}
	return out
}
