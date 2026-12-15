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
	var flat []*ExecError
	for _, e := range errs {
		if len(e.Errors) > 0 {
			flat = append(flat, e.Errors...)
		} else {
			flat = append(flat, e)
		}
	}
	errs = flat
	if len(errs) == 1 {
		return errs[0]
	}
	var b strings.Builder
	b.WriteString("Several failures occurred:")
	cont := true
	for i, e := range errs {
		fmt.Fprintf(&b, "\n\n%d) %s", i+1, e.Message)
		cont = cont && e.Continuable
	}
	return &ExecError{Message: b.String(), Errors: errs, Continuable: cont}
}

// dataErrorf creates an error carrying a Robot Framework style message
// (capitalised and punctuated, as users see it).
func dataErrorf(format string, args ...any) error {
	return &ExecError{Message: fmt.Sprintf(format, args...), Syntax: true}
}
