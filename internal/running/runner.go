package running

import (
	"context"
	"fmt"
	"io"
	"math/rand"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"time"

	"github.com/samautomateai/gorobot/internal/pybridge"
	"github.com/samautomateai/gorobot/internal/pyexpr"
	"github.com/samautomateai/gorobot/internal/variables"
)

// Options configure execution.
type Options struct {
	Include   []string
	Exclude   []string
	Tests     []string
	Suites    []string
	Variables []string // NAME:value
	LogLevel  string
	// ResultFiles are ${OUTPUT FILE}, ${LOG FILE}, ${REPORT FILE} and
	// ${DEBUG FILE}: absolute paths or NONE.
	ResultFiles   map[string]string
	Skip          []string
	SkipOnFailure []string
	ExitOnFailure bool
	Console       io.Writer
	ConsoleWidth  int
	OutputDir     string
	Listener      Listener
	DryRun        bool
	// GlobalValues are typed global variables (for example from variable files).
	GlobalValues []NamedValue
	PythonPath   []string
	// VariableFiles are loaded into the global scope before execution (path[:args]).
	VariableFiles []string
	SetTags       []string
	Doc           string
	Metadata      [][2]string
	// Randomize is all, suites, tests or none, optionally followed by :seed.
	Randomize string
	// Listeners are Python listener specifications (name or path, optional :args).
	Listeners []string
	// Processes runs child suites concurrently when greater than one.
	Processes int
}

// NamedValue is a variable name and value pair.
type NamedValue struct {
	Name  string
	Value any
}

// Listener receives execution events (used by the console reporter).
type Listener interface {
	StartSuite(s *Suite, r *SuiteResult)
	EndSuite(s *Suite, r *SuiteResult)
	StartTest(t *Test, r *TestResult)
	EndTest(t *Test, r *TestResult)
	Message(m Message)
}

var levels = map[string]int{"TRACE": 0, "DEBUG": 1, "INFO": 2, "WARN": 3, "ERROR": 4, "NONE": 5}

const maxDepth = 100

// Runner executes suites natively.
type Runner struct {
	opts      Options
	scopes    *variables.Scopes
	res       *variables.Resolver
	ns        *Namespace
	builtin   *Library
	stack     []*Result
	errors    Errors
	fatal     bool
	stopped   bool
	threshold int
	// initialThreshold is the log level given on the command line.
	initialThreshold int
	kwStack          []*UserKeyword
	depth            int
	ctx              context.Context
	timeoutMsg       string
	test             *TestResult
	testModel        *Test
	suite            *SuiteResult
	suiteModel       *Suite
	prevTest         [3]string
	teardown         int
	template         string
	testMessage      *string
	pyLibCache       map[string]*Library
	// reservedVariables are unresolved Variables section names that
	// variable files must not override.
	reservedVariables map[string]bool
	inTestTeardown    bool
	python            *pybridge.Provider
	// extraListeners are listeners loaded from --listener (Python).
	extraListeners []Listener
	// libListeners are library listeners, one list per running suite.
	libListeners  [][]*pyListener
	pyHandleNames map[string]string
	// hasLibListeners records whether a library has listeners.
	hasLibListeners map[string]bool
	// lazyValues counts temporary variables holding non-string arguments
	// of run keyword variants.
	lazyValues int
	inListener bool
}

// NewRunner creates a runner.
func NewRunner(opts Options) *Runner {
	if opts.LogLevel == "" {
		opts.LogLevel = "INFO"
	}
	r := &Runner{opts: opts, scopes: variables.NewScopes(), ctx: context.Background()}
	r.res = &variables.Resolver{Scopes: r.scopes}
	r.res.Import = r.pythonImport
	r.res.Fallback = r.pythonEvaluate
	lvl, _, _ := strings.Cut(strings.ToUpper(opts.LogLevel), ":")
	r.threshold = levels[lvl]
	r.initialThreshold = r.threshold
	r.builtin = newBuiltIn()
	// Built-in variables (GlobalVariableValue) come first: command line
	// variables and Variables sections may override them.
	outDir := opts.OutputDir
	if abs, err := filepath.Abs(outDir); err == nil && outDir != "" {
		outDir = abs
	}
	r.scopes.SetBuiltin("OUTPUT DIR", outDir)
	for _, name := range []string{"OUTPUT FILE", "LOG FILE", "REPORT FILE", "DEBUG FILE"} {
		value := "NONE"
		if v, ok := opts.ResultFiles[name]; ok {
			value = v
		}
		r.scopes.SetBuiltin(name, value)
	}
	r.scopes.SetBuiltin("LOG LEVEL", lvl)
	for _, name := range prevTestVariables {
		r.scopes.SetBuiltin(name, "")
	}
	r.scopes.SetBuiltin("OPTIONS", optionsVariable(opts, false))
	for _, nv := range opts.GlobalValues {
		r.scopes.SetCommandLine(nv.Name, nv.Value)
	}
	for _, v := range opts.Variables {
		name, value, err := cliVariable(v)
		if err != nil {
			r.reportError(err.Error())
			continue
		}
		r.scopes.SetCommandLine(name, value)
	}
	return r
}

var cliTypedVariable = regexp.MustCompile(`^([^:]+): ([^:]+):(.*)$`)

// cliVariable parses NAME:value and NAME: type:value (VariableScopes._set_cli_variables).
func cliVariable(spec string) (string, any, error) {
	m := cliTypedVariable.FindStringSubmatch(spec)
	if m == nil {
		name, value, _ := strings.Cut(spec, ":")
		return name, value, nil
	}
	name, typ, value := m[1], m[2], m[3]
	decorated := "${" + name + ": " + typ + "}"
	info, err := TypeFromVariable('$', typ)
	if err != nil {
		return "", nil, dataErrorf("Invalid command line variable '%s': %s", decorated, err.Error())
	}
	if info.Kind == "secret" {
		return name, pyexpr.NewSecret(value), nil
	}
	converted, err := info.Convert(value, &decorated, "Command line variable")
	if err != nil {
		return "", nil, dataErrorf("%s", err.Error())
	}
	return name, converted, nil
}

// Errors returns WARN/ERROR execution messages.
func (r *Runner) Errors() Errors { return r.errors }

// Resolver exposes variable replacement to libraries.
func (r *Runner) Resolver() *variables.Resolver { return r.res }

// Scopes exposes variable scopes to libraries.
func (r *Runner) Scopes() *variables.Scopes { return r.scopes }

func (r *Runner) current() *Result {
	if len(r.stack) == 0 {
		return nil
	}
	return r.stack[len(r.stack)-1]
}

// Log records a message at the given level in the current keyword.
func (r *Runner) Log(level, text string, html bool) {
	level = strings.ToUpper(level)
	if level == "HTML" {
		level, html = "INFO", true
	}
	m := Message{Time: time.Now(), Level: level, Text: text, HTML: html}
	if level == "WARN" || level == "ERROR" {
		r.errors = append(r.errors, m)
		for _, l := range r.listeners() {
			l.Message(m)
		}
	}
	if levels[level] < r.threshold {
		return
	}
	r.notifyLog(m)
	if c := r.current(); c != nil {
		c.Items = append(c.Items, Item{Message: &m})
	}
}

func (r *Runner) reportError(text string) {
	m := Message{Time: time.Now(), Level: "ERROR", Text: text}
	r.errors = append(r.errors, m)
	if r.opts.Listener != nil {
		r.opts.Listener.Message(m)
	}
	if r.inListener {
		return
	}
	r.inListener = true
	for _, l := range r.activeListeners() {
		l.Message(m)
	}
	r.inListener = false
}

func (r *Runner) currentUserKeyword() *UserKeyword {
	if len(r.kwStack) == 0 {
		return nil
	}
	return r.kwStack[len(r.kwStack)-1]
}

// Run executes a suite tree and returns its result.
func (r *Runner) Run(s *Suite) *SuiteResult {
	r.filter(s)
	if r.opts.Doc != "" {
		s.Doc = r.opts.Doc
	}
	s.Metadata = append(s.Metadata, r.opts.Metadata...)
	if len(r.opts.SetTags) > 0 {
		applySetTags(s, r.opts.SetTags)
	}
	r.randomize(s)
	defer r.Close()
	r.loadListeners()
	for _, vf := range r.opts.VariableFiles {
		path, argStr, _ := strings.Cut(vf, ";")
		var args []any
		if argStr != "" {
			for _, a := range strings.Split(argStr, ";") {
				args = append(args, a)
			}
		}
		vars, err := r.loadVariableFile(path, path, args)
		if err != nil {
			r.reportError(err.Error())
			continue
		}
		for _, nv := range vars {
			r.scopes.Global.Set(nv.Name, nv.Value)
		}
	}
	return r.runSuite(s, nil, "", "")
}

