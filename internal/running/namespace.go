package running

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"unicode"

	"github.com/samautomateai/gorobot/internal/pybridge"
	"github.com/samautomateai/gorobot/internal/pyexpr"
	"github.com/samautomateai/gorobot/internal/syntax"
	"github.com/samautomateai/gorobot/internal/variables"
)

// LibKeyword is a natively implemented library keyword.
type LibKeyword struct {
	Name string
	Spec ArgSpec
	Doc  string
	// Tags are the keyword's own tags (not those in the documentation).
	Tags []string
	Run  func(r *Runner, a *Bound) (any, error)
	// Lazy keywords receive raw (unresolved) argument strings in VarArgs,
	// used by Run Keyword If style keywords whose branches must not be resolved eagerly.
	Lazy bool
	// Types documents argument types (used by libdoc).
	Types  map[string]string
	emb    *EmbeddedArgs
	embErr string
}

func (k *LibKeyword) embeddedArgs() *EmbeddedArgs { return k.emb }

// validateLibraryEmbedded is TestLibrary._validate_embedded.
func validateLibraryEmbedded(k *LibKeyword) string {
	if k.Spec.VarArgs == "" && len(k.emb.Args) > len(k.Spec.Positional) {
		return "Keyword must accept at least as many positional arguments as it has embedded arguments."
	}
	for i, typ := range k.emb.Types {
		if typ != "" {
			return fmt.Sprintf("Library keywords do not support type information with embedded arguments like '${%s: %s}'. Use type hints with function arguments instead.", k.emb.Args[i], typ)
		}
	}
	return ""
}

// Library is a keyword library.
type Library struct {
	Name string
	Real string // original name when imported with an alias
	// Errors are keyword creation problems reported when the library is
	// imported (TestLibrary._adding_keyword_failed).
	Errors   []string
	Standard bool
	Keywords []*LibKeyword
	index    map[string]*LibKeyword
	// handle identifies a Python library instance in the provider.
	handle     string
	pyKeywords []pybridge.Keyword
}

// RealName is the library name before a possible alias.
func (l *Library) RealName() string {
	if l.Real != "" {
		return l.Real
	}
	return l.Name
}

// NewLibrary builds a library from keyword definitions.
func NewLibrary(name string, standard bool, kws []*LibKeyword) *Library {
	l := &Library{Name: name, Standard: standard, index: map[string]*LibKeyword{}}
	for _, k := range kws {
		if strings.Contains(k.Name, "${") && k.emb == nil && k.embErr == "" {
			if e, err := ParseEmbedded(k.Name); err != nil {
				k.embErr = err.Error()
			} else {
				k.emb = e
			}
		}
		if k.emb != nil {
			if msg := validateLibraryEmbedded(k); msg != "" {
				l.Errors = append(l.Errors, fmt.Sprintf("Adding keyword '%s' failed: %s", k.Name, msg))
				continue
			}
		} else if first, ok := l.index[normName(k.Name)]; ok {
			// TestLibrary._handle_duplicates
			msg := "Keyword with same name defined multiple times."
			first.embErr = msg
			l.Errors = append(l.Errors, fmt.Sprintf("Adding keyword '%s' failed: %s", k.Name, msg))
			continue
		} else {
			l.index[normName(k.Name)] = k
		}
		l.Keywords = append(l.Keywords, k)
	}
	return l
}

// Find returns a keyword by normalized name.
func (l *Library) Find(name string) *LibKeyword { return l.index[normName(name)] }

func normName(s string) string { return variables.Normalize(s) }

// LibraryFactory creates a library instance from import arguments.
type LibraryFactory func(r *Runner, args []any) (*Library, error)

var libraryRegistry = map[string]LibraryFactory{}

// RegisterLibrary makes a native library importable by name.
func RegisterLibrary(name string, f LibraryFactory) { libraryRegistry[normName(name)] = f }

// Namespace resolves keywords for one suite.
type Namespace struct {
	suite     *Suite
	keywords  []*UserKeyword
	resources []*ResourceFile
	libraries []*Library
	aliases   map[string]*Library
	imported  map[string]bool
	order     []string
	// pyHandles are the Python libraries whose scope managers follow this
	// namespace; runningTest mirrors Namespace._running_test.
	pyHandles   []string
	runningTest bool
}

type handler struct {
	user      *UserKeyword
	lib       *LibKeyword
	library   *Library
	resource  string
	suiteFile bool // user keyword defined in the suite file itself
	embedded  []string
	name      string
}

func (h *handler) owner() string {
	if h.library != nil {
		return h.library.Name
	}
	return h.resource
}

// fullName is KeywordImplementation.full_name: suite file keywords have no
// owner name.
func (h *handler) fullName() string {
	if h.library != nil {
		return h.library.Name + "." + h.lib.Name
	}
	if h.suiteFile || h.resource == "" {
		return h.user.Name
	}
	return h.resource + "." + h.user.Name
}

func (r *Runner) newNamespace(s *Suite) *Namespace {
	ns := &Namespace{suite: s, aliases: map[string]*Library{}, imported: map[string]bool{}}
	ns.keywords = s.Resource.Keywords
	ns.libraries = append(ns.libraries, r.builtin)
	ns.aliases[normName("BuiltIn")] = r.builtin
	return ns
}

