package variables

import (
	"fmt"
	"os"
	"strconv"
	"strings"

	"github.com/samautomateai/gorobot/internal/pyexpr"
)

// Store is a case, space and underscore insensitive variable store.
type Store struct {
	data map[string]entry
}

type entry struct {
	name  string
	value any
}

// NewStore returns an empty store.
func NewStore() *Store { return &Store{data: map[string]entry{}} }

// Set stores a value under a bare (undecorated) name.
func (s *Store) Set(name string, value any) {
	s.data[Normalize(name)] = entry{name: name, value: value}
}

// Get returns a value by bare name.
func (s *Store) Get(name string) (any, bool) {
	e, ok := s.data[Normalize(name)]
	return e.value, ok
}

// Delete removes a bare name.
func (s *Store) Delete(name string) { delete(s.data, Normalize(name)) }

// Names returns stored names in their original form.
func (s *Store) Names() []string {
	out := make([]string, 0, len(s.data))
	for _, e := range s.data {
		out = append(out, e.name)
	}
	return out
}

// Copy returns a shallow copy.
func (s *Store) Copy() *Store {
	c := NewStore()
	for k, v := range s.data {
		c.data[k] = v
	}
	return c
}

// Scopes implements Robot Framework global, suite, test and local scopes.
type Scopes struct {
	Global *Store
	suites []*Store
	test   *Store
	frames []*Store
	// suiteBases holds the first frame index of each active suite.
	suiteBases []int
	// inherited holds, per suite, variables propagated to child suites.
	inherited []*Store
	testBase  int
	// suiteLocals holds, per suite, test variables set on suite level
	// (outside tests) and the suite values they replaced, which tests see.
	suiteLocals []map[string]suiteLocal
	// kwSets holds, per local frame, keyword variables (SetKeyword) that
	// keywords started from that frame inherit (SetVariables.set_keyword).
	kwSets map[*Store]*Store
}

type suiteLocal struct {
	prev any
	has  bool
}

// NewScopes creates scopes with built-in variables populated.
func NewScopes() *Scopes {
	g := NewStore()
	sep := string(os.PathSeparator)
	g.Set("/", sep)
	g.Set(":", string(os.PathListSeparator))
	g.Set("\\n", "\n")
	g.Set("SPACE", " ")
	g.Set("True", true)
	g.Set("False", false)
	g.Set("None", nil)
	g.Set("null", nil)
	g.Set("TEMPDIR", os.TempDir())
	if wd, err := os.Getwd(); err == nil {
		g.Set("EXECDIR", wd)
	}
	return &Scopes{Global: g, frames: []*Store{NewStore()}}
}

// Current returns the store that receives local assignments.
func (s *Scopes) Current() *Store { return s.frames[len(s.frames)-1] }

// StartSuite enters a suite scope.
func (s *Scopes) StartSuite() {
	suite, inherit := NewStore(), NewStore()
	if n := len(s.inherited); n > 0 {
		inherit = s.inherited[n-1].Copy()
		suite = inherit.Copy()
	}
	s.inherited = append(s.inherited, inherit)
	s.suiteLocals = append(s.suiteLocals, map[string]suiteLocal{})
	s.suites = append(s.suites, suite)
	s.suiteBases = append(s.suiteBases, len(s.frames))
	s.frames = append(s.frames, NewStore())
}

// EndSuite leaves the current suite scope.
func (s *Scopes) EndSuite() {
	s.suites = s.suites[:len(s.suites)-1]
	s.inherited = s.inherited[:len(s.inherited)-1]
	s.suiteLocals = s.suiteLocals[:len(s.suiteLocals)-1]
	s.frames = s.frames[:s.suiteBases[len(s.suiteBases)-1]]
	s.suiteBases = s.suiteBases[:len(s.suiteBases)-1]
}

// StartTest enters a test scope.
func (s *Scopes) StartTest() {
	s.test = NewStore()
	s.testBase = len(s.frames)
	s.frames = append(s.frames, NewStore())
}

// EndTest leaves the test scope.
func (s *Scopes) EndTest() {
	s.test = nil
	s.frames = s.frames[:s.testBase]
}

// StartKeyword enters a new local scope for a user keyword.
func (s *Scopes) StartKeyword() {
	frame := NewStore()
	if set := s.kwSets[s.Current()]; set != nil {
		for k, e := range set.data {
			frame.data[k] = e
		}
		s.kwSets[frame] = set.Copy()
	}
	s.frames = append(s.frames, frame)
}

