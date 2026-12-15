package running

import (
	"strings"

	"github.com/samautomateai/gorobot/internal/pyexpr"
	"github.com/samautomateai/gorobot/internal/variables"
)

// This file ports the "run keyword variant" machinery of BuiltIn: the
// arguments of keywords such as Run Keyword If are resolved only partially
// (run_keyword_variant(resolve=N)) and the executed keyword's name and
// arguments are resolved by run_keyword itself.

// lazyItems wraps unresolved argument strings.
func lazyItems(raw []string) []argItem {
	return rawItems(raw)
}

func (r *Runner) inTeardown() bool { return r.teardown > 0 }

// replaceListItem resolves one item like Replacer._replace_list([item]):
// list variables are expanded. Errors are ignored in teardowns when asked.
func (r *Runner) replaceListItem(it argItem, ignoreErrors bool) ([]any, error) {
	if !it.lazy {
		return []any{it.value}, nil
	}
	vals, err := r.res.ReplaceList([]string{it.raw})
	if err != nil {
		if ignoreErrors {
			return []any{r.res.ReplaceStringIgnoreErrors(it.raw)}, nil
		}
		return nil, err
	}
	return vals, nil
}

// replaceListUntil is Replacer._replace_list_until: items are resolved until
// limit values exist; extra values from list variables are kept as values
// (Robot Framework escapes them) and the remaining items stay unresolved.
func (r *Runner) replaceListUntil(items []argItem, limit int, ignoreErrors bool) ([]argItem, error) {
	var replaced []argItem
	i := 0
	for len(replaced) < limit && i < len(items) {
		vals, err := r.replaceListItem(items[i], ignoreErrors)
		if err != nil {
			return nil, err
		}
		for _, v := range vals {
			replaced = append(replaced, argItem{value: v})
		}
		i++
	}
	return append(replaced, items[i:]...), nil
}

// variantItems resolves the first resolve arguments of a run keyword
// variant and validates the minimum argument count.
func (r *Runner) variantItems(raw []string, resolve, minArgs int, kwName string) ([]argItem, error) {
	items := lazyItems(raw)
	if resolve > 0 {
		var err error
		items, err = r.replaceListUntil(items, resolve, false)
		if err != nil {
			return nil, err
		}
	}
	if len(items) < minArgs {
		plural := "s"
		if minArgs == 1 {
			plural = ""
		}
		return nil, failf("Keyword 'BuiltIn.%s' expected at least %d argument%s, got %d.", kwName, minArgs, plural, len(items))
	}
	return items, nil
}

func isControlWord(it argItem, word string) bool {
	return it.lazy && it.raw == word
}

func itemRepr(items []argItem) string {
	vals := make([]any, len(items))
	for i, it := range items {
		if it.lazy {
			vals[i] = it.raw
		} else {
			vals[i] = it.value
		}
	}
	return pyexpr.Repr(pyexpr.NewList(vals...))
}

// runKeyword is BuiltIn.run_keyword with _replace_variables_in_name.
func (r *Runner) runKeyword(name argItem, args []argItem) (any, error) {
	if !name.lazy {
		s, ok := name.value.(string)
		if !ok {
			return nil, failf("Keyword name must be a string.")
		}
		return r.RunKeywordItems(s, args)
	}
	raw := name.raw
	m, found, err := variables.SearchStrict(raw, 0)
	if err != nil {
		return nil, dataErrorf("%s", err.Error())
	}
	if !found {
		return r.RunKeywordItems(variables.Unescape(raw), args)
	}
	if m.Identifier == '@' && m.Start == 0 && m.End == len(raw) {
		all := append([]argItem{name}, args...)
		resolved, err := r.replaceListUntil(all, 1, r.inTeardown())
		if err != nil {
			return nil, err
		}
		if len(resolved) == 0 {
			return nil, dataErrorf("Keyword name missing: Given arguments %s resolved to an empty list.", itemRepr(all))
		}
		return r.runKeyword(resolved[0], resolved[1:])
	}
	var replaced any
	if r.inTeardown() {
		v, err := r.res.ReplaceScalar(raw)
		if err != nil {
			v = r.res.ReplaceStringIgnoreErrors(raw)
		}
		replaced = v
	} else {
		replaced, err = r.res.ReplaceScalar(raw)
		if err != nil {
			return nil, err
		}
	}
	s, ok := replaced.(string)
	if !ok {
		return nil, failf("Keyword name must be a string.")
	}
	// A keyword accepting embedded arguments gets the original name so that
	// non-string values can be used as embedded arguments.
	if r.acceptsEmbedded(s) && r.acceptsEmbedded(raw) {
		return r.RunKeywordItems(raw, args)
	}
	return r.RunKeywordItems(s, args)
}

func (r *Runner) acceptsEmbedded(name string) bool {
	h, err := r.findKeyword(name)
	return err == nil && h != nil && h.embedded != nil
}

