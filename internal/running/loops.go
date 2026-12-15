package running

import (
	"fmt"
	"regexp"
	"strings"
	"time"

	"github.com/samautomateai/gorobot/internal/pyexpr"
	"github.com/samautomateai/gorobot/internal/variables"
)

func (r *Runner) runFor(st Step, cont bool) error {
	flavor, vars, rawValues := splitFor(st.Args)
	res := r.startResult(&Result{Type: "FOR", Flavor: flavor, Assign: vars, Values: rawValues})
	hasSep := false
	for _, a := range st.Args {
		if a == flavor {
			hasSep = true
		}
	}
	switch {
	case !hasSep:
		return r.finish(res, &ExecError{Message: "FOR loop has no 'IN' or other valid separator.", Syntax: true})
	case len(vars) == 0:
		return r.finish(res, &ExecError{Message: "FOR loop has no loop variables.", Syntax: true})
	case len(st.Body) == 0:
		return r.finish(res, &ExecError{Message: "FOR loop cannot be empty.", Syntax: true})
	}
	for _, v := range vars {
		if !variables.IsAssign(v, false) || v[0] != '$' && !(len(vars) == 1 && v[0] != '%') {
			return r.finish(res, &ExecError{Message: fmt.Sprintf("Invalid FOR loop variable '%s'.", v), Syntax: true})
		}
	}
	var opts map[string]string
	rawValues, opts = forOptions(flavor, rawValues)
	for k, v := range opts {
		switch k {
		case "start":
			res.Start2 = v
		case "mode":
			res.Mode = v
		case "fill":
			res.Fill = v
		}
	}
	// Typed loop variables: ${x: int} (TypeInfo.from_variable).
	types := make([]*TypeInfo, len(vars))
	for i, v := range vars {
		name := strings.TrimSpace(strings.TrimSuffix(v, "="))
		if _, typ := splitTyped(name[2 : len(name)-1]); typ != "" {
			info, terr := TypeFromVariable('$', typ)
			if terr != nil {
				return r.finish(res, &ExecError{Message: fmt.Sprintf("Invalid FOR loop variable '%s': %s", name, terr.Error()), Syntax: true})
			}
			types[i] = info
		}
	}
	iterations, err := r.forIterations(flavor, vars, rawValues, opts)
	if err != nil {
		return r.finish(res, err)
	}
	r.stack = append(r.stack, res)
	defer func() { r.stack = r.stack[:len(r.stack)-1] }()
	var failures []*ExecError
	for _, values := range iterations {
		if err := r.checkTimeout(); err != nil {
			return r.finish(res, err)
		}
		it := r.startResult(&Result{Type: "ITERATION"})
		for i, v := range vars {
			name := strings.TrimSpace(strings.TrimSuffix(v, "="))
			it.IterVars = append(it.IterVars, [2]string{name, pyexpr.Str(values[i])})
			rawBase, _ := splitTyped(name[2 : len(name)-1])
			base, rerr := r.res.ReplaceString(rawBase)
			if rerr != nil {
				return r.finish(res, r.finish(it, rerr))
			}
			value := values[i]
			if types[i] != nil {
				converted, cerr := convertNamed(types[i], value, &name, "FOR loop variable")
				if cerr != nil {
					return r.finish(res, r.finish(it, cerr))
				}
				value = converted
			}
			r.scopes.SetLocal(base, value)
		}
		r.stack = append(r.stack, it)
		err := r.runSteps(st.Body, cont)
		r.stack = r.stack[:len(r.stack)-1]
		ferr := r.finish(it, err)
		if ferr == nil {
			continue
		}
		e := asExec(ferr)
		switch e.Kind {
		case KindBreak:
			return r.finish(res, failuresOrNil(failures))
		case KindContinue:
			continue
		}
		if e.canContinue(cont || r.teardown > 0) {
			failures = append(failures, e)
			continue
		}
		if len(failures) > 0 && !e.isFlow() {
			return r.finish(res, combine(append(failures, e)))
		}
		return r.finish(res, e)
	}
	if len(iterations) == 0 {
		it := r.startResult(&Result{Type: "ITERATION", Status: NOTRUN})
		for _, v := range vars {
			it.IterVars = append(it.IterVars, [2]string{strings.TrimSpace(strings.TrimSuffix(v, "=")), ""})
		}
		r.markNotRun(it, st.Body)
		it.Status = NOTRUN
	}
	return r.finish(res, failuresOrNil(failures))
}

