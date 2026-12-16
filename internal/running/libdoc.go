package running

import (
	"os"
	"path/filepath"
	"sort"
	"strings"

	"github.com/samautomateai/gorobot/internal/pyexpr"
)

// ArgDoc documents one keyword argument (libdoc spec version 3 subset).
type ArgDoc struct {
	Name         string   `json:"name"`
	Types        []string `json:"types"`
	DefaultValue *string  `json:"defaultValue"`
	Kind         string   `json:"kind"`
	Required     bool     `json:"required"`
	Repr         string   `json:"repr"`
}

// KeywordDoc documents a keyword.
type KeywordDoc struct {
	Name     string   `json:"name"`
	Args     []ArgDoc `json:"args"`
	Doc      string   `json:"doc"`
	ShortDoc string   `json:"shortdoc"`
	Tags     []string `json:"tags"`
	Source   string   `json:"source,omitempty"`
	Lineno   int      `json:"lineno,omitempty"`
}

// LibraryDoc documents a library or resource file.
type LibraryDoc struct {
	SpecVersion int          `json:"specversion"`
	Name        string       `json:"name"`
	Doc         string       `json:"doc"`
	Version     string       `json:"version"`
	Generated   string       `json:"generated"`
	Type        string       `json:"type"`
	Scope       string       `json:"scope"`
	DocFormat   string       `json:"docFormat"`
	Source      string       `json:"source,omitempty"`
	Inits       []KeywordDoc `json:"inits"`
	Keywords    []KeywordDoc `json:"keywords"`
	Tags        []string     `json:"tags"`
	TypeDocs    []any        `json:"typedocs"`
}

func defaultRepr(v any) string {
	switch x := v.(type) {
	case pythonDefault:
		return x.repr
	case string:
		return x
	case nil:
		return "None"
	}
	return pyexpr.Repr(v)
}

func argDocs(spec ArgSpec, types map[string]string) []ArgDoc {
	out := []ArgDoc{}
	mk := func(name, kind string, def any, hasDef bool) ArgDoc {
		base, typ := splitTyped(name)
		if t, ok := types[base]; ok && typ == "" {
			typ = t
		}
		a := ArgDoc{Name: base, Kind: kind, Types: []string{}, Required: !hasDef && (kind == "POSITIONAL_OR_NAMED" || kind == "NAMED_ONLY")}
		if typ != "" {
			a.Types = []string{typ}
		}
		repr := base
		if typ != "" {
			repr += ": " + typ
		}
		if hasDef {
			d := defaultRepr(def)
			a.DefaultValue = &d
			if typ != "" {
				repr += " = " + d
			} else {
				repr += "=" + d
			}
		}
		switch kind {
		case "VAR_POSITIONAL":
			repr = "*" + repr
		case "VAR_NAMED":
			repr = "**" + repr
		}
		a.Repr = repr
		return a
	}
	for _, p := range spec.Positional {
		def, ok := spec.Defaults[p]
		out = append(out, mk(p, "POSITIONAL_OR_NAMED", def, ok))
	}
	if spec.VarArgs != "" {
		out = append(out, mk(spec.VarArgs, "VAR_POSITIONAL", nil, false))
	} else if len(spec.NamedOnly) > 0 {
		out = append(out, ArgDoc{Name: "", Kind: "NAMED_ONLY_MARKER", Types: []string{}, Repr: "*"})
	}
	for _, p := range spec.NamedOnly {
		def, ok := spec.Defaults[p]
		out = append(out, mk(p, "NAMED_ONLY", def, ok))
	}
	if spec.KwArgs != "" {
		out = append(out, mk(spec.KwArgs, "VAR_NAMED", nil, false))
	}
	return out
}

func shortDoc(doc string) string {
	para, _, _ := strings.Cut(strings.TrimSpace(doc), "\n\n")
	return strings.Join(strings.Fields(para), " ")
}

// Libdoc builds documentation for a library name, Python module/path or resource file.
func (r *Runner) Libdoc(name string, args []any) (*LibraryDoc, error) {
	doc := &LibraryDoc{SpecVersion: 3, Name: name, Type: "LIBRARY", Scope: "GLOBAL", DocFormat: "ROBOT", Tags: []string{}, TypeDocs: []any{}, Inits: []KeywordDoc{}}
	ext := strings.ToLower(filepath.Ext(name))
	if ext == ".resource" || ext == ".robot" || ext == ".txt" || ext == ".tsv" {
		raw, err := os.ReadFile(name)
		if err != nil {
			return nil, dataErrorf("Resource file '%s' does not exist.", name)
		}
		abs, _ := filepath.Abs(name)
		rf, err := ParseResource(abs, string(raw))
		if err != nil {
			return nil, err
		}
		doc.Name, doc.Type, doc.Doc, doc.Source = rf.Name, "RESOURCE", rf.Doc, abs
		for _, k := range rf.Keywords {
			spec, err := UserSpec(k.Args)
			if err != nil {
				spec = ArgSpec{}
			}
			for key, v := range spec.Defaults {
				spec.Defaults[key] = v
			}
			tags := append([]string{}, k.Tags...)
			doc.Keywords = append(doc.Keywords, KeywordDoc{Name: k.Name, Args: argDocs(spec, nil), Doc: k.Doc, ShortDoc: shortDoc(k.Doc), Tags: tags, Source: abs, Lineno: k.Line})
		}
		sortKeywords(doc.Keywords)
		return doc, nil
	}
	var lib *Library
	switch {
	case normName(name) == "builtin":
		lib = r.builtin
	default:
		if f, ok := libraryRegistry[normName(name)]; ok {
			var err error
			if lib, err = f(r, args); err != nil {
				return nil, err
			}
		} else {
			var err error
			if lib, err = r.pythonLibrary(name, args); err != nil {
				return nil, dataErrorf("Importing library '%s' failed: %v", name, err)
			}
		}
	}
	doc.Name = lib.Name
	for _, k := range lib.Keywords {
		doc.Keywords = append(doc.Keywords, KeywordDoc{Name: k.Name, Args: argDocs(k.Spec, k.Types), Doc: k.Doc, ShortDoc: shortDoc(k.Doc), Tags: []string{}})
	}
	sortKeywords(doc.Keywords)
	return doc, nil
}

func sortKeywords(kws []KeywordDoc) {
	sort.SliceStable(kws, func(i, j int) bool { return strings.ToLower(kws[i].Name) < strings.ToLower(kws[j].Name) })
}