// handleImports processes suite imports, recursing into resources.
func (r *Runner) handleImports(ns *Namespace, res *ResourceFile) {
	for _, e := range res.Errors {
		r.reportError(e)
	}
	for _, imp := range res.Imports {
		if err := r.importOne(ns, res, imp, false); err != nil {
			r.reportError(fmt.Sprintf("Error in file '%s' on line %d: %v", res.Source, imp.Line, err))
		}
	}
}

func (r *Runner) importOne(ns *Namespace, res *ResourceFile, imp Import, resolved bool) error {
	name := imp.Name
	if !resolved {
		var err error
		if name, err = r.res.ReplaceString(imp.Name); err != nil {
			return err
		}
	}
	switch imp.Kind {
	case "Library":
		args, err := r.importArguments(imp.Args)
		if err != nil {
			return err
		}
		alias := imp.Alias
		if !resolved && alias != "" {
			if alias, err = r.res.ReplaceString(alias); err != nil {
				return err
			}
		}
		return r.importLibrary(ns, name, args, alias)
	case "Resource":
		path := resolvePath(name, res.Source)
		key := "resource:" + path
		if ns.imported[key] {
			return nil
		}
		ns.imported[key] = true
		raw, err := os.ReadFile(path)
		if err != nil {
			return dataErrorf("Resource file '%s' does not exist.", name)
		}
		rf, err := ParseResource(path, string(raw))
		if err != nil {
			return err
		}
		ns.resources = append(ns.resources, rf)
		pending := r.resolveVariableSection(rf.Variables, rf.Source, true, false)
		r.handleImports(ns, rf)
		r.resolveVariableSection(pending, rf.Source, true, true)
		return nil
	case "Variables":
		path := resolvePath(name, res.Source)
		args, err := r.res.ReplaceList(imp.Args)
		if err != nil {
			return err
		}
		return r.importVariableFile(path, name, args, false)
	}
	return nil
}

// importArguments resolves library import arguments. Literal name=value
// arguments may be named arguments (decided against the library's
// signature); values coming from variables are always positional.
func (r *Runner) importArguments(raw []string) ([]any, error) {
	var out []any
	for _, a := range raw {
		if isListVariable(a) || isDictVariable(a) {
			items, err := r.res.ReplaceList([]string{a})
			if err != nil {
				return nil, err
			}
			out = append(out, items...)
			continue
		}
		if n, v, ok := splitNamed(a); ok {
			name, err := r.res.ReplaceString(n)
			if err != nil {
				return nil, err
			}
			value, err := r.res.ReplaceScalar(v)
			if err != nil {
				return nil, err
			}
			full, err := r.res.ReplaceScalar(a)
			if err != nil {
				return nil, err
			}
			out = append(out, &pybridge.MaybeNamed{Name: name, Value: value, Full: full})
			continue
		}
		v, err := r.res.ReplaceScalar(a)
		if err != nil {
			return nil, err
		}
		out = append(out, v)
	}
	return out, nil
}

// importCacheKey identifies an import by its arguments; name=value written
// in the data differs from the same string coming from a variable.
func importCacheKey(args []any) string {
	parts := make([]string, len(args))
	for i, a := range args {
		if m, ok := a.(*pybridge.MaybeNamed); ok {
			parts[i] = "named:" + m.Name + "=" + pyexpr.Repr(m.Value)
		} else {
			parts[i] = pyexpr.Repr(a)
		}
	}
	return strings.Join(parts, ", ")
}

// plainImportArguments converts possibly named arguments to their full form.
func plainImportArguments(args []any) []any {
	out := make([]any, len(args))
	for i, a := range args {
		if m, ok := a.(*pybridge.MaybeNamed); ok {
			out[i] = m.Full
		} else {
			out[i] = a
		}
	}
	return out
}

func resolvePath(name, from string) string {
	if filepath.IsAbs(name) {
		return name
	}
	cand := filepath.Join(filepath.Dir(from), name)
	if _, err := os.Stat(cand); err == nil {
		return cand
	}
	if wd, err := os.Getwd(); err == nil {
		if _, err := os.Stat(filepath.Join(wd, name)); err == nil {
			return filepath.Join(wd, name)
		}
	}
	return cand
}

