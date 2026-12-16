package running

import (
	"fmt"
	"sort"
	"strings"

	"github.com/samautomateai/gorobot/internal/pyexpr"
	"github.com/samautomateai/gorobot/internal/variables"
)

// This file ports robot.running.arguments: the user keyword argument spec
// parser, NamedArgumentResolver, VariableReplacer, ArgumentValidator and
// ArgumentMapper. Messages match Robot Framework 7.5.1.

// splitFromEquals is robot.utils.split_from_equals: the first "=" that is
// neither escaped nor inside a variable separates name and value.
func splitFromEquals(s string) (string, string, bool) {
	if !strings.Contains(s, "=") {
		return s, "", false
	}
	pos := 0
	for {
		m, ok := variables.Search(s, pos)
		end := len(s)
		if ok {
			end = m.Start
		}
		if i := unescapedEquals(s[pos:end]); i >= 0 {
			return s[:pos+i], s[pos+i+1:], true
		}
		if !ok {
			return s, "", false
		}
		pos = m.End
	}
}

func unescapedEquals(part string) int {
	for i := 0; i < len(part); i++ {
		if part[i] != '=' {
			continue
		}
		backslashes := 0
		for j := i - 1; j >= 0 && part[j] == '\\'; j-- {
			backslashes++
		}
		if backslashes%2 == 0 {
			return i
		}
	}
	return -1
}

// splitNamed detects name=value in a string argument (non-empty name that is
// not itself a complete variable).
func splitNamed(s string) (string, string, bool) {
	name, value, ok := splitFromEquals(s)
	if !ok || name == "" {
		return "", "", false
	}
	return name, value, true
}

func baseName(p string) string {
	b, _ := splitTyped(p)
	return b
}

func (s ArgSpec) bases(list []string) []string {
	out := make([]string, len(list))
	for i, p := range list {
		out[i] = baseName(p)
	}
	return out
}

func (s ArgSpec) positionalOrNamed() []string {
	n := min(s.PositionalOnly, len(s.Positional))
	return s.bases(s.Positional[n:])
}

// named is ArgumentSpec.named: named-only plus positional-or-named.
func (s ArgSpec) named() []string {
	return append(s.bases(s.NamedOnly), s.positionalOrNamed()...)
}

func (s ArgSpec) accepts(name string) bool {
	return s.KwArgs != "" || contains(s.named(), name)
}

// argName maps a call-site argument name to the declared (possibly typed) name.
func (s ArgSpec) argName(name string) string {
	for _, list := range [][]string{s.Positional, s.NamedOnly} {
		for _, p := range list {
			if baseName(p) == name || p == name {
				return p
			}
		}
	}
	return ""
}

func (s ArgSpec) hasDefault(p string) bool {
	if _, ok := s.Defaults[p]; ok {
		return true
	}
	for k := range s.Defaults {
		if baseName(k) == p {
			return true
		}
	}
	return false
}

func (s ArgSpec) errorf(format string, args ...any) error {
	name := ""
	if s.Name != "" {
		name = "'" + s.Name + "' "
	}
	typ := s.Type
	if typ == "" {
		typ = "Keyword"
	}
	return &ExecError{Message: typ + " " + name + fmt.Sprintf(format, args...) + "."}
}

func isDictVariable(s string) bool {
	m, ok := variables.Search(s, 0)
	return ok && m.Start == 0 && m.End == len(s) && m.Identifier == '&'
}

func isListVariable(s string) bool {
	m, ok := variables.Search(s, 0)
	return ok && m.Start == 0 && m.End == len(s) && m.Identifier == '@'
}

type namedArg struct {
	item  argItem
	dict  bool
	name  string
	value string
}