// SetKeyword assigns in the current local scope so that keywords started
// from it see the variable too (VariableScopes.set_keyword).
func (s *Scopes) SetKeyword(name string, v any) {
	cur := s.Current()
	cur.Set(name, v)
	if s.kwSets == nil {
		s.kwSets = map[*Store]*Store{}
	}
	if s.kwSets[cur] == nil {
		s.kwSets[cur] = NewStore()
	}
	s.kwSets[cur].Set(name, v)
}

// EndKeyword leaves a user keyword scope.
func (s *Scopes) EndKeyword() {
	delete(s.kwSets, s.Current())
	s.frames = s.frames[:len(s.frames)-1]
}

// Suite returns the current suite store (or global outside suites).
func (s *Scopes) Suite() *Store {
	if len(s.suites) == 0 {
		return s.Global
	}
	return s.suites[len(s.suites)-1]
}

// InTest reports whether a test scope is active.
func (s *Scopes) InTest() bool { return s.test != nil }

// Get resolves a bare name: local frame, test, suite, global.
func (s *Scopes) Get(name string) (any, bool) {
	if v, ok := s.Current().Get(name); ok {
		return v, true
	}
	if s.test != nil {
		if v, ok := s.test.Get(name); ok {
			return v, true
		}
	}
	if s.test != nil {
		if local, ok := s.suiteLocal(name); ok {
			return local.prev, local.has
		}
	}
	if len(s.suites) > 0 {
		if v, ok := s.Suite().Get(name); ok {
			return v, true
		}
	}
	return s.Global.Get(name)
}

func (s *Scopes) suiteLocal(name string) (suiteLocal, bool) {
	if n := len(s.suiteLocals); n > 0 {
		local, ok := s.suiteLocals[n-1][Normalize(name)]
		return local, ok
	}
	return suiteLocal{}, false
}

func (s *Scopes) framesSince(base int) []*Store {
	if base > len(s.frames) {
		base = len(s.frames)
	}
	return s.frames[base:]
}

// SetLocal assigns in the current local scope.
func (s *Scopes) SetLocal(name string, v any) { s.Current().Set(name, v) }

// SetTest assigns in the test scope and every active local frame of the test.
func (s *Scopes) SetTest(name string, v any) error {
	if s.test == nil {
		if len(s.suites) == 0 {
			return errf("Cannot set test variable when no test is started.")
		}
		// Set on suite level and remember the replaced suite value, which
		// tests started later still see (VariableScopes.set_test).
		prev, has := s.Suite().Get(name)
		s.SetSuite(name, v)
		s.suiteLocals[len(s.suiteLocals)-1][Normalize(name)] = suiteLocal{prev: prev, has: has}
		return nil
	}
	s.test.Set(name, v)
	for _, f := range s.framesSince(s.testBase) {
		f.Set(name, v)
	}
	return nil
}

// SetSuite assigns in the suite scope and all more-local scopes.
func (s *Scopes) SetSuite(name string, v any) {
	if n := len(s.suiteLocals); n > 0 {
		delete(s.suiteLocals[n-1], Normalize(name))
	}
	s.Suite().Set(name, v)
	if s.test != nil {
		s.test.Set(name, v)
	}
	base := 0
	if len(s.suiteBases) > 0 {
		base = s.suiteBases[len(s.suiteBases)-1]
	}
	for _, f := range s.framesSince(base) {
		f.Set(name, v)
	}
}

// SetTopSuite assigns in the top-level suite scope only (set_suite(top=True)).
func (s *Scopes) SetTopSuite(name string, v any) {
	if len(s.suites) == 0 {
		s.Global.Set(name, v)
		return
	}
	s.suites[0].Set(name, v)
}

// SetSuiteChildren assigns in the suite scope and makes the variable visible
// in child suites started afterwards (Set Suite Variable children=True, VAR scope=SUITES).
func (s *Scopes) SetSuiteChildren(name string, v any) {
	s.SetSuite(name, v)
	if n := len(s.inherited); n > 0 {
		s.inherited[n-1].Set(name, v)
	}
}

// SetGlobal assigns in every scope.
func (s *Scopes) SetGlobal(name string, v any) {
	s.Global.Set(name, v)
	for _, st := range s.suites {
		st.Set(name, v)
	}
	if s.test != nil {
		s.test.Set(name, v)
	}
	for _, f := range s.frames {
		f.Set(name, v)
	}
}

// Error is a variable resolution failure.
type Error struct{ Message string }