func (r *Runner) importLibrary(ns *Namespace, name string, args []any, alias string) error {
	key := "library:" + normName(name) + ":" + normName(alias)
	if ns.imported[key] {
		return nil
	}
	ns.imported[key] = true
	base := name
	if strings.HasSuffix(strings.ToLower(base), ".py") {
		base = strings.TrimSuffix(filepath.Base(base), filepath.Ext(base))
	}
	var lib *Library
	var err error
	if normName(base) == "builtin" {
		if alias == "" {
			return nil
		}
		lib = r.builtin
	} else if f, ok := libraryRegistry[normName(base)]; ok {
		lib, err = f(r, plainImportArguments(args))
	} else {
		resolved := resolveLibraryPath(name, ns)
		key := normName(resolved) + ":" + importCacheKey(args)
		if cached, ok := r.pyLibCache[key]; ok {
			lib = cached
		} else {
			lib, err = r.pythonLibrary(resolved, args)
			if err != nil {
				if f, ok := err.(*pybridge.Failure); ok && f.Plain {
					return dataErrorf("%s", f.Message)
				}
				return dataErrorf("Importing library '%s' failed: %v", name, err)
			}
			if r.pyLibCache == nil {
				r.pyLibCache = map[string]*Library{}
			}
			r.pyLibCache[key] = lib
		}
		if alias != "" {
			if h, cerr := r.python.Copy(lib.handle); cerr == nil {
				lib = r.pythonLibraryFor(lib.Name, h, lib.pyKeywords)
			}
		}
		ns.pyHandles = append(ns.pyHandles, lib.handle)
		r.libraryScopeEvent(lib.handle, "start_suite")
		if ns.runningTest {
			r.libraryScopeEvent(lib.handle, "start_test")
		}
	}
	if err != nil {
		return dataErrorf("Initializing library '%s' with arguments %s failed: %v", name, pyexpr.Repr(pyexpr.NewList(args...)), err)
	}
	if alias != "" {
		real := lib.RealName()
		lib = NewLibrary(alias, lib.Standard, lib.Keywords)
		lib.Real = real
	}
	for _, e := range lib.Errors {
		r.reportError(fmt.Sprintf("Error in library '%s': %s", lib.Name, e))
	}
	ns.libraries = append(ns.libraries, lib)
	ns.aliases[normName(lib.Name)] = lib
	return nil
}

func (r *Runner) importVariableFile(path, name string, args []any, overwrite bool) error {
	vars, err := r.loadVariableFile(path, name, args)
	if err != nil {
		return err
	}
	for _, nv := range vars {
		if _, exists := r.scopes.Global.Get(nv.Name); exists && !overwrite && !r.scopes.IsBuiltin(nv.Name) {
			continue
		}
		if !overwrite && r.reservedVariables[normName(variableDeclBase(nv.Name))] {
			continue
		}
		if _, exists := r.scopes.Suite().Get(nv.Name); exists && !overwrite {
			continue
		}
		r.scopes.Suite().Set(nv.Name, nv.Value)
	}
	return nil
}

// scalarValue is ScalarVariableResolver: values are joined with a separator
// given explicitly (VAR) or as a leading "SEPARATOR=" value; a single value
// keeps its type.
func (r *Runner) scalarValue(values []string, separator *string) (any, error) {
	if separator == nil && len(values) > 0 && strings.HasPrefix(values[0], "SEPARATOR=") {
		sep := values[0][len("SEPARATOR="):]
		separator, values = &sep, values[1:]
	}
	if separator == nil && len(values) == 1 && !isListVariable(values[0]) {
		return r.res.ReplaceScalar(values[0])
	}
	sep := " "
	if separator != nil {
		s, err := r.res.ReplaceString(*separator)
		if err != nil {
			return nil, err
		}
		sep = s
	}
	items, err := r.res.ReplaceList(values)
	if err != nil {
		return nil, err
	}
	parts := make([]string, len(items))
	for i, it := range items {
		parts[i] = pyexpr.Str(it)
	}
	return strings.Join(parts, sep), nil
}

// loadVariableFile reads JSON variable files natively and Python or YAML
// variable files through the Python provider.
func (r *Runner) loadVariableFile(path, name string, args []any) ([]NamedValue, error) {
	ext := strings.ToLower(filepath.Ext(path))
	if ext != ".py" && ext != ".yaml" && ext != ".yml" {
		return readVariableFile(path, name)
	}
	if _, err := os.Stat(path); err != nil {
		return nil, dataErrorf("Variable file '%s' does not exist.", name)
	}
	if err := r.ensurePython(); err != nil {
		return nil, dataErrorf("Processing variable file '%s' failed: %v", path, err)
	}
	pairs, err := r.python.Variables(path, args)
	if err != nil {
		withArgs := ""
		if len(args) > 0 {
			withArgs = "with arguments " + pyexpr.Repr(pyexpr.NewList(args...)) + " "
		}
		return nil, dataErrorf("Processing variable file '%s' %sfailed: %v", path, withArgs, err)
	}
	out := make([]NamedValue, len(pairs))
	for i, p := range pairs {
		out[i] = NamedValue{Name: p[0].(string), Value: p[1]}
	}
	return out, nil
}

// ReadVariableFile reads a JSON variable file into name/value pairs.
func ReadVariableFile(path string) ([]NamedValue, error) { return readVariableFile(path, path) }

func readVariableFile(path, name string) ([]NamedValue, error) {
	raw, err := os.ReadFile(path)
	if err != nil {
		return nil, dataErrorf("Variable file '%s' does not exist.", name)
	}
	ext := strings.ToLower(filepath.Ext(path))
	if ext != ".json" {
		return nil, dataErrorf("Processing variable file '%s' failed: unsupported variable file type '%s'.", path, ext)
	}
	dec := json.NewDecoder(strings.NewReader(string(raw)))
	dec.UseNumber()
	data, err := decodeOrderedJSON(dec)
	if err != nil {
		return nil, dataErrorf("Processing variable file '%s' failed: %v", path, err)
	}
	d, ok := data.(*pyexpr.Dict)
	if !ok {
		return nil, dataErrorf("Processing variable file '%s' failed: JSON variable file must be a mapping, got %s.", path, typeNameRF(data))
	}
	var out []NamedValue
	for _, k := range d.Keys() {
		v, _ := d.Get(k)
		out = append(out, NamedValue{Name: pyexpr.Str(k), Value: dotTree(v)})
	}
	return out, nil
}