func (r *Runner) runSuite(s *Suite, parent *SuiteResult, parentFailure, parentSkip string) *SuiteResult {
	res := &SuiteResult{ID: s.ID, Name: s.Name, Source: s.Source, Doc: s.Doc, Metadata: s.Metadata, Parent: parent, RPA: s.RPA, Start: time.Now()}
	prevSuite, prevModel, prevNS := r.suite, r.suiteModel, r.ns
	r.suite, r.suiteModel = res, s
	r.libListeners = append(r.libListeners, nil) // new_suite_scope
	r.scopes.StartSuite()
	r.ns = r.newNamespace(s)
	r.setSuiteVariables(s, res)
	pending := r.resolveVariableSection(s.Resource.Variables, s.Source, false, false)
	r.handleImports(r.ns, s.Resource)
	r.resolveVariableSection(pending, s.Source, false, true)
	res.Doc = r.res.ReplaceStringIgnoreErrors(s.Doc)
	resolved := make([][2]string, len(res.Metadata))
	for i, m := range res.Metadata {
		resolved[i] = [2]string{r.res.ReplaceStringIgnoreErrors(m[0]), r.res.ReplaceStringIgnoreErrors(m[1])}
	}
	res.Metadata = resolved
	r.setSuiteDocAndMetadata(res)
	for _, l := range r.listeners() {
		l.StartSuite(s, res)
	}
	failure := parentFailure
	skipped := parentSkip
	anyRun := r.anyTestRun(s)
	if failure == "" && skipped == "" && s.Setup != nil && !r.stopped && anyRun {
		res.Setup = r.runFixture(s.Setup, "SETUP")
		switch res.Setup.Status {
		case FAIL:
			failure = prefixMessage("Parent suite setup failed:\n", res.Setup.Message)
			res.Message = prefixMessage("Suite setup failed:\n", res.Setup.Message)
		case SKIP:
			skipped = prefixMessage("Skipped in parent suite setup:\n", res.Setup.Message)
			res.Message = prefixMessage("Skipped in suite setup:\n", res.Setup.Message)
		}
	}
	if res.Message == "" {
		// ParentMessage: suites under a failed or skipped parent.
		if parentFailure != "" {
			res.Message = parentFailure
		} else if parentSkip != "" {
			res.Message = parentSkip
		}
	}
	for _, t := range s.Tests {
		if tr := r.runTest(t, res, failure, skipped); tr != nil {
			res.Tests = append(res.Tests, tr)
		}
	}
	if r.parallelEnabled(s) {
		res.Suites = append(res.Suites, r.runChildrenParallel(s.Suites, res, failure)...)
	} else {
		for _, c := range s.Suites {
			res.Suites = append(res.Suites, r.runSuite(c, res, failure, skipped))
		}
	}
	if parentFailure == "" && parentSkip == "" && s.Teardown != nil && anyRun {
		r.scopes.SetSuite("SUITE STATUS", suiteStatus(res))
		r.scopes.SetSuite("SUITE MESSAGE", fullSuiteMessage(res))
		res.Teardown = r.runFixture(s.Teardown, "TEARDOWN")
		switch res.Teardown.Status {
		case FAIL:
			if res.Message != "" {
				res.Message = alsoTeardown(res.Message, "Also suite teardown failed:\n", res.Teardown.Message)
			} else {
				res.Message = prefixMessage("Suite teardown failed:\n", res.Teardown.Message)
			}
		case SKIP:
			res.Message = skippedInTeardown(res.Message, "Skipped in suite teardown:\n", "Skipped in suite teardown:\n", res.Teardown.Message)
		}
	}
	res.Status = suiteStatus(res)
	res.Elapsed = time.Since(res.Start)
	for _, l := range r.listeners() {
		l.EndSuite(s, res)
	}
	// ExecutionContext.end_suite promotes the previous test to global scope.
	for _, name := range prevTestVariables {
		v, _ := r.scopes.Get(name)
		r.scopes.SetGlobal(name, v)
	}
	r.pythonScope(r.ns, "end_suite")
	if parent == nil {
		r.pythonScope(r.ns, "close_global") // close_global_library_listeners
	}
	r.scopes.EndSuite()
	r.libListeners = r.libListeners[:len(r.libListeners)-1] // discard_suite_scope
	r.suite, r.suiteModel, r.ns = prevSuite, prevModel, prevNS
	return res
}

// anyTestRun is SuiteRunner._any_test_run: setups and teardowns run only
// when some test is not skipped or excluded by tags.
func (r *Runner) anyTestRun(s *Suite) bool {
	for _, t := range s.Tests {
		tags := staticTags(s, t)
		if !anyTag(tags, r.opts.Skip) && !hasTag(tags, "robot:skip") && !hasTag(tags, "robot:exclude") {
			return true
		}
	}
	for _, c := range s.Suites {
		if r.anyTestRun(c) {
			return true
		}
	}
	return false
}

// prefixMessage is _format_setup_or_teardown_message: an HTML message
// makes the prefixed message HTML.
func prefixMessage(prefix, msg string) string {
	if strings.HasPrefix(msg, "*HTML*") {
		return "*HTML* " + prefix + strings.TrimLeft(msg[6:], " \t\n\r\f\v")
	}
	return prefix + msg
}

// alsoTeardown is _format_message_with_teardown_message.
func alsoTeardown(message, prefix, teardown string) string {
	switch {
	case strings.HasPrefix(teardown, "*HTML*"):
		teardown = strings.TrimLeft(teardown[6:], " \t\n\r\f\v")
		if !strings.HasPrefix(message, "*HTML*") {
			message = "*HTML* " + htmlEscape(message)
		}
	case strings.HasPrefix(message, "*HTML*"):
		teardown = htmlEscape(teardown)
	}
	return message + "\n\n" + prefix + teardown
}

// skippedInTeardown is Message._get_message_after_teardown for a skipped
// teardown: an earlier message is kept after the skip message.
func skippedInTeardown(message, normalPrefix, prefix, teardown string) string {
	if message == "" {
		return prefixMessage(normalPrefix, teardown)
	}
	switch {
	case strings.HasPrefix(teardown, "*HTML*"):
		teardown = strings.TrimLeft(teardown[6:], " \t\n\r\f\v")
		if !strings.HasPrefix(message, "*HTML*") {
			message = "*HTML* " + htmlEscape(message)
		}
	case strings.HasPrefix(message, "*HTML*"):
		teardown = htmlEscape(teardown)
	}
	return prefix + teardown + "\n\nEarlier message:\n" + message
}

// fullSuiteMessage is TestSuite.full_message: the message and statistics.
func fullSuiteMessage(s *SuiteResult) string {
	st := s.Stats()
	kind := "test"
	if s.RPA {
		kind = "task"
	}
	if st.Total() != 1 {
		kind += "s"
	}
	stat := fmt.Sprintf("%d %s, %d passed, %d failed", st.Total(), kind, st.Pass, st.Fail)
	if st.Skip > 0 {
		stat += fmt.Sprintf(", %d skipped", st.Skip)
	}
	if s.Message == "" {
		return stat
	}
	return s.Message + "\n\n" + stat
}

func suiteStatus(s *SuiteResult) string {
	st := s.Stats()
	switch {
	case s.Teardown != nil && s.Teardown.Status == SKIP && st.Total() > 0:
		// SuiteTeardownFailed(skipped=True) marks all tests skipped.
		return SKIP
	case st.Fail > 0:
		return FAIL
	case st.Pass == 0 && st.Skip > 0:
		return SKIP
	case s.Setup != nil && s.Setup.Status == FAIL, s.Teardown != nil && s.Teardown.Status == FAIL:
		return FAIL
	}
	return PASS
}

func (r *Runner) setSuiteVariables(s *Suite, res *SuiteResult) {
	if res.Parent == nil {
		r.scopes.Global.Set("OPTIONS", optionsVariable(r.opts, s.RPA))
	}
	r.setSuiteDocAndMetadata(res)
	st := r.scopes.Suite()
	st.Set("SUITE NAME", res.LongName())
	st.Set("SUITE SOURCE", s.Source)
	if s.Source != "" {
		r.scopes.Suite().Set("CURDIR", filepath.Dir(s.Source))
	}
}

// metadataDict is a copy of robot.model.Metadata: a NormalizedDict.
func metadataDict(md [][2]string) *pyexpr.Dict {
	d := pyexpr.NewNormalizedDict()
	for _, m := range md {
		d.Set(m[0], m[1])
	}
	return d
}

func (r *Runner) setSuiteDocAndMetadata(res *SuiteResult) {
	st := r.scopes.Suite()
	st.Set("SUITE DOCUMENTATION", res.Doc)
	st.Set("SUITE METADATA", metadataDict(res.Metadata))
}

// AddTag adds a tag unless an equivalent one exists, keeping tags sorted.
func AddTag(tags []string, tag string) []string {
	for _, t := range tags {
		if normName(t) == normName(tag) {
			return tags
		}
	}
	tags = append(tags, tag)
	for i := len(tags) - 1; i > 0 && normName(tags[i]) < normName(tags[i-1]); i-- {
		tags[i], tags[i-1] = tags[i-1], tags[i]
	}
	return tags
}

func hasTag(tags []string, pattern string) bool {
	for _, t := range tags {
		if MatchTagPattern(pattern, []string{t}) {
			return true
		}
	}
	return false
}

func (r *Runner) runTest(t *Test, suite *SuiteResult, parentFailure, parentSkip string) *TestResult {
	tags := r.computeTags(t)
	if hasTag(tags, "robot:exclude") {
		// SuiteRunner.visit_test: tags created using variables can exclude
		// the test only after they are resolved.
		return nil
	}
	res := &TestResult{ID: fmt.Sprintf("%s-t%d", suite.ID, len(suite.Tests)+1), Name: t.Name, Doc: t.Doc, Line: t.Line, Parent: suite, Start: time.Now()}
	r.test, r.testModel = res, t
	msg := ""
	r.testMessage = &msg
	r.scopes.StartTest()
	res.Tags = tags
	res.Name = r.res.ReplaceStringIgnoreErrors(t.Name)
	res.Doc = r.res.ReplaceStringIgnoreErrors(t.Doc)
	for _, m := range t.Metadata {
		res.setMetadata(r.res.ReplaceStringIgnoreErrors(m[0]), r.res.ReplaceStringIgnoreErrors(m[1]))
	}
	r.setTestVariables(res)
	r.ns.runningTest = true
	r.pythonScope(r.ns, "start_test")
	for _, l := range r.listeners() {
		l.StartTest(t, res)
	}
	r.execTest(t, res, parentFailure, parentSkip)
	if res.Status == FAIL && (hasTag(res.Tags, "robot:skip-on-failure") || anyTag(res.Tags, r.opts.SkipOnFailure)) {
		how := "'robot:skip-on-failure' tag"
		if anyTag(res.Tags, r.opts.SkipOnFailure) {
			how = "'--skip-on-failure' command line option"
		}
		res.Status, res.Message = SKIP, fmt.Sprintf("Failed test skipped using %s.\n\nOriginal failure:\n%s", how, res.Message)
	}
	res.Elapsed = time.Since(res.Start)
	r.prevTest = [3]string{res.Name, res.Status, res.Message}
	if res.Status == FAIL && (r.opts.ExitOnFailure || hasTag(res.Tags, "robot:exit-on-failure")) {
		r.stopped = true
	}
	for _, l := range r.listeners() {
		l.EndTest(t, res)
	}
	r.pythonScope(r.ns, "end_test")
	r.scopes.EndTest()
	// ExecutionContext.end_test.
	for i, name := range prevTestVariables {
		r.scopes.SetSuite(name, r.prevTest[i])
	}
	r.test, r.testModel = nil, nil
	return res
}

// setTestVariables is ExecutionContext.start_test.
func (r *Runner) setTestVariables(res *TestResult) {
	tags := make([]any, len(res.Tags))
	for i, t := range res.Tags {
		tags[i] = t
	}
	r.scopes.SetTest("TEST_NAME", res.Name)
	r.scopes.SetTest("TEST_DOCUMENTATION", res.Doc)
	r.scopes.SetTest("TEST_METADATA", metadataDict(res.Metadata))
	r.scopes.SetTest("TEST_TAGS", pyexpr.NewList(tags...))
}