func (e *Error) Error() string { return e.Message }

// searchErr is SearchStrict with unclosed variables reported as *Error.
func searchErr(s string, pos int) (Match, bool, error) {
	m, ok, err := SearchStrict(s, pos)
	if err != nil {
		return m, false, &Error{Message: err.Error()}
	}
	return m, ok, nil
}

func errf(format string, args ...any) error { return &Error{Message: fmt.Sprintf(format, args...)} }

// Resolver replaces variables using scopes.
type Resolver struct {
	Scopes *Scopes
	// Import imports modules that the native expression evaluator does not
	// provide (Python modules through the Python provider).
	Import func(name string) (any, error)
}

// lookup is VariableFinder.find for the (already variable-replaced) base
// name of a match: stored, number, empty, inline Python, environment and
// extended variables are tried in that order.
func (r *Resolver) lookup(ident byte, base string) (any, error) {
	name := string(ident) + "{" + base + "}"
	if ident == '%' {
		envName, def, hasDef := strings.Cut(base, "=")
		if v, ok := os.LookupEnv(envName); ok {
			return v, nil
		}
		if hasDef {
			return def, nil
		}
		return nil, notFound(name, envVars(), "Environment variable '"+name+"' not found.")
	}
	if v, ok := r.Scopes.Get(base); ok {
		return v, nil
	}
	if ident == '$' {
		if v, ok := findNumber(base); ok {
			return v, nil
		}
	}
	if strings.EqualFold(strings.ReplaceAll(strings.Join(strings.Fields(base), ""), "_", ""), "empty") {
		switch ident {
		case '$':
			return "", nil
		case '@':
			return &pyexpr.List{Tuple: true}, nil
		case '&':
			return pyexpr.NewDict(), nil
		}
	}
	if strings.HasPrefix(base, "{") && strings.HasSuffix(base, "}") && len(base) >= 2 {
		v, err := EvaluateExpression(strings.TrimSpace(base[1:len(base)-1]), r.Env(), r.Scopes.Visible)
		if err != nil {
			return nil, errf("Resolving variable '%s' failed: %s", name, err.Error())
		}
		return v, nil
	}
	if baseName, ext, ok := splitExtended(base); ok {
		v, err := r.lookup('$', baseName)
		if err != nil {
			return nil, errf("Resolving variable '%s' failed: %s", name, err.Error())
		}
		env := &pyexpr.Env{Names: map[string]any{"_BASE_VAR_": v}}
		res, err := pyexpr.Evaluate("_BASE_VAR_"+ext, env)
		if err != nil {
			return nil, errf("Resolving variable '%s' failed: %s", name, extendedError(err))
		}
		return res, nil
	}
	return nil, notFound(name, r.Scopes.Visible(), "")
}

// extendedError formats an evaluation error like get_error_message():
// syntax errors carry the "(<string>, line 1)" location of eval().
func extendedError(err error) string {
	msg := err.Error()
	if strings.HasPrefix(msg, "SyntaxError: ") && !strings.HasSuffix(msg, "(<string>, line 1)") {
		msg += " (<string>, line 1)"
	}
	return msg
}

// Env returns an expression environment exposing variables via $name.
func (r *Resolver) Env() *pyexpr.Env {
	return &pyexpr.Env{Variable: func(name string) (any, bool) { return r.Scopes.Get(name) }, Import: r.Import}
}

// Resolve returns the value of a single match, applying item access.
func (r *Resolver) Resolve(m Match) (any, error) {
	base, err := r.replaceBase(m.Base)
	if err != nil {
		return nil, err
	}
	v, err := r.lookup(m.Identifier, base)
	if err != nil {
		return nil, err
	}
	name := string(m.Identifier) + "{" + base + "}"
	for _, raw := range m.Items {
		item, err := r.ReplaceScalar(raw)
		if err != nil {
			return nil, err
		}
		v, err = itemAccess(v, item, raw, name)
		if err != nil {
			return nil, err
		}
		name += "[" + raw + "]"
	}
	if len(m.Items) == 0 {
		switch m.Identifier {
		case '@':
			// Replacer._validate_value returns list(value): a new list.
			if ll, ok := v.(pyexpr.ListLike); ok {
				items, listLike, err := ll.AsList()
				if err != nil {
					return nil, errf("Resolving variable '%s' failed: %s", name, err.Error())
				}
				if !listLike {
					return nil, errf("Value of variable '%s' is not list or list-like.", name)
				}
				return pyexpr.NewList(items...), nil
			}
			l, ok := v.(*pyexpr.List)
			if !ok {
				d, isDict := v.(*pyexpr.Dict)
				if !isDict {
					return nil, errf("Value of variable '%s' is not list or list-like.", name)
				}
				return pyexpr.NewList(d.Keys()...), nil
			}
			return pyexpr.NewList(append([]any(nil), l.Items...)...), nil
		case '&':
			if dl, ok := v.(pyexpr.DictLike); ok {
				d, dictLike, err := dl.AsDict()
				if err != nil {
					return nil, errf("Resolving variable '%s' failed: %s", name, err.Error())
				}
				if !dictLike {
					return nil, errf("Value of variable '%s' is not dictionary or dictionary-like.", name)
				}
				v = d
			}
			d, ok := v.(*pyexpr.Dict)
			if !ok {
				return nil, errf("Value of variable '%s' is not dictionary or dictionary-like.", name)
			}
			// DotDict(value): a new dictionary.
			return pyexpr.ToDotDict(d), nil
		}
	}
	return v, nil
}