// runKeywordIf is BuiltIn.run_keyword_if called with resolved condition.
func (r *Runner) runKeywordIf(items []argItem) (any, error) {
	cond, name, args := items[0], items[1], items[2:]
	args, branch, err := r.splitElifOrElse(args)
	if err != nil {
		return nil, err
	}
	ok, err := r.isTrue(cond.value)
	if err != nil {
		return nil, err
	}
	if ok {
		return r.runKeyword(name, args)
	}
	return branch()
}

// splitElifOrElse is BuiltIn._split_elif_or_else_branch.
func (r *Runner) splitElifOrElse(args []argItem) ([]argItem, func() (any, error), error) {
	for _, spec := range []struct {
		word     string
		required int
		what     string
	}{{"ELSE IF", 2, "condition and keyword"}, {"ELSE", 1, "keyword"}} {
		idx := -1
		for i, it := range args {
			if isControlWord(it, spec.word) {
				idx = i
				break
			}
		}
		if idx < 0 {
			continue
		}
		branch, err := r.replaceListUntil(args[idx+1:], spec.required, false)
		if err != nil {
			return nil, nil, err
		}
		if len(branch) < spec.required {
			return nil, nil, dataErrorf("%s requires %s.", spec.word, spec.what)
		}
		if spec.word == "ELSE IF" {
			return args[:idx], func() (any, error) { return r.runKeywordIf(branch) }, nil
		}
		return args[:idx], func() (any, error) { return r.runKeyword(branch[0], branch[1:]) }, nil
	}
	return args, func() (any, error) { return nil, nil }, nil
}

// splitRunKeywords is BuiltIn._split_run_keywords.
func (r *Runner) splitRunKeywords(items []argItem) ([][]argItem, error) {
	hasAnd := false
	for _, it := range items {
		if isControlWord(it, "AND") {
			hasAnd = true
			break
		}
	}
	var calls [][]argItem
	if !hasAnd {
		for _, it := range items {
			if it.lazy && isListVariable(it.raw) {
				vals, err := r.replaceListItem(it, r.inTeardown())
				if err != nil {
					return nil, err
				}
				for _, v := range vals {
					calls = append(calls, []argItem{{value: v}})
				}
				continue
			}
			calls = append(calls, []argItem{it})
		}
		return calls, nil
	}
	var cur []argItem
	for _, it := range items {
		if isControlWord(it, "AND") {
			calls = append(calls, cur)
			cur = nil
			continue
		}
		cur = append(cur, it)
	}
	return append(calls, cur), nil
}

// runKeywords is BuiltIn._run_keywords over Run Keywords calls; an empty
// call between ANDs fails when it is reached.
func (r *Runner) runKeywords(calls [][]argItem) error {
	var errs []*ExecError
	for _, call := range calls {
		if len(call) == 0 {
			return dataErrorf("AND must have keyword before and after.")
		}
		_, err := r.runKeyword(call[0], call[1:])
		if err == nil {
			continue
		}
		e := asExec(err)
		if isExecutionPassed(e) {
			return withEarlierFailures(errs, e)
		}
		errs = append(errs, e)
		if !e.canContinue(r.failureMode(false)) {
			break
		}
	}
	return failuresOrNil(errs)
}

func isExecutionPassed(e *ExecError) bool {
	switch e.Kind {
	case KindPassExecution, KindReturn, KindBreak, KindContinue:
		return true
	}
	return false
}

// setVariableIf is BuiltIn.set_variable_if with a resolved condition.
func (r *Runner) setVariableIf(cond any, values []argItem) (any, error) {
	for {
		var err error
		values, err = r.verifySetVariableIfValues(values)
		if err != nil {
			return nil, err
		}
		ok, err := r.isTrue(cond)
		if err != nil {
			return nil, err
		}
		if ok {
			return r.itemScalar(values[0])
		}
		if len(values) == 1 {
			return nil, nil
		}
		if len(values) == 2 {
			return r.itemScalar(values[1])
		}
		cond, err = r.itemScalar(values[1])
		if err != nil {
			return nil, err
		}
		values = values[2:]
	}
}

func (r *Runner) verifySetVariableIfValues(values []argItem) ([]argItem, error) {
	for {
		if len(values) == 0 {
			return nil, failf("At least one value is required.")
		}
		if !values[0].lazy || !isListVariable(values[0].raw) {
			return values, nil
		}
		v, err := r.res.ReplaceScalar(strings.Replace(values[0].raw, "@", "$", 1))
		if err != nil {
			return nil, err
		}
		items, err := pyexpr.Iterate(v)
		if err != nil {
			return nil, failf("Value of variable '%s' is not list or list-like.", values[0].raw)
		}
		expanded := make([]argItem, 0, len(items)+len(values)-1)
		for _, x := range items {
			expanded = append(expanded, argItem{value: x})
		}
		values = append(expanded, values[1:]...)
	}
}

func (r *Runner) itemScalar(it argItem) (any, error) {
	if !it.lazy {
		return it.value, nil
	}
	return r.res.ReplaceScalar(it.raw)
}
