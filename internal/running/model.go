// Package running builds executable suites from parsed Robot Framework
// sources and executes them natively.
package running

import (
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"sort"
	"strings"
	"unicode"

	"github.com/samautomateai/gorobot/internal/syntax"
	"github.com/samautomateai/gorobot/internal/variables"
)

// Step is one executable body item.
type Step struct {
	Kind     string // KEYWORD, IF, FOR, WHILE, TRY, GROUP, RETURN, BREAK, CONTINUE, VAR, ERROR
	Name     string
	Args     []string
	Assign   []string
	Line     int
	Body     []Step
	Branches []Branch
	Error    string
}

// Branch is an IF/ELSE IF/ELSE or TRY/EXCEPT/ELSE/FINALLY branch.
type Branch struct {
	Kind string
	Args []string
	Body []Step
	Line int
}

// Fixture is a setup or teardown call.
type Fixture struct {
	Name string
	Args []string
	Line int
}

// Test is an executable test or task.
type Test struct {
	Name     string
	Doc      string
	Metadata [][2]string
	Tags     []string
	Setup    *Fixture
	Teardown *Fixture
	// SetupSet/TeardownSet record an explicit [Setup]/[Teardown] (possibly NONE).
	SetupSet, TeardownSet bool
	Template              string
	TemplateSet           bool
	Timeout               string
	Body                  []Step
	Line                  int
	Error                 string
}

// UserKeyword is a keyword implemented in Robot Framework syntax.
type UserKeyword struct {
	Name     string
	Doc      string
	Args     []string
	Tags     []string
	Setup    *Fixture
	Teardown *Fixture
	Return   []string
	Timeout  string
	Body     []Step
	Line     int
	Source   string
	Owner    string
	Error    string
	emb      *EmbeddedArgs
}

// Import is a Library, Resource or Variables import.
type Import struct {
	Kind  string
	Name  string
	Args  []string
	Alias string
	Line  int
}

// ResourceFile holds keywords, imports and variables of one file.
type ResourceFile struct {
	Source    string
	Name      string
	Doc       string
	Keywords  []*UserKeyword
	Imports   []Import
	Variables []syntax.Instruction
	Errors    []string
}

// Suite is an executable suite built from a file or directory.
type Suite struct {
	Name          string
	Source        string
	Doc           string
	Metadata      [][2]string
	Setup         *Fixture
	Teardown      *Fixture
	TestSetup     *Fixture
	TestTeardown  *Fixture
	TestTemplate  string
	TestTimeout   string
	TestTags      []string
	DefaultTags   []string
	KeywordTags   []string
	Tests         []*Test
	Suites        []*Suite
	Resource      *ResourceFile
	RPA           bool
	Parent        *Suite
	ID            string
	InitFile      string
	ParsingErrors []string
}

// LongName returns the dotted full name.
func (s *Suite) LongName() string {
	if s.Parent == nil {
		return s.Name
	}
	return s.Parent.LongName() + "." + s.Name
}

// TestCount returns the number of tests in this suite and its children.
func (s *Suite) TestCount() int {
	n := len(s.Tests)
	for _, c := range s.Suites {
		n += c.TestCount()
	}
	return n
}

// NameFromPath mirrors Robot Framework's suite naming rules.
func NameFromPath(path string) string {
	base := filepath.Base(path)
	if st, err := os.Stat(path); err != nil || !st.IsDir() {
		base = strings.TrimSuffix(base, filepath.Ext(base))
	}
	if i := strings.Index(base, "__"); i >= 0 && base[i+2:] != "" {
		base = base[i+2:]
	}
	name := strings.TrimSpace(strings.ReplaceAll(base, "_", " "))
	if name == strings.ToLower(name) && name != strings.ToUpper(name) {
		return title(name)
	}
	return name
}

func title(s string) string {
	var b strings.Builder
	prev := false
	for _, r := range s {
		if unicode.IsLetter(r) {
			if prev {
				b.WriteRune(unicode.ToLower(r))
			} else {
				b.WriteRune(unicode.ToUpper(r))
			}
			prev = true
		} else {
			b.WriteRune(r)
			prev = false
		}
	}
	return b.String()
}

// BuildOptions control suite discovery.
type BuildOptions struct {
	Extensions []string // defaults to .robot
	Name       string   // overrides top-level suite name
	RPA        *bool
}