func itemAccess(v, item any, raw, name string) (any, error) {
	switch x := v.(type) {
	case *pyexpr.Dict:
		res, ok := x.Get(item)
		if !ok {
			return nil, errf("Dictionary '%s' has no key '%s'.", name, pyexpr.Str(item))
		}
		return res, nil
	case *pyexpr.List, string:
		if s, ok := item.(string); ok && strings.Contains(s, ":") {
			var parts [3]any
			for i, p := range strings.SplitN(s, ":", 3) {
				if strings.TrimSpace(p) == "" {
					continue
				}
				n, err := strconv.ParseInt(strings.TrimSpace(p), 10, 64)
				if err != nil {
					return nil, errf("%s '%s' used with invalid index '%s'. To use '[%s]' as a literal value, it needs to be escaped like '\\[%s]'.", kind(v), name, raw, raw, raw)
				}
				parts[i] = n
			}
			return pyexpr.Slice(v, parts[0], parts[1], parts[2])
		}
		idx, ok := item.(int64)
		if !ok {
			s, isStr := item.(string)
			n, err := strconv.ParseInt(strings.TrimSpace(s), 10, 64)
			if !isStr || err != nil {
				return nil, errf("%s '%s' used with invalid index '%s'. To use '[%s]' as a literal value, it needs to be escaped like '\\[%s]'.", kind(v), name, raw, raw, raw)
			}
			idx = n
		}
		res, err := pyexpr.Index(v, idx)
		if err != nil {
			return nil, errf("%s '%s' has no item in index %d.", kind(v), name, idx)
		}
		return res, nil
	}
	return nil, errf("Variable '%s' is %s, which is not subscriptable, and thus accessing item '%s' from it is not possible. To use '[%s]' as a literal value, it needs to be escaped like '\\[%s]'.", name, pyexpr.TypeName(v), raw, raw, raw)
}

func kind(v any) string {
	if _, ok := v.(string); ok {
		return "String"
	}
	return "List"
}

// ReplaceScalar returns the object value when s is a single variable,
// otherwise the string with all variables replaced and escapes removed.
func (r *Resolver) ReplaceScalar(s string) (any, error) {
	m, ok, err := searchErr(s, 0)
	if err != nil {
		return nil, err
	}
	if ok && m.Start == 0 && m.End == len(s) {
		return r.Resolve(m)
	}
	return r.replaceParts(s)
}

// replaceParts is VariableReplacer._replace for strings that are not a single
// variable: when every part is bytes the result is bytes, otherwise parts are
// joined with safe_str.
func (r *Resolver) replaceParts(s string) (any, error) {
	if _, ok, err := searchErr(s, 0); err != nil || !ok {
		if err != nil {
			return nil, err
		}
		return Unescape(s), nil
	}
	var parts []any
	pos := 0
	for {
		m, ok, err := searchErr(s, pos)
		if err != nil {
			return nil, err
		}
		if !ok {
			if pos < len(s) {
				parts = append(parts, Unescape(s[pos:]))
			}
			break
		}
		if m.Start > pos {
			parts = append(parts, Unescape(s[pos:m.Start]))
		}
		v, err := r.Resolve(m)
		if err != nil {
			return "", err
		}
		parts = append(parts, v)
		pos = m.End
	}
	allBytes := len(parts) > 0
	for _, p := range parts {
		if _, ok := p.([]byte); !ok {
			allBytes = false
		}
	}
	if allBytes {
		var out []byte
		for _, p := range parts {
			out = append(out, p.([]byte)...)
		}
		return out, nil
	}
	var b strings.Builder
	for _, p := range parts {
		b.WriteString(SafeStr(p))
	}
	return b.String(), nil
}