// optionsVariable is the ${OPTIONS} DotDict of selected command line options.
func optionsVariable(opts Options, rpa bool) *pyexpr.Dict {
	list := func(items []string) *pyexpr.List {
		out := make([]any, len(items))
		for i, it := range items {
			out[i] = it
		}
		return pyexpr.NewList(out...)
	}
	width := opts.ConsoleWidth
	if width == 0 {
		width = 78
	}
	d := pyexpr.NewDict()
	d.Set("rpa", rpa)
	d.Set("include", list(opts.Include))
	d.Set("exclude", list(opts.Exclude))
	d.Set("skip", list(opts.Skip))
	d.Set("skip_on_failure", list(opts.SkipOnFailure))
	d.Set("console_width", int64(width))
	return pyexpr.ToDotDict(d)
}

var prevTestVariables = []string{"PREV_TEST_NAME", "PREV_TEST_STATUS", "PREV_TEST_MESSAGE"}

func (r *Runner) execTest(t *Test, res *TestResult, parentFailure, parentSkip string) {
	switch {
	case r.fatal || r.stopped:
		// TestStatus.message: exit takes precedence over parent failures.
		res.Status, res.Message = FAIL, "Test execution stopped due to a fatal error."
		res.Tags = AddTag(res.Tags, "robot:exit")
		return
	case parentFailure != "":
		res.Status, res.Message = FAIL, parentFailure
		return
	case parentSkip != "":
		res.Status, res.Message = SKIP, parentSkip
		return
	case hasTag(res.Tags, "robot:skip"):
		res.Status, res.Message = SKIP, "Test skipped using 'robot:skip' tag."
		return
	case anyTag(res.Tags, r.opts.Skip):
		res.Status, res.Message = SKIP, "Test skipped using '--skip' command line option."
		return
	case t.Error != "":
		res.Status, res.Message = FAIL, t.Error
		return
	case strings.TrimSpace(t.Name) == "":
		res.Status, res.Message = FAIL, r.testOrTask("{Test} name cannot be empty.")
		return
	case len(t.Body) == 0:
		res.Status, res.Message = FAIL, r.testOrTask("{Test} cannot be empty.")
		return
	}
	setup, teardown := r.suiteModel.TestSetup, r.suiteModel.TestTeardown
	if t.SetupSet {
		setup = t.Setup
	}
	if t.TeardownSet {
		teardown = t.Teardown
	}
	template := r.suiteModel.TestTemplate
	if t.TemplateSet {
		template = t.Template
	}
	timeout := r.suiteModel.TestTimeout
	if t.Timeout != "" {
		timeout = t.Timeout
	}
	var cancel context.CancelFunc = func() {}
	prevCtx, prevMsg := r.ctx, r.timeoutMsg
	if timeout != "" && !strings.EqualFold(timeout, "NONE") {
		tv, err := r.res.ReplaceString(timeout)
		d, perr := ParseTime(tv)
		if err != nil || perr != nil {
			res.Status, res.Message = FAIL, fmt.Sprintf("Setting test timeout failed: Invalid time string '%s'.", tv)
			return
		}
		res.Timeout = SecsToTimestr(d)
		if d > 0 {
			r.ctx, cancel = context.WithTimeout(context.Background(), d)
			r.timeoutMsg = fmt.Sprintf("Test timeout %s exceeded.", res.Timeout)
		}
	}
	var failure *ExecError
	if setup != nil {
		res.Setup = r.runFixture(setup, "SETUP")
		switch res.Setup.Status {
		case FAIL:
			failure = &ExecError{Message: prefixMessage("Setup failed:\n", res.Setup.Message)}
		case SKIP:
			failure = &ExecError{Message: res.Setup.Message, Kind: KindSkip}
		}
		if res.Setup.Status == PASS && res.Setup.passMessage != "" {
			*r.testMessage = res.Setup.passMessage
		}
	}
	passMsg := ""
	if failure == nil {
		r.template = template
		root := &Result{Type: "BODY"}
		r.stack = append(r.stack, root)
		err := r.runSteps(t.Body, template != "")
		r.stack = r.stack[:len(r.stack)-1]
		r.template = ""
		res.Body = root.Children()
		if err != nil {
			e := asExec(err)
			switch e.Kind {
			case KindPassExecution:
				if len(e.Errors) > 0 {
					failure = combine(e.Errors)
				} else {
					passMsg = e.Message
				}
			case KindReturn:
				// ReturnFromKeyword outside user keywords.
				failure = withEarlierFailuresMsg(e, "Invalid 'RETURN' usage.")
			case KindBreak, KindContinue:
			default:
				failure = e
			}
		}
	}
	if failure != nil && failure.Kind == KindFatal {
		r.fatal = true
	}
	cancel()
	r.ctx, r.timeoutMsg = prevCtx, prevMsg
	switch {
	case failure == nil:
		res.Status = PASS
		res.Message = *r.testMessage
		if passMsg != "" {
			res.Message = passMsg
		}
	case failure.Kind == KindSkip:
		res.Status, res.Message = SKIP, failure.Message
	default:
		res.Status, res.Message = FAIL, failure.Message
	}
	if teardown != nil {
		r.scopes.SetTest("TEST STATUS", res.Status)
		r.scopes.SetTest("TEST MESSAGE", res.Message)
		*r.testMessage = res.Message
		r.inTestTeardown = true
		res.Teardown = r.runFixture(teardown, "TEARDOWN")
		r.inTestTeardown = false
		res.Message = *r.testMessage
		switch res.Teardown.Status {
		case FAIL:
			if res.Status == FAIL {
				res.Message = alsoTeardown(res.Message, "Also teardown failed:\n", res.Teardown.Message)
			} else if res.Status == SKIP {
				res.Message = alsoTeardown(res.Message, "Also teardown failed:\n", res.Teardown.Message)
			} else {
				res.Status, res.Message = FAIL, prefixMessage("Teardown failed:\n", res.Teardown.Message)
			}
		case SKIP:
			earlier := ""
			if res.Status != PASS {
				earlier = res.Message
			}
			res.Status, res.Message = SKIP, skippedInTeardown(earlier, "", "Skipped in teardown:\n", res.Teardown.Message)
		case PASS:
			// Pass Execution in teardown overrides the message.
			if res.Teardown.passMessage != "" && res.Status != SKIP {
				res.Message = res.Teardown.passMessage
			}
		}
	}
}

func anyTag(tags, patterns []string) bool {
	for _, p := range patterns {
		if MatchTagPattern(p, tags) {
			return true
		}
	}
	return false
}

// runFixture runs a setup or teardown keyword.
func (r *Runner) runFixture(f *Fixture, kind string) *Result {
	holder := &Result{Type: "BODY"}
	r.stack = append(r.stack, holder)
	if kind == "TEARDOWN" {
		r.teardown++
	}
	step := Step{Kind: "KEYWORD", Name: f.Name, Args: f.Args, Line: f.Line}
	name, err := r.res.ReplaceString(f.Name)
	if err != nil || name == "" || strings.EqualFold(name, "NONE") {
		r.stack = r.stack[:len(r.stack)-1]
		if kind == "TEARDOWN" {
			r.teardown--
		}
		if err != nil {
			// Setup/teardown names may contain variables; failing to
			// resolve them fails the fixture (Keyword._get_name).
			return &Result{Type: kind, Status: FAIL, Name: f.Name, Args: f.Args, Message: asExec(err).Message}
		}
		return &Result{Type: kind, Status: PASS, Name: name}
	}
	ferr := r.runStep(step, kind == "TEARDOWN")
	if kind == "TEARDOWN" {
		r.teardown--
	}
	r.stack = r.stack[:len(r.stack)-1]
	res := holder.Children()[0]
	res.Type = kind
	if ferr != nil && asExec(ferr).Kind == KindFatal {
		r.fatal = true
	}
	if ferr != nil && asExec(ferr).Kind == KindReturn {
		res.Status, res.Message = FAIL, withEarlierFailuresMsg(asExec(ferr), "Invalid 'RETURN' usage.").Message
	}
	return res
}

// runSteps executes a body. cont marks a templated test body (or dry run),
// where execution continues after failures by default.
func (r *Runner) runSteps(steps []Step, cont bool) error {
	var failures []*ExecError
	var parent *Result
	start := 0
	if cont && len(r.stack) > 0 {
		parent = r.stack[len(r.stack)-1]
		start = len(parent.Children())
	}
	for i, st := range steps {
		err := r.runStep(st, cont)
		if err == nil {
			continue
		}
		e := asExec(err)
		if e.canContinueTemplated(r.failureMode(cont), cont) {
			failures = append(failures, e)
			continue
		}
		r.notRun(steps[i+1:])
		if e.Kind != KindFail && e.Kind != KindSkip {
			return withEarlierFailures(failures, e)
		}
		failures = append(failures, e)
		break
	}
	if len(failures) > 0 && parent != nil {
		var err error
		failures, err = handleSkipWithTemplates(flatErrors(failures), parent.Children()[start:])
		if err != nil {
			return err
		}
	}
	if len(failures) > 0 {
		return combine(failures)
	}
	return nil
}

// handleSkipWithTemplates is BodyRunner._handle_skip_with_templates: with
// several templated iterations, skipped ones are ignored unless all were
// skipped.
func handleSkipWithTemplates(errs []*ExecError, iterations []*Result) ([]*ExecError, error) {
	anySkip := false
	for _, e := range errs {
		anySkip = anySkip || e.Kind == KindSkip
	}
	if len(iterations) < 2 || !anySkip {
		return errs, nil
	}
	allSkipped := true
	for _, it := range iterations {
		allSkipped = allSkipped && it.Status == SKIP
	}
	if allSkipped {
		return nil, &ExecError{Message: "All iterations skipped.", Kind: KindSkip}
	}
	var out []*ExecError
	for _, e := range errs {
		if e.Kind != KindSkip {
			out = append(out, e)
		}
	}
	return out, nil
}

func (r *Runner) notRun(steps []Step) {
	parent := r.current()
	if parent == nil {
		return
	}
	for _, st := range steps {
		res := &Result{Type: st.Kind, Name: st.Name, Args: st.Args, Assign: st.Assign, Status: NOTRUN, Start: time.Now()}
		switch st.Kind {
		case "IF", "TRY":
			for _, b := range st.Branches {
				br := &Result{Type: "BRANCH", BranchType: b.Kind, Status: NOTRUN, Start: res.Start}
				if b.Kind == "IF" || b.Kind == "ELSE IF" {
					br.Condition = strings.Join(b.Args, " ")
				}
				res.Add(br)
			}
		case "FOR":
			res.Flavor, res.Assign, res.Values = splitFor(st.Args)
		case "WHILE":
			if len(st.Args) > 0 {
				res.Condition = st.Args[0]
			}
		}
		if st.Kind == "KEYWORD" {
			res.Type = "KEYWORD"
		}
		parent.Add(res)
	}
}