func failuresOrNil(f []*ExecError) error {
	if len(f) == 0 {
		return nil
	}
	return combine(f)
}

var forOptionRe = regexp.MustCompile(`^(start|mode|fill)=(.*)$`)

func forOptions(flavor string, values []string) ([]string, map[string]string) {
	opts := map[string]string{}
	allowed := map[string][]string{"IN ENUMERATE": {"start"}, "IN ZIP": {"mode", "fill"}}[flavor]
	for len(values) > 0 {
		m := forOptionRe.FindStringSubmatch(values[len(values)-1])
		if m == nil || !contains(allowed, m[1]) {
			break
		}
		if _, dup := opts[m[1]]; dup {
			break
		}
		opts[m[1]] = m[2]
		values = values[:len(values)-1]
	}
	return values, opts
}

func (r *Runner) forIterations(flavor string, vars, raw []string, opts map[string]string) ([][]any, error) {
	n := len(vars)
	group := func(values []any) ([][]any, error) {
		if n > 1 && len(values)%n != 0 {
			return nil, failf("Number of FOR loop values should be multiple of its variables. Got %d variables but %d value%s.", n, len(values), plural1(len(values)))
		}
		var out [][]any
		for i := 0; i+n <= len(values); i += n {
			out = append(out, values[i:i+n])
		}
		return out, nil
	}
	unpack := func(items []any) ([][]any, error) {
		var out [][]any
		for _, it := range items {
			if n == 1 {
				out = append(out, []any{it})
				continue
			}
			parts, err := listLike(it)
			if err != nil || len(parts) != n {
				return nil, failf("Number of FOR loop values should be multiple of its variables. Got %d variables but %d value%s.", n, len(parts), plural1(len(parts)))
			}
			out = append(out, parts)
		}
		return out, nil
	}
	switch flavor {
	case "IN":
		if r.isDictIteration(raw) {
			pairs, err := r.dictPairs(raw)
			if err != nil {
				return nil, err
			}
			if n > 2 {
				return nil, failf("Number of FOR loop variables must be 1 or 2 when iterating over dictionaries, got %d.", n)
			}
			return unpack(pairs)
		}
		values, err := r.res.ReplaceList(raw)
		if err != nil {
			return nil, err
		}
		return group(values)
	case "IN RANGE":
		values, err := r.res.ReplaceList(raw)
		if err != nil {
			return nil, err
		}
		if len(values) < 1 || len(values) > 3 {
			return nil, failf("FOR IN RANGE expected 1-3 values, got %d.", len(values))
		}
		nums := make([]any, len(values))
		allInt := true
		for i, v := range values {
			num, err := r.toNumber(v)
			if err != nil {
				return nil, failf("Converting FOR IN RANGE value '%s' to number failed: %v", pyexpr.Str(v), err)
			}
			nums[i] = num
			if _, isInt := num.(int64); !isInt {
				allInt = false
			}
		}
		start, stop, step := any(int64(0)), nums[0], any(int64(1))
		if len(nums) > 1 {
			start, stop = nums[0], nums[1]
		}
		if len(nums) > 2 {
			step = nums[2]
		}
		var items []any
		if allInt {
			s, e, st := start.(int64), stop.(int64), step.(int64)
			if st == 0 {
				return nil, failf("FOR IN RANGE step cannot be zero.")
			}
			for i := s; (st > 0 && i < e) || (st < 0 && i > e); i += st {
				items = append(items, i)
			}
		} else {
			f := func(v any) float64 { x, _ := pyexpr.ToFloat(v); return x.(float64) }
			s, e, st := f(start), f(stop), f(step)
			if st == 0 {
				return nil, failf("FOR IN RANGE step cannot be zero.")
			}
			for i := 0; ; i++ {
				v := s + float64(i)*st
				if st > 0 && v >= e || st < 0 && v <= e {
					break
				}
				items = append(items, v)
			}
		}
		return group(items)
	case "IN ENUMERATE":
		start := int64(0)
		if s, ok := opts["start"]; ok {
			v, err := r.res.ReplaceScalar(s)
			if err != nil {
				return nil, err
			}
			iv, err := pyexpr.ToInt(v, 10)
			if err != nil {
				return nil, failf("Invalid FOR IN ENUMERATE start value '%s'.", s)
			}
			start = iv.(int64)
		}
		var base [][]any
		var err error
		if r.isDictIteration(raw) {
			pairs, derr := r.dictPairs(raw)
			if derr != nil {
				return nil, derr
			}
			for _, p := range pairs {
				base = append(base, p.(*pyexpr.List).Items)
			}
		} else {
			values, rerr := r.res.ReplaceList(raw)
			if rerr != nil {
				return nil, rerr
			}
			inner := n - 1
			if inner < 1 {
				inner = 1
			}
			if len(values)%inner != 0 {
				return nil, failf("Number of FOR loop values should be multiple of its variables (excluding the index). Got %d variables but %d values.", inner, len(values))
			}
			for i := 0; i+inner <= len(values); i += inner {
				base = append(base, values[i:i+inner])
			}
		}
		_ = err
		var out [][]any
		for i, b := range base {
			idx := start + int64(i)
			if n == 1 {
				out = append(out, []any{&pyexpr.List{Items: append([]any{idx}, b...), Tuple: true}})
				continue
			}
			row := append([]any{idx}, b...)
			if len(row) != n {
				return nil, failf("Number of FOR loop values should be multiple of its variables (excluding the index). Got %d variables but %d values.", n-1, len(b))
			}
			out = append(out, row)
		}
		return out, nil
	case "IN ZIP":
		values, err := r.res.ReplaceList(raw)
		if err != nil {
			return nil, err
		}
		mode := "SHORTEST"
		if m, ok := opts["mode"]; ok {
			mv, err := r.res.ReplaceString(m)
			if err != nil {
				return nil, err
			}
			mode = strings.ToUpper(mv)
			if mode != "SHORTEST" && mode != "STRICT" && mode != "LONGEST" {
				return nil, failf("Invalid FOR IN ZIP mode '%s'. Valid values are 'STRICT', 'SHORTEST' and 'LONGEST'.", mv)
			}
		}
		var fill any
		if f, ok := opts["fill"]; ok {
			fv, err := r.res.ReplaceScalar(f)
			if err != nil {
				return nil, err
			}
			fill = fv
		}
		var lists [][]any
		minLen, maxLen := -1, 0
		for i, v := range values {
			items, err := pyexpr.Iterate(v)
			if err != nil {
				return nil, failf("FOR IN ZIP items must be list-like, but item %d is %s.", i+1, pyexpr.TypeName(v))
			}
			lists = append(lists, items)
			if minLen < 0 || len(items) < minLen {
				minLen = len(items)
			}
			if len(items) > maxLen {
				maxLen = len(items)
			}
		}
		if mode == "STRICT" && minLen != maxLen {
			return nil, failf("FOR IN ZIP items must have equal lengths in the STRICT mode, but lengths are %s.", lengths(lists))
		}
		count := minLen
		if mode == "LONGEST" {
			count = maxLen
		}
		var tuples []any
		for i := 0; i < count; i++ {
			row := make([]any, len(lists))
			for j, l := range lists {
				if i < len(l) {
					row[j] = l[i]
				} else {
					row[j] = fill
				}
			}
			tuples = append(tuples, &pyexpr.List{Items: row, Tuple: true})
		}
		if n == 1 {
			return group(tuples)
		}
		if len(lists) != n {
			return nil, failf("FOR IN ZIP expects an equal number of variables and iterables. Got %d variable%s and %d iterable%s.", n, plural1(n), len(lists), plural1(len(lists)))
		}
		return unpack(tuples)
	}
	return nil, failf("Invalid FOR loop type '%s'.", flavor)
}

