package variables

import (
	"fmt"
	"math"
	"os"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"unicode"

	"github.com/samautomateai/gorobot/internal/pyexpr"
	"github.com/samautomateai/gorobot/internal/recommend"
)

// Visible returns all variables visible in the current scope as original
// (undecorated) names mapped to values; inner scopes shadow outer ones.
func (s *Scopes) Visible() map[string]any {
	norm := map[string]entry{}
	add := func(st *Store) {
		if st == nil {
			return
		}
		for k, e := range st.data {
			norm[k] = e
		}
	}
	add(s.Global)
	if len(s.suites) > 0 {
		add(s.Suite())
	}
	if s.test != nil && len(s.suiteLocals) > 0 {
		for k, local := range s.suiteLocals[len(s.suiteLocals)-1] {
			if local.has {
				norm[k] = entry{name: norm[k].name, value: local.prev}
			} else {
				delete(norm, k)
			}
		}
	}
	add(s.test)
	add(s.Current())
	out := make(map[string]any, len(norm))
	for _, e := range norm {
		out[e.name] = e.value
	}
	return out
}

// notFoundPlain is variable_not_found(..., deco_braces=False) as a message.
func notFoundPlain(name string, candidates map[string]any) string {
	return notFoundMessage(name, candidates, "", false)
}

// notFound is robot.variables.notfound.variable_not_found.
func notFound(name string, candidates map[string]any, message string) error {
	return &Error{Message: notFoundMessage(name, candidates, message, true)}
}

func notFoundMessage(name string, candidates map[string]any, message string, decoBraces bool) string {
	if message == "" {
		message = "Variable '" + name + "' not found."
	}
	names := make([]string, 0, len(candidates))
	for n := range candidates {
		names = append(names, n)
	}
	sort.Strings(names)
	normalizer := func(s string) string {
		s = strings.Map(func(r rune) rune {
			if strings.ContainsRune("$@&%{}_", r) {
				return -1
			}
			return r
		}, s)
		return recommend.NormalizeName(s)
	}
	ident := name[0]
	var recs []string
	for _, n := range recommend.Find(name, names, normalizer, 10) {
		v := candidates[n]
		switch ident {
		case '@':
			if !isListLike(v) {
				continue
			}
		case '&':
			if _, ok := v.(*pyexpr.Dict); !ok {
				continue
			}
		}
		if decoBraces {
			recs = append(recs, string(ident)+"{"+n+"}")
		} else {
			recs = append(recs, string(ident)+n)
		}
	}
	return recommend.Format(message, recs)
}

func isListLike(v any) bool {
	switch v.(type) {
	case *pyexpr.List, *pyexpr.Dict:
		return true
	}
	return false
}

func envVars() map[string]any {
	out := map[string]any{}
	for _, kv := range os.Environ() {
		if k, v, ok := strings.Cut(kv, "="); ok {
			out[k] = v
		}
	}
	return out
}

// findNumber is NumberFinder: the base is normalized (case and whitespace
// ignored) and converted with int() or float().
func findNumber(base string) (any, bool) {
	number := strings.ToLower(strings.Join(strings.Fields(base), ""))
	if number == "" {
		return nil, false
	}
	for prefix, b := range map[string]int{"0b": 2, "0o": 8, "0x": 16} {
		if strings.HasPrefix(number, prefix) {
			if digits, ok := pyUnderscores(number[2:]); ok {
				if n, err := strconv.ParseInt(digits, b, 64); err == nil {
					return n, true
				}
			}
			return pyFloat(number)
		}
	}
	if digits, ok := pyUnderscores(number); ok {
		if n, err := strconv.ParseInt(digits, 10, 64); err == nil {
			return n, true
		}
	}
	return pyFloat(number)
}

// pyUnderscores validates Python's rule that underscores may only appear
// between digits and returns the string without them.
func pyUnderscores(s string) (string, bool) {
	if !strings.Contains(s, "_") {
		return s, true
	}
	isDigit := func(c byte) bool {
		return c >= '0' && c <= '9' || c >= 'a' && c <= 'f'
	}
	for i := 0; i < len(s); i++ {
		if s[i] == '_' && (i == 0 || i == len(s)-1 || !isDigit(s[i-1]) || !isDigit(s[i+1])) {
			return "", false
		}
	}
	return strings.ReplaceAll(s, "_", ""), true
}

func pyFloat(s string) (any, bool) {
	if strings.ContainsAny(s, "xp") {
		return nil, false
	}
	clean, ok := pyUnderscores(s)
	if !ok {
		return nil, false
	}
	switch strings.TrimLeft(clean, "+-") {
	case "inf", "infinity", "nan":
	default:
		if strings.ContainsAny(clean, "infaty") {
			return nil, false
		}
	}
	f, err := strconv.ParseFloat(clean, 64)
	if err != nil && !math.IsInf(f, 0) {
		return nil, false
	}
	return f, true
}

func isPyWord(r rune) bool {
	return r == '_' || unicode.IsLetter(r) || unicode.IsDigit(r) || unicode.IsNumber(r)
}

// splitExtended is ExtendedFinder's `(.+?)([^\s\w].+)` match.
func splitExtended(base string) (string, string, bool) {
	rs := []rune(base)
	for i := 1; i < len(rs)-1; i++ {
		if !unicode.IsSpace(rs[i]) && !isPyWord(rs[i]) {
			return string(rs[:i]), string(rs[i:]), true
		}
	}
	return "", "", false
}