func splitFor(args []string) (string, []string, []string) {
	for i, a := range args {
		switch a {
		case "IN", "IN RANGE", "IN ENUMERATE", "IN ZIP":
			return a, args[:i], args[i+1:]
		}
	}
	return "IN", args, nil
}

func (r *Runner) checkTimeout() error {
	if r.ctx.Err() != nil {
		return &ExecError{Message: r.timeoutMsg, Kind: KindTimeout}
	}
	return nil
}

// runStep executes one step, recording a result in the current parent.
func (r *Runner) runStep(st Step, cont bool) error {
	if r.opts.DryRun {
		return r.dryStep(st, cont)
	}
	if err := r.checkTimeout(); err != nil {
		return err
	}
	switch st.Kind {
	case "KEYWORD":
		if r.template != "" && len(r.kwStack) == 0 {
			return r.runTemplated(st)
		}
		return r.runKeywordStep(st)
	case "IF":
		return r.runIf(st, cont)
	case "FOR":
		return r.runFor(st, cont)
	case "WHILE":
		return r.runWhile(st, cont)
	case "TRY":
		return r.runTry(st, cont)
	case "GROUP":
		return r.runGroup(st, cont)
	case "VAR":
		return r.runVar(st)
	case "RETURN", "BREAK", "CONTINUE":
		return r.runFlow(st)
	}
	res := r.startResult(&Result{Type: "ERROR", Values: append([]string{st.Name}, st.Args...)})
	return r.finish(res, &ExecError{Message: st.Error, Syntax: true, Structure: true})
}

func (r *Runner) startResult(res *Result) *Result {
	res.Start = time.Now()
	if p := r.current(); p != nil {
		p.Add(res)
	}
	return res
}

func (r *Runner) listeners() []Listener {
	var out []Listener
	if r.opts.Listener != nil {
		out = append(out, r.opts.Listener)
	}
	if !r.inListener {
		out = append(out, r.activeListeners()...)
	}
	return out
}

// activeListeners are --listener listeners followed by the listeners of
// libraries in the current suite scope.
func (r *Runner) activeListeners() []Listener {
	if len(r.libListeners) == 0 || len(r.libListeners[len(r.libListeners)-1]) == 0 {
		return r.extraListeners
	}
	out := append([]Listener{}, r.extraListeners...)
	for _, l := range r.libListeners[len(r.libListeners)-1] {
		out = append(out, l)
	}
	return out
}

func (r *Runner) keywordEvent(res *Result, start bool) {
	active := r.activeListeners()
	if r.inListener || len(active) == 0 || start && res.startNotified {
		return
	}
	if start {
		res.startNotified = true
	}
	r.inListener = true
	defer func() { r.inListener = false }()
	for _, l := range active {
		if kl, ok := l.(KeywordListener); ok {
			if start {
				kl.StartKeyword(res)
			} else {
				kl.EndKeyword(res)
			}
		}
	}
}

func (r *Runner) notifyLog(m Message) {
	active := r.activeListeners()
	if r.inListener || len(active) == 0 {
		return
	}
	r.inListener = true
	defer func() { r.inListener = false }()
	for _, l := range active {
		if pl, ok := l.(*pyListener); ok {
			pl.LogMessage(m)
		}
	}
}

// finish completes a result from an error and returns the error.
func (r *Runner) finish(res *Result, err error) error {
	res.Elapsed = time.Since(res.Start)
	if res.Type == "KEYWORD" || res.Type == "SETUP" || res.Type == "TEARDOWN" {
		r.keywordEvent(res, true)
		defer r.keywordEvent(res, false)
	}
	if err == nil {
		res.Status = PASS
		return nil
	}
	e := asExec(err)
	if e.Kind == KindFail && res.Type == "KEYWORD" {
		e.Message = cutLongMessage(e.Message)
	}
	switch e.Kind {
	case KindSkip:
		res.Status = SKIP
		res.Message = e.Message
	case KindPassExecution:
		if len(e.Errors) > 0 {
			res.Status, res.Message = FAIL, combine(e.Errors).Message
			break
		}
		res.Status = PASS
		res.passMessage = e.Message
	case KindBreak, KindContinue, KindReturn:
		res.Status = PASS
		if len(e.Errors) > 0 {
			res.Status, res.Message = FAIL, combine(e.Errors).Message
		}
	default:
		res.Status = FAIL
		res.Message = e.Message
	}
	return e
}

func (r *Runner) runTemplated(st Step) error {
	// With a template every cell is an argument; cells that looked like
	// assignments are arguments too (KeywordCallLexer._lex_as_template).
	targs := append([]string{}, st.Assign...)
	if st.Name != "" || len(st.Args) > 0 {
		targs = append(targs, st.Name)
	}
	targs = append(targs, st.Args...)
	if len(targs) == 0 {
		return nil
	}
	name, args := formatTemplate(r.template, targs)
	return r.runKeywordStep(Step{Kind: "KEYWORD", Name: name, Args: args, Line: st.Line})
}

// runKeywordStep resolves and executes a keyword call from data.
func (r *Runner) runKeywordStep(st Step) error {
	res := r.startResult(&Result{Type: "KEYWORD", Name: st.Name, Args: st.Args, Assign: normalizeAssign(st.Assign)})
	if r.depth >= maxDepth {
		return r.finish(res, &ExecError{Message: "Recursive execution stopped."})
	}
	h, err := r.lookup(st.Name)
	if err != nil {
		return r.finish(res, err)
	}
	if h == nil {
		return r.finish(res, &ExecError{Message: r.noKeywordMessage(st.Name)})
	}
	r.describe(res, h)
	if err := checkAssign(st.Assign); err != nil {
		return r.finish(res, err)
	}
	r.keywordEvent(res, true)
	r.stack = append(r.stack, res)
	r.warnIfDeprecated(res)
	r.depth++
	value, err := r.invoke(h, rawItems(st.Args), res)
	r.depth--
	if err != nil && len(st.Assign) > 0 {
		// VariableAssigner.__exit__: continuable failures still assign.
		if e := asExec(err); e.Kind == KindFail && e.canContinue(r.failureMode(r.template != "" && len(r.kwStack) == 0)) {
			if aerr := r.assign(st.Assign, e.ReturnValue); aerr != nil {
				err = combine([]*ExecError{e, asExec(aerr)})
			}
		}
	} else if err == nil && len(st.Assign) > 0 {
		err = r.assign(st.Assign, value)
	}
	r.stack = r.stack[:len(r.stack)-1]
	return r.finish(res, err)
}

func (r *Runner) describe(res *Result, h *handler) {
	if h.library != nil {
		res.Name, res.Owner, res.Doc = h.lib.Name, h.library.Name, shortDocParagraph(h.lib.Doc)
		// LibraryKeywordRunner: all_tags; -tag has no special meaning here.
		res.Tags = addTags(h.lib.Tags, docTags(h.lib.Doc, func() {
			r.Log("WARN", fmt.Sprintf("Invalid documentation in '%s': Not having an empty row before 'Tags:' is deprecated.", h.lib.Name), false)
		}), false)
		if len(res.Tags) == 0 {
			res.Tags = nil
		}
		if h.embedded != nil {
			res.SourceName, res.Name = h.lib.Name, h.name
		}
		return
	}
	res.Owner = h.resource
	res.Doc = shortDocParagraph(r.res.ReplaceStringIgnoreErrors(h.user.Doc))
	// UserKeywordRunner: all_tags (doc tags too) with variables resolved.
	tags := h.user.Tags
	if extra := docTags(h.user.Doc, func() {
		r.Log("WARN", fmt.Sprintf("Invalid documentation in '%s': Not having an empty row before 'Tags:' is deprecated.", h.user.Name), false)
	}); extra != nil {
		tags = addTags(tags, extra, true)
	}
	res.Tags = normalizeTags(replaceListIgnoringErrors(r.res, tags))
	if h.embedded != nil {
		res.SourceName = h.user.Name
		if name, err := r.res.ReplaceString(h.name); err == nil {
			res.Name = name
		}
	} else {
		res.Name = h.user.Name
	}
}

// warnIfDeprecated is StatusReporter._warn_if_deprecated.
func (r *Runner) warnIfDeprecated(res *Result) {
	doc := res.Doc
	if !strings.HasPrefix(doc, "*DEPRECATED") || !strings.Contains(doc[1:], "*") {
		return
	}
	parts := strings.SplitN(doc, "*", 3)
	name := res.Name
	if res.Owner != "" {
		name = res.Owner + "." + name
	}
	r.Log("WARN", fmt.Sprintf("Keyword '%s' is deprecated. %s", name, strings.TrimSpace(parts[len(parts)-1])), false)
}

func normalizeAssign(a []string) []string {
	out := make([]string, len(a))
	for i, s := range a {
		s = strings.TrimSpace(s)
		if strings.HasSuffix(s, "=") {
			s = strings.TrimSpace(strings.TrimSuffix(s, "="))
			if i == len(a)-1 {
				s += " ="
			}
		}
		out[i] = s
	}
	if len(out) > 0 && strings.HasSuffix(out[len(out)-1], " =") {
		out[len(out)-1] = strings.TrimSuffix(out[len(out)-1], " =") + "="
	}
	return out
}

func checkAssign(assign []string) error {
	for _, a := range assign {
		t := strings.TrimSpace(strings.TrimSuffix(strings.TrimSpace(a), "="))
		if !variables.IsAssign(t, true) {
			return &ExecError{Message: fmt.Sprintf("Invalid variable to assign: %s", a), Syntax: true}
		}
	}
	// AssignmentValidator.
	var errs []string
	add := func(msg string) {
		for _, e := range errs {
			if e == msg {
				return
			}
		}
		errs = append(errs, msg)
	}
	seenList, seenDict, seenAny, seenMark := false, false, false, false
	for _, a := range assign {
		v := strings.TrimSpace(a)
		if seenMark {
			add("Assign mark '=' can be used only with the last variable.")
		}
		if strings.HasSuffix(v, "=") {
			seenMark = true
			v = strings.TrimSpace(strings.TrimSuffix(v, "="))
		}
		isList, isDict := v[0] == '@', v[0] == '&'
		if isList && seenList {
			add("Assignment can contain only one list variable.")
		}
		if seenDict || isDict && seenAny {
			add("Dictionary variable cannot be assigned with other variables.")
		}
		seenList = seenList || isList
		seenDict = seenDict || isDict
		seenAny = true
	}
	switch len(errs) {
	case 0:
		return nil
	case 1:
		return &ExecError{Message: errs[0], Syntax: true}
	}
	return &ExecError{Message: "Multiple errors:\n- " + strings.Join(errs, "\n- "), Syntax: true}
}