// decodeOrderedJSON decodes one JSON value keeping object key order, like
// json.load with Python dicts.
func decodeOrderedJSON(dec *json.Decoder) (any, error) {
	tok, err := dec.Token()
	if err != nil {
		return nil, err
	}
	switch t := tok.(type) {
	case json.Delim:
		switch t {
		case '{':
			d := pyexpr.NewDict()
			for dec.More() {
				kt, err := dec.Token()
				if err != nil {
					return nil, err
				}
				v, err := decodeOrderedJSON(dec)
				if err != nil {
					return nil, err
				}
				d.Set(kt.(string), v)
			}
			if _, err := dec.Token(); err != nil {
				return nil, err
			}
			return d, nil
		case '[':
			var items []any
			for dec.More() {
				v, err := decodeOrderedJSON(dec)
				if err != nil {
					return nil, err
				}
				items = append(items, v)
			}
			if _, err := dec.Token(); err != nil {
				return nil, err
			}
			return pyexpr.NewList(items...), nil
		}
	}
	return FromJSON(tok), nil
}

// dotTree is JsonImporter._dot_dict.
func dotTree(v any) any {
	switch x := v.(type) {
	case *pyexpr.Dict:
		d := pyexpr.NewDict()
		d.Dot = true
		for _, k := range x.Keys() {
			val, _ := x.Get(k)
			d.Set(k, dotTree(val))
		}
		return d
	case *pyexpr.List:
		out := make([]any, len(x.Items))
		for i, it := range x.Items {
			out[i] = dotTree(it)
		}
		return pyexpr.NewList(out...)
	}
	return v
}

// FromJSON converts decoded JSON into Python-compatible values.
func FromJSON(v any) any {
	switch x := v.(type) {
	case json.Number:
		if n, err := x.Int64(); err == nil {
			return n
		}
		f, _ := x.Float64()
		return f
	case float64:
		if x == float64(int64(x)) {
			return int64(x)
		}
		return x
	case []any:
		out := make([]any, len(x))
		for i, it := range x {
			out[i] = FromJSON(it)
		}
		return pyexpr.NewList(out...)
	case map[string]any:
		d := pyexpr.NewDict()
		keys := make([]string, 0, len(x))
		for k := range x {
			keys = append(keys, k)
		}
		sort.Strings(keys)
		for _, k := range keys {
			d.Set(k, FromJSON(x[k]))
		}
		return d
	}
	return v
}

// findKeyword resolves a keyword name in the namespace. It ports
// robot.running.namespace.KeywordStore._get_runner: BDD prefixes first, then
// the suite file, explicit Owner.Name references, resource files and finally
// libraries.
func (r *Runner) findKeyword(name string) (*handler, error) {
	if r.ns == nil {
		r.ns = r.newNamespace(&Suite{Resource: &ResourceFile{}})
	}
	if name == "" {
		return nil, failf("Keyword name cannot be empty.")
	}
	if h, err := r.bddRunner(name); h != nil || err != nil {
		if h != nil {
			c := *h
			c.name = name
			return &c, nil
		}
		return nil, err
	}
	return r.findKeywordExact(name)
}

// bddRunner is Namespace._get_bdd_style_runner.
func (r *Runner) bddRunner(name string) (*handler, error) {
	prefixes := syntax.Active.BDDPrefixes()
	matched := false
	for _, p := range prefixes {
		if rest, ok := bddRest(name, p); ok {
			matched = true
			if h, err := r.findKeywordExact(rest); h != nil || err != nil {
				return h, err
			}
			break
		}
	}
	if !matched {
		return nil, nil
	}
	norm := syntax.PyTitle(strings.Join(strings.Fields(name), " "))
	for _, q := range prefixes {
		if strings.HasPrefix(norm, q+" ") {
			if h, err := r.findKeywordExact(norm[len(q)+1:]); h != nil || err != nil {
				return h, err
			}
		}
	}
	return nil, nil
}

func (r *Runner) findKeywordExact(name string) (*handler, error) {
	if r.ns == nil {
		r.ns = r.newNamespace(&Suite{Resource: &ResourceFile{}})
	}
	if name == "" {
		return nil, failf("Keyword name cannot be empty.")
	}
	if h, err := r.fromSuiteFile(name); h != nil || err != nil {
		return h, err
	}
	if strings.Contains(name, ".") {
		if h, err := r.explicitKeyword(name); h != nil || err != nil {
			return h, err
		}
	}
	if h, err := r.fromResources(name); h != nil || err != nil {
		return h, err
	}
	return r.fromLibraries(name)
}

func (r *Runner) fromSuiteFile(name string) (*handler, error) {
	found := userKeywords(r.ns.keywords, name, "", true)
	if len(found) > 1 {
		found = selectBestMatches(found)
		if len(found) > 1 {
			return nil, multipleError(name, found, true)
		}
	}
	if len(found) == 1 {
		return found[0], nil
	}
	return nil, nil
}