func lengths(lists [][]any) string {
	var parts []string
	for _, l := range lists {
		parts = append(parts, fmt.Sprint(len(l)))
	}
	if len(parts) <= 1 {
		return strings.Join(parts, "")
	}
	return strings.Join(parts[:len(parts)-1], ", ") + " and " + parts[len(parts)-1]
}

func plural1(n int) string {
	if n == 1 {
		return ""
	}
	return "s"
}

func (r *Runner) isDictIteration(raw []string) bool {
	if len(raw) == 0 {
		return false
	}
	sawDict := false
	for _, a := range raw {
		if m, ok := variables.Search(a, 0); ok && m.Start == 0 && m.End == len(a) && m.Identifier == '&' && len(m.Items) == 0 {
			sawDict = true
			continue
		}
		if _, _, ok := splitNamed(a); ok {
			continue
		}
		return false
	}
	return sawDict
}

func (r *Runner) dictPairs(raw []string) ([]any, error) {
	d, err := r.variableValue('&', raw)
	if err != nil {
		return nil, err
	}
	var out []any
	dict := d.(*pyexpr.Dict)
	for _, k := range dict.Keys() {
		v, _ := dict.Get(k)
		out = append(out, &pyexpr.List{Items: []any{k, v}, Tuple: true})
	}
	return out, nil
}