// Build creates a suite tree from one or more paths.
func Build(paths []string, opts BuildOptions) (*Suite, error) {
	if len(opts.Extensions) == 0 {
		opts.Extensions = []string{".robot"}
	}
	var root *Suite
	if len(paths) == 1 {
		s, err := buildPath(paths[0], opts, true)
		if err != nil {
			return nil, err
		}
		root = s
	} else {
		root = &Suite{Resource: &ResourceFile{}}
		var names []string
		for _, p := range paths {
			s, err := buildPath(p, opts, true)
			if err != nil {
				return nil, err
			}
			s.Parent = root
			root.Suites = append(root.Suites, s)
			names = append(names, s.Name)
		}
		root.Name = strings.Join(names, " & ")
	}
	if root == nil || root.TestCount() == 0 {
		name := strings.Join(paths, ", ")
		if root != nil {
			name = root.Name
		}
		return nil, dataErrorf("Suite '%s' contains no tests or tasks.", name)
	}
	if opts.Name != "" {
		root.Name = opts.Name
	}
	if opts.RPA != nil {
		setRPA(root, *opts.RPA)
	}
	assignIDs(root, "s1")
	inherit(root)
	return root, nil
}

// inherit propagates initialization-file test defaults to child suites.
func inherit(s *Suite) {
	for _, c := range s.Suites {
		c.TestTags = append(append([]string{}, s.TestTags...), c.TestTags...)
		if c.TestSetup == nil {
			c.TestSetup = s.TestSetup
		}
		if c.TestTeardown == nil {
			c.TestTeardown = s.TestTeardown
		}
		if c.TestTimeout == "" {
			c.TestTimeout = s.TestTimeout
		}
		inherit(c)
	}
}

func setRPA(s *Suite, rpa bool) {
	s.RPA = rpa
	for _, c := range s.Suites {
		setRPA(c, rpa)
	}
}

func assignIDs(s *Suite, id string) {
	s.ID = id
	for i, c := range s.Suites {
		c.Parent = s
		assignIDs(c, fmt.Sprintf("%s-s%d", id, i+1))
	}
}

func hasExt(path string, exts []string) bool {
	ext := strings.ToLower(filepath.Ext(path))
	for _, e := range exts {
		if ext == strings.ToLower(e) {
			return true
		}
	}
	return false
}

func buildPath(path string, opts BuildOptions, top bool) (*Suite, error) {
	st, err := os.Stat(path)
	if err != nil {
		return nil, dataErrorf("Parsing '%s' failed: File or directory to execute does not exist.", path)
	}
	abs, _ := filepath.Abs(path)
	if !st.IsDir() {
		return BuildFile(abs)
	}
	suite := &Suite{Name: NameFromPath(abs), Source: abs, Resource: &ResourceFile{Source: abs}}
	entries, err := os.ReadDir(abs)
	if err != nil {
		return nil, err
	}
	sort.Slice(entries, func(i, j int) bool { return strings.ToLower(entries[i].Name()) < strings.ToLower(entries[j].Name()) })
	for _, e := range entries {
		name := e.Name()
		if !e.IsDir() && strings.HasPrefix(strings.ToLower(name), "__init__.") && (hasExt(name, opts.Extensions) || strings.EqualFold(filepath.Ext(name), ".robot")) {
			if err := applyInit(suite, filepath.Join(abs, name)); err != nil {
				return nil, err
			}
		}
	}
	for _, e := range entries {
		name := e.Name()
		full := filepath.Join(abs, name)
		if strings.HasPrefix(name, ".") || strings.HasPrefix(name, "_") && !strings.HasPrefix(strings.ToLower(name), "__init__.") {
			continue
		}
		if !e.IsDir() && strings.HasPrefix(strings.ToLower(name), "__init__.") {
			continue
		}
		if e.IsDir() {
			child, err := buildPath(full, opts, false)
			if err != nil {
				return nil, err
			}
			if child.TestCount() > 0 {
				child.Parent = suite
				suite.Suites = append(suite.Suites, child)
			}
			continue
		}
		if !hasExt(name, opts.Extensions) {
			continue
		}
		child, err := BuildFile(full)
		if err != nil {
			return nil, err
		}
		if child.TestCount() > 0 {
			child.Parent = suite
			suite.Suites = append(suite.Suites, child)
		}
	}
	_ = top
	return suite, nil
}

func applyInit(suite *Suite, path string) error {
	raw, err := os.ReadFile(path)
	if err != nil {
		return err
	}
	init, err := parseFile(path, string(raw), "init")
	if err != nil {
		return err
	}
	init.Name = suite.Name
	if init.Resource != nil {
		init.Resource.Source = path
	}
	init.Source = suite.Source
	init.InitFile = path
	*suite = *init
	return nil
}

