package running

import "time"

// Statuses.
const (
	PASS   = "PASS"
	FAIL   = "FAIL"
	SKIP   = "SKIP"
	NOTRUN = "NOT RUN"
)

// Message is a log message.
type Message struct {
	Time  time.Time
	Level string
	Text  string
	HTML  bool
}

// Item is either a nested result or a message, preserving log order.
type Item struct {
	Result  *Result
	Message *Message
}

// Result is the outcome of a keyword or control structure.
type Result struct {
	// passMessage is the message of Pass Execution used in this step.
	passMessage string
	Type        string // KEYWORD SETUP TEARDOWN FOR ITERATION IF BRANCH TRY WHILE RETURN BREAK CONTINUE VAR GROUP ERROR
	BranchType  string // IF, ELSE IF, ELSE, TRY, EXCEPT, FINALLY
	Name        string
	Owner       string
	SourceName  string
	Args        []string
	Assign      []string
	Tags        []string
	Doc         string
	Timeout     string
	Items       []Item
	Status      string
	Message     string
	Start       time.Time
	Elapsed     time.Duration
	// Control structure details.
	Flavor      string
	Values      []string
	Condition   string
	Patterns    []string
	PatternType string
	AssignVar   string
	Limit       string
	OnLimit     string
	OnLimitMsg  string
	Scope       string
	Separator   string
	IterVars    [][2]string
	Start2      string
	Mode, Fill  string
	// startNotified records that listeners received the start event.
	startNotified bool
}

// Add appends a nested result.
func (r *Result) Add(c *Result) { r.Items = append(r.Items, Item{Result: c}) }

// Children returns nested results only.
func (r *Result) Children() []*Result {
	var out []*Result
	for _, it := range r.Items {
		if it.Result != nil {
			out = append(out, it.Result)
		}
	}
	return out
}

// TestResult is the outcome of a test.
type TestResult struct {
	Metadata [][2]string
	ID       string
	Name     string
	Doc      string
	Tags     []string
	Timeout  string
	Line     int
	Setup    *Result
	Body     []*Result
	Teardown *Result
	Status   string
	Message  string
	Start    time.Time
	Elapsed  time.Duration
	Parent   *SuiteResult
}

// LongName returns the dotted full name.
func (t *TestResult) LongName() string { return t.Parent.LongName() + "." + t.Name }

// SuiteResult is the outcome of a suite.
type SuiteResult struct {
	ID       string
	Name     string
	Source   string
	Doc      string
	Metadata [][2]string
	Setup    *Result
	Teardown *Result
	Suites   []*SuiteResult
	Tests    []*TestResult
	Status   string
	Message  string
	Start    time.Time
	Elapsed  time.Duration
	Parent   *SuiteResult
	RPA      bool
}

// LongName returns the dotted full name.
func (s *SuiteResult) LongName() string {
	if s.Parent == nil {
		return s.Name
	}
	return s.Parent.LongName() + "." + s.Name
}

// Stats counts test statuses.
type Stats struct{ Pass, Fail, Skip int }

// Total returns the total count.
func (s Stats) Total() int { return s.Pass + s.Fail + s.Skip }

// Add records a status.
func (s *Stats) Add(status string) {
	switch status {
	case PASS:
		s.Pass++
	case FAIL:
		s.Fail++
	case SKIP:
		s.Skip++
	}
}

// Stats returns aggregated test statistics.
func (s *SuiteResult) Stats() Stats {
	var st Stats
	for _, t := range s.Tests {
		st.Add(t.Status)
	}
	for _, c := range s.Suites {
		cs := c.Stats()
		st.Pass += cs.Pass
		st.Fail += cs.Fail
		st.Skip += cs.Skip
	}
	return st
}

// AllTests returns every test in execution order.
func (s *SuiteResult) AllTests() []*TestResult {
	var out []*TestResult
	out = append(out, s.Tests...)
	for _, c := range s.Suites {
		out = append(out, c.AllTests()...)
	}
	return out
}

// Errors are WARN/ERROR level execution messages.
type Errors []Message

// setMetadata sets test metadata; names are matched like NormalizedDict keys.
func (t *TestResult) setMetadata(name, value string) {
	for i, m := range t.Metadata {
		if normName(m[0]) == normName(name) {
			t.Metadata[i][1] = value
			return
		}
	}
	t.Metadata = append(t.Metadata, [2]string{name, value})
}

// FailedAfterTeardowns is statistics.failed of the result model after
// SuiteTeardownFailureHandler: output.xml keeps statuses as tests ended, but
// tests in suites whose teardown failed count as failed unless skipped.
func (s *SuiteResult) FailedAfterTeardowns() int {
	return s.failedAfterTeardowns(nil)
}

// failedAfterTeardowns applies suite teardown failures and skips from the
// innermost suite outwards (the handler visits suites in end order): a
// failed teardown fails tests that are not skipped, a skipped one skips all.
func (s *SuiteResult) failedAfterTeardowns(outer []string) int {
	modes := outer
	if s.Teardown != nil && (s.Teardown.Status == FAIL || s.Teardown.Status == SKIP) {
		modes = append([]string{s.Teardown.Status}, outer...)
	}
	n := 0
	for _, t := range s.Tests {
		status := t.Status
		for _, m := range modes {
			if m == SKIP {
				status = SKIP
			} else if status != SKIP {
				status = FAIL
			}
		}
		if status == FAIL {
			n++
		}
	}
	for _, c := range s.Suites {
		n += c.failedAfterTeardowns(modes)
	}
	return n
}
