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
	if e.Structure && e.Kind == KindFail {
		return false
	}
	if e.Kind != KindFail || e.Exit || e.Syntax && !mode {
		if e.Kind == KindFail && e.Syntax && mode {
			return true
		}
		return false
	}
	return mode || e.Continuable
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
	cont, structure, exit := true, false, false
	for i, e := range errs {
		messages[i] = e.Message
		if html != "" {
			messages[i] = htmlFormat(e.Message)
		}
		cont = cont && e.Continuable
		structure = structure || e.Structure
		exit = exit || e.Exit
	}
	var b strings.Builder
	b.WriteString(html + "Several failures occurred:")
	for i, m := range messages {
		fmt.Fprintf(&b, "\n\n%d) %s", i+1, m)
	}
	return &ExecError{Message: b.String(), Errors: errs, Continuable: cont, Structure: structure, Exit: exit}
}

// dataErrorf creates an error carrying a Robot Framework style message
// (capitalised and punctuated, as users see it).
func dataErrorf(format string, args ...any) error {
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