func (r *Runner) fromResources(name string) (*handler, error) {
	var found []*handler
	for _, rf := range r.ns.resources {
		found = append(found, userKeywords(rf.Keywords, name, rf.Name, false)...)
	}
	if len(found) > 1 {
		found = r.filterSearchOrder(found)
		if len(found) > 1 {
			found = r.prioritizeSameFileOrPublic(found)
			if len(found) > 1 {
				found = selectBestMatches(found)
				if len(found) > 1 {
					return nil, multipleError(name, found, true)
				}
			}
		}
	}
	if len(found) == 1 {
		return found[0], nil
	}
	return nil, nil
}

func (r *Runner) fromLibraries(name string) (*handler, error) {
	var found []*handler
	for _, lib := range r.ns.libraries {
		found = append(found, libraryKeywords(lib, name)...)
	}
	if len(found) > 1 {
		found = r.filterSearchOrder(found)
		if len(found) > 1 {
			found = selectBestMatches(found)
			if len(found) > 1 {
				var warning string
				found, warning = filterStdlibWarning(found)
				if len(found) > 1 {
					return nil, multipleError(name, found, true)
				}
				if warning != "" {
					r.Log("WARN", warning, false)
				}
			}
		}
	}
	if len(found) == 1 {
		return found[0], nil
	}
	return nil, nil
}

// explicitKeyword is KeywordStore._get_explicit_runner.
func (r *Runner) explicitKeyword(name string) (*handler, error) {
	tokens := strings.Split(name, ".")
	var found []*handler
	for i := 1; i < len(tokens); i++ {
		owner, kwName := strings.Join(tokens[:i], "."), strings.Join(tokens[i:], ".")
		for _, lib := range r.ns.libraries {
			if eqName(lib.Name, owner) {
				found = append(found, libraryKeywords(lib, kwName)...)
			}
		}
		for _, rf := range r.ns.resources {
			if eqName(rf.Name, owner) {
				found = append(found, userKeywords(rf.Keywords, kwName, rf.Name, false)...)
			}
		}
	}
	switch len(found) {
	case 0:
		return nil, nil
	case 1:
		return found[0], nil
	}
	matches := selectBestMatches(found)
	if len(matches) > 1 {
		return nil, multipleError(name, found, false)
	}
	return matches[0], nil
}

// eqName is robot.utils.eq: case and space insensitive comparison.
func eqName(a, b string) bool {
	return strings.EqualFold(strings.Join(strings.Fields(a), ""), strings.Join(strings.Fields(b), ""))
}

// userKeywords is KeywordCache.find for user keywords: a normal keyword
// matching the normalized name wins, otherwise all matching embedded ones.
func userKeywords(kws []*UserKeyword, name, owner string, suiteFile bool) []*handler {
	n := normName(name)
	for _, k := range kws {
		if k.emb == nil && normName(k.Name) == n {
			return []*handler{{user: k, resource: owner, suiteFile: suiteFile, name: k.Name}}
		}
	}
	var out []*handler
	for _, k := range kws {
		if k.emb == nil {
			continue
		}
		if vals, ok := k.emb.Parse(name); ok && len(vals) > 0 {
			out = append(out, &handler{user: k, resource: owner, suiteFile: suiteFile, embedded: vals, name: name})
		}
	}
	return out
}

func libraryKeywords(lib *Library, name string) []*handler {
	if k := lib.Find(name); k != nil {
		return []*handler{{lib: k, library: lib, name: k.Name}}
	}
	var out []*handler
	for _, k := range lib.Keywords {
		e := k.embeddedArgs()
		if e == nil {
			continue
		}
		if vals, ok := e.Parse(name); ok && len(vals) > 0 {
			out = append(out, &handler{lib: k, library: lib, embedded: vals, name: name})
		}
	}
	return out
}

// keywordError is the keyword's own error (kw.error in Robot Framework).
func (h *handler) keywordError() string {
	if h.lib != nil {
		return h.lib.embErr
	}
	return h.user.Error
}

func (h *handler) defName() string {
	if h.lib != nil {
		return h.lib.Name
	}
	return h.user.Name
}

func (h *handler) emb() *EmbeddedArgs {
	if h.lib != nil {
		return h.lib.embeddedArgs()
	}
	return h.user.emb
}

// matches is KeywordImplementation.matches.
func (h *handler) matches(name string) bool {
	if e := h.emb(); e != nil {
		return e.Matches(name)
	}
	return normName(h.defName()) == normName(name)
}

// selectBestMatches is KeywordStore._select_best_matches.
func selectBestMatches(found []*handler) []*handler {
	var normal []*handler
	for _, h := range found {
		if h.emb() == nil {
			normal = append(normal, h)
		}
	}
	if len(normal) > 0 {
		return normal
	}
	better := func(c, o *handler) bool { return o.matches(c.defName()) && !c.matches(o.defName()) }
	var out []*handler
	for _, c := range found {
		worse := false
		for _, o := range found {
			if c != o && better(o, c) && !better(c, o) {
				worse = true
				break
			}
		}
		if !worse {
			out = append(out, c)
		}
	}
	if len(out) == 0 {
		return found
	}
	return out
}