func (r *Runner) toNumber(v any) (any, error) {
	switch v.(type) {
	case int64, float64:
		return v, nil
	case bool:
		return pyexpr.ToInt(v, 10)
	}
	s := pyexpr.Str(v)
	if n, err := pyexpr.ToInt(s, 10); err == nil {
		return n, nil
	}
	if f, err := pyexpr.ToFloat(s); err == nil {
		return f, nil
	}
	res, err := pyexpr.Evaluate(s, r.res.Env())
	if err != nil {
		return nil, err
	}
	if _, ok := res.(int64); ok {
		return res, nil
	}
	if _, ok := res.(float64); ok {
		return res, nil
	}
	return nil, fmt.Errorf("not a number")
}

func (r *Runner) runWhile(st Step, cont bool) error {
	res := r.startResult(&Result{Type: "WHILE"})
	args := st.Args
	var cond string
	if len(args) > 0 && !strings.HasPrefix(args[0], "limit=") && !strings.HasPrefix(args[0], "on_limit") {
		cond, args = args[0], args[1:]
	}
	res.Condition = cond
	limitStr, onLimit, onLimitMsg := "", "", ""
	for _, a := range args {
		switch {
		case strings.HasPrefix(a, "limit="):
			limitStr = strings.TrimPrefix(a, "limit=")
			res.Limit = limitStr
		case strings.HasPrefix(a, "on_limit_message="):
			onLimitMsg = strings.TrimPrefix(a, "on_limit_message=")
			res.OnLimitMsg = onLimitMsg
		case strings.HasPrefix(a, "on_limit="):
			onLimit = strings.TrimPrefix(a, "on_limit=")
			res.OnLimit = onLimit
		default:
			return r.finish(res, &ExecError{Message: fmt.Sprintf("WHILE accepts only one condition, got %d conditions %s.", 1+len(args), quoteList(append([]string{cond}, args...))), Syntax: true})
		}
	}
	if len(st.Body) == 0 {
		return r.finish(res, &ExecError{Message: "WHILE loop cannot be empty.", Syntax: true})
	}
	maxIter := int64(10000)
	var maxTime time.Duration
	if limitStr != "" {
		lv, err := r.res.ReplaceString(limitStr)
		if err != nil {
			return r.finish(res, err)
		}
		switch {
		case strings.EqualFold(lv, "NONE"):
			maxIter = -1
		default:
			t := strings.TrimSpace(strings.TrimSuffix(strings.TrimSuffix(strings.TrimSpace(lv), "times"), "x"))
			if n, err := pyexpr.ToInt(t, 10); err == nil {
				if n.(int64) <= 0 {
					return r.finish(res, &ExecError{Message: fmt.Sprintf("Invalid WHILE loop limit: Iteration count must be a positive integer, got '%s'.", lv), Syntax: true})
				}
				maxIter = n.(int64)
			} else if d, err := ParseTime(lv); err == nil {
				maxTime, maxIter = d, -1
			} else {
				return r.finish(res, &ExecError{Message: fmt.Sprintf("Invalid WHILE loop limit: Invalid time string '%s'.", lv), Syntax: true})
			}
		}
	}
	if onLimit != "" {
		ov, err := r.res.ReplaceString(onLimit)
		if err != nil {
			return r.finish(res, err)
		}
		onLimit = strings.ToUpper(ov)
		if onLimit != "PASS" && onLimit != "FAIL" {
			return r.finish(res, &ExecError{Message: fmt.Sprintf("Invalid WHILE loop 'on_limit' value '%s'. Valid values are 'PASS' and 'FAIL'.", ov), Syntax: true})
		}
	}
	r.stack = append(r.stack, res)
	defer func() { r.stack = r.stack[:len(r.stack)-1] }()
	start := time.Now()
	var failures []*ExecError
	count := int64(0)
	for {
		if err := r.checkTimeout(); err != nil {
			return r.finish(res, err)
		}
		ok := true
		if cond != "" {
			v, err := r.EvaluateCondition(cond)
			if err != nil {
				return r.finish(res, &ExecError{Message: "Invalid WHILE loop condition: " + err.Error(), Syntax: asExec(err).Syntax})
			}
			ok = v
		}
		if !ok {
			break
		}
		if maxIter >= 0 && count >= maxIter || maxTime > 0 && time.Since(start) > maxTime {
			if onLimit == "PASS" {
				return r.finish(res, failuresOrNil(failures))
			}
			msg := ""
			if onLimitMsg != "" {
				msg, _ = r.res.ReplaceString(onLimitMsg)
			} else if maxTime > 0 {
				msg = fmt.Sprintf("WHILE loop was aborted because it did not finish within the limit of %s. Use the 'limit' argument to increase or remove the limit if needed.", SecsToTimestr(maxTime))
			} else {
				msg = fmt.Sprintf("WHILE loop was aborted because it did not finish within the limit of %d iterations. Use the 'limit' argument to increase or remove the limit if needed.", maxIter)
			}
			return r.finish(res, failuresOrNil(append(failures, &ExecError{Message: msg})))
		}
		count++
		it := r.startResult(&Result{Type: "ITERATION"})
		r.stack = append(r.stack, it)
		err := r.runSteps(st.Body, cont)
		r.stack = r.stack[:len(r.stack)-1]
		ferr := r.finish(it, err)
		if ferr == nil {
			continue
		}
		e := asExec(ferr)
		if e.Kind == KindBreak {
			break
		}
		if e.Kind == KindContinue {
			continue
		}
		if e.canContinue(cont || r.teardown > 0) {
			failures = append(failures, e)
			continue
		}
		return r.finish(res, e)
	}
	if count == 0 {
		it := r.startResult(&Result{Type: "ITERATION"})
		r.markNotRun(it, st.Body)
		it.Status = NOTRUN
	}
	return r.finish(res, failuresOrNil(failures))
}