// expandItems ports NamedArgumentResolver.resolve and VariableReplacer.replace:
// it splits name=value arguments, resolves variables and expands @{list} and
// &{dict} arguments. Lazy keywords get raw strings unchanged.
func (r *Runner) expandItems(items []argItem, spec ArgSpec, lazy bool) ([]argItem, error) {
	if lazy {
		// Lazy keywords resolve their arguments themselves. Values that are
		// already resolved are escaped (robot.utils.escape) so that they are
		// not resolved again and are not taken as control words.
		out := make([]argItem, len(items))
		for i, it := range items {
			if it.lazy {
				it = argItem{value: it.raw}
			} else if s, ok := it.value.(string); ok {
				it = argItem{value: escapeItem(s)}
			}
			out[i] = it
		}
		return out, nil
	}
	known := max(spec.PositionalOnly, spec.Embedded)
	var positional []argItem
	var named []namedArg
	for i, it := range items {
		if i < known || it.named {
			if it.named {
				named = append(named, namedArg{item: it})
			} else {
				positional = append(positional, it)
			}
			continue
		}
		// Resolved values (for example extra items of list variables given to
		// run keyword variants, which Robot Framework escapes) are never
		// named arguments.
		text, isText := it.raw, it.lazy
		if isText && isDictVariable(text) {
			named = append(named, namedArg{item: it, dict: true})
			continue
		}
		if isText {
			if n, v, ok := splitFromEquals(text); ok && r.isNamed(n, len(named) > 0, spec, it.lazy) {
				named = append(named, namedArg{item: it, name: n, value: v})
				continue
			}
		}
		if len(named) > 0 {
			return nil, spec.errorf("got positional argument after named arguments")
		}
		positional = append(positional, it)
	}
	var out []argItem
	for i, it := range positional {
		if !it.lazy {
			out = append(out, it)
			continue
		}
		if i >= spec.Embedded && isListVariable(it.raw) {
			m, _ := variables.Search(it.raw, 0)
			v, err := r.res.Resolve(m)
			if err != nil {
				return nil, err
			}
			l, ok := v.(*pyexpr.List)
			if !ok {
				return nil, failf("Value of variable '%s' is not list or list-like.", it.raw)
			}
			for _, x := range l.Items {
				out = append(out, argItem{value: x})
			}
			continue
		}
		v, err := r.res.ReplaceScalar(it.raw)
		if err != nil {
			return nil, err
		}
		out = append(out, argItem{value: v})
	}
	for _, n := range named {
		switch {
		case n.item.named:
			out = append(out, n.item)
		case n.dict:
			v, err := r.res.ReplaceScalar(n.item.raw)
			if err != nil {
				return nil, err
			}
			d, ok := v.(*pyexpr.Dict)
			if !ok {
				return nil, failf("Value of variable '%s' is not dictionary or dictionary-like.", n.item.raw)
			}
			for _, k := range d.Keys() {
				ks, ok := k.(string)
				if !ok {
					return nil, failf("Argument names must be strings.")
				}
				val, _ := d.Get(k)
				out = append(out, argItem{name: ks, named: true, value: val})
			}
		case n.item.lazy:
			nameV, err := r.res.ReplaceScalar(n.name)
			if err != nil {
				return nil, err
			}
			name, ok := nameV.(string)
			if !ok {
				return nil, failf("Argument names must be strings.")
			}
			val, err := r.res.ReplaceScalar(n.value)
			if err != nil {
				return nil, err
			}
			out = append(out, argItem{name: name, named: true, value: val})
		default:
			out = append(out, argItem{name: variables.Unescape(n.name), named: true, value: variables.Unescape(n.value)})
		}
	}
	return out, nil
}

// isNamed is NamedArgumentResolver._is_named.
func (r *Runner) isNamed(name string, previousNamed bool, spec ArgSpec, raw bool) bool {
	if previousNamed || spec.KwArgs != "" {
		return true
	}
	if raw {
		v, err := r.res.ReplaceScalar(name)
		if err != nil {
			return false
		}
		s, ok := v.(string)
		if !ok {
			return false
		}
		name = s
	} else {
		name = variables.Unescape(name)
	}
	return contains(spec.named(), name)
}

// bind validates call arguments (ArgumentValidator.validate) and maps them to
// the spec (ArgumentMapper). Only explicitly given values are stored; callers
// apply defaults for missing ones.
func bind(name string, s ArgSpec, items []argItem) (*Bound, error) {
	if s.Name == "" {
		s.Name = name
	}
	b := &Bound{Values: map[string]any{}, given: map[string]bool{}}
	var positional []any
	type pair struct {
		name  string
		value any
	}
	var named []pair
	for _, it := range items {
		if it.named {
			named = append(named, pair{it.name, it.value})
			continue
		}
		if len(named) > 0 {
			return nil, s.errorf("got positional argument after named arguments")
		}
		positional = append(positional, it.value)
	}
	names := s.bases(s.Positional)
	posOnly := names[:min(s.PositionalOnly, len(names))]
	posOrNamed := s.positionalOrNamed()
	namedOnly := s.bases(s.NamedOnly)
	namedSet := map[string]bool{}
	for _, n := range named {
		namedSet[n.name] = true
	}
	// _validate_no_multiple_values
	for _, p := range names[:max(0, min(len(names), len(positional)-s.Embedded))] {
		if namedSet[p] && !contains(posOnly, p) {
			return nil, s.errorf("got multiple values for argument '%s'", p)
		}
	}
	// _validate_positional_limits
	count := len(positional)
	for n := range namedSet {
		if contains(posOrNamed, n) {
			count++
		}
	}
	minArgs := 0
	for _, p := range s.Positional {
		if !s.hasDefault(p) && !s.hasDefault(baseName(p)) {
			minArgs++
		}
	}
	maxArgs := len(s.Positional)
	if count < minArgs || (s.VarArgs == "" && count > maxArgs) {
		return nil, s.wrongCount(count, minArgs, maxArgs)
	}
	// _validate_no_mandatory_missing
	if len(positional) < len(names) {
		for i, p := range names[len(positional):] {
			if !s.hasDefault(s.Positional[len(positional)+i]) && !namedSet[p] {
				return nil, s.errorf("missing value for argument '%s'", p)
			}
		}
	}
	// _validate_no_named_only_missing
	var missing []string
	for i, p := range namedOnly {
		if !namedSet[p] && !s.hasDefault(s.NamedOnly[i]) {
			missing = append(missing, p)
		}
	}
	if len(missing) > 0 {
		sort.Strings(missing)
		return nil, s.errorf("missing named-only argument%s %s", pluralS(len(missing)), seq2str(toAny(missing)))
	}
	// _validate_no_extra_named
	if s.KwArgs == "" {
		var extra []string
		for n := range namedSet {
			if !contains(posOrNamed, n) && !contains(namedOnly, n) {
				extra = append(extra, n)
			}
		}
		if len(extra) > 0 {
			sort.Strings(extra)
			return nil, s.errorf("got unexpected named argument%s %s", pluralS(len(extra)), seq2str(toAny(extra)))
		}
	}
	b.Positional = positional
	for _, n := range named {
		b.Named = append(b.Named, [2]any{n.name, n.value})
	}
	// ArgumentMapper
	for i, p := range s.Positional {
		if i < len(positional) {
			b.Values[p] = positional[i]
			b.given[p] = true
		}
	}
	if len(positional) > len(s.Positional) {
		b.VarArgs = positional[len(s.Positional):]
	}
	if s.KwArgs != "" {
		b.KwArgs = pyexpr.NewDict()
	}
	for _, n := range named {
		if contains(posOrNamed, n.name) || contains(namedOnly, n.name) {
			decl := s.argName(n.name)
			b.Values[decl] = n.value
			b.given[decl] = true
			continue
		}
		b.KwArgs.Set(n.name, n.value)
	}
	return b, nil
}

