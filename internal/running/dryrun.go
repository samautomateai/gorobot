package running

import (
	"fmt"
	"strings"

	"github.com/samautomateai/gorobot/internal/variables"
)

// Library keywords that are executed even in dry-run mode because they
// affect keyword resolution.
var dryRunExecuted = map[string]bool{
	normName("Import Library"): true, normName("Import Resource"): true, normName("Import Variables"): true,
	normName("Set Library Search Order"): true, normName("Comment"): true, normName("No Operation"): true,
}

// Run-keyword variants whose nested keyword is validated in dry-run mode,
// mapped to the index of the keyword name argument.
var dryRunNested = map[string]int{
	normName("Run Keyword"): 0, normName("Run Keyword And Ignore Error"): 0, normName("Run Keyword And Return Status"): 0,
	normName("Run Keyword And Continue On Failure"): 0, normName("Run Keyword And Expect Error"): 1,
	normName("Run Keyword And Return"): 0, normName("Run Keyword And Warn On Failure"): 0, normName("Repeat Keyword"): 1,
	normName("Wait Until Keyword Succeeds"): 2, normName("Run Keyword If"): 1, normName("Run Keyword Unless"): 1,
	normName("Run Keyword And Return If"): 1,
}

// dryStep validates a step without executing library keywords.
func (r *Runner) dryStep(st Step, cont bool) error {
	switch st.Kind {
	case "KEYWORD":
		if r.template != "" && len(r.kwStack) == 0 {
			return r.runTemplated(st)
		}
		return r.dryKeyword(st)
	case "IF", "TRY":
		res := r.startResult(&Result{Type: st.Kind})
		r.stack = append(r.stack, res)
		var failures []*ExecError
		for _, b := range st.Branches {
			br := r.startResult(&Result{Type: "BRANCH", BranchType: b.Kind, Condition: strings.Join(b.Args, " ")})
			r.stack = append(r.stack, br)
			err := r.runSteps(b.Body, cont)
			r.stack = r.stack[:len(r.stack)-1]
			if ferr := r.finish(br, err); ferr != nil && !asExec(ferr).isFlow() {
				failures = append(failures, asExec(ferr))
			}
		}
		r.stack = r.stack[:len(r.stack)-1]
		return r.finish(res, failuresOrNil(failures))
	case "FOR", "WHILE", "GROUP":
		res := r.startResult(&Result{Type: st.Kind, Name: st.Name})
		if st.Kind == "FOR" {
			res.Flavor, res.Assign, res.Values = splitFor(st.Args)
		}
		if len(st.Body) == 0 && st.Kind != "GROUP" {
			return r.finish(res, &ExecError{Message: fmt.Sprintf("%s loop cannot be empty.", st.Kind), Syntax: true})
		}
		r.stack = append(r.stack, res)
		it := res
		if st.Kind != "GROUP" {
			it = r.startResult(&Result{Type: "ITERATION"})
			r.stack = append(r.stack, it)
		}
		err := r.runSteps(st.Body, cont)
		if st.Kind != "GROUP" {
			r.stack = r.stack[:len(r.stack)-1]
			r.finish(it, err)
		}
		r.stack = r.stack[:len(r.stack)-1]
		if e := asExec(err); e != nil && e.isFlow() {
			err = nil
		}
		return r.finish(res, err)
	case "RETURN", "BREAK", "CONTINUE", "VAR":
		res := r.startResult(&Result{Type: st.Kind, Values: st.Args})
		if st.Kind == "VAR" && len(st.Args) > 0 {
			res.Name = st.Args[0]
		}
		return r.finish(res, nil)
	}
	res := r.startResult(&Result{Type: "ERROR", Values: append([]string{st.Name}, st.Args...)})
	return r.finish(res, &ExecError{Message: st.Error, Syntax: true})
}

func (r *Runner) dryKeyword(st Step) error {
	res := r.startResult(&Result{Type: "KEYWORD", Name: st.Name, Args: st.Args, Assign: normalizeAssign(st.Assign)})
	if r.depth >= maxDepth {
		return r.finish(res, nil)
	}
	h, err := r.findKeyword(st.Name)
	if err != nil {
		return r.finish(res, err)
	}
	if h == nil {
		if strings.Contains(st.Name, "${") {
			return r.finish(res, nil)
		}
		return r.finish(res, &ExecError{Message: fmt.Sprintf("No keyword with name '%s' found.", st.Name), Syntax: true})
	}
	r.describe(res, h)
	if err := checkAssign(st.Assign); err != nil {
		return r.finish(res, err)
	}
	r.stack = append(r.stack, res)
	r.depth++
	err = r.dryInvoke(h, st.Args)
	r.depth--
	r.stack = r.stack[:len(r.stack)-1]
	return r.finish(res, err)
}

// countable reports whether argument count validation is possible without
// resolving variables (list or dictionary expansion makes it unknown).
func countable(args []string) bool {
	for _, a := range args {
		if m, ok := variables.Search(a, 0); ok && m.Start == 0 && m.End == len(a) && (m.Identifier == '@' || m.Identifier == '&') {
			return false
		}
	}
	return true
}

func dryItems(args []string, spec ArgSpec) []argItem {
	items := make([]argItem, 0, len(args))
	for _, a := range args {
		if n, _, ok := splitNamed(a); ok && spec.accepts(n) {
			items = append(items, argItem{name: n, named: true, value: a})
			continue
		}
		items = append(items, argItem{value: a})
	}
	return items
}

func (r *Runner) dryInvoke(h *handler, args []string) error {
	if h.lib != nil {
		key := normName(h.lib.Name)
		if dryRunExecuted[key] {
			_, err := r.invoke(h, rawItems(args), r.current())
			return err
		}
		if idx, ok := dryRunNested[key]; ok && h.library == r.builtin {
			if idx < len(args) && !strings.Contains(args[idx], "${") {
				return r.dryKeyword(Step{Kind: "KEYWORD", Name: args[idx], Args: args[idx+1:]})
			}
			return nil
		}
		if h.lib.Lazy || !countable(args) {
			return nil
		}
		_, err := bind(h.fullName(), h.lib.Spec, dryItems(args, h.lib.Spec))
		return err
	}
	k := h.user
	if k.Error != "" {
		return &ExecError{Message: k.Error, Syntax: true}
	}
	spec, err := UserSpec(k.Args)
	if err != nil {
		return &ExecError{Message: err.Error(), Syntax: true}
	}
	if h.embedded == nil && countable(args) {
		if _, err := bind(k.Name, spec, dryItems(args, spec)); err != nil {
			return err
		}
	}
	for _, kw := range r.kwStack {
		if kw == k {
			return nil // avoid infinite recursion when validating recursive keywords
		}
	}
	if len(k.Body) == 0 && len(k.Return) == 0 {
		return &ExecError{Message: "User keyword cannot be empty.", Syntax: true}
	}
	r.scopes.StartKeyword()
	r.kwStack = append(r.kwStack, k)
	prev := r.template
	r.template = ""
	err = r.runSteps(k.Body, true)
	r.template = prev
	r.kwStack = r.kwStack[:len(r.kwStack)-1]
	r.scopes.EndKeyword()
	if e := asExec(err); e != nil && e.isFlow() {
		return nil
	}
	return err
}