func (r *Runner) runTry(st Step, cont bool) error {
	res := r.startResult(&Result{Type: "TRY"})
	r.stack = append(r.stack, res)
	defer func() { r.stack = r.stack[:len(r.stack)-1] }()
	var pending *ExecError
	handled := false
	var finallyBranch *Branch
	for i := range st.Branches {
		b := &st.Branches[i]
		switch b.Kind {
		case "TRY":
			br := r.startResult(&Result{Type: "BRANCH", BranchType: "TRY"})
			r.stack = append(r.stack, br)
			err := r.runSteps(b.Body, cont)
			r.stack = r.stack[:len(r.stack)-1]
			if ferr := r.finish(br, err); ferr != nil {
				pending = asExec(ferr)
			}
		case "EXCEPT":
			patterns, ptype, as := parseExcept(b.Args)
			br := r.startResult(&Result{Type: "BRANCH", BranchType: "EXCEPT", Patterns: patterns, PatternType: ptype, AssignVar: as})
			if pending == nil || handled || !catchable(pending) {
				br.Status = NOTRUN
				r.markNotRun(br, b.Body)
				continue
			}
			match, err := r.exceptMatches(pending.Message, patterns, ptype)
			if err != nil {
				pending = asExec(r.finish(br, err))
				continue
			}
			if !match {
				br.Status = NOTRUN
				r.markNotRun(br, b.Body)
				continue
			}
			handled = true
			caught := pending
			pending = nil
			if as != "" {
				if err := r.assignOne(strings.TrimSpace(as), caught.Message); err != nil {
					pending = asExec(r.finish(br, err))
					continue
				}
			}
			r.stack = append(r.stack, br)
			err = r.runSteps(b.Body, cont)
			r.stack = r.stack[:len(r.stack)-1]
			if ferr := r.finish(br, err); ferr != nil {
				pending = asExec(ferr)
			}
		case "ELSE":
			br := r.startResult(&Result{Type: "BRANCH", BranchType: "ELSE"})
			if pending != nil || handled {
				br.Status = NOTRUN
				r.markNotRun(br, b.Body)
				continue
			}
			r.stack = append(r.stack, br)
			err := r.runSteps(b.Body, cont)
			r.stack = r.stack[:len(r.stack)-1]
			if ferr := r.finish(br, err); ferr != nil {
				pending = asExec(ferr)
			}
		case "FINALLY":
			finallyBranch = b
		}
	}
	if finallyBranch != nil {
		br := r.startResult(&Result{Type: "BRANCH", BranchType: "FINALLY"})
		r.stack = append(r.stack, br)
		err := r.runSteps(finallyBranch.Body, cont)
		r.stack = r.stack[:len(r.stack)-1]
		if ferr := r.finish(br, err); ferr != nil && pending == nil {
			pending = asExec(ferr)
		}
	}
	if pending == nil {
		return r.finish(res, nil)
	}
	if pending.isFlow() {
		r.finish(res, nil)
		return pending
	}
	return r.finish(res, pending)
}

