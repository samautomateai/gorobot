package running

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"unicode"

	"github.com/samautomateai/gorobot/internal/pyexpr"
	"github.com/samautomateai/gorobot/internal/syntax"
	"github.com/samautomateai/gorobot/internal/variables"
)

// LibKeyword is a natively implemented library keyword.
type LibKeyword struct {
	Name string
	Spec ArgSpec
	Doc  string
	Run  func(r *Runner, a *Bound) (any, error)
	// Lazy keywords receive raw (unresolved) argument strings in VarArgs,
	// used by Run Keyword If style keywords whose branches must not be resolved eagerly.
	Lazy bool
	// Types documents argument types (used by libdoc).
	Types map[string]string
}

// Library is a keyword library.
type Library struct {
	Name     string
	Standard bool
	Keywords []*LibKeyword
	index    map[string]*LibKeyword
}

// NewLibrary builds a library from keyword definitions.
func NewLibrary(name string, standard bool, kws []*LibKeyword) *Library {
	l := &Library{Name: name, Standard: standard, Keywords: kws, index: map[string]*LibKeyword{}}
	for _, k := range kws {
		l.index[normName(k.Name)] = k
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
}

type handler struct {
	user     *UserKeyword
	lib      *LibKeyword
	library  *Library
	resource string
	embedded []string
	name     string
}

func (h *handler) owner() string {
	if h.library != nil {
		return h.library.Name
	}
	return h.resource
}

func (h *handler) fullName() string {
	if h.library != nil {
		return h.library.Name + "." + h.lib.Name
	}
	return h.user.Name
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
		args, err := r.res.ReplaceList(imp.Args)
		if err != nil {
			return err
		}
		return r.importLibrary(ns, name, args, imp.Alias)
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
		r.setVariableSection(rf.Variables, rf.Source, true)
		r.handleImports(ns, rf)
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
	if normName(base) == "builtin" {
		return nil
	}
	var lib *Library
	var err error
	if f, ok := libraryRegistry[normName(base)]; ok {
		lib, err = f(r, args)
	} else {
		lib, err = r.pythonLibrary(resolveLibraryPath(name, ns), args)
		if err != nil {
			return dataErrorf("Importing library '%s' failed: %v", name, err)
		}
	}
	if err != nil {
		return dataErrorf("Initializing library '%s' with arguments %s failed: %v", name, pyexpr.Repr(pyexpr.NewList(args...)), err)
	}
	if alias != "" {
		lib = NewLibrary(alias, lib.Standard, lib.Keywords)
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
		if _, exists := r.scopes.Global.Get(nv.Name); exists && !overwrite {
			continue
		}
		r.scopes.Suite().Set(nv.Name, nv.Value)
	}
	return nil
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
		return nil, dataErrorf("Processing variable file '%s' failed: %v", path, err)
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
	var data map[string]any
	dec := json.NewDecoder(strings.NewReader(string(raw)))
	dec.UseNumber()
	if err := dec.Decode(&data); err != nil {
		return nil, dataErrorf("Processing variable file '%s' failed: %v", path, err)
	}
	keys := make([]string, 0, len(data))
	for k := range data {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	var out []NamedValue
	for _, k := range keys {
		out = append(out, NamedValue{Name: k, Value: FromJSON(data[k])})
	}
	return out, nil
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

// findKeyword resolves a keyword name in the namespace.
func (r *Runner) findKeyword(name string) (*handler, error) {
	h, err := r.findKeywordExact(name)
	if h != nil || err != nil {
		return h, err
	}
	// Mirrors Namespace._get_bdd_style_runner: try the longest matching
	// prefix first, then every matching prefix individually.
	norm := syntax.PyTitle(strings.Join(strings.Fields(name), " "))
	for _, p := range syntax.Active.BDDPrefixes() {
		if rest, ok := bddRest(name, p); ok {
			h, err := r.findKeywordExact(rest)
			if h != nil || err != nil {
				return h, err
			}
			for _, q := range syntax.Active.BDDPrefixes() {
				if strings.HasPrefix(norm, q+" ") {
					if h, err := r.findKeywordExact(norm[len(q)+1:]); h != nil || err != nil {
						return h, err
					}
				}
			}
			return nil, nil
		}
	}
	return nil, nil
}

func (r *Runner) findKeywordExact(name string) (*handler, error) {
	if r.ns == nil {
		r.ns = r.newNamespace(&Suite{Resource: &ResourceFile{}})
	}
	ns := r.ns
	if name == "" {
		return nil, failf("Keyword name cannot be empty.")
	}
	// Keywords in the same resource file as the running keyword win.
	if kw := r.currentUserKeyword(); kw != nil && kw.Source != ns.suite.Source {
		for _, rf := range ns.resources {
			if rf.Source == kw.Source {
				if h, err := findInUser(rf.Keywords, name, rf.Name); h != nil || err != nil {
					return h, err
				}
			}
		}
	}
	if h, err := findInUser(ns.keywords, name, ns.suite.Resource.Name); h != nil || err != nil {
		return h, err
	}
	var found []*handler
	for _, rf := range ns.resources {
		h, err := findInUser(rf.Keywords, name, rf.Name)
		if err != nil {
			return nil, err
		}
		if h != nil {
			found = append(found, h)
		}
	}
	if len(found) == 1 {
		return found[0], nil
	}
	if len(found) > 1 {
		if h := r.bySearchOrder(found); h != nil {
			return h, nil
		}
		return nil, multipleError(name, found)
	}
	for _, lib := range ns.libraries {
		if k := lib.Find(name); k != nil {
			found = append(found, &handler{lib: k, library: lib, name: k.Name})
		}
	}
	if len(found) > 1 {
		if h := r.bySearchOrder(found); h != nil {
			return h, nil
		}
		var custom []*handler
		for _, h := range found {
			if !h.library.Standard {
				custom = append(custom, h)
			}
		}
		if len(custom) == 1 {
			return custom[0], nil
		}
		return nil, multipleError(name, found)
	}
	if len(found) == 1 {
		return found[0], nil
	}
	// Full name: Owner.Keyword
	for i := strings.LastIndex(name, "."); i > 0; i = strings.LastIndex(name[:i], ".") {
		owner, kwName := name[:i], name[i+1:]
		if lib, ok := ns.aliases[normName(owner)]; ok {
			if k := lib.Find(kwName); k != nil {
				return &handler{lib: k, library: lib, name: k.Name}, nil
			}
		}
		for _, rf := range append([]*ResourceFile{ns.suite.Resource}, ns.resources...) {
			if normName(rf.Name) == normName(owner) {
				if h, err := findInUser(rf.Keywords, kwName, rf.Name); h != nil || err != nil {
					return h, err
				}
			}
		}
	}
	return nil, nil
}

func (r *Runner) bySearchOrder(found []*handler) *handler {
	for _, o := range r.ns.order {
		for _, h := range found {
			if normName(h.owner()) == normName(o) {
				return h
			}
		}
	}
	return nil
}

func multipleError(name string, found []*handler) error {
	var names []string
	for _, h := range found {
		names = append(names, h.owner()+"."+h.name)
	}
	sort.Strings(names)
	return failf("Multiple keywords with name '%s' found. Give the full name of the keyword you want to use:\n    %s", name, strings.Join(names, "\n    "))
}

func findInUser(kws []*UserKeyword, name, owner string) (*handler, error) {
	n := normName(name)
	var exact []*UserKeyword
	for _, k := range kws {
		if k.embedded == nil && normName(k.Name) == n {
			exact = append(exact, k)
		}
	}
	if len(exact) > 0 {
		if len(exact) > 1 {
			return nil, failf("Keyword with same name defined multiple times.")
		}
		return &handler{user: exact[0], resource: owner, name: exact[0].Name}, nil
	}
	var matches []*handler
	for _, k := range kws {
		if vals, ok := k.Embedded(name); ok {
			matches = append(matches, &handler{user: k, resource: owner, embedded: vals, name: name})
		}
	}
	if len(matches) == 1 {
		return matches[0], nil
	}
	if len(matches) > 1 {
		// Prefer the match with the longest literal (most specific) text.
		// Prefer the keyword with more literal (non-argument) text.
		score := func(k *UserKeyword) int { return len(embeddedRe.ReplaceAllString(k.Name, "")) }
		best, bestScore, tie := matches[0], -1, false
		for _, m := range matches {
			l := score(m.user)
			if l > bestScore {
				best, bestScore, tie = m, l, false
			} else if l == bestScore {
				tie = true
			}
		}
		if tie {
			var names []string
			for _, m := range matches {
				names = append(names, m.user.Name)
			}
			return nil, failf("Multiple keywords matching name '%s' found:\n    %s", name, strings.Join(names, "\n    "))
		}
		return best, nil
	}
	return nil, nil
}

// setVariableSection resolves a *** Variables *** section into the suite scope.
// Global variables (for example from the command line) always win; resource
// variables never overwrite existing suite variables.
func (r *Runner) setVariableSection(vars []syntax.Instruction, source string, isResource bool) {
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
			if _, exists := r.scopes.Global.Get(name); exists {
				continue
			}
			if _, exists := r.scopes.Suite().Get(name); exists && isResource {
				continue
			}
			r.scopes.Suite().Set(name, value)
		}
		if len(failed) == len(pending) {
			for i, v := range failed {
				r.reportError(fmt.Sprintf("Error in file '%s' on line %d: Setting variable '%s' failed: %v", source, v.Line, v.Name, errs[i]))
			}
			return
		}
		pending = failed
	}
}

func (r *Runner) resolveVariableDecl(v syntax.Instruction) (string, any, error) {
	name := strings.TrimSpace(strings.TrimSuffix(strings.TrimSpace(v.Name), "="))
	if !variables.IsVariable(name) || name[0] == '%' {
		return "", nil, dataErrorf("Invalid variable name '%s'.", v.Name)
	}
	base := name[2 : len(name)-1]
	value, err := r.variableValue(name[0], v.Arguments)
	return base, value, err
}

// variableValue builds a value for ${}, @{} or &{} declarations (also used by VAR).
func (r *Runner) variableValue(ident byte, args []string) (any, error) {
	switch ident {
	case '$':
		sep := " "
		if len(args) > 1 && strings.HasPrefix(args[len(args)-1], "separator=") {
			s, err := r.res.ReplaceString(strings.TrimPrefix(args[len(args)-1], "separator="))
			if err != nil {
				return nil, err
			}
			sep, args = s, args[:len(args)-1]
		}
		if len(args) == 1 {
			return r.res.ReplaceScalar(args[0])
		}
		parts := make([]string, 0, len(args))
		for _, a := range args {
			s, err := r.res.ReplaceString(a)
			if err != nil {
				return nil, err
			}
			parts = append(parts, s)
		}
		return strings.Join(parts, sep), nil
	case '@':
		items, err := r.res.ReplaceList(args)
		if err != nil {
			return nil, err
		}
		return pyexpr.NewList(items...), nil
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
		k, val, ok := splitNamed(a)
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
		d.Set(key, value)
	}
	return d, nil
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