func (r *Runner) filterSearchOrder(found []*handler) []*handler {
	for _, o := range r.ns.order {
		var matches []*handler
		for _, h := range found {
			if eqName(h.owner(), o) {
				matches = append(matches, h)
			}
		}
		if len(matches) > 0 {
			return matches
		}
	}
	return found
}

// prioritizeSameFileOrPublic is KeywordStore._prioritize_same_file_or_public.
func (r *Runner) prioritizeSameFileOrPublic(found []*handler) []*handler {
	if kw := r.currentUserKeyword(); kw != nil {
		var same []*handler
		for _, h := range found {
			if h.user != nil && h.user.Source == kw.Source {
				same = append(same, h)
			}
		}
		if len(same) > 0 {
			return same
		}
	}
	var public []*handler
	for _, h := range found {
		if h.user == nil || !hasTag(h.user.Tags, "robot:private") {
			public = append(public, h)
		}
	}
	if len(public) > 0 {
		return public
	}
	return found
}

// filterStdlib is KeywordStore._filter_stdlib_handler: with exactly two
// matches, a custom library keyword wins over a standard library one.
func filterStdlib(found []*handler) []*handler {
	kept, _ := filterStdlibWarning(found)
	return kept
}

// builtinRunKeywords are the BuiltIn keywords registered with
// run_keyword_variant (RUN_KW_REGISTER).
var builtinRunKeywords = map[string]bool{}

func init() {
	for _, n := range []string{"create_dictionary", "get_variable_value", "variable_should_exist", "variable_should_not_exist",
		"set_local_variable", "set_test_variable", "set_task_variable", "set_suite_variable", "set_global_variable",
		"run_keyword", "run_keywords", "run_keyword_if", "run_keyword_unless", "run_keyword_and_ignore_error",
		"run_keyword_and_warn_on_failure", "run_keyword_and_return_status", "run_keyword_and_continue_on_failure",
		"run_keyword_and_expect_error", "repeat_keyword", "wait_until_keyword_succeeds", "set_variable_if",
		"run_keyword_if_test_failed", "run_keyword_if_test_passed", "run_keyword_if_timeout_occurred",
		"run_keyword_if_all_tests_passed", "run_keyword_if_any_tests_failed", "return_from_keyword",
		"return_from_keyword_if", "run_keyword_and_return", "run_keyword_and_return_if", "pass_execution_if",
		"log_many", "comment", "import_library", "import_variables", "import_resource"} {
		builtinRunKeywords[normName(n)] = true
	}
}

// filterStdlibWarning is KeywordStore._filter_stdlib_handler: with exactly
// two matches and one from a standard library, the other one wins. The
// returned warning is the conflict warning (empty for run keyword variants).
func filterStdlibWarning(found []*handler) ([]*handler, string) {
	if len(found) != 2 {
		return found, ""
	}
	std := func(h *handler) bool { return h.library.Standard && !strings.EqualFold(h.library.RealName(), "Remote") }
	var custom, standard *handler
	switch {
	case std(found[0]):
		standard, custom = found[0], found[1]
	case std(found[1]):
		custom, standard = found[0], found[1]
	default:
		return found, ""
	}
	if strings.EqualFold(custom.library.RealName(), "BuiltIn") && builtinRunKeywords[normName(custom.lib.Name)] {
		return []*handler{custom}, ""
	}
	withName := func(l *Library) string {
		if l.Name != l.RealName() {
			return fmt.Sprintf(" imported as '%s'", l.Name)
		}
		return ""
	}
	warning := fmt.Sprintf("Keyword '%s' found both from a custom library '%s'%s and a standard library '%s'%s. "+
		"The custom keyword is used. To select explicitly, and to get rid of this warning, use either '%s.%s' or '%s.%s'.",
		standard.lib.Name, custom.library.RealName(), withName(custom.library), standard.library.RealName(), withName(standard.library),
		custom.library.Name, custom.lib.Name, standard.library.Name, standard.lib.Name)
	return []*handler{custom}, warning
}

// multipleError is KeywordStore._raise_multiple_keywords_found.
func multipleError(name string, found []*handler, implicit bool) error {
	embedded := false
	for _, h := range found {
		embedded = embedded || h.emb() != nil
	}
	msg := fmt.Sprintf("Multiple keywords with name '%s' found", name)
	if embedded {
		msg = fmt.Sprintf("Multiple keywords matching name '%s' found", name)
	} else if implicit {
		msg += ". Give the full name of the keyword you want to use"
	}
	var names []string
	for _, h := range found {
		names = append(names, h.fullName())
	}
	sort.Strings(names)
	return failf("%s", strings.Join(append([]string{msg + ":"}, names...), "\n    "))
}