func (r *Runner) lookup(name string) (*handler, error) {
	h, err := r.findKeyword(name)
	if h != nil || err != nil {
		return h, err
	}
	if strings.Contains(name, "{") {
		resolved, rerr := r.res.ReplaceString(name)
		if rerr == nil && resolved != name {
			return r.findKeyword(resolved)
		}
	}
	return nil, nil
}

func rawItems(args []string) []argItem {
	items := make([]argItem, len(args))
	for i, a := range args {
		items[i] = argItem{raw: a, lazy: true}
	}
	return items
}

func valueItems(values []any) []argItem {
	items := make([]argItem, len(values))
	for i, v := range values {
		items[i] = argItem{value: v}
	}
	return items
}

// invoke runs a resolved keyword handler with call items.
func (r *Runner) invoke(h *handler, items []argItem, res *Result) (any, error) {
	if h.lib != nil {
		if h.lib.embErr != "" {
			return nil, &ExecError{Message: h.lib.embErr}
		}
		spec := h.lib.Spec
		spec.Name = h.fullName()
		if h.embedded != nil {
			// LibraryKeyword EmbeddedArgumentsRunner: embedded values come
			// first as positional arguments (ArgumentSpec.embedded).
			items = append(rawItems(h.embedded), items...)
			spec.Embedded = len(h.embedded)
		}
		items, err := r.expandItems(items, spec, h.lib.Lazy)
		if err != nil {
			return nil, err
		}
		b, err := bind(spec.Name, spec, items)
		if err != nil {
			return nil, err
		}
		for name, def := range h.lib.Spec.Defaults {
			if _, ok := b.Values[name]; !ok {
				b.Values[name] = def
			}
		}
		v, err := h.lib.Run(r, b)
		if err != nil {
			if pe, ok := err.(*pyexpr.Error); ok {
				return nil, &ExecError{Message: pe.Error()}
			}
			return nil, err
		}
		return v, nil
	}
	return r.runUserKeyword(h, items, res)
}

func (r *Runner) runUserKeyword(h *handler, items []argItem, res *Result) (any, error) {
	k := h.user
	if k.Error != "" {
		return nil, &ExecError{Message: k.Error}
	}
	spec, err := UserSpec(k.Args)
	if err != nil {
		return nil, &ExecError{Message: err.Error()}
	}
	spec.Name = k.Name
	// Normal arguments are resolved before embedded ones, as in
	// EmbeddedArgumentsRunner._resolve_arguments.
	items, err = r.expandItems(items, spec, false)
	if err != nil {
		return nil, err
	}
	b, err := bind(k.Name, spec, items)
	if err != nil {
		return nil, err
	}
	var embedVals []any
	if h.embedded != nil && k.emb != nil {
		for i, raw := range h.embedded {
			v, err := r.res.ReplaceScalar(raw)
			if err != nil {
				return nil, err
			}
			if typ := k.emb.Types[i]; typ != "" {
				info, err := TypeFromVariable('$', typ)
				if err != nil {
					return nil, &ExecError{Message: "Invalid embedded argument '${" + k.emb.Args[i] + ": " + typ + "}': " + err.Error(), Syntax: true}
				}
				converted, err := convertNamed(info, v, &k.emb.Args[i], "Argument")
				if err != nil {
					return nil, err
				}
				v = converted
			}
			embedVals = append(embedVals, v)
		}
	}
	if len(k.Body) == 0 && len(k.Return) == 0 {
		return nil, &ExecError{Message: "User keyword cannot be empty."}
	}
	r.scopes.StartKeyword()
	defer r.scopes.EndKeyword()
	for i, v := range embedVals {
		r.scopes.SetLocal(k.emb.Args[i], v)
	}
	// Argument types use TypeInfo.from_variable(handle_list_and_dict=False):
	// @{args: int} converts each item and &{kwargs: int} each value.
	typeOf := func(p string) (*TypeInfo, string, error) {
		name, typ := splitTyped(p)
		if typ == "" {
			return nil, name, nil
		}
		info, err := TypeFromVariable('$', typ)
		return info, name, err
	}
	setArg := func(p string, v any, kind string) error {
		info, name, err := typeOf(p)
		if err != nil {
			return err
		}
		if info != nil {
			if v, err = convertNamed(info, v, &name, kind); err != nil {
				return err
			}
		}
		r.scopes.SetLocal(name, v)
		return nil
	}
	defaultValue := func(p string) (any, error) {
		dv, err := r.res.ReplaceScalar(spec.Defaults[p].(string))
		if err != nil {
			return nil, failf("Resolving argument default values failed: %s", err.Error())
		}
		return dv, nil
	}
	for _, list := range [][]string{spec.Positional, nil, spec.NamedOnly} {
		if list == nil && spec.VarArgs != "" {
			info, name, err := typeOf(spec.VarArgs)
			if err != nil {
				return nil, err
			}
			items := append([]any{}, b.VarArgs...)
			if info != nil {
				for i, it := range items {
					if items[i], err = convertNamed(info, it, &name, "Argument"); err != nil {
						return nil, err
					}
				}
			}
			r.scopes.SetLocal(name, pyexpr.NewList(items...))
		}
		for _, p := range list {
			v, ok := b.Values[p]
			kind := "Argument"
			if !ok {
				dv, err := defaultValue(p)
				if err != nil {
					return nil, err
				}
				v, kind = dv, "Default value for argument"
			}
			if err := setArg(p, v, kind); err != nil {
				return nil, err
			}
		}
	}
	if spec.KwArgs != "" {
		info, name, err := typeOf(spec.KwArgs)
		if err != nil {
			return nil, err
		}
		kw := b.KwArgs
		if info != nil {
			kw = pyexpr.NewDict()
			for _, key := range b.KwArgs.Keys() {
				val, _ := b.KwArgs.Get(key)
				keyName := pyexpr.Str(key)
				if val, err = convertNamed(info, val, &keyName, "Argument"); err != nil {
					return nil, err
				}
				kw.Set(key, val)
			}
		}
		r.scopes.SetLocal(name, pyexpr.ToDotDict(kw))
	}
	r.kwStack = append(r.kwStack, k)
	prevTemplate := r.template
	r.template = ""
	defer func() {
		r.kwStack = r.kwStack[:len(r.kwStack)-1]
		r.template = prevTemplate
	}()
	var cancel context.CancelFunc = func() {}
	prevCtx, prevMsg := r.ctx, r.timeoutMsg
	if k.Timeout != "" {
		tv, err := r.res.ReplaceString(k.Timeout)
		if err == nil && !strings.EqualFold(tv, "NONE") && tv != "" {
			d, perr := ParseTime(tv)
			if perr != nil {
				return nil, failf("Setting keyword timeout failed: Invalid time string '%s'.", tv)
			}
			res.Timeout = SecsToTimestr(d)
			kctx, c := context.WithTimeout(r.ctx, d)
			if dl, ok := prevCtx.Deadline(); !ok || time.Until(dl) > d {
				r.ctx, cancel, r.timeoutMsg = kctx, c, fmt.Sprintf("Keyword timeout %s exceeded.", res.Timeout)
			} else {
				c()
			}
		}
	}
	defer func() {
		cancel()
		r.ctx, r.timeoutMsg = prevCtx, prevMsg
	}()
	var bodyErr *ExecError
	if k.Setup != nil {
		s := r.runFixture(k.Setup, "SETUP")
		if s.Status == FAIL {
			bodyErr = &ExecError{Message: s.Message}
		}
	}
	var returns []any
	returned, listReturn, rawReturns := false, false, false
	if bodyErr == nil {
		err := r.runSteps(k.Body, false)
		if err != nil {
			e := asExec(err)
			if e.Kind == KindReturn {
				returns, returned, listReturn, rawReturns = e.Returns, true, e.ListReturn, e.ResolveReturns
				if len(e.Errors) > 0 {
					bodyErr = combine(e.Errors)
				}
			} else if e.Kind == KindPassExecution && len(e.Errors) > 0 {
				// The earlier failures fail the keyword and are not continuable.
				bodyErr = combine(e.Errors)
				bodyErr.Continuable = false
			} else {
				bodyErr = e
				if e.Returned {
					returns, returned, listReturn, rawReturns = e.Returns, true, e.ListReturn, e.ResolveReturns
				}
			}
		}
	}
	if bodyErr != nil && bodyErr.Kind == KindTimeout && r.ctx != prevCtx && r.ctx.Err() != nil && prevCtx.Err() == nil {
		// The keyword's own timeout: outside the keyword it is a failure
		// that only teardowns (where it is a normal failure) and templated
		// tests continue after.
		bodyErr = &ExecError{Message: bodyErr.Message, KeywordTimeout: !r.inTeardown()}
	}
	if bodyErr == nil && !returned && len(k.Return) > 0 {
		vals, listRet, err := r.returnValues(k.Return)
		if err != nil {
			bodyErr = asExec(err)
		} else {
			returns, returned, listReturn = vals, true, listRet
		}
	}
	if k.Teardown != nil {
		// ExecutionContext.keyword_teardown.
		status, message := "PASS", ""
		if bodyErr != nil {
			status, message = "FAIL", bodyErr.Message
		}
		r.scopes.SetKeyword("KEYWORD_STATUS", status)
		r.scopes.SetKeyword("KEYWORD_MESSAGE", message)
		t := r.runFixture(k.Teardown, "TEARDOWN")
		if t.Status == FAIL {
			if bodyErr != nil {
				bodyErr = &ExecError{Message: bodyErr.Message + "\n\nAlso keyword teardown failed:\n" + t.Message, Kind: bodyErr.Kind}
			} else {
				bodyErr = &ExecError{Message: "Keyword teardown failed:\n" + t.Message}
			}
		}
	}
	if returned && rawReturns {
		if bodyErr != nil && !bodyErr.canContinue(r.failureMode(false)) {
			return nil, bodyErr
		}
		vals, listRet, rerr := r.resolveReturnFromKeyword(returns)
		if rerr != nil {
			return nil, rerr
		}
		returns, listReturn = vals, listRet
	}
	var value any
	switch {
	case !returned:
	case listReturn:
		value = pyexpr.NewList(returns...)
	case len(returns) == 1:
		value = returns[0]
	case len(returns) > 1:
		value = pyexpr.NewList(returns...)
	}
	if bodyErr != nil {
		if returned {
			bodyErr.ReturnValue = value
		}
		return nil, bodyErr
	}
	return value, nil
}