// BuildFile parses a single suite file.
func BuildFile(path string) (*Suite, error) {
	raw, err := os.ReadFile(path)
	if err != nil {
		return nil, dataErrorf("Parsing '%s' failed: %v", path, err)
	}
	return parseFile(path, string(raw), "suite")
}

// ParseSuite parses suite source text (used by tests and tools).
func ParseSuite(path, source string) (*Suite, error) { return parseFile(path, source, "suite") }

// ParseResource parses a resource file.
func ParseResource(path, source string) (*ResourceFile, error) {
	s, err := parseFile(path, source, "resource")
	if err != nil {
		return nil, err
	}
	return s.Resource, nil
}

func replaceCurdir(source, path string) string {
	if !strings.Contains(source, "${CURDIR}") {
		return source
	}
	dir := filepath.Dir(path)
	return strings.ReplaceAll(source, "${CURDIR}", strings.ReplaceAll(dir, `\`, `\\`))
}

func parseFile(path, source, kind string) (*Suite, error) {
	source = replaceCurdir(source, path)
	doc, err := syntax.Parse(source)
	if err != nil {
		return nil, dataErrorf("Parsing '%s' failed: %v", path, err)
	}
	suite := &Suite{Name: NameFromPath(path), Source: path, Resource: &ResourceFile{Source: path, Name: strings.TrimSuffix(filepath.Base(path), filepath.Ext(path))}}
	for _, sec := range doc.Sections {
		if sec.Kind == "invalid" {
			header := sec.Header.Cells[0].Text
			valid := "'Settings', 'Variables', 'Test Cases', 'Tasks', 'Keywords' and 'Comments'"
			if kind != "suite" {
				valid = "'Settings', 'Variables', 'Keywords' and 'Comments'"
			}
			msg := fmt.Sprintf("Error in file '%s' on line %d: Unrecognized section header '%s'. Valid sections: %s.", path, sec.Header.Line, header, valid)
			if kind == "resource" {
				// Resource files are parsed with raise_on_invalid_header.
				return nil, &ExecError{Message: msg, Syntax: true}
			}
			suite.Resource.Errors = append(suite.Resource.Errors, msg)
			continue
		}
		if sec.Kind == "tasks" {
			suite.RPA = true
		}
		if (sec.Kind == "tests" || sec.Kind == "tasks") && kind != "suite" {
			what := "Resource file"
			if kind == "init" {
				what = "Initialization file"
			}
			return nil, dataErrorf("Parsing '%s' failed: %s with '%s' section is invalid.", path, what, strings.Trim(sec.Header.Cells[0].Text, "* "))
		}
	}
	model, err := syntax.BuildModelLenient(doc)
	if err != nil {
		return nil, dataErrorf("Parsing '%s' failed: %v", path, err)
	}
	for _, e := range doc.Errors {
		suite.Resource.Errors = append(suite.Resource.Errors, fmt.Sprintf("Error in file '%s' on line %d: %s", path, e.Line, e.Message))
	}
	applySettings(suite, model.Settings, kind)
	suite.Resource.Variables = model.Variables
	seen := map[string]*UserKeyword{}
	for _, def := range model.Keywords {
		if strings.TrimSpace(def.Name) == "" {
			suite.Resource.Errors = append(suite.Resource.Errors, fmt.Sprintf("Error in file '%s' on line %d: Creating keyword '' failed: User keyword name cannot be empty.", path, def.Line))
			continue
		}
		kw := buildKeyword(def, path, suite.Resource.Name)
		// KeywordBuilder: Keyword Tags first, then own [Tags] where -pattern
		// removes tags.
		kw.Tags = addTags(normalizeTags(suite.KeywordTags), kw.Tags, true)
		if _, err := UserSpec(kw.Args); err != nil && kw.Error == "" {
			// KeywordBuilder.visit_Arguments reports and stores the error.
			kw.Error = err.Error()
			suite.Resource.Errors = append(suite.Resource.Errors, fmt.Sprintf("Error in file '%s' on line %d: Creating keyword '%s' failed: %s", path, def.Line, kw.Name, kw.Error))
		}
		if kw.emb == nil {
			// KeywordBuilder._handle_duplicates: the first definition stays
			// but fails when used; later ones are dropped.
			if first, ok := seen[normName(kw.Name)]; ok {
				msg := "Keyword with same name defined multiple times."
				first.Error = msg
				suite.Resource.Errors = append(suite.Resource.Errors, fmt.Sprintf("Error in file '%s' on line %d: Creating keyword '%s' failed: %s", path, def.Line, kw.Name, msg))
				continue
			}
			seen[normName(kw.Name)] = kw
		}
		suite.Resource.Keywords = append(suite.Resource.Keywords, kw)
	}
	for _, def := range model.Tests {
		suite.Tests = append(suite.Tests, buildTest(def))
	}
	return suite, nil
}

func fixture(args []string, line int) *Fixture {
	if len(args) == 0 || strings.EqualFold(args[0], "NONE") || args[0] == "" {
		return nil
	}
	return &Fixture{Name: args[0], Args: args[1:], Line: line}
}

func applySettings(s *Suite, settings []syntax.Instruction, kind string) {
	checker := newSettingChecker(fileSettingsContext(kind))
	for _, in := range settings {
		args := in.Arguments
		name, msg := checker.check(in)
		if msg != "" {
			s.Resource.Errors = append(s.Resource.Errors, fmt.Sprintf("Error in file '%s' on line %d: %s", s.Source, in.Line, msg))
			continue
		}
		switch strings.ToLower(name) {
		case "documentation":
			s.Doc = joinDoc(args, in.RowBreaks)
			s.Resource.Doc = s.Doc
		case "metadata":
			if len(args) > 0 {
				s.Metadata = append(s.Metadata, [2]string{args[0], strings.Join(args[1:], " ")})
			}
		case "name":
			if len(args) > 0 {
				s.Name = strings.Join(args, " ")
			}
		case "suite setup":
			s.Setup = fixture(args, in.Line)
		case "suite teardown":
			s.Teardown = fixture(args, in.Line)
		case "test setup", "task setup":
			s.TestSetup = fixture(args, in.Line)
		case "test teardown", "task teardown":
			s.TestTeardown = fixture(args, in.Line)
		case "test template", "task template":
			if len(args) > 0 && !strings.EqualFold(args[0], "NONE") {
				s.TestTemplate = args[0]
			}
		case "test timeout", "task timeout":
			if len(args) > 0 {
				s.TestTimeout = args[0]
			}
		case "test tags", "task tags", "force tags":
			s.TestTags = append(s.TestTags, args...)
		case "default tags":
			s.DefaultTags = append(s.DefaultTags, args...)
		case "keyword tags":
			s.KeywordTags = append(s.KeywordTags, args...)
		case "library", "resource", "variables":
			imp := Import{Kind: name, Line: in.Line}
			if len(args) == 0 {
				s.Resource.Errors = append(s.Resource.Errors, fmt.Sprintf("Error in file '%s' on line %d: %s setting requires value.", s.Source, in.Line, imp.Kind))
				continue
			}
			imp.Name = args[0]
			rest := args[1:]
			if imp.Kind == "Library" && len(rest) >= 2 && (rest[len(rest)-2] == "AS" || rest[len(rest)-2] == "WITH NAME") {
				imp.Alias = rest[len(rest)-1]
				rest = rest[:len(rest)-2]
			}
			imp.Args = rest
			s.Resource.Imports = append(s.Resource.Imports, imp)
		}
	}
}

// settingStep is the ERROR step Robot Framework creates for an invalid
// setting in a test or keyword body.
func settingStep(in syntax.Instruction, msg string) Step {
	return Step{Kind: "ERROR", Name: in.Name, Args: in.Arguments, Line: in.Line, Error: msg}
}

func buildTest(def syntax.Definition) *Test {
	t := &Test{Name: def.Name, Line: def.Line}
	checker := newSettingChecker(testSettings)
	for _, n := range def.Tree {
		in := n.Instruction
		if in.Kind != "setting" {
			t.Body = append(t.Body, convertNode(n))
			continue
		}
		name, msg := checker.check(in)
		if msg != "" {
			t.Body = append(t.Body, settingStep(in, msg))
			continue
		}
		switch strings.ToLower(name) {
		case "metadata":
			if len(in.Arguments) > 0 {
				t.Metadata = append(t.Metadata, [2]string{in.Arguments[0], strings.Join(in.Arguments[1:], " ")})
			}
		case "documentation":
			t.Doc = joinDoc(in.Arguments, in.RowBreaks)
		case "tags":
			t.Tags = append(t.Tags, in.Arguments...)
			if t.Tags == nil {
				t.Tags = []string{}
			}
		case "setup":
			t.Setup, t.SetupSet = fixture(in.Arguments, in.Line), true
		case "teardown":
			t.Teardown, t.TeardownSet = fixture(in.Arguments, in.Line), true
		case "template":
			t.TemplateSet = true
			if len(in.Arguments) > 0 && !strings.EqualFold(in.Arguments[0], "NONE") {
				t.Template = in.Arguments[0]
			}
		case "timeout":
			if len(in.Arguments) > 0 {
				t.Timeout = in.Arguments[0]
			}
		}
	}
	return t
}

func buildKeyword(def syntax.Definition, source, owner string) *UserKeyword {
	k := &UserKeyword{Name: def.Name, Line: def.Line, Source: source, Owner: owner}
	checker := newSettingChecker(keywordSettings)
	for _, n := range def.Tree {
		in := n.Instruction
		if in.Kind != "setting" {
			k.Body = append(k.Body, convertNode(n))
			continue
		}
		name, msg := checker.check(in)
		if msg != "" {
			k.Body = append(k.Body, settingStep(in, msg))
			continue
		}
		switch strings.ToLower(name) {
		case "documentation":
			k.Doc = joinDoc(in.Arguments, in.RowBreaks)
		case "arguments":
			k.Args = append(k.Args, in.Arguments...)
		case "tags":
			k.Tags = append(k.Tags, in.Arguments...)
		case "setup":
			k.Setup = fixture(in.Arguments, in.Line)
		case "teardown":
			k.Teardown = fixture(in.Arguments, in.Line)
		case "return":
			k.Return = in.Arguments
		case "timeout":
			if len(in.Arguments) > 0 {
				k.Timeout = in.Arguments[0]
			}
		}
	}
	if strings.Contains(k.Name, "${") {
		k.compileEmbedded()
	}
	return k
}

func (k *UserKeyword) compileEmbedded() {
	e, err := ParseEmbedded(k.Name)
	if err != nil {
		k.Error = err.Error()
		return
	}
	k.emb = e
}

// Embedded returns the embedded argument values if name matches.
func (k *UserKeyword) Embedded(name string) ([]string, bool) {
	if k.emb == nil {
		return nil, false
	}
	return k.emb.Parse(name)
}

func convertBody(nodes []syntax.Node) []Step {
	var steps []Step
	for _, n := range nodes {
		steps = append(steps, convertNode(n))
	}
	return steps
}

func convertNode(n syntax.Node) Step {
	in := n.Instruction
	st := Step{Name: in.Name, Args: in.Arguments, Assign: in.Assignments, Line: in.Line}
	if len(n.Errors) > 0 {
		st.Kind = "ERROR"
		st.Error = formatErrors(n.Errors)
		return st
	}
	if in.Kind == "setting" {
		st.Kind = "ERROR"
		st.Error = fmt.Sprintf("Non-existing setting '%s'.", strings.Trim(in.Name, "[]"))
		return st
	}
	if in.Kind != "control" {
		st.Kind = "KEYWORD"
		return st
	}
	switch in.Name {
	case "IF":
		if len(in.Arguments) > 1 || len(in.Assignments) > 0 {
			return inlineIf(in)
		}
		st.Kind = "IF"
		st.Branches = append(st.Branches, Branch{Kind: "IF", Args: in.Arguments, Body: convertBody(n.Body), Line: in.Line})
		for _, b := range n.Branches {
			st.Branches = append(st.Branches, Branch{Kind: b.Instruction.Name, Args: b.Instruction.Arguments, Body: convertBody(b.Body), Line: b.Instruction.Line})
		}
		if n.EndLine == 0 {
			st.Kind, st.Error = "ERROR", "IF must have closing END."
		}
	case "TRY":
		st.Kind = "TRY"
		st.Branches = append(st.Branches, Branch{Kind: "TRY", Body: convertBody(n.Body), Line: in.Line})
		for _, b := range n.Branches {
			st.Branches = append(st.Branches, Branch{Kind: b.Instruction.Name, Args: b.Instruction.Arguments, Body: convertBody(b.Body), Line: b.Instruction.Line})
		}
	case "FOR", "WHILE", "GROUP":
		st.Kind = in.Name
		st.Body = convertBody(n.Body)
	case "RETURN", "BREAK", "CONTINUE", "VAR":
		st.Kind = in.Name
	default:
		st.Kind = "ERROR"
		st.Error = fmt.Sprintf("Unexpected %s.", in.Name)
	}
	return st
}

type inlineBranch struct {
	kind    string
	cond    []string
	hasCond bool
	call    []string
}

// splitInlineIf is InlineIfLexer._split: branches with their condition and
// body tokens.
func splitInlineIf(args []string) []inlineBranch {
	branches := []inlineBranch{{kind: "IF"}}
	cur := &branches[0]
	expectCond := true
	for i, a := range args {
		if !expectCond && len(cur.call) == 0 && a == "IF" {
			// A nested inline IF owns the rest of the statement.
			cur.call = append(cur.call, args[i:]...)
			break
		}
		switch {
		case expectCond:
			cur.cond, cur.hasCond = []string{a}, true
			expectCond = false
		case strings.Join(strings.Fields(a), " ") == "ELSE IF":
			branches = append(branches, inlineBranch{kind: "ELSE IF"})
			cur = &branches[len(branches)-1]
			expectCond = true
		case a == "ELSE":
			branches = append(branches, inlineBranch{kind: "ELSE"})
			cur = &branches[len(branches)-1]
		default:
			cur.call = append(cur.call, a)
		}
	}
	return branches
}

func inlineIf(in syntax.Instruction) Step {
	branches := splitInlineIf(in.Arguments)
	// Errors in the order the running builder collects them: per branch
	// the header errors, then the block errors; the first branch also
	// validates the structure and the inline IF rules.
	var errs []string
	for i, br := range branches {
		if br.kind != "ELSE" && !br.hasCond {
			errs = append(errs, br.kind+" must have a condition.")
		}
		if len(br.call) == 0 {
			errs = append(errs, br.kind+" branch cannot be empty.")
		}
		if i > 0 {
			continue
		}
		elseSeen := false
		var structure []string
		for _, o := range branches[1:] {
			if elseSeen {
				msg := "ELSE IF not allowed after ELSE."
				if o.kind == "ELSE" {
					msg = "Only one ELSE allowed."
				}
				if !slices.Contains(structure, msg) {
					structure = append(structure, msg)
				}
			}
			elseSeen = elseSeen || o.kind == "ELSE"
		}
		errs = append(errs, structure...)
		for _, o := range branches {
			if len(o.call) == 0 {
				continue
			}
			if len(in.Assignments) > 0 && controlWord(o.call[0]) {
				errs = append(errs, "Inline IF with assignment can only contain keyword calls.")
			}
			if IsAssignTarget(o.call[0]) {
				errs = append(errs, "Inline IF branches cannot contain assignments.")
			}
			if o.call[0] == "IF" {
				errs = append(errs, "Inline IF cannot be nested.")
			}
		}
	}
	if len(errs) > 0 {
		return Step{Kind: "ERROR", Line: in.Line, Error: formatErrors(errs)}
	}
	st := Step{Kind: "IF", Name: "IF", Line: in.Line, Assign: in.Assignments}
	for _, br := range branches {
		inner := Step{Kind: "KEYWORD", Name: br.call[0], Args: br.call[1:], Assign: in.Assignments, Line: in.Line}
		switch br.call[0] {
		case "RETURN", "BREAK", "CONTINUE", "VAR":
			inner.Kind = br.call[0]
			inner.Assign = nil
		}
		st.Branches = append(st.Branches, Branch{Kind: br.kind, Args: br.cond, Body: []Step{inner}, Line: in.Line})
	}
	return st
}

// IsAssignTarget reports whether s is an assignment target.
func IsAssignTarget(s string) bool { return variables.IsAssign(s, true) }

// joinDoc joins documentation cells with spaces and rows with newlines
// (an empty continuation row yields an empty line).
func joinDoc(args []string, breaks []int) string {
	var b strings.Builder
	for i, a := range args {
		if i > 0 {
			n := 0
			for _, br := range breaks {
				if br == i {
					n++
				}
			}
			switch {
			case n == 0:
				b.WriteString(" ")
			case strings.HasSuffix(args[i-1], "\\n"):
				b.WriteString(strings.Repeat("\n", n-1))
			default:
				b.WriteString(strings.Repeat("\n", n))
			}
		}
		b.WriteString(a)
	}
	return b.String()
}

// formatErrors is format_error from Robot Framework's running builder.
func formatErrors(errs []string) string {
	if len(errs) == 1 {
		return errs[0]
	}
	return strings.Join(append([]string{"Multiple errors:"}, errs...), "\n- ")
}

func controlWord(s string) bool {
	switch s {
	case "RETURN", "BREAK", "CONTINUE", "VAR", "GROUP", "FOR", "WHILE", "TRY", "END", "ELSE", "ELSE IF", "EXCEPT", "FINALLY":
		return true
	}
	return false
}
