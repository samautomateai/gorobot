package running

import (
	"fmt"
	"math"
	"regexp"
	"strconv"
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
			failures = append(failures, e.Errors...)
			return r.finish(res, failuresOrNil(failures))
		case KindContinue:
			failures = append(failures, e.Errors...)
			continue
		}
		if e.canContinueTemplated(r.failureMode(cont), cont) {
			failures = append(failures, e)
			continue
		}
		return r.finish(res, withEarlierFailures(failures, e))
	}
	if cont && len(failures) > 1 {
		allSkip := true
		for _, f := range flatErrors(failures) {
			allSkip = allSkip && f.Kind == KindSkip
		}
		if allSkip {
			return r.finish(res, &ExecError{Message: "All iterations skipped.", Kind: KindSkip})
		}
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

// forIterations ports ForInRunner and its IN RANGE, IN ZIP and IN
// ENUMERATE variants: it returns the values assigned to the loop variables
// on each round.
func (r *Runner) forIterations(flavor string, vars, raw []string, opts map[string]string) ([][]any, error) {
	perRound := len(vars)
	var zipMode string
	var zipFill any
	start := int64(0)
	switch flavor {
	case "IN ZIP":
		if m, ok := opts["mode"]; ok && m != "" {
			mv, err := r.res.ReplaceString(m)
			if err != nil {
				return nil, failf("Invalid FOR IN ZIP mode: %s", errorText(err))
			}
			zipMode = strings.ToUpper(mv)
			if zipMode != "STRICT" && zipMode != "SHORTEST" && zipMode != "LONGEST" {
				return nil, failf("Invalid FOR IN ZIP mode: Value '%s' is not accepted. Valid values are 'STRICT', 'SHORTEST' and 'LONGEST'.", mv)
			}
		}
		if f, ok := opts["fill"]; ok && f != "" {
			fv, err := r.res.ReplaceScalar(f)
			if err != nil {
				return nil, failf("Invalid FOR IN ZIP fill value: %s", errorText(err))
			}
			zipFill = fv
		}
	case "IN ENUMERATE":
		if sv, ok := opts["start"]; ok && sv != "" {
			s, err := r.res.ReplaceString(sv)
			if err != nil {
				return nil, failf("Invalid FOR IN ENUMERATE start value: %s", errorText(err))
			}
			n, perr := pyIntString(s)
			if perr != nil {
				return nil, failf("Invalid FOR IN ENUMERATE start value: Value must be an integer, got '%s'.", s)
			}
			start = n
		}
	}
	var rounds [][]any
	if r.isDictIteration(raw) {
		switch flavor {
		case "IN RANGE":
			return nil, syntaxErrorf("FOR IN RANGE loops do not support iterating over dictionaries.")
		case "IN ZIP":
			return nil, syntaxErrorf("FOR IN ZIP loops do not support iterating over dictionaries.")
		}
		items, err := r.forDictItems(raw)
		if err != nil {
			return nil, err
		}
		switch flavor {
		case "IN":
			if perRound > 2 {
				return nil, syntaxErrorf("Number of FOR loop variables must be 1 or 2 when iterating over dictionaries, got %d.", perRound)
			}
			rounds = items
		case "IN ENUMERATE":
			if perRound > 3 {
				return nil, syntaxErrorf("Number of FOR IN ENUMERATE loop variables must be 1-3 when iterating over dictionaries, got %d.", perRound)
			}
			for i, kv := range items {
				idx := start + int64(i)
				if perRound == 2 {
					rounds = append(rounds, []any{idx, &pyexpr.List{Items: kv, Tuple: true}})
				} else {
					rounds = append(rounds, append([]any{idx}, kv...))
				}
			}
		}
	} else {
		values, err := r.res.ReplaceList(raw)
		if err != nil {
			return nil, err
		}
		switch flavor {
		case "IN":
			if rounds, err = chunkRounds(values, perRound, false); err != nil {
				return nil, err
			}
		case "IN RANGE":
			if len(values) < 1 || len(values) > 3 {
				return nil, syntaxErrorf("FOR IN RANGE expected 1-3 values, got %d.", len(values))
			}
			nums := make([]any, len(values))
			for i, v := range values {
				num, err := r.toNumberWithArithmetic(v)
				if err != nil {
					return nil, failf("Converting FOR IN RANGE values failed: %s.", err.Error())
				}
				nums[i] = num
			}
			items, err := frange(nums)
			if err != nil {
				return nil, err
			}
			if rounds, err = chunkRounds(items, perRound, false); err != nil {
				return nil, err
			}
		case "IN ZIP":
			rounds, err = zipRounds(values, perRound, zipMode, zipFill, r)
			if err != nil {
				return nil, err
			}
		case "IN ENUMERATE":
			chunks, err := chunkRounds(values, max(perRound-1, 1), true)
			if err != nil {
				return nil, err
			}
			for i, c := range chunks {
				rounds = append(rounds, append([]any{start + int64(i)}, c...))
			}
		default:
			return nil, failf("Invalid FOR loop type '%s'.", flavor)
		}
	}
	// _run_one_round: a single variable gets all values of a round as a
	// tuple; otherwise values are zipped to variables.
	out := make([][]any, len(rounds))
	for i, round := range rounds {
		switch {
		case perRound == 1 && len(round) != 1:
			out[i] = []any{&pyexpr.List{Items: round, Tuple: true}}
		case len(round) > perRound:
			out[i] = round[:perRound]
		default:
			out[i] = round
		}
	}
	return out, nil
}

// chunkRounds is ForInRunner._map_values_to_rounds.
func chunkRounds(values []any, perRound int, enumerate bool) ([][]any, error) {
	if len(values)%perRound != 0 {
		if enumerate {
			return nil, failf("Number of FOR IN ENUMERATE loop values should be multiple of its variables (excluding the index). Got %d variables but %d value%s.", perRound, len(values), plural1(len(values)))
		}
		return nil, failf("Number of FOR loop values should be multiple of its variables. Got %d variables but %d value%s.", perRound, len(values), plural1(len(values)))
	}
	var out [][]any
	for i := 0; i < len(values); i += perRound {
		out = append(out, values[i:i+perRound])
	}
	return out, nil
}

// zipRounds is ForInZipRunner._map_values_to_rounds.
func zipRounds(values []any, perRound int, mode string, fill any, r *Runner) ([][]any, error) {
	lists := make([][]any, len(values))
	for i, v := range values {
		items, ok := listLikeItems(v)
		if !ok {
			return nil, failf("FOR IN ZIP items must be list-like, but item %d is %s.", i+1, typeNameRF(v))
		}
		lists[i] = items
	}
	if len(values)%perRound != 0 {
		return nil, failf("Number of FOR loop values should be multiple of its variables. Got %d variables but %d value%s.", perRound, len(values), plural1(len(values)))
	}
	minLen, maxLen := -1, 0
	for _, l := range lists {
		if minLen < 0 || len(l) < minLen {
			minLen = len(l)
		}
		maxLen = max(maxLen, len(l))
	}
	if minLen < 0 {
		minLen = 0
	}
	if minLen != maxLen {
		msg := fmt.Sprintf("FOR IN ZIP items must have equal lengths in the STRICT mode, but lengths are %s.", lengths(lists))
		switch mode {
		case "STRICT":
			return nil, failf("%s", msg)
		case "":
			r.Log("WARN", "FOR IN ZIP default mode will be changed from SHORTEST to STRICT in Robot Framework 8.0. Use 'mode=SHORTEST' to keep using the SHORTEST mode. If the mode is not changed, execution will fail like this in the future: "+msg, false)
		}
	}
	count := minLen
	if mode == "LONGEST" {
		count = maxLen
	}
	rounds := make([][]any, count)
	for i := range rounds {
		row := make([]any, len(lists))
		for j, l := range lists {
			if i < len(l) {
				row[j] = l[i]
			} else {
				row[j] = fill
			}
		}
		rounds[i] = row
	}
	return rounds, nil
}

// listLikeItems is is_list_like followed by list(value).
func listLikeItems(v any) ([]any, bool) {
	switch x := v.(type) {
	case string, []byte:
		return nil, false
	case *pyexpr.List:
		return x.Items, true
	case *pyexpr.Dict:
		return x.Keys(), true
	}
	return nil, false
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

// isDictIteration is ForInRunner._is_dict_iteration.
func (r *Runner) isDictIteration(raw []string) bool {
	allNameValue := true
	for _, a := range raw {
		if isDictVariable(a) {
			return true
		}
		if _, _, ok := splitFromEquals(a); !ok {
			allNameValue = false
		}
	}
	if allNameValue && len(raw) > 0 {
		name, value, _ := splitFromEquals(raw[0])
		r.Log("WARN", fmt.Sprintf("FOR loop iteration over values that are all in 'name=value' format like '%s' is deprecated. In the future this syntax will mean iterating over names and values separately like when iterating over '&{dict} variables. Escape at least one of the values like '%s\\=%s' to use normal FOR loop iteration and to disable this warning.", raw[0], name, value), false)
	}
	return false
}

// forDictItems is ForInRunner._resolve_dict_values: key/value pairs.
func (r *Runner) forDictItems(raw []string) ([][]any, error) {
	d := pyexpr.NewDict()
	for _, item := range raw {
		if isDictVariable(item) {
			v, err := r.res.ReplaceScalar(item)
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
		k, val, ok := splitFromEquals(item)
		if !ok {
			return nil, syntaxErrorf("Invalid FOR loop value '%s'. When iterating over dictionaries, values must be '&{dict}' variables or use 'key=value' syntax.", item)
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
			return nil, failf("Invalid dictionary item '%s': TypeError: unhashable type: '%s'", item, pyexpr.TypeName(key))
		}
		d.Set(key, value)
	}
	var items [][]any
	for _, k := range d.Keys() {
		v, _ := d.Get(k)
		items = append(items, []any{k, v})
	}
	return items, nil
}

// toNumberWithArithmetic is ForInRangeRunner._to_number_with_arithmetic.
func (r *Runner) toNumberWithArithmetic(v any) (any, error) {
	switch x := v.(type) {
	case int64, float64:
		return v, nil
	case bool:
		if x {
			return int64(1), nil
		}
		return int64(0), nil
	}
	res, err := pyexpr.Evaluate(pyexpr.Str(v), &pyexpr.Env{})
	if err != nil {
		msg := err.Error()
		if strings.HasPrefix(msg, "SyntaxError: ") {
			msg += " (<string>, line 1)"
		}
		return nil, fmt.Errorf("%s", msg)
	}
	switch res.(type) {
	case int64, float64, bool:
		return res, nil
	}
	return nil, failf("TypeError: Expected number, got %s.", typeNameRF(v))
}

// frange is robot.utils.frange: range() that accepts floats.
func frange(args []any) ([]any, error) {
	allInt := true
	for _, a := range args {
		if _, ok := a.(float64); ok {
			allInt = false
		}
	}
	toInt := func(a any) int64 {
		switch x := a.(type) {
		case bool:
			if x {
				return 1
			}
			return 0
		case int64:
			return x
		}
		return 0
	}
	toFloat := func(a any) float64 {
		if f, ok := a.(float64); ok {
			return f
		}
		return float64(toInt(a))
	}
	var start, stop, step any = int64(0), args[0], int64(1)
	if len(args) >= 2 {
		start, stop = args[0], args[1]
	}
	if len(args) == 3 {
		step = args[2]
	}
	if allInt {
		s, e, st := toInt(start), toInt(stop), toInt(step)
		if st == 0 {
			return nil, failf("ValueError: range() arg 3 must not be zero")
		}
		var out []any
		for i := s; st > 0 && i < e || st < 0 && i > e; i += st {
			out = append(out, i)
		}
		return out, nil
	}
	digits := max(floatDigits(start), floatDigits(stop), floatDigits(step))
	factor := math.Pow(10, float64(digits))
	s := int64(math.RoundToEven(toFloat(start) * factor))
	e := int64(math.RoundToEven(toFloat(stop) * factor))
	st := int64(math.RoundToEven(toFloat(step) * factor))
	if st == 0 {
		return nil, failf("ValueError: range() arg 3 must not be zero")
	}
	var out []any
	for i := s; st > 0 && i < e || st < 0 && i > e; i += st {
		out = append(out, float64(i)/factor)
	}
	return out, nil
}

// floatDigits is frange._digits applied to repr(number).
func floatDigits(v any) int { return reprDigits(pyexpr.Repr(v)) }

func reprDigits(number string) int {
	if mantissa, exp, ok := strings.Cut(number, "e"); ok {
		e, _ := strconv.Atoi(exp)
		return max(reprDigits(mantissa)-e, 0)
	}
	if _, frac, ok := strings.Cut(number, "."); ok {
		if frac == "0" {
			return 0
		}
		return len(frac)
	}
	return 0
}

// pyIntString is int(str) for FOR IN ENUMERATE start values.
func pyIntString(s string) (int64, error) {
	clean := strings.TrimSpace(s)
	if digits, ok := pyUnderscoreDigits(clean); ok {
		return strconv.ParseInt(digits, 10, 64)
	}
	return 0, fmt.Errorf("invalid literal")
}

func pyUnderscoreDigits(s string) (string, bool) {
	if strings.HasPrefix(s, "_") || strings.HasSuffix(s, "_") || strings.Contains(s, "__") {
		return "", false
	}
	return strings.ReplaceAll(s, "_", ""), true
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
	if r.templatedBody(st.Body) {
		return r.finish(res, &ExecError{Message: "WHILE does not support templates.", Syntax: true})
	}
	r.stack = append(r.stack, res)
	defer func() { r.stack = r.stack[:len(r.stack)-1] }()
	notRun := func(err error) error {
		it := r.startResult(&Result{Type: "ITERATION"})
		r.markNotRun(it, st.Body)
		it.Status = NOTRUN
		return r.finish(res, err)
	}
	run, err := r.whileShouldRun(cond)
	if err != nil {
		return notRun(err)
	}
	if !run {
		return notRun(nil)
	}
	limit, err := r.whileLimit(limitStr, onLimit, onLimitMsg)
	if err != nil {
		return notRun(err)
	}
	var failures []*ExecError
	for {
		if err := r.checkTimeout(); err != nil {
			return r.finish(res, withEarlierFailures(failures, asExec(err)))
		}
		if msg, exceeded := limit.enter(); exceeded {
			if limit.onLimit == "PASS" {
				r.Log("INFO", msg, false)
			} else {
				failures = append(failures, &ExecError{Message: msg})
			}
			break
		}
		it := r.startResult(&Result{Type: "ITERATION"})
		r.stack = append(r.stack, it)
		err := r.runSteps(st.Body, cont)
		r.stack = r.stack[:len(r.stack)-1]
		if ferr := r.finish(it, err); ferr != nil {
			e := asExec(ferr)
			if e.Kind == KindBreak {
				failures = append(failures, e.Errors...)
				break
			}
			if e.Kind == KindContinue {
				failures = append(failures, e.Errors...)
			} else if e.canContinueTemplated(r.failureMode(cont), cont) {
				failures = append(failures, e)
			} else {
				return r.finish(res, withEarlierFailures(failures, e))
			}
		}
		run, err := r.whileShouldRun(cond)
		if err != nil {
			return r.finish(res, err)
		}
		if !run {
			break
		}
	}
	return r.finish(res, failuresOrNil(failures))
}

// templatedBody tells whether a control structure in a templated test body
// contains template data (TemplatesNotAllowed).
func (r *Runner) templatedBody(body []Step) bool {
	if r.template == "" || len(r.kwStack) > 0 {
		return false
	}
	for _, st := range body {
		switch st.Kind {
		case "KEYWORD":
			return true
		case "IF", "TRY":
			for _, b := range st.Branches {
				if r.templatedBody(b.Body) {
					return true
				}
			}
		case "FOR", "WHILE", "GROUP":
			if r.templatedBody(st.Body) {
				return true
			}
		}
	}
	return false
}

// whileShouldRun is WhileRunner._should_run.
func (r *Runner) whileShouldRun(cond string) (bool, error) {
	if cond == "" {
		return true, nil
	}
	v, err := r.res.EvaluateWithVariables(cond)
	if err != nil {
		return false, failf("Invalid WHILE loop condition: %s", err.Error())
	}
	return pyexpr.Truthy(v), nil
}

// whileLimitState is WhileLimit and its count, duration and no-limit kinds.
type whileLimitState struct {
	maxIter    int64 // -1 for no count limit
	maxTime    time.Duration
	started    time.Time
	count      int64
	onLimit    string
	onLimitMsg string
	text       string
}

// whileLimit is WhileLimit.create.
func (r *Runner) whileLimit(limitStr, onLimit, onLimitMsg string) (*whileLimitState, error) {
	l := &whileLimitState{maxIter: 10000, text: "10000 iterations"}
	var limit string
	if limitStr != "" {
		v, err := r.res.ReplaceString(limitStr)
		if err != nil {
			return nil, failf("Invalid WHILE loop limit: %s", errorText(err))
		}
		limit = v
	}
	if onLimit != "" {
		v, err := r.res.ReplaceString(onLimit)
		if err != nil {
			return nil, failf("Invalid WHILE loop 'on_limit': %s", errorText(err))
		}
		l.onLimit = strings.ToUpper(v)
		if l.onLimit != "PASS" && l.onLimit != "FAIL" {
			return nil, failf("Invalid WHILE loop 'on_limit': Value '%s' is not accepted. Valid values are 'PASS' and 'FAIL'.", v)
		}
	}
	if onLimitMsg != "" {
		v, err := r.res.ReplaceString(onLimitMsg)
		if err != nil {
			return nil, failf("Invalid WHILE loop 'on_limit_message': '%s", errorText(err))
		}
		l.onLimitMsg = v
	}
	if limit == "" {
		return l, nil
	}
	if strings.EqualFold(limit, "NONE") {
		return &whileLimitState{maxIter: -1}, nil
	}
	norm := strings.ToLower(strings.Join(strings.Fields(limit), ""))
	switch {
	case strings.HasSuffix(norm, "times"):
		norm = norm[:len(norm)-5]
	case strings.HasSuffix(norm, "x"):
		norm = norm[:len(norm)-1]
	}
	if digits, ok := pyUnderscoreDigits(norm); ok {
		if n, err := strconv.ParseInt(strings.TrimPrefix(digits, "+"), 10, 64); err == nil {
			if n <= 0 {
				return nil, failf("Invalid WHILE loop limit: Iteration count must be a positive integer, got '%d'.", n)
			}
			l.maxIter, l.text = n, fmt.Sprintf("%d iterations", n)
			return l, nil
		}
	}
	d, err := ParseTime(limit)
	if err != nil {
		return nil, failf("Invalid WHILE loop limit: Invalid time string '%s'.", limit)
	}
	l.maxIter, l.maxTime, l.text = -1, d, SecsToTimestr(d)
	return l, nil
}

// enter is WhileLimit.__enter__: it reports the limit exceeded message.
func (l *whileLimitState) enter() (string, bool) {
	exceeded := false
	switch {
	case l.maxTime > 0:
		if l.started.IsZero() {
			l.started = time.Now()
		}
		exceeded = time.Since(l.started) > l.maxTime
	case l.maxIter >= 0:
		exceeded = l.count >= l.maxIter
		if !exceeded {
			l.count++
		}
	}
	if !exceeded {
		return "", false
	}
	if l.onLimitMsg != "" {
		return l.onLimitMsg, true
	}
	return fmt.Sprintf("WHILE loop was aborted because it did not finish within the limit of %s. Use the 'limit' argument to increase or remove the limit if needed.", l.text), true
}

func (r *Runner) runTry(st Step, cont bool) error {
	res := r.startResult(&Result{Type: "TRY"})
	r.stack = append(r.stack, res)
	defer func() { r.stack = r.stack[:len(r.stack)-1] }()
	for _, b := range st.Branches {
		if r.templatedBody(b.Body) {
			return r.finish(res, &ExecError{Message: "TRY does not support templates.", Syntax: true})
		}
	}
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
	return e.Kind == KindFail && !e.Syntax && !e.KeywordTimeout
}

// parseExcept is ExceptHeaderLexer: values after AS are the variable and
// a trailing "type=" argument before AS is the pattern type option.
func parseExcept(args []string) ([]string, string, string) {
	patterns, as := args, ""
	for i, a := range args {
		if a == "AS" {
			patterns = args[:i]
			if i+1 < len(args) {
				as = args[i+1]
			}
			break
		}
	}
	ptype := ""
	if n := len(patterns); n > 0 && strings.HasPrefix(patterns[n-1], "type=") {
		ptype = strings.TrimPrefix(patterns[n-1], "type=")
		patterns = patterns[:n-1]
	}
	return patterns, ptype, as
}

func (r *Runner) exceptMatches(msg string, patterns []string, ptype string) (bool, error) {
	if len(patterns) == 0 {
		return true, nil
	}
	kind, given := "LITERAL", "LITERAL"
	if ptype != "" {
		v, err := r.res.ReplaceString(ptype)
		if err != nil {
			return false, err
		}
		kind, given = strings.ToUpper(v), v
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
				return false, &ExecError{Message: fmt.Sprintf("Invalid regular expression '%s': %v", pv, err)}
			}
			if re.MatchString(msg) {
				return true, nil
			}
		default:
			return false, &ExecError{Message: fmt.Sprintf("Invalid EXCEPT pattern type '%s'. Valid values are 'GLOB', 'REGEXP', 'START' and 'LITERAL'.", given)}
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