// withEarlierFailures combines continuable failures that happened before e
// with e. Pass Execution and RETURN keep their meaning and carry the earlier
// failures (ExecutionPassed.earlier_failures, ExecutionFailed.return_value).
func withEarlierFailures(failures []*ExecError, e *ExecError) *ExecError {
	if len(failures) == 0 {
		return e
	}
	switch {
	case e.Kind == KindPassExecution:
		return &ExecError{Kind: KindPassExecution, Message: e.Message, Errors: append(append([]*ExecError{}, failures...), e.Errors...)}
	case e.Kind == KindReturn:
		// ReturnFromKeyword with earlier failures still returns.
		return &ExecError{Kind: KindReturn, Errors: append(append([]*ExecError{}, failures...), e.Errors...), Returns: e.Returns, ListReturn: e.ListReturn, ResolveReturns: e.ResolveReturns}
	case e.Kind == KindBreak, e.Kind == KindContinue:
		// BreakLoop/ContinueLoop carry the earlier failures to the loop.
		return &ExecError{Kind: e.Kind, Errors: append(append([]*ExecError{}, failures...), e.Errors...)}
	case e.isFlow():
		return combine(failures)
	case e.Returned:
		c := combine(append(failures, e))
		c.Returned, c.Returns, c.ListReturn, c.ResolveReturns = true, e.Returns, e.ListReturn, e.ResolveReturns
		return c
	}
	return combine(append(failures, e))
}

func flatErrors(errs []*ExecError) []*ExecError {
	var flat []*ExecError
	for _, e := range errs {
		if len(e.Errors) > 0 {
			flat = append(flat, e.Errors...)
		} else {
			flat = append(flat, e)
		}
	}
	return flat
}

// resolveReturnFromKeyword is UserKeywordRunner._handle_return_value for
// values given to Return From Keyword (If): variables in them are replaced.
func (r *Runner) resolveReturnFromKeyword(values []any) ([]any, bool, *ExecError) {
	if len(values) == 0 {
		return nil, false, nil
	}
	var out []any
	listVar := false
	for _, v := range values {
		s, ok := v.(string)
		if !ok {
			out = append(out, v)
			continue
		}
		if isListVariable(s) {
			listVar = true
		}
		items, err := r.res.ReplaceList([]string{s})
		if err != nil {
			return nil, false, failf("Replacing variables from keyword return value failed: %s", errorText(err))
		}
		out = append(out, items...)
	}
	if len(out) != 1 || listVar {
		return out, true, nil
	}
	return out, false, nil
}

// withEarlierFailuresMsg turns a misplaced flow signal into a failure.
func withEarlierFailuresMsg(e *ExecError, msg string) *ExecError {
	f := &ExecError{Message: msg}
	if len(e.Errors) > 0 {
		return combine(append(append([]*ExecError{}, e.Errors...), f))
	}
	return f
}

// failureMode tells whether execution continues after a failure; cont is
// set for templated test bodies and dry run.
func (r *Runner) failureMode(cont bool) bool {
	if r.opts.DryRun {
		return cont
	}
	return r.continueOnFailure(cont)
}

// continueOnFailure is ExecutionContext.continue_on_failure: the closest
// user keyword and then the test decide with their robot:*-on-failure tags;
// recursive tags also apply to nested keywords. Teardowns continue by default.
func (r *Runner) continueOnFailure(def bool) bool {
	var parents [][]string
	for i := len(r.kwStack) - 1; i >= 0; i-- {
		tags := make([]string, len(r.kwStack[i].Tags))
		for j, t := range r.kwStack[i].Tags {
			tags[j] = r.res.ReplaceStringIgnoreErrors(t)
		}
		parents = append(parents, tags)
	}
	if r.test != nil {
		parents = append(parents, r.test.Tags)
	}
	for i, tags := range parents {
		if i == 0 && hasTag(tags, "robot:stop-on-failure") {
			return false
		}
		if i == 0 && hasTag(tags, "robot:continue-on-failure") {
			return true
		}
		if hasTag(tags, "robot:recursive-stop-on-failure") {
			return false
		}
		if hasTag(tags, "robot:recursive-continue-on-failure") {
			return true
		}
	}
	return def || r.teardown > 0
}

// RunKeyword executes a keyword by name with already resolved arguments.
func (r *Runner) RunKeyword(name string, args []any) (any, error) {
	return r.RunKeywordItems(name, valueItems(args))
}

// RunKeywordRaw executes a keyword whose arguments are unresolved data
// (Run Keyword and friends resolve nested arguments lazily).
func (r *Runner) RunKeywordRaw(name string, args []string) (any, error) {
	return r.RunKeywordItems(name, rawItems(args))
}

// RunKeywordItems executes a keyword with mixed raw and resolved arguments.
func (r *Runner) RunKeywordItems(name string, items []argItem) (any, error) {
	res := r.startResult(&Result{Type: "KEYWORD", Name: name})
	for _, it := range items {
		if it.lazy {
			res.Args = append(res.Args, it.raw)
		} else {
			res.Args = append(res.Args, pyexpr.Str(it.value))
		}
	}
	if r.depth >= maxDepth {
		return nil, r.finish(res, &ExecError{Message: "Recursive execution stopped."})
	}
	if err := r.checkTimeout(); err != nil {
		return nil, r.finish(res, err)
	}
	h, err := r.lookup(name)
	if err != nil {
		return nil, r.finish(res, err)
	}
	if h == nil {
		return nil, r.finish(res, &ExecError{Message: r.noKeywordMessage(name)})
	}
	r.describe(res, h)
	r.keywordEvent(res, true)
	r.stack = append(r.stack, res)
	r.warnIfDeprecated(res)
	r.depth++
	v, err := r.invoke(h, items, res)
	r.depth--
	r.stack = r.stack[:len(r.stack)-1]
	return v, r.finish(res, err)
}

// assign stores keyword return values into assignment targets
// (ReturnValueResolver and VariableAssigner).
func (r *Runner) assign(targets []string, value any) error {
	clean := make([]string, len(targets))
	for i, t := range targets {
		clean[i] = strings.TrimSpace(strings.TrimSuffix(strings.TrimSpace(t), "="))
	}
	if len(clean) == 1 {
		if value == nil {
			switch clean[0][0] {
			case '@':
				value = pyexpr.NewList()
			case '&':
				value = pyexpr.NewDict()
			}
		}
		return r.assignOne(clean[0], value)
	}
	listIdx := -1
	for i, t := range clean {
		if t[0] == '@' {
			listIdx = i
		}
	}
	minimum := len(clean)
	if listIdx >= 0 {
		minimum--
	}
	var items []any
	if value == nil {
		items = make([]any, minimum)
	} else {
		var ok bool
		if items, ok = iterableItems(value); !ok {
			return failf("Cannot set variables: Expected list-like value, got %s.", typeNameRF(value))
		}
	}
	if listIdx < 0 && len(items) != len(clean) {
		return failf("Cannot set variables: Expected %d return values, got %d.", len(clean), len(items))
	}
	if listIdx >= 0 && len(items) < minimum {
		return failf("Cannot set variables: Expected %d or more return values, got %d.", minimum, len(items))
	}
	pos := 0
	for i, t := range clean {
		if i == listIdx {
			n := len(items) - (len(clean) - 1)
			if err := r.assignOne(t, pyexpr.NewList(items[pos:pos+n]...)); err != nil {
				return err
			}
			pos += n
			continue
		}
		if err := r.assignOne(t, items[pos]); err != nil {
			return err
		}
		pos++
	}
	return nil
}

// iterableItems is list(value) for values that are not strings.
func iterableItems(v any) ([]any, bool) {
	switch x := v.(type) {
	case string:
		return nil, false
	case *pyexpr.List:
		return x.Items, true
	case *pyexpr.Dict:
		return x.Keys(), true
	case []byte:
		out := make([]any, len(x))
		for i, c := range x {
			out[i] = int64(c)
		}
		return out, true
	}
	return nil, false
}

// listLike is is_list_like followed by list(value).
func listLike(v any) ([]any, error) {
	if _, isBytes := v.([]byte); isBytes {
		return nil, fmt.Errorf("not list-like")
	}
	if items, ok := iterableItems(v); ok {
		return items, nil
	}
	return nil, fmt.Errorf("not list-like")
}

// handleListAndDict is VariableAssigner._handle_list_and_dict.
func handleListAndDict(value any, ident byte) (any, error) {
	switch ident {
	case '@':
		items, err := listLike(value)
		if err != nil {
			return nil, failf("Expected list-like value, got %s.", typeNameRF(value))
		}
		return pyexpr.NewList(append([]any(nil), items...)...), nil
	case '&':
		d, ok := value.(*pyexpr.Dict)
		if !ok {
			return nil, failf("Expected dictionary-like value, got %s.", typeNameRF(value))
		}
		return pyexpr.ToDotDict(d), nil
	}
	return value, nil
}

func (r *Runner) assignOne(target string, value any) error {
	m, _ := variables.Search(target, 0)
	// The type is split before variables in the name are resolved, so it can
	// never come from a variable (search_variable(parse_type=True)).
	rawBase, rawType := splitTyped(m.Base)
	if len(m.Items) > 0 {
		if rawType != "" {
			info, terr := TypeFromVariable(m.Identifier, rawType)
			if terr != nil {
				return failf("%s", terr.Error())
			}
			converted, cerr := convertNamed(info, value, nil, "Return value")
			if cerr != nil {
				return cerr
			}
			value = converted
			m.Base = rawBase
		}
		return r.itemAssign(target, m, value)
	}
	// ReturnValueResolver converts typed values before assignment.
	if rawType != "" {
		info, terr := TypeFromVariable(m.Identifier, rawType)
		if terr != nil {
			return failf("%s", terr.Error())
		}
		converted, cerr := convertNamed(info, value, nil, "Return value")
		if cerr != nil {
			return cerr
		}
		value = converted
	}
	decorated := string(m.Identifier) + "{" + rawBase + "}"
	name, err := r.res.ReplaceString(rawBase)
	if err != nil {
		return failf("Setting variable '%s' failed: %s", decorated, errorText(err))
	}
	if done, err := r.extendedAssign(target[:1], name, value); done || err != nil {
		return err
	}
	value, err = handleListAndDict(value, m.Identifier)
	if err != nil {
		return failf("Setting variable '%s' failed: %s", decorated, errorText(err))
	}
	r.scopes.SetLocal(name, value)
	r.Log("INFO", fmt.Sprintf("%s = %s", target, formatAssigned(m.Identifier, value)), false)
	return nil
}