// setVariableSection resolves a *** Variables *** section into the suite scope.
// Global variables (for example from the command line) always win; resource
// variables never overwrite existing suite variables.
// resolveVariableSection resolves entries until no more can be resolved.
// Unresolved entries are reported when report is set and returned otherwise
// (their names are reserved so that variable files do not override them).
func (r *Runner) resolveVariableSection(vars []syntax.Instruction, source string, isResource, report bool) []syntax.Instruction {
	pending := append([]syntax.Instruction(nil), vars...)
	for len(pending) > 0 {
		var failed []syntax.Instruction
		var errs []error
		for _, v := range pending {
			name, value, err := r.resolveVariableDecl(v)
			if err != nil {
				failed = append(failed, v)
				errs = append(errs, err)
				continue
			}
			delete(r.reservedVariables, normName(name))
			if _, exists := r.scopes.Global.Get(name); exists && !r.scopes.IsBuiltin(name) {
				continue
			}
			if _, exists := r.scopes.Suite().Get(name); exists && isResource {
				continue
			}
			r.scopes.Suite().Set(name, value)
		}
		if len(failed) == len(pending) {
			if !report {
				for _, v := range failed {
					if r.reservedVariables == nil {
						r.reservedVariables = map[string]bool{}
					}
					r.reservedVariables[normName(variableDeclBase(v.Name))] = true
				}
				return failed
			}
			for i, v := range failed {
				delete(r.reservedVariables, normName(variableDeclBase(v.Name)))
				r.reportError(fmt.Sprintf("Error in file '%s' on line %d: Setting variable '%s' failed: %v", source, v.Line, v.Name, errs[i]))
			}
			return nil
		}
		pending = failed
	}
	return nil
}

func variableDeclBase(decl string) string {
	name := strings.TrimSpace(strings.TrimSuffix(strings.TrimSpace(decl), "="))
	if !variables.IsVariable(name) {
		return name
	}
	base, _ := splitTyped(name[2 : len(name)-1])
	return base
}

func (r *Runner) resolveVariableDecl(v syntax.Instruction) (string, any, error) {
	name := strings.TrimSpace(strings.TrimSuffix(strings.TrimSpace(v.Name), "="))
	if !variables.IsVariable(name) || name[0] == '%' {
		return "", nil, dataErrorf("Invalid variable name '%s'.", v.Name)
	}
	base, typ := splitTyped(name[2 : len(name)-1])
	var info *TypeInfo
	if typ != "" {
		var err error
		if info, err = TypeFromVariable(name[0], typ); err != nil {
			return "", nil, dataErrorf("Invalid variable '%s': %s", name, err.Error())
		}
	}
	if strings.Contains(base, "{") {
		// Names may be based on other variables (RF 7.0).
		resolved, err := r.res.ReplaceString(base)
		if err != nil {
			return "", nil, err
		}
		base = resolved
	}
	var value any
	var err error
	args := v.Arguments
	if n := len(args); name[0] == '$' && n > 0 && strings.HasPrefix(args[n-1], "separator=") {
		sep := strings.TrimPrefix(args[n-1], "separator=")
		value, err = r.typedValue('$', args[:n-1], &sep, typ)
	} else {
		value, err = r.typedValue(name[0], args, nil, typ)
	}
	if err != nil || info == nil {
		return base, value, err
	}
	converted, cerr := info.Convert(value, nil, "Value")
	if cerr != nil {
		return "", nil, dataErrorf("%s", cerr.Error())
	}
	return base, converted, nil
}

func isSecretType(t string) bool { return t != "" && syntax.PyTitle(t) == "Secret" }

// typedValue is variableValue honouring Secret types like VariableResolver:
// environment variables and existing secrets produce Secret objects.
func (r *Runner) typedValue(ident byte, args []string, separator *string, typ string) (any, error) {
	switch ident {
	case '$':
		if isSecretType(typ) && separator == nil && len(args) == 1 && !isListVariable(args[0]) && !strings.HasPrefix(args[0], "SEPARATOR=") {
			return r.handleSecrets(args[0])
		}
		return r.scalarValue(args, separator)
	case '@':
		if !isSecretType(typ) {
			return r.variableValue(ident, args)
		}
		var items []any
		for _, a := range args {
			if isListVariable(a) {
				v, err := r.res.ReplaceList([]string{a})
				if err != nil {
					return nil, err
				}
				items = append(items, v...)
				continue
			}
			v, err := r.handleSecrets(a)
			if err != nil {
				return nil, err
			}
			items = append(items, v)
		}
		return pyexpr.NewList(items...), nil
	}
	secretKey, secretValue := false, false
	if k, v, found := strings.Cut(typ, "="); found {
		secretKey, secretValue = isSecretType(k), isSecretType(v)
	} else {
		secretValue = isSecretType(typ)
	}
	if !secretKey && !secretValue {
		return r.variableValue(ident, args)
	}
	value, err := r.variableValue(ident, nil)
	if err != nil {
		return nil, err
	}
	d := value.(*pyexpr.Dict)
	for _, a := range args {
		if isDictVariable(a) {
			src, err := r.variableValue(ident, []string{a})
			if err != nil {
				return nil, err
			}
			sd := src.(*pyexpr.Dict)
			for _, k := range sd.Keys() {
				v, _ := sd.Get(k)
				d.Set(k, v)
			}
			continue
		}
		k, v, ok := splitFromEquals(a)
		if !ok {
			return r.variableValue(ident, args) // reports the invalid item
		}
		resolve := func(s string, secret bool) (any, error) {
			if secret {
				return r.handleSecrets(s)
			}
			return r.res.ReplaceScalar(s)
		}
		key, err := resolve(k, secretKey)
		if err != nil {
			return nil, err
		}
		val, err := resolve(v, secretValue)
		if err != nil {
			return nil, err
		}
		if !hashable(key) {
			return nil, dataErrorf("Creating dictionary variable failed: unhashable type: '%s'", pyexpr.TypeName(key))
		}
		d.Set(key, val)
	}
	return d, nil
}