var dollarName = regexp.MustCompile(`\$([A-Za-z_][A-Za-z0-9_]*)`)

// fallbackEvaluate retries a failed native evaluation through env.Fallback
// (real Python), passing the $name variables the expression references.
func fallbackEvaluate(expr string, env *pyexpr.Env) (any, bool) {
	vars := map[string]any{}
	if env.Variable != nil {
		for _, m := range dollarName.FindAllStringSubmatch(expr, -1) {
			if v, ok := env.Variable(m[1]); ok {
				vars[m[1]] = v
			}
		}
	}
	names := map[string]any{}
	for k, v := range env.Names {
		if _, isModule := v.(*pyexpr.Module); !isModule {
			names[k] = v
		}
	}
	v, ok, err := env.Fallback(expr, vars, names)
	if !ok || err != nil {
		return nil, false
	}
	return v, true
}

var bareName = regexp.MustCompile(`name '([^'$]+)' is not defined`)

// EvaluateExpression is robot.variables.evaluation.evaluate_expression with
// its error formatting. candidates lists the variables used for "Did you
// mean" recommendations when a $name variable does not exist.
func EvaluateExpression(expr string, env *pyexpr.Env, candidates func() map[string]any) (any, error) {
	if strings.TrimSpace(expr) == "" {
		return nil, errf("Evaluating expression %s failed: ValueError: Expression cannot be empty.", pyexpr.Repr(expr))
	}
	v, err := pyexpr.Evaluate(expr, env)
	_, isPyErr := err.(*pyexpr.Error)
	if _, isGen := v.(*pyexpr.Generator); isGen {
		// Generators are Python objects with identity; create them in Python when possible.
		isPyErr = true
	}
	if isPyErr && env != nil && env.Fallback != nil {
		if fv, ok := fallbackEvaluate(expr, env); ok {
			return fv, nil
		}
	}
	if err != nil {
		msg := err.Error()
		switch e := err.(type) {
		case *pyexpr.Error:
			msg = extendedError(err)
			if e.Type == "NameError" {
				msg = bareName.ReplaceAllString(msg, "name '$1' is not defined nor importable as module")
			}
		case *pyexpr.VariableNotFound:
			var cands map[string]any
			if candidates != nil {
				cands = candidates()
			}
			msg = notFoundPlain("$"+e.Name, cands)
		}
		return nil, errf("Evaluating expression %s failed: %s", pyexpr.Repr(expr), msg)
	}
	return v, nil
}

// EvaluateWithVariables is evaluate_expression(..., resolve_variables=True)
// used by IF and WHILE conditions: variables are replaced first and Python
// errors get a hint about the $var syntax when the original expression
// contained variables.
func (r *Resolver) EvaluateWithVariables(original string) (any, error) {
	value, err := r.ReplaceScalar(original)
	if err != nil {
		return nil, errf("Evaluating expression %s failed: %s", pyexpr.Repr(original), err.Error())
	}
	expr, ok := value.(string)
	if !ok {
		return value, nil
	}
	v, err := EvaluateExpression(expr, r.Env(), r.Scopes.Visible)
	if err != nil {
		if hint := recommendSpecialVariables(original); hint != "" && !isVariableNotFound(err) {
			return nil, errf("%s\n\n%s", err.Error(), hint)
		}
		return nil, err
	}
	return v, nil
}

func isVariableNotFound(err error) bool {
	return strings.Contains(err.Error(), "failed: Variable '$")
}

// recommendSpecialVariables is evaluation._recommend_special_variables.
func recommendSpecialVariables(expression string) string {
	var example []string
	rest := expression
	found := false
	for {
		m, ok := Search(rest, 0)
		if !ok {
			break
		}
		found = true
		before, after := rest[:m.Start], rest[m.End:]
		if len(example) > 0 {
			example = example[:len(example)-1]
		}
		example = append(example, before, string(m.Identifier)+m.Base, after)
		rest = after
	}
	if !found {
		return ""
	}
	return fmt.Sprintf("Variables in the original expression %s were resolved before the expression was evaluated. Try using %s syntax to avoid that. See Evaluating Expressions appendix in Robot Framework User Guide for more details.",
		pyexpr.Repr(expression), pyexpr.Repr(strings.Join(removePossibleQuoting(example), "")))
}

func removePossibleQuoting(tokens []string) []string {
	var out []string
	var before, variable, after string
	for i, item := range tokens {
		switch {
		case i == 0:
			before = item
		case i%2 == 1:
			variable = item
		default:
			after = item
			switch {
			case len(before) >= 3 && len(after) >= 3 && (strings.HasSuffix(before, `"""`) || strings.HasSuffix(before, "'''")) && after[:3] == before[len(before)-3:]:
				before, after = before[:len(before)-3], after[3:]
			case len(before) >= 1 && len(after) >= 1 && (before[len(before)-1] == '"' || before[len(before)-1] == '\'') && after[0] == before[len(before)-1]:
				before, after = before[:len(before)-1], after[1:]
			}
			out = append(out, before, variable)
			before = after
		}
	}
	return append(out, after)
}