func hashable(v any) bool {
	switch x := v.(type) {
	case *pyexpr.Dict:
		return false
	case *pyexpr.List:
		if !x.Tuple {
			return false
		}
		for _, it := range x.Items {
			if !hashable(it) {
				return false
			}
		}
	}
	return true
}

// itemAssign is VariableAssigner._item_assign.
func (r *Runner) itemAssign(target string, m variables.Match, value any) error {
	nested, item := m.Items[:len(m.Items)-1], m.Items[len(m.Items)-1]
	decoratedNested := ""
	for _, it := range nested {
		decoratedNested += "[" + it + "]"
	}
	full := m.Name() + decoratedNested
	base, err := r.res.Resolve(variables.Match{Identifier: '$', Base: m.Base, Items: nested})
	if err != nil {
		return err
	}
	key, err := r.res.ReplaceScalar(item)
	if err != nil {
		return err
	}
	fail := func(msg string) error {
		return failf("Setting value to %s variable '%s' at index [%s] failed: %s", typeNameRF(base), full, item, msg)
	}
	switch c := base.(type) {
	case *pyexpr.Dict:
		v, herr := handleListAndDict(value, m.Identifier)
		if herr != nil {
			return fail(errorText(herr))
		}
		if !hashable(key) {
			return fail(fmt.Sprintf("TypeError: unhashable type: '%s'", pyexpr.TypeName(key)))
		}
		c.Set(key, v)
	case *pyexpr.List:
		if c.Tuple {
			return failf("Variable '%s' is tuple and does not support item assignment.", full)
		}
		if ks, isStr := key.(string); isStr && strings.Contains(ks, ":") && strings.Count(ks, ":") <= 2 {
			return r.assignSlice(c, ks, value, full)
		}
		if sl, isSlice := key.(*pyexpr.SliceValue); isSlice && sl.Step == nil {
			bound := func(v any) string {
				if v == nil {
					return ""
				}
				return pyexpr.Str(v)
			}
			return r.assignSlice(c, bound(sl.Lo)+":"+bound(sl.Hi), value, full)
		}
		idx, ok := key.(int64)
		if !ok {
			ks, isStr := key.(string)
			n, perr := strconv.ParseInt(strings.TrimSpace(ks), 10, 64)
			if !isStr || perr != nil {
				return fail(fmt.Sprintf("TypeError: list indices must be integers or slices, not %s", pyexpr.TypeName(key)))
			}
			idx = n
		}
		v, herr := handleListAndDict(value, m.Identifier)
		if herr != nil {
			return fail(errorText(herr))
		}
		if idx < 0 {
			idx += int64(len(c.Items))
		}
		if idx < 0 || idx >= int64(len(c.Items)) {
			return fail("IndexError: list assignment index out of range")
		}
		c.Items[idx] = v
		value = v
	case interface {
		HasSetItem() bool
		SetItem(key, value any) error
	}:
		if !c.HasSetItem() {
			return failf("Variable '%s' is %s and does not support item assignment.", full, typeNameRF(base))
		}
		v, herr := handleListAndDict(value, m.Identifier)
		if herr != nil {
			return fail(errorText(herr))
		}
		if err := c.SetItem(key, v); err != nil {
			return fail(errorText(err))
		}
	default:
		return failf("Variable '%s' is %s and does not support item assignment.", full, typeNameRF(base))
	}
	r.Log("INFO", fmt.Sprintf("%s = %s", target, pyexpr.Str(value)), false)
	return nil
}

func formatAssigned(ident byte, v any) string {
	switch ident {
	case '@':
		var parts []string
		for _, it := range v.(*pyexpr.List).Items {
			parts = append(parts, pyexpr.Str(it))
		}
		return "[ " + strings.Join(parts, " | ") + " ]"
	case '&':
		d := v.(*pyexpr.Dict)
		var parts []string
		for _, k := range d.Keys() {
			val, _ := d.Get(k)
			parts = append(parts, pyexpr.Str(k)+"="+pyexpr.Str(val))
		}
		return "{ " + strings.Join(parts, " | ") + " }"
	}
	return pyexpr.Str(v)
}

// EvaluateCondition evaluates an IF/WHILE/Should Be True style condition.
func (r *Runner) EvaluateCondition(cond string) (bool, error) {
	v, err := r.res.EvaluateWithVariables(cond)
	if err != nil {
		return false, failf("%s", err.Error())
	}
	return pyexpr.Truthy(v), nil
}

// Evaluate evaluates a Python expression with Robot variables available as $name.
func (r *Runner) Evaluate(expr string, names map[string]any) (any, error) {
	env := r.res.Env()
	env.Names = names
	v, err := variables.EvaluateExpression(expr, env, r.scopes.Visible)
	if err != nil {
		return nil, failf("%s", err.Error())
	}
	return v, nil
}

func (r *Runner) runIf(st Step, cont bool) error {
	res := r.startResult(&Result{Type: "IF", Assign: st.Assign})
	r.stack = append(r.stack, res)
	defer func() { r.stack = r.stack[:len(r.stack)-1] }()
	executed := false
	var outErr error
	for _, b := range st.Branches {
		br := r.startResult(&Result{Type: "BRANCH", BranchType: b.Kind})
		if b.Kind != "ELSE" {
			br.Condition = strings.Join(b.Args, " ")
		}
		if executed || outErr != nil {
			br.Status = NOTRUN
			r.markNotRun(br, b.Body)
			continue
		}
		run := b.Kind == "ELSE"
		if !run {
			if len(b.Args) != 1 {
				outErr = r.finish(br, &ExecError{Message: fmt.Sprintf("%s must have a condition.", b.Kind), Syntax: true})
				if len(b.Args) > 1 {
					outErr = r.finish(br, &ExecError{Message: fmt.Sprintf("%s cannot have more than one condition, got %s.", b.Kind, quoteList(b.Args)), Syntax: true})
				}
				continue
			}
			ok, err := r.EvaluateCondition(b.Args[0])
			if err != nil {
				outErr = r.finish(br, failf("Invalid %s condition: %s", b.Kind, err.Error()))
				continue
			}
			run = ok
		}
		if !run {
			br.Status = NOTRUN
			r.markNotRun(br, b.Body)
			continue
		}
		executed = true
		r.stack = append(r.stack, br)
		err := r.runSteps(b.Body, cont)
		r.stack = r.stack[:len(r.stack)-1]
		outErr = r.finish(br, err)
	}
	if !executed && outErr == nil && len(st.Assign) > 0 {
		for _, a := range st.Assign {
			t := strings.TrimSpace(strings.TrimSuffix(strings.TrimSpace(a), "="))
			var v any
			switch t[0] {
			case '@':
				v = pyexpr.NewList()
			case '&':
				v = pyexpr.NewDict()
			}
			if err := r.assignOne(t, v); err != nil {
				outErr = err
			}
		}
	}
	return r.finish(res, outErr)
}

func quoteList(items []string) string {
	q := make([]string, len(items))
	for i, s := range items {
		q[i] = "'" + s + "'"
	}
	return strings.Join(q, ", ")
}

func (r *Runner) markNotRun(parent *Result, steps []Step) {
	r.stack = append(r.stack, parent)
	r.notRun(steps)
	r.stack = r.stack[:len(r.stack)-1]
}

func (r *Runner) runGroup(st Step, cont bool) error {
	res := r.startResult(&Result{Type: "GROUP"})
	if len(st.Args) > 0 {
		name, err := r.res.ReplaceString(st.Args[0])
		if err != nil {
			return r.finish(res, err)
		}
		res.Name = name
	}
	r.stack = append(r.stack, res)
	err := r.runSteps(st.Body, cont)
	r.stack = r.stack[:len(r.stack)-1]
	return r.finish(res, err)
}

func (r *Runner) runFlow(st Step) error {
	res := r.startResult(&Result{Type: st.Kind, Values: st.Args})
	switch st.Kind {
	case "RETURN":
		if len(r.kwStack) == 0 {
			return r.finish(res, &ExecError{Message: "RETURN can only be used inside a user keyword.", Syntax: true})
		}
		// ReturnFromKeyword(values): the user keyword resolves the values.
		vals := make([]any, len(st.Args))
		for i, v := range st.Args {
			vals[i] = v
		}
		r.finish(res, nil)
		return &ExecError{Kind: KindReturn, Returns: vals, ResolveReturns: true}
	case "BREAK":
		if len(st.Args) > 0 {
			return r.finish(res, &ExecError{Message: "BREAK does not accept arguments, got " + quoteList(st.Args) + ".", Syntax: true})
		}
		r.finish(res, nil)
		return &ExecError{Kind: KindBreak}
	}
	if len(st.Args) > 0 {
		return r.finish(res, &ExecError{Message: "CONTINUE does not accept arguments, got " + quoteList(st.Args) + ".", Syntax: true})
	}
	r.finish(res, nil)
	return &ExecError{Kind: KindContinue}
}

// varOptions is VarLexer option lexing: trailing name=value arguments with
// a known option name, each name at most once, are options.
func varOptions(name string, args []string) (values []string, scope, separator *string) {
	names := map[string]bool{"scope": true}
	if strings.HasPrefix(name, "$") {
		names["separator"] = true
	}
	seen := map[string]bool{}
	end := len(args)
	for end > 0 {
		opt, value, ok := strings.Cut(args[end-1], "=")
		if !ok || !names[opt] || seen[opt] {
			break
		}
		seen[opt] = true
		v := value
		if opt == "scope" {
			scope = &v
		} else {
			separator = &v
		}
		end--
	}
	return args[:end], scope, separator
}

// varErrors is the VAR statement validation (VariableValidator and option
// validation).
func varErrors(name string, values []string, scope *string) []string {
	var errs []string
	clean := strings.TrimSpace(strings.TrimSuffix(name, "="))
	if !variables.IsAssign(clean, false) {
		return []string{fmt.Sprintf("Invalid variable name '%s'.", name)}
	}
	if clean[0] == '&' {
		for _, it := range values {
			if _, _, ok := splitFromEquals(it); !ok && !isDictVariable(it) {
				errs = append(errs, fmt.Sprintf("Invalid dictionary variable item '%s'. Items must use 'name=value' syntax or be dictionary variables themselves.", it))
			}
		}
	}
	if _, typ := splitTyped(clean[2 : len(clean)-1]); typ != "" {
		if _, err := TypeFromVariable(clean[0], typ); err != nil {
			errs = append(errs, fmt.Sprintf("Invalid variable '%s': %s", name, err.Error()))
		}
	}
	if scope != nil && !strings.Contains(*scope, "{") {
		switch strings.ToUpper(*scope) {
		case "LOCAL", "TEST", "TASK", "SUITE", "SUITES", "GLOBAL":
		default:
			errs = append(errs, fmt.Sprintf("VAR option 'scope' does not accept value '%s'. Valid values are 'LOCAL', 'TEST', 'TASK', 'SUITE', 'SUITES' and 'GLOBAL'.", *scope))
		}
	}
	return errs
}