// wrongCount is ArgumentValidator._raise_wrong_count.
func (s ArgSpec) wrongCount(count, minArgs, maxArgs int) error {
	minArgs -= s.Embedded
	maxArgs -= s.Embedded
	var expected string
	switch {
	case minArgs == maxArgs && s.VarArgs == "":
		expected = fmt.Sprintf("%d argument%s", minArgs, pluralS(minArgs))
	case s.VarArgs == "":
		expected = fmt.Sprintf("%d to %d arguments", minArgs, maxArgs)
	default:
		expected = fmt.Sprintf("at least %d argument%s", minArgs, pluralS(minArgs))
	}
	if s.KwArgs != "" || len(s.NamedOnly) > 0 {
		expected = strings.ReplaceAll(expected, "argument", "non-named argument")
	}
	return s.errorf("expected %s, got %d", expected, count-s.Embedded)
}

func pluralS(n int) string {
	if n == 1 || n == -1 {
		return ""
	}
	return "s"
}

func toAny(items []string) []any {
	out := make([]any, len(items))
	for i, s := range items {
		out[i] = s
	}
	return out
}

// UserSpec builds a spec from user keyword [Arguments] like Robot Framework's
// UserKeywordArgumentParser, reporting all problems at once.
func UserSpec(args []string) (ArgSpec, error) {
	s := ArgSpec{Defaults: map[string]any{}}
	var errs []string
	report := func(msg string) { errs = append(errs, msg) }
	namedOnlySeen := false
	target := &s.Positional
	for _, a := range args {
		arg, def, hasDef := splitFromEquals(a)
		m, ok := variables.Search(arg, 0)
		valid := ok && m.Start == 0 && m.End == len(arg) && len(m.Items) == 0 && strings.ContainsRune("$@&", rune(m.Identifier))
		separator := valid && m.Identifier == '@' && m.Base == ""
		if !valid {
			report(fmt.Sprintf("Invalid argument syntax '%s'.", arg))
			if s.KwArgs != "" {
				report("Only last argument can be kwargs.")
			}
			continue
		}
		if _, typ := splitTyped(m.Base); typ != "" {
			if _, err := TypeFromVariable('$', typ); err != nil {
				report(fmt.Sprintf("Invalid argument '%s': %s", arg, err.Error()))
			}
		}
		if hasDef && arg[0] != '$' {
			kind := "dictionary"
			if arg[0] == '@' {
				kind = "list"
			}
			report(fmt.Sprintf("Only normal arguments accept default values, %s arguments like '%s' do not.", kind, arg))
			hasDef = false
		}
		switch {
		case s.KwArgs != "":
			report("Only last argument can be kwargs.")
		case hasDef:
			*target = append(*target, m.Base)
			s.Defaults[m.Base] = def
		case m.Identifier == '&':
			s.KwArgs = m.Base
		case m.Identifier == '@':
			if namedOnlySeen {
				report("Cannot have multiple varargs.")
			} else if !separator {
				s.VarArgs = m.Base
			}
			namedOnlySeen = true
			target = &s.NamedOnly
		default:
			if len(s.Defaults) > 0 && !namedOnlySeen {
				report("Non-default argument after default arguments.")
			}
			*target = append(*target, m.Base)
		}
	}
	if len(errs) > 0 {
		return s, dataErrorf("Invalid argument specification: %s", formatErrors(errs))
	}
	return s, nil
}

// escapeItem is robot.utils.escape.
func escapeItem(s string) string {
	switch s {
	case "ELSE", "ELSE IF", "AND", "WITH NAME", "AS":
		return "\\" + s
	}
	for _, seq := range []string{"\\", "${", "@{", "%{", "&{", "*{", "="} {
		s = strings.ReplaceAll(s, seq, "\\"+seq)
	}
	return s
}