func catchable(e *ExecError) bool {
	return e.Kind == KindFail && !e.Syntax
}

func parseExcept(args []string) ([]string, string, string) {
	var patterns []string
	ptype, as := "", ""
	for i := 0; i < len(args); i++ {
		a := args[i]
		switch {
		case a == "AS" && i+1 < len(args):
			as = args[i+1]
			i++
		case strings.HasPrefix(a, "type="):
			ptype = strings.TrimPrefix(a, "type=")
		default:
			patterns = append(patterns, a)
		}
	}
	return patterns, ptype, as
}

func (r *Runner) exceptMatches(msg string, patterns []string, ptype string) (bool, error) {
	if len(patterns) == 0 {
		return true, nil
	}
	kind := "LITERAL"
	if ptype != "" {
		v, err := r.res.ReplaceString(ptype)
		if err != nil {
			return false, err
		}
		kind = strings.ToUpper(v)
	}
	for _, p := range patterns {
		pv, err := r.res.ReplaceString(p)
		if err != nil {
			return false, err
		}
		switch kind {
		case "LITERAL":
			if msg == pv {
				return true, nil
			}
		case "GLOB":
			if globMatch(pv, msg, false) {
				return true, nil
			}
		case "START":
			if strings.HasPrefix(msg, pv) {
				return true, nil
			}
		case "REGEXP":
			re, err := pyexpr.CompileRegexp(`\A(?:`+pv+`)\z`, 16)
			if err != nil {
				return false, &ExecError{Message: fmt.Sprintf("Invalid regular expression '%s': %v", pv, err), Syntax: true}
			}
			if re.MatchString(msg) {
				return true, nil
			}
		default:
			return false, &ExecError{Message: fmt.Sprintf("Invalid EXCEPT pattern type '%s'. Valid values are 'GLOB', 'LITERAL', 'REGEXP' and 'START'.", kind), Syntax: true}
		}
	}
	return false, nil
}

// globMatch implements fnmatch-style matching (* ? [seq]).
func globMatch(pattern, s string, normalize bool) bool {
	if normalize {
		pattern, s = normName(pattern), normName(s)
	}
	p := []rune(pattern)
	var b strings.Builder
	b.WriteString("(?s)^")
	for i := 0; i < len(p); i++ {
		c := p[i]
		switch c {
		case '*':
			b.WriteString(".*")
		case '?':
			b.WriteString(".")
		case '[':
			j := -1
			for k := i + 1; k < len(p); k++ {
				if p[k] == ']' {
					j = k
					break
				}
			}
			if j < 0 {
				b.WriteString(`\[`)
				continue
			}
			set := string(p[i+1 : j])
			if strings.HasPrefix(set, "!") {
				set = "^" + set[1:]
			}
			b.WriteString("[" + strings.ReplaceAll(set, `\`, `\\`) + "]")
			i = j
		default:
			b.WriteString(regexp.QuoteMeta(string(c)))
		}
	}
	b.WriteString("$")
	re, err := regexp.Compile(b.String())
	if err != nil {
		return pattern == s
	}
	return re.MatchString(s)
}