func joinErrors(errs []string) string {
	if len(errs) == 1 {
		return errs[0]
	}
	return "Multiple errors:\n- " + strings.Join(errs, "\n- ")
}

// runVar runs the VAR statement (running.model.Var).
func (r *Runner) runVar(st Step) error {
	res := r.startResult(&Result{Type: "VAR"})
	name := ""
	var args []string
	if len(st.Args) > 0 {
		name, args = st.Args[0], st.Args[1:]
	}
	values, scopeOpt, sepOpt := varOptions(name, args)
	res.Name = strings.TrimSpace(strings.TrimSuffix(name, "="))
	res.Values = values
	if scopeOpt != nil {
		res.Scope = *scopeOpt
	}
	if sepOpt != nil {
		res.Separator = *sepOpt
	}
	if errs := varErrors(name, values, scopeOpt); len(errs) > 0 {
		return r.finish(res, &ExecError{Message: joinErrors(errs), Syntax: true})
	}
	name = res.Name
	scope := "local"
	children := false
	if scopeOpt != nil {
		sv, err := r.res.ReplaceString(*scopeOpt)
		if err != nil {
			return r.finish(res, failf("Invalid VAR scope: %s", errorText(err)))
		}
		switch strings.ToUpper(sv) {
		case "TASK", "TEST":
			scope = "test"
		case "SUITES":
			scope, children = "suite", true
		case "LOCAL", "SUITE", "GLOBAL":
			scope = strings.ToLower(sv)
		default:
			return r.finish(res, failf("Invalid VAR scope: Value '%s' is not accepted. Valid values are 'LOCAL', 'TEST', 'TASK', 'SUITE', 'SUITES' and 'GLOBAL'.", sv))
		}
	}
	if scope != "local" && len(values) == 0 && name[0] == '$' {
		r.Log("WARN", fmt.Sprintf("Using the VAR syntax to create a scalar variable without a value in other than the local scope like 'VAR    %s    scope=%s' is deprecated. In the future this syntax will promote an existing variable to the new scope. Use 'VAR    %s    ${EMPTY}    scope=%s' instead.", name, *scopeOpt, name, *scopeOpt), false)
	}
	setFailed := func(err error) error {
		return r.finish(res, failf("Setting variable '%s' failed: %s", name, errorText(err)))
	}
	rawBase, rawType := splitTyped(name[2 : len(name)-1])
	value, err := r.typedValue(name[0], values, sepOpt, rawType)
	if err != nil {
		return setFailed(err)
	}
	if rawType != "" {
		info, _ := TypeFromVariable(name[0], rawType)
		converted, cerr := info.Convert(value, nil, "Value")
		if cerr != nil {
			return setFailed(cerr)
		}
		value = converted
	}
	base, err := r.res.ReplaceString(rawBase)
	if err != nil {
		return setFailed(err)
	}
	switch scope {
	case "local":
		r.scopes.SetLocal(base, value)
	case "test":
		if err := r.scopes.SetTest(base, value); err != nil {
			return setFailed(err)
		}
	case "suite":
		if children {
			r.scopes.SetSuiteChildren(base, value)
		} else {
			r.scopes.SetSuite(base, value)
		}
	case "global":
		r.scopes.SetGlobal(base, value)
	}
	assigned := name[:2] + base + "}"
	r.Log("INFO", fmt.Sprintf("%s = %s", assigned, formatAssigned(name[0], value)), false)
	return r.finish(res, nil)
}

// ensure os is used for EXECDIR updates when needed.
var _ = os.Getwd

func applySetTags(s *Suite, tags []string) {
	s.TestTags = append(s.TestTags, tags...)
	for _, c := range s.Suites {
		applySetTags(c, tags)
	}
}

func (r *Runner) randomize(s *Suite) {
	what, seedStr, _ := strings.Cut(strings.ToLower(r.opts.Randomize), ":")
	if what == "" || what == "none" {
		return
	}
	seed := time.Now().UnixNano()
	if seedStr != "" {
		fmt.Sscan(seedStr, &seed)
	}
	rng := rand.New(rand.NewSource(seed))
	var walk func(*Suite)
	walk = func(c *Suite) {
		if what == "all" || what == "suites" {
			rng.Shuffle(len(c.Suites), func(i, j int) { c.Suites[i], c.Suites[j] = c.Suites[j], c.Suites[i] })
		}
		if what == "all" || what == "tests" {
			rng.Shuffle(len(c.Tests), func(i, j int) { c.Tests[i], c.Tests[j] = c.Tests[j], c.Tests[i] })
		}
		for _, child := range c.Suites {
			walk(child)
		}
	}
	walk(s)
	assignIDs(s, s.ID)
	s.Metadata = append(s.Metadata, [2]string{"Randomized", fmt.Sprintf("%s (seed %d)", what, seed)})
}

// testOrTask is robot.utils.test_or_task for the current suite.
func (r *Runner) testOrTask(text string) string {
	word := "Test"
	if r.suiteModel != nil && r.suiteModel.RPA {
		word = "Task"
	}
	return strings.ReplaceAll(text, "{Test}", word)
}

// formatTemplate is TestCaseBuilder._format_template: embedded ${args} in the
// template name are replaced only when their count equals the argument count.
func formatTemplate(template string, args []string) (string, []string) {
	var matches []variables.Match
	for pos := 0; ; {
		m, ok := searchIdentifier(template, pos, '$')
		if !ok {
			break
		}
		matches = append(matches, m)
		pos = m.End
	}
	if len(matches) == 0 || len(matches) != len(args) {
		return template, args
	}
	var b strings.Builder
	pos := 0
	for i, m := range matches {
		b.WriteString(template[pos:m.Start])
		b.WriteString(args[i])
		pos = m.End
	}
	b.WriteString(template[pos:])
	return b.String(), nil
}

var validExtendedAttr = regexp.MustCompile(`^[_a-zA-Z]\w*$`)

// extendedAssign is VariableAssigner._extended_assign: ${obj.attr} = value
// sets an attribute (a key for dictionaries) on an existing object.
func (r *Runner) extendedAssign(identifier, name string, value any) (bool, error) {
	if !strings.Contains(name, ".") {
		return false, nil
	}
	if _, exists := r.scopes.Get(name); exists {
		return false, nil
	}
	i := strings.LastIndex(name, ".")
	base, attr := strings.TrimSpace(name[:i]), strings.TrimSpace(name[i+1:])
	obj, err := r.res.ReplaceScalar("${" + base + "}")
	if err != nil {
		return false, nil
	}
	switch obj.(type) {
	case string, int64, float64, bool:
		return false, nil
	}
	if !validExtendedAttr.MatchString(attr) {
		return false, nil
	}
	full := identifier + "{" + name + "}"
	if identifier == "@" {
		items, lerr := listLike(value)
		if lerr != nil {
			return true, failf("Setting '%s' failed: Expected list-like value, got %s.", full, typeNameRF(value))
		}
		value = pyexpr.NewList(items...)
	}
	if identifier == "&" {
		if _, isDict := value.(*pyexpr.Dict); !isDict {
			return true, failf("Setting '%s' failed: Expected dictionary-like value, got %s.", full, typeNameRF(value))
		}
	}
	switch o := obj.(type) {
	case *pyexpr.Dict:
		o.Set(attr, value)
	case interface{ SetAttr(string, any) error }:
		if err := o.SetAttr(attr, value); err != nil {
			return true, failf("Setting '%s' failed: %s", full, errorText(err))
		}
	default:
		return true, failf("Setting '%s' failed: AttributeError: '%s' object has no attribute '%s'", full, pyexpr.TypeName(obj), attr)
	}
	r.Log("INFO", fmt.Sprintf("%s = %s", full, pyexpr.Str(value)), false)
	return true, nil
}

// returnValues is UserKeywordRunner._handle_return_value: values are resolved
// as a list; a single value is returned as such unless a list variable was
// used.
func (r *Runner) returnValues(raw []string) ([]any, bool, error) {
	listRet := false
	for _, v := range raw {
		listRet = listRet || isListVariable(v)
	}
	vals, err := r.res.ReplaceList(raw)
	if err != nil {
		return nil, false, failf("Replacing variables from keyword return value failed: %s", err.Error())
	}
	return vals, listRet, nil
}

// typeNameRF is robot.utils.type_name used in assignment errors.
func typeNameRF(v any) string {
	switch x := v.(type) {
	case string:
		return "string"
	case int64:
		return "integer"
	case float64:
		return "float"
	case bool:
		return "boolean"
	case nil:
		return "None"
	case *pyexpr.Dict:
		if x.Dot {
			return "DotDict"
		}
		return "dictionary"
	case interface{ RFTypeName() string }:
		return x.RFTypeName()
	}
	return strings.Trim(pyexpr.TypeName(v), "_")
}

func errorText(err error) string {
	if f, ok := err.(interface{ Text() string }); ok {
		return f.Text()
	}
	return err.Error()
}

// assignSlice implements ${list}[start:end] = values.
func (r *Runner) assignSlice(l *pyexpr.List, index string, value any, name string) error {
	parts := strings.Split(index, ":")
	prefix := fmt.Sprintf("Setting value to list variable '%s' at index [%s] failed: TypeError: ", name, index)
	if len(parts) > 2 {
		return failf("%slist indices must be integers or slices, not str", prefix)
	}
	n := len(l.Items)
	bound := func(s string, def int) (int, error) {
		if strings.TrimSpace(s) == "" {
			return def, nil
		}
		var v int
		if _, err := fmt.Sscan(s, &v); err != nil {
			return 0, err
		}
		if v < 0 {
			v += n
		}
		return max(0, min(v, n)), nil
	}
	start, err1 := bound(parts[0], 0)
	end, err2 := bound(parts[1], n)
	if err1 != nil || err2 != nil {
		return failf("%slist indices must be integers or slices, not str", prefix)
	}
	if end < start {
		end = start
	}
	items, err := listLike(value)
	if err != nil {
		return failf("%smust assign iterable to extended slice", prefix)
	}
	out := append(append(append([]any{}, l.Items[:start]...), items...), l.Items[end:]...)
	l.Items = out
	return nil
}