// ReplaceStringIgnoreErrors is replace_string(..., ignore_errors=True):
// variables that cannot be resolved are kept as they are written.
func (r *Resolver) ReplaceStringIgnoreErrors(s string) string {
	var b strings.Builder
	pos := 0
	for {
		m, ok := Search(s, pos)
		if !ok {
			b.WriteString(Unescape(s[pos:]))
			return SafeStr(b.String())
		}
		b.WriteString(Unescape(s[pos:m.Start]))
		v, err := r.Resolve(m)
		if err != nil {
			b.WriteString(Unescape(s[m.Start:m.End]))
		} else {
			b.WriteString(SafeStr(v))
		}
		pos = m.End
	}
}

// ReplaceString replaces all variables in s; the result is always a string
// (replace_string followed by safe_str).
func (r *Resolver) ReplaceString(s string) (string, error) {
	v, err := r.ReplaceScalar(s)
	if err != nil {
		return "", err
	}
	return SafeStr(v), nil
}

// SafeStr is robot.utils.safe_str: bytes map each byte to the code point
// with the same ordinal (latin-1); other values use str().
func SafeStr(v any) string {
	if b, ok := v.([]byte); ok {
		runes := make([]rune, len(b))
		for i, c := range b {
			runes[i] = rune(c)
		}
		return pyexpr.NFC(string(runes))
	}
	return pyexpr.NFC(pyexpr.Str(v))
}

// ReplaceList expands an argument list: @{list} items are spread and
// everything else is replaced as a scalar.
func (r *Resolver) ReplaceList(items []string) ([]any, error) {
	var out []any
	for _, it := range items {
		m, ok := Search(it, 0)
		if ok && m.Start == 0 && m.End == len(it) && m.Identifier == '@' {
			v, err := r.Resolve(m)
			if err != nil {
				return nil, err
			}
			l, isList := v.(*pyexpr.List)
			if !isList {
				return nil, errf("Value of variable '%s' is not list or list-like.", m.Full())
			}
			out = append(out, l.Items...)
			continue
		}
		v, err := r.ReplaceScalar(it)
		if err != nil {
			return nil, err
		}
		out = append(out, v)
	}
	return out, nil
}

// Inherited returns a copy of the variables current child suites inherit.
func (s *Scopes) Inherited() *Store {
	if n := len(s.inherited); n > 0 {
		return s.inherited[n-1].Copy()
	}
	return NewStore()
}

// SeedInherited makes st the inherited variables for the next started suite
// (used by parallel workers that start from a parent suite's state).
func (s *Scopes) SeedInherited(st *Store) { s.inherited = append(s.inherited, st) }

// replaceBase is VariableMatch.resolve_base: variables in the base are
// replaced, but only escapes before variable syntax or curly braces are
// removed (unescape_variable_syntax), so ${{ 'a\nb' }} keeps "\n".
func (r *Resolver) replaceBase(s string) (string, error) {
	var b strings.Builder
	pos := 0
	for {
		m, ok, err := searchErr(s, pos)
		if err != nil {
			return "", err
		}
		if !ok {
			b.WriteString(UnescapeVariableSyntax(s[pos:]))
			return b.String(), nil
		}
		b.WriteString(UnescapeVariableSyntax(s[pos:m.Start]))
		v, err := r.Resolve(m)
		if err != nil {
			return "", err
		}
		b.WriteString(SafeStr(v))
		pos = m.End
	}
}

// UnescapeVariableSyntax is robot.variables.search.unescape_variable_syntax.
func UnescapeVariableSyntax(s string) string {
	var b strings.Builder
	i := 0
	for i < len(s) {
		if s[i] != '\\' {
			b.WriteByte(s[i])
			i++
			continue
		}
		j := i
		for j < len(s) && s[j] == '\\' {
			j++
		}
		escapes := s[i:j]
		if j < len(s) && len(escapes)%2 == 1 && startsWithVariableOrCurly(s[j:]) {
			escapes = escapes[1:]
		}
		b.WriteString(escapes)
		i = j
	}
	return b.String()
}

func startsWithVariableOrCurly(text string) bool {
	if text[0] == '{' || text[0] == '}' {
		return true
	}
	m, ok := Search(text, 0)
	return ok && m.Start == 0
}