// handleSecrets is VariableResolver._handle_secrets.
func (r *Runner) handleSecrets(value string) (any, error) {
	m, ok, err := variables.SearchIdentifiers(value, 0, "$%")
	if err != nil {
		return nil, err
	}
	if ok && m.Start == 0 && m.End == len(value) {
		v, err := r.res.ReplaceScalar(value)
		if err != nil {
			return nil, err
		}
		if m.Identifier == '%' {
			return pyexpr.NewSecret(v), nil
		}
		return v, nil
	}
	var b strings.Builder
	seen := false
	rest := value
	for ok {
		v, err := r.res.ReplaceScalar(rest[m.Start:m.End])
		if err != nil {
			return nil, err
		}
		if m.Identifier == '%' {
			seen = true
		} else if s, isSecret := v.(*pyexpr.Secret); isSecret {
			v, seen = s.Value, true
		}
		b.WriteString(variables.Unescape(rest[:m.Start]))
		b.WriteString(safeStrValue(v))
		rest = rest[m.End:]
		if m, ok, err = variables.SearchIdentifiers(rest, 0, "$%"); err != nil {
			return nil, err
		}
	}
	b.WriteString(variables.Unescape(rest))
	if seen {
		return pyexpr.NewSecret(b.String()), nil
	}
	return b.String(), nil
}

// variableValue builds a value for ${}, @{} or &{} declarations (also used by VAR).
func (r *Runner) variableValue(ident byte, args []string) (any, error) {
	switch ident {
	case '$':
		return r.scalarValue(args, nil)
	case '@':
		items, err := r.res.ReplaceList(args)
		if err != nil {
			return nil, err
		}
		return pyexpr.NewList(items...), nil
	}
	var invalid []string
	for _, a := range args {
		if _, _, ok := splitFromEquals(a); !ok && !isDictVariable(a) {
			invalid = append(invalid, fmt.Sprintf("Invalid dictionary variable item '%s'. Items must use 'name=value' syntax or be dictionary variables themselves.", a))
		}
	}
	switch len(invalid) {
	case 0:
	case 1:
		return nil, dataErrorf("%s", invalid[0])
	default:
		return nil, dataErrorf("Multiple errors:\n- %s", strings.Join(invalid, "\n- "))
	}
	d := pyexpr.NewDict()
	for _, a := range args {
		if m, ok := variables.Search(a, 0); ok && m.Start == 0 && m.End == len(a) && m.Identifier == '&' {
			v, err := r.res.Resolve(m)
			if err != nil {
				return nil, err
			}
			src := v.(*pyexpr.Dict)
			for _, k := range src.Keys() {
				val, _ := src.Get(k)
				d.Set(k, val)
			}
			continue
		}
		k, val, ok := splitFromEquals(a)
		if !ok {
			return nil, dataErrorf("Invalid dictionary variable item '%s'. Items must use 'name=value' syntax or be dictionary variables themselves.", a)
		}
		key, err := r.res.ReplaceScalar(k)
		if err != nil {
			return nil, err
		}
		value, err := r.res.ReplaceScalar(val)
		if err != nil {
			return nil, err
		}
		if !hashable(key) {
			return nil, dataErrorf("Creating dictionary variable failed: unhashable type: '%s'", pyexpr.TypeName(key))
		}
		d.Set(key, value)
	}
	return pyexpr.ToDotDict(d), nil
}

// NewKeyword creates a library keyword from a Python-style argument spec.
func NewKeyword(name, spec, doc string, run func(r *Runner, a *Bound) (any, error)) *LibKeyword {
	return kw(name, spec, doc, run)
}

// Fail creates a keyword failure with the given message.
func Fail(format string, args ...any) error { return failf(format, args...) }

// FormatAssigned renders a value like Robot Framework logs assignments.
func FormatAssigned(ident byte, v any) string { return formatAssigned(ident, v) }

// GlobMatch reports whether s matches a glob pattern.
func GlobMatch(pattern, s string) bool { return globMatch(pattern, s, false) }

func resolveLibraryPath(name string, ns *Namespace) string {
	if !strings.HasSuffix(strings.ToLower(name), ".py") && !strings.ContainsAny(name, "/\\") {
		return name
	}
	if filepath.IsAbs(name) || ns == nil || ns.suite == nil {
		return name
	}
	return resolvePath(name, ns.suite.Source)
}

// bddRest matches prefix p (spaces matching any whitespace character)
// case-insensitively at the start of name, followed by one whitespace.
func bddRest(name, p string) (string, bool) {
	nr, pr := []rune(name), []rune(p)
	if len(nr) <= len(pr) {
		return "", false
	}
	for i, c := range pr {
		if c == ' ' {
			if !unicode.IsSpace(nr[i]) {
				return "", false
			}
			continue
		}
		if !strings.EqualFold(string(nr[i]), string(c)) {
			return "", false
		}
	}
	if !unicode.IsSpace(nr[len(pr)]) {
		return "", false
	}
	return string(nr[len(pr)+1:]), true
}
