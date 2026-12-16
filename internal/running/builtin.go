package running

import (
	"bytes"
	"fmt"
	"math"
	"os"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"time"
	"unicode"

	"github.com/samautomateai/gorobot/internal/pyexpr"
	"github.com/samautomateai/gorobot/internal/variables"
)

func kw(name, spec, doc string, run func(r *Runner, a *Bound) (any, error)) *LibKeyword {
	return &LibKeyword{Name: name, Spec: ParseLibSpec(spec), Doc: doc, Run: run}
}

// importLibraryKeyword is BuiltIn.Import Library: a run keyword variant
// (resolve=0) so that AS / WITH NAME coming from variables is not an alias.
func importLibraryKeyword() *LibKeyword {
	k := lazy("Import Library", "Imports a library with the given name and optional arguments.", func(r *Runner, raw []string) (any, error) {
		if len(raw) == 0 {
			return nil, failf("Keyword 'BuiltIn.Import Library' expected at least 1 argument, got 0.")
		}
		rawArgs := raw[1:]
		rawAlias := ""
		if n := len(rawArgs); n > 1 {
			m := strings.Map(func(c rune) rune {
				if unicode.IsSpace(c) {
					return ' '
				}
				return c
			}, rawArgs[n-2])
			if m == "WITH NAME" || m == "AS" {
				rawAlias, rawArgs = rawArgs[n-1], rawArgs[:n-2]
			}
		}
		name, err := r.res.ReplaceString(raw[0])
		if err != nil {
			return nil, err
		}
		args, err := r.importArguments(rawArgs)
		if err != nil {
			return nil, err
		}
		alias := ""
		if rawAlias != "" {
			if alias, err = r.res.ReplaceString(rawAlias); err != nil {
				return nil, err
			}
		}
		return nil, r.importLibrary(r.ns, name, args, alias)
	})
	return k
}

func lazy(name, doc string, run func(r *Runner, raw []string) (any, error)) *LibKeyword {
	return &LibKeyword{Name: name, Spec: ParseLibSpec("*args"), Doc: doc, Lazy: true, Run: func(r *Runner, a *Bound) (any, error) {
		raw := make([]string, len(a.VarArgs))
		var temporary []string
		for i, v := range a.VarArgs {
			if s, ok := v.(string); ok {
				raw[i] = s
				continue
			}
			// Non-string values (from Python libraries calling BuiltIn
			// methods) resolve to themselves like replace_scalar(value).
			r.lazyValues++
			name := fmt.Sprintf("__gorobot_value_%d", r.lazyValues)
			r.scopes.Current().Set(name, v)
			temporary = append(temporary, name)
			raw[i] = "${" + name + "}"
		}
		defer func() {
			for _, name := range temporary {
				r.scopes.Current().Delete(name)
			}
		}()
		return run(r, raw)
	}}
}

// typeName mirrors robot.utils.type_name for assertion messages.
func typeName(v any) string {
	switch v.(type) {
	case string:
		return "string"
	case int64:
		return "integer"
	case float64:
		return "float"
	case bool:
		return "boolean"
	case nil:
		return "None"
	case *pyexpr.Dict:
		return "dictionary"
	case []byte:
		return "bytes"
	}
	return pyexpr.TypeName(v)
}

func formatter(name string) (func(any) string, error) {
	switch strings.ToLower(name) {
	case "", "str":
		return variables.SafeStr, nil
	case "repr":
		return func(v any) string { return pyexpr.NFC(pyexpr.Repr(v)) }, nil
	case "ascii":
		return pyexpr.ASCII, nil
	case "len":
		return func(v any) string { n, _ := pyexpr.Len(v); return strconv.Itoa(n) }, nil
	case "type":
		return func(v any) string { return pyexpr.TypeName(v) }, nil
	}
	return nil, failf("ValueError: Argument 'formatter' got value %s that cannot be converted to 'str', 'repr', 'ascii', 'type' or 'len'.", pyexpr.Repr(name))
}

func includeValues(v any) bool {
	if s, ok := v.(string); ok && strings.EqualFold(s, "NO VALUES") {
		return false
	}
	return IsTruthy(v)
}

func reportInequality(a, b any, delim string, msg any, values any, f func(any) string) error {
	s1, s2 := f(a), f(b)
	base := s1 + " " + delim + " " + s2
	if delim == "!=" && s1 == s2 {
		base = fmt.Sprintf("%s (%s) != %s (%s)", s1, typeName(a), s2, typeName(b))
	}
	m, hasMsg := optString(msg)
	if !hasMsg || m == "" {
		return &ExecError{Message: base}
	}
	if includeValues(values) {
		return &ExecError{Message: m + ": " + base}
	}
	return &ExecError{Message: m}
}

func optString(v any) (string, bool) {
	if v == nil {
		return "", false
	}
	return pyexpr.Str(v), true
}

func (r *Runner) shouldBeEqual(a, b any, msg, values any, fname string) error {
	if pyexpr.Equal(a, b) {
		return nil
	}
	f, err := formatter(fname)
	if err != nil {
		return err
	}
	s1, ok1 := a.(string)
	s2, ok2 := b.(string)
	if ok1 && ok2 && includeValues(values) {
		if err := r.multiDiff(s1, s2, msg, f); err != nil {
			return err
		}
	}
	return reportInequality(a, b, "!=", msg, values, f)
}

func (r *Runner) multiDiff(a, b string, msg any, f func(any) string) error {
	l1, l2 := splitLinesKeep(a), splitLinesKeep(b)
	if len(l1) < 3 || len(l2) < 3 {
		return nil
	}
	r.Log("INFO", pyRstrip(a)+"\n\n!=\n\n"+pyRstrip(b), false)
	diff := unifiedDiff(l1, l2)
	for i := 3; i < len(diff); i++ {
		if diff[i] != "" {
			diff[i] = diff[i][:1] + pyRstrip(f(diff[i][1:]))
		}
	}
	prefix := "Multiline strings are different:"
	if m, ok := optString(msg); ok && m != "" {
		prefix = m + ": " + prefix
	}
	return &ExecError{Message: strings.Join(append([]string{prefix}, diff...), "\n")}
}

// splitLinesKeep mirrors str.splitlines(keepends=True).
func splitLinesKeep(s string) []string {
	var out []string
	start := 0
	rs := []rune(s)
	for i := 0; i < len(rs); i++ {
		switch rs[i] {
		case '\r':
			if i+1 < len(rs) && rs[i+1] == '\n' {
				i++
			}
		case '\n', '\v', '\f', 0x1c, 0x1d, 0x1e, 0x85, 0x2028, 0x2029:
		default:
			continue
		}
		out = append(out, string(rs[start:i+1]))
		start = i + 1
	}
	if start < len(rs) {
		out = append(out, string(rs[start:]))
	}
	return out
}

// pyRstrip mirrors str.rstrip() without arguments.
func pyRstrip(s string) string {
	return strings.TrimRightFunc(s, pyIsSpace)
}

func pyIsSpace(r rune) bool {
	switch r {
	case 0x1c, 0x1d, 0x1e, 0x1f:
		return true
	}
	return unicode.IsSpace(r)
}

// unifiedDiff produces a difflib.unified_diff compatible single-hunk diff.
func unifiedDiff(a, b []string) []string {
	// LCS table.
	n, m := len(a), len(b)
	dp := make([][]int, n+1)
	for i := range dp {
		dp[i] = make([]int, m+1)
	}
	for i := n - 1; i >= 0; i-- {
		for j := m - 1; j >= 0; j-- {
			if a[i] == b[j] {
				dp[i][j] = dp[i+1][j+1] + 1
			} else if dp[i+1][j] >= dp[i][j+1] {
				dp[i][j] = dp[i+1][j]
			} else {
				dp[i][j] = dp[i][j+1]
			}
		}
	}
	var lines []string
	i, j := 0, 0
	for i < n || j < m {
		switch {
		case i < n && j < m && a[i] == b[j]:
			lines = append(lines, " "+a[i])
			i++
			j++
		case j < m && (i == n || dp[i][j+1] > dp[i+1][j]):
			lines = append(lines, "+"+b[j])
			j++
		default:
			lines = append(lines, "-"+a[i])
			i++
		}
	}
	header := []string{"--- first", "+++ second", fmt.Sprintf("@@ -%s +%s @@", rangeStr(n), rangeStr(m))}
	return append(header, lines...)
}

func rangeStr(n int) string {
	switch n {
	case 0:
		return "0,0"
	case 1:
		return "1"
	}
	return fmt.Sprintf("1,%d", n)
}

func stringMsg(a, b any, msg, values any, delim string, quoteA, quoteB bool) error {
	sa, sb := pyexpr.Str(a), pyexpr.Str(b)
	if quoteA {
		sa = "'" + sa + "'"
	}
	if quoteB {
		sb = "'" + sb + "'"
	}
	base := sa + " " + delim + " " + sb
	m, ok := optString(msg)
	if !ok || m == "" {
		return &ExecError{Message: base}
	}
	if includeValues(values) {
		return &ExecError{Message: m + ": " + base}
	}
	return &ExecError{Message: m}
}

func stripModes(strip any) (leading, trailing bool) {
	switch v := strip.(type) {
	case string:
		switch strings.ToUpper(v) {
		case "LEADING":
			return true, false
		case "TRAILING":
			return false, true
		case "", "FALSE", "NO", "NONE":
			return false, false
		}
		return true, true
	case bool:
		return v, v
	}
	return false, false
}

var pyWhitespaceRe = regexp.MustCompile(`[\s\x0b\x1c-\x1f\x{85}\p{Z}]+`)

func normalizeStr(s string, ignoreCase bool, strip any, collapse bool) string {
	if ignoreCase {
		s = pyexpr.CaseFold(s)
	}
	leading, trailing := stripModes(strip)
	if leading {
		s = strings.TrimLeftFunc(s, pyIsSpace)
	}
	if trailing {
		s = strings.TrimRightFunc(s, pyIsSpace)
	}
	if collapse {
		s = pyWhitespaceRe.ReplaceAllString(s, " ")
	}
	return s
}

func isASCIISpace(c byte) bool {
	return c == ' ' || (c >= '\t' && c <= '\r')
}

// normalizeBytes mirrors Normalizer.normalize_bytes.
func normalizeBytes(b []byte, ignoreCase bool, strip any, collapse bool) []byte {
	out := append([]byte(nil), b...)
	if ignoreCase {
		for i, c := range out {
			if c >= 'A' && c <= 'Z' {
				out[i] = c + 32
			}
		}
	}
	leading, trailing := stripModes(strip)
	if leading {
		for len(out) > 0 && isASCIISpace(out[0]) {
			out = out[1:]
		}
	}
	if trailing {
		for len(out) > 0 && isASCIISpace(out[len(out)-1]) {
			out = out[:len(out)-1]
		}
	}
	if collapse {
		var c []byte
		for i := 0; i < len(out); i++ {
			if isASCIISpace(out[i]) {
				for i+1 < len(out) && isASCIISpace(out[i+1]) {
					i++
				}
				c = append(c, ' ')
				continue
			}
			c = append(c, out[i])
		}
		out = c
	}
	return out
}

func normalizeValue(v any, ignoreCase bool, strip any, collapse bool) any {
	switch x := v.(type) {
	case string:
		return normalizeStr(x, ignoreCase, strip, collapse)
	case []byte:
		return normalizeBytes(x, ignoreCase, strip, collapse)
	case *pyexpr.Dict:
		if !normalizerActive(ignoreCase, strip, collapse) {
			return x
		}
		out := pyexpr.NewDict()
		for _, k := range x.Keys() {
			v, _ := x.Get(k)
			out.Set(normalizeValue(k, ignoreCase, strip, collapse), normalizeValue(v, ignoreCase, strip, collapse))
		}
		return out
	case *pyexpr.List:
		if !ignoreCase && strip == nil && !collapse {
			return x
		}
		out := make([]any, len(x.Items))
		for i, it := range x.Items {
			out[i] = normalizeValue(it, ignoreCase, strip, collapse)
		}
		return &pyexpr.List{Items: out, Tuple: x.Tuple}
	}
	return v
}

// ensureBytes mirrors BuiltIn._ensure_bytes: when first is bytes, second
// is converted to bytes too.
func ensureBytes(first, second any) (any, error) {
	if _, isBytes := first.([]byte); !isBytes {
		return second, nil
	}
	if _, isBytes := second.([]byte); isBytes {
		return second, nil
	}
	v, err := newTypeInfo("bytes").Convert(second, nil, "Argument")
	if err != nil {
		return nil, failf("ValueError: %s", err.Error())
	}
	return v, nil
}

// literalArg validates an argument typed as Literal[...] like RF's argument
// conversion: matching is case-insensitive and the canonical value is used.
func literalArg(a *Bound, name string, options ...string) (string, error) {
	v := a.Get(name)
	if s, ok := v.(string); ok {
		for _, o := range options {
			if strings.EqualFold(s, o) {
				return o, nil
			}
		}
	}
	return "", failf("ValueError: Argument '%s' got value %s that cannot be converted to %s.", name, pyexpr.Repr(v), seq2strSep(options, " or "))
}

func normalizerActive(ignoreCase bool, strip any, collapse bool) bool {
	leading, trailing := stripModes(strip)
	return ignoreCase || leading || trailing || collapse
}

// normalizeContainer is Normalizer.normalize(container, mapping_to_list=True).
func normalizeContainer(v any, ignoreCase bool, strip any, collapse bool) any {
	if d, ok := v.(*pyexpr.Dict); ok && normalizerActive(ignoreCase, strip, collapse) {
		keys := d.Keys()
		out := make([]any, len(keys))
		for i, k := range keys {
			out[i] = normalizeValue(k, ignoreCase, strip, collapse)
		}
		return &pyexpr.List{Items: out}
	}
	return normalizeValue(v, ignoreCase, strip, collapse)
}

// getMsg mirrors BuiltIn._get_msg.
func getMsg(item1, item2 any, msg, values any, delim string, quote1, quote2 bool) error {
	m, _ := optString(msg)
	include := includeValues(values)
	if m != "" && !include {
		return &ExecError{Message: m}
	}
	s1, s2 := variables.SafeStr(item1), variables.SafeStr(item2)
	if quote1 {
		s1 = "'" + s1 + "'"
	}
	if quote2 {
		s2 = "'" + s2 + "'"
	}
	base := s1 + " " + delim + " " + s2
	if m == "" {
		return &ExecError{Message: base}
	}
	return &ExecError{Message: m + ": " + base}
}

// seq2strOr is seq2str(items, lastsep=" or ").
func seq2strOr(items []any) string {
	q := make([]string, len(items))
	for i, it := range items {
		q[i] = variables.SafeStr(it)
	}
	return seq2strSep(q, " or ")
}

// containCheck implements the shared part of Should (Not) Contain (Any).
func containCheck(container any, items []any, ic bool, strip any, coll bool) (any, []any, []bool, error) {
	if _, isBytes := container.([]byte); isBytes {
		conv := make([]any, len(items))
		for i, it := range items {
			v, err := ensureBytes(container, it)
			if err != nil {
				return nil, nil, nil, err
			}
			conv[i] = v
		}
		items = conv
	}
	normalized := normalizeContainer(container, ic, strip, coll)
	norm := make([]any, len(items))
	found := make([]bool, len(items))
	for i, it := range items {
		norm[i] = normalizeValue(it, ic, strip, coll)
		ok, err := containsValue(normalized, norm[i])
		if err != nil {
			return nil, nil, nil, err
		}
		found[i] = ok
	}
	return normalized, norm, found, nil
}

func stripArg(a *Bound, name string) any {
	v := a.Get(name)
	if s, ok := v.(string); ok {
		up := strings.ToUpper(s)
		if up == "LEADING" || up == "TRAILING" {
			return up
		}
		return IsTruthy(s)
	}
	return IsTruthy(v)
}

// ToInteger mirrors BuiltIn._convert_to_integer: strings are normalized
// (case, whitespace and underscores ignored) and may carry a 0b/0o/0x prefix.
func ToInteger(v any, base any) (int64, error) {
	b := int64(0)
	if base != nil {
		if str, ok := base.(string); ok && strings.TrimSpace(str) == "" {
			base = nil
		}
	}
	if base != nil {
		bv, err := convertTyped(base, "int")
		if err != nil {
			return 0, failf("ValueError: Argument 'base' got value '%s' that cannot be converted to integer or None.", pyexpr.Str(base))
		}
		b = bv.(int64)
	}
	orig := pyexpr.Str(v)
	item, isStr := v.(string)
	if isStr {
		item = normalizeNumber(item)
		if b == 0 {
			item, b = numberBase(item)
		}
	}
	fail := func(reason string) error {
		return failf("ValueError: '%s' cannot be converted to an integer: %s", orig, reason)
	}
	if b == 0 {
		switch x := v.(type) {
		case int64:
			return x, nil
		case bool:
			if x {
				return 1, nil
			}
			return 0, nil
		case float64:
			if math.IsInf(x, 0) {
				return 0, fail("cannot convert float infinity to integer")
			}
			if math.IsNaN(x) {
				return 0, fail("cannot convert float NaN to integer")
			}
			return int64(x), nil
		}
		if !isStr {
			return 0, fail(fmt.Sprintf("int() argument must be a string, a bytes-like object or a real number, not '%s'", pyexpr.TypeName(v)))
		}
		n, err := strconv.ParseInt(strings.TrimPrefix(item, "+"), 10, 64)
		if err != nil {
			return 0, fail(fmt.Sprintf("invalid literal for int() with base 10: %s", pyexpr.Repr(item)))
		}
		return n, nil
	}
	if !isStr {
		return 0, fail(fmt.Sprintf("%s objects do not support base.", typeNameRF(v)))
	}
	digits := strings.TrimPrefix(item, "+")
	neg := strings.HasPrefix(digits, "-")
	digits = strings.TrimPrefix(digits, "-")
	// int(text, base) accepts a prefix matching the base.
	if prefix := map[int64]string{2: "0b", 8: "0o", 16: "0x"}[b]; prefix != "" {
		digits = strings.TrimPrefix(digits, prefix)
	}
	n, err := strconv.ParseInt(digits, int(b), 64)
	if err != nil || digits == "" {
		return 0, fail(fmt.Sprintf("invalid literal for int() with base %d: %s", b, pyexpr.Repr(item)))
	}
	if neg {
		n = -n
	}
	return n, nil
}

// normalizeNumber is robot.utils.normalize(item, ignore="_").
func normalizeNumber(s string) string {
	return strings.ToLower(strings.ReplaceAll(strings.Join(strings.Fields(s), ""), "_", ""))
}

// numberBase is BuiltIn._get_base.
func numberBase(value string) (string, int64) {
	sign := ""
	if strings.HasPrefix(value, "-") || strings.HasPrefix(value, "+") {
		sign, value = value[:1], value[1:]
	}
	for prefix, b := range map[string]int64{"0b": 2, "0o": 8, "0x": 16} {
		if strings.HasPrefix(value, prefix) {
			return sign + value[2:], b
		}
	}
	return sign + value, 0
}

func ToNumber(v any, precision any) (float64, error) {
	var f float64
	switch x := v.(type) {
	case int64:
		f = float64(x)
	case float64:
		f = x
	case bool:
		if x {
			f = 1
		}
	case string:
		// _convert_to_number: normalize, try float, then integer with base.
		item := normalizeNumber(x)
		fv, err := pyexpr.ToFloat(item)
		if err == nil {
			f = fv.(float64)
			break
		}
		n, ierr := ToInteger(item, nil)
		if ierr != nil {
			return 0, failf("ValueError: '%s' cannot be converted to a floating point number: could not convert string to float: %s", item, pyexpr.Repr(item))
		}
		f = float64(n)
	default:
		return 0, failf("ValueError: '%s' cannot be converted to a floating point number: float() argument must be a string or a real number, not '%s'", pyexpr.Str(v), pyexpr.TypeName(v))
	}
	if precision != nil {
		p, err := ToInteger(precision, nil)
		if err != nil {
			return 0, err
		}
		pow := math.Pow(10, float64(p))
		f = math.RoundToEven(f*pow) / pow
		if s := strconv.FormatFloat(f, 'f', int(math.Max(float64(p), 0)), 64); s != "" {
			f, _ = strconv.ParseFloat(s, 64)
		}
	}
	return f, nil
}

func toBoolean(v any) any {
	if s, ok := v.(string); ok {
		switch strings.ToUpper(strings.TrimSpace(s)) {
		case "TRUE":
			return true
		case "FALSE":
			return false
		}
	}
	return pyexpr.Truthy(v)
}

func getLength(v any) (int, error) {
	n, err := pyexpr.Len(v)
	if err != nil {
		return 0, failf("Could not get length of '%s'.", pyexpr.Str(v))
	}
	return n, nil
}

func containsValue(container, item any) (bool, error) {
	ok, err := pyexpr.Contains(container, item)
	if err != nil {
		return false, failf("Converting '%s' to list failed: %v", pyexpr.Str(container), err)
	}
	return ok, nil
}

func seq2str(items []any) string {
	q := make([]string, len(items))
	for i, it := range items {
		q[i] = "'" + pyexpr.Str(it) + "'"
	}
	if len(q) <= 1 {
		return strings.Join(q, "")
	}
	return strings.Join(q[:len(q)-1], ", ") + " and " + q[len(q)-1]
}

// MatchGlob reports whether s matches a glob pattern (Should Match semantics).
func MatchGlob(pattern, s string, ignoreCase bool) bool {
	if ignoreCase {
		pattern, s = strings.ToLower(pattern), strings.ToLower(s)
	}
	return globMatch(pattern, s, false)
}

func (r *Runner) resolveFirst(raw []string, n int) ([]any, []argItem, error) {
	var resolved []any
	var rest []argItem
	for i, a := range raw {
		if len(resolved) >= n {
			for _, x := range raw[i:] {
				rest = append(rest, argItem{raw: x, lazy: true})
			}
			break
		}
		vals, err := r.res.ReplaceList([]string{a})
		if err != nil {
			return nil, nil, err
		}
		for _, v := range vals {
			if len(resolved) < n {
				resolved = append(resolved, v)
			} else {
				rest = append(rest, argItem{value: v})
			}
		}
	}
	return resolved, rest, nil
}

func (r *Runner) runNested(raw []string, skip int) (any, error) {
	if len(raw) <= skip {
		return nil, failf("Keyword name cannot be empty.")
	}
	items := lazyItems(raw[skip:])
	return r.runKeyword(items[0], items[1:])
}

func (r *Runner) variableName(raw string) (string, byte, error) {
	name := strings.TrimPrefix(strings.TrimSpace(raw), "\\")
	if len(name) < 3 || !strings.Contains("$@&", name[:1]) || name[1] != '{' || !strings.HasSuffix(name, "}") {
		if strings.HasPrefix(name, "$") && !strings.HasPrefix(name, "${") && len(name) > 1 {
			return name[1:], '$', nil
		}
		return "", 0, failf("Invalid variable name '%s'.", raw)
	}
	base, err := r.res.ReplaceString(name[2 : len(name)-1])
	if err != nil {
		return "", 0, err
	}
	return base, name[0], nil
}

// evaluationNamespace converts Evaluate's namespace argument (any mapping)
// into names for the expression evaluator.
func (r *Runner) evaluationNamespace(ns any) (map[string]any, error) {
	switch x := ns.(type) {
	case nil:
		return nil, nil
	case *pyexpr.Dict:
		names := map[string]any{}
		for _, k := range x.Keys() {
			v, _ := x.Get(k)
			names[pyexpr.Str(k)] = v
		}
		return names, nil
	case pyexpr.Object:
		keysFn, err := x.GetAttr("keys")
		if err != nil {
			return nil, err
		}
		keys, err := pyexpr.Call(keysFn, nil, nil)
		if err != nil {
			return nil, err
		}
		items, err := pyexpr.Iterate(keys)
		if err != nil {
			return nil, err
		}
		getter, err := x.GetAttr("__getitem__")
		if err != nil {
			return nil, err
		}
		names := map[string]any{}
		for _, k := range items {
			v, err := pyexpr.Call(getter, []any{k}, nil)
			if err != nil {
				return nil, err
			}
			names[pyexpr.Str(k)] = v
		}
		return names, nil
	}
	return nil, &pyexpr.Error{Type: "TypeError", Message: "globals must be a dict"}
}

// importModules is evaluation._import_modules: each listed module and its
// parent packages are imported and bound by name.
func (r *Runner) importModules(spec string) (map[string]any, error) {
	out := map[string]any{}
	for _, name := range strings.Split(strings.ReplaceAll(spec, " ", ""), ",") {
		for name != "" {
			if _, done := out[name]; done {
				break
			}
			m, err := r.importModule(name)
			if err != nil {
				return nil, err
			}
			out[name] = m
			i := strings.LastIndex(name, ".")
			if i < 0 {
				break
			}
			name = name[:i]
		}
	}
	return out, nil
}

func (r *Runner) importModule(name string) (any, error) {
	if !strings.Contains(name, ".") {
		if m, ok := pyexpr.StdModule(name); ok {
			return m, nil
		}
	}
	if r.ensurePython() == nil {
		v, err := r.python.ImportModule(name, r.opts.PythonPath, true)
		if err != nil {
			return nil, err
		}
		if v != nil {
			return v, nil
		}
	}
	return nil, &pyexpr.Error{Type: "ModuleNotFoundError", Message: fmt.Sprintf("No module named '%s'", name)}
}

// newText ports BuiltIn._get_new_text.
func newText(old, new string, appendText, handleHTML bool, separator string) string {
	if !appendText || old == "" {
		return new
	}
	if handleHTML {
		if rest, ok := strings.CutPrefix(new, "*HTML*"); ok {
			new = strings.TrimLeft(rest, " \t\n\r\v\f")
			if !strings.HasPrefix(old, "*HTML*") {
				old = "*HTML* " + htmlEscape(old)
			}
			separator = htmlEscape(separator)
		} else if strings.HasPrefix(old, "*HTML*") {
			new = htmlEscape(new)
			separator = htmlEscape(separator)
		}
	}
	return old + separator + new
}

// getVarName ports BuiltIn._get_var_name: it accepts ${name}, $name and
// \${name} forms, resolves nested variables in the base and returns the
// normalized decorated name such as ${name}.
func (r *Runner) getVarName(original string, requireAssign bool) (string, error) {
	replaced, err := r.res.ReplaceString(original)
	if err != nil {
		replaced = original
	}
	name, ok := r.resolveVarName(replaced)
	if !ok {
		name = original
	}
	m, found := searchAssignable(name)
	valid := false
	if found {
		m, err = r.resolveMatchBase(m)
		if err != nil {
			return "", err
		}
		if requireAssign {
			_, nested := variables.Search(m.Base, 0)
			valid = len(m.Items) == 0 && !nested
		} else {
			valid = true
		}
	}
	if !valid {
		return "", dataErrorf("Invalid variable name '%s'.", name)
	}
	return m.Full(), nil
}

func searchAssignable(name string) (variables.Match, bool) {
	m, ok := variables.Search(name, 0)
	if !ok || m.Start != 0 || m.End != len(name) || m.Identifier == '%' {
		return m, false
	}
	return m, true
}

func (r *Runner) resolveVarName(name string) (string, bool) {
	name = strings.TrimPrefix(name, "\\")
	if len(name) < 2 || !strings.ContainsRune("$@&", rune(name[0])) {
		return "", false
	}
	if name[1] != '{' {
		name = name[:1] + "{" + name[1:] + "}"
	}
	m, ok := searchAssignable(name)
	if !ok {
		return "", false
	}
	m, err := r.resolveMatchBase(m)
	if err != nil {
		return "", false
	}
	if _, nested := variables.Search(m.Base, 0); nested || len(m.Items) > 0 {
		return "", false
	}
	return m.Full(), true
}

func (r *Runner) resolveMatchBase(m variables.Match) (variables.Match, error) {
	if _, nested := variables.Search(m.Base, 0); !nested {
		return m, nil
	}
	base, err := r.res.ReplaceString(m.Base)
	if err != nil {
		return m, err
	}
	m.Base = base
	return m, nil
}

func (r *Runner) variableShouldExist(raw []string, negate bool) error {
	kwName := map[bool]string{false: "Variable Should Exist", true: "Variable Should Not Exist"}[negate]
	if len(raw) == 0 || len(raw) > 2 {
		return failf("Keyword 'BuiltIn.%s' expected 1 to 2 arguments, got %d.", kwName, len(raw))
	}
	name, err := r.getVarName(raw[0], true)
	if err != nil {
		return err
	}
	_, lookupErr := r.res.ReplaceScalar(name)
	if (lookupErr == nil) != negate {
		return nil
	}
	if len(raw) == 2 && raw[1] != "" {
		m, err := r.res.ReplaceString(raw[1])
		if err != nil {
			return err
		}
		return &ExecError{Message: m}
	}
	if negate {
		return failf("Variable '%s' exists.", name)
	}
	return failf("Variable '%s' does not exist.", name)
}

func (r *Runner) varValue(name string, ident byte, values []string) (any, error) {
	if len(values) == 0 {
		v, ok := r.scopes.Get(name)
		if !ok {
			return nil, failf("Variable '%c{%s}' not found.", ident, name)
		}
		return v, nil
	}
	if ident == '$' {
		if len(values) > 1 {
			return nil, failf("Setting list value to scalar variable '${%s}' is not supported anymore. Create list variable '@{%s}' instead.", name, name)
		}
		return r.res.ReplaceScalar(values[0])
	}
	return r.variableValue(ident, values)
}

func (r *Runner) setScopedVariable(raw []string, scope string) error {
	if len(raw) == 0 {
		return failf("Keyword 'BuiltIn.Set %s Variable' expected at least 1 argument, got 0.", scope)
	}
	name, ident, err := r.variableName(raw[0])
	if err != nil {
		return err
	}
	values := raw[1:]
	children := false
	if scope == "Suite" && len(values) > 0 && strings.HasPrefix(values[len(values)-1], "children=") {
		cv, _ := r.res.ReplaceScalar(strings.TrimPrefix(values[len(values)-1], "children="))
		children = IsTruthy(cv)
		values = values[:len(values)-1]
	}
	v, err := r.varValue(name, ident, values)
	if err != nil {
		return err
	}
	switch scope {
	case "Test", "Task":
		if err := r.scopes.SetTest(name, v); err != nil {
			return err
		}
	case "Suite":
		if children {
			r.scopes.SetSuiteChildren(name, v)
		} else {
			r.scopes.SetSuite(name, v)
		}
	case "Global":
		r.scopes.SetGlobal(name, v)
	case "Local":
		r.scopes.SetLocal(name, v)
	}
	r.Log("INFO", fmt.Sprintf("%c{%s} = %s", ident, name, formatAssigned(ident, v)), false)
	return nil
}

func (r *Runner) expectError(expected, actual string) bool {
	switch {
	case strings.HasPrefix(expected, "EQUALS:"):
		return actual == strings.TrimSpace(expected[7:])
	case strings.HasPrefix(expected, "STARTS:"):
		return strings.HasPrefix(actual, strings.TrimSpace(expected[7:]))
	case strings.HasPrefix(expected, "REGEXP:"):
		re, err := pyexpr.CompileRegexp(`\A(?:`+strings.TrimSpace(expected[7:])+`)\z`, 16)
		return err == nil && re.MatchString(actual)
	case strings.HasPrefix(expected, "GLOB:"):
		return globMatch(strings.TrimSpace(expected[5:]), actual, false)
	}
	return globMatch(expected, actual, false)
}

func newBuiltIn() *Library {
	k := []*LibKeyword{
		kw("Log", "message, level=INFO, html=False, console=False, repr=DEPRECATED, formatter=str", "Logs the given message with the given level.", func(r *Runner, a *Bound) (any, error) {
			fname, err := literalArg(a, "formatter", "str", "repr", "ascii", "type", "len")
			if err != nil {
				return nil, err
			}
			msg := a.Get("message")
			var text string
			if fname == "len" {
				n, err := pyexpr.Len(msg)
				if err != nil {
					return nil, failf("TypeError: object of type '%s' has no len()", pyexpr.TypeName(msg))
				}
				text = strconv.Itoa(n)
			} else {
				f, _ := formatter(fname)
				text = f(msg)
			}
			if a.Str("repr") != "DEPRECATED" && a.Bool("repr") {
				text = pyexpr.Repr(msg)
			}
			level := strings.ToUpper(a.Str("level"))
			if _, ok := levels[level]; (!ok || level == "NONE") && level != "HTML" && level != "CONSOLE" {
				return nil, failf("ValueError: Argument 'level' got value '%s' that cannot be converted to 'TRACE', 'DEBUG', 'INFO', 'CONSOLE', 'HTML', 'WARN' or 'ERROR'.", a.Str("level"))
			}
			if level == "CONSOLE" {
				level = "INFO"
				r.console(text, false)
			}
			r.Log(level, text, a.Bool("html"))
			if a.Bool("console") {
				r.console(text, false)
			}
			return nil, nil
		}),
		lazy("Log Many", "Logs the given messages as separate entries using the INFO level.", func(r *Runner, raw []string) (any, error) {
			for _, m := range raw {
				if vm, ok := variables.Search(m, 0); ok && vm.Start == 0 && vm.End == len(m) && vm.Identifier == '&' && len(vm.Items) == 0 {
					v, err := r.res.Resolve(vm)
					if err != nil {
						return nil, err
					}
					d := v.(*pyexpr.Dict)
					for _, k := range d.Keys() {
						val, _ := d.Get(k)
						r.Log("INFO", pyexpr.Str(k)+"="+pyexpr.Str(val), false)
					}
					continue
				}
				vals, err := r.res.ReplaceList([]string{m})
				if err != nil {
					return nil, err
				}
				for _, v := range vals {
					r.Log("INFO", pyexpr.Str(v), false)
				}
			}
			return nil, nil
		}),
		kw("Log To Console", "message, stream=STDOUT, no_newline=False, format=", "Logs the given message to the console.", func(r *Runner, a *Bound) (any, error) {
			text := a.Str("message")
			if f := a.Str("format"); f != "" {
				s, err := pyexpr.FormatSpec(text, f)
				if err != nil {
					return nil, err
				}
				text = s
			}
			r.console(text, a.Bool("no_newline"))
			return nil, nil
		}),
		kw("Comment", "*messages", "Displays the given messages in the log file as keyword arguments.", func(r *Runner, a *Bound) (any, error) { return nil, nil }),
		kw("No Operation", "", "Does absolutely nothing.", func(r *Runner, a *Bound) (any, error) { return nil, nil }),
		kw("Set Log Level", "level", "Sets the log threshold to the specified level.", func(r *Runner, a *Bound) (any, error) {
			lvl := strings.ToUpper(a.Str("level"))
			n, ok := levels[lvl]
			if !ok {
				return nil, failf("ValueError: Argument 'level' got value '%s' that cannot be converted to 'TRACE', 'DEBUG', 'INFO', 'WARN', 'ERROR' or 'NONE'.", a.Str("level"))
			}
			old := levelName(r.threshold)
			r.threshold = n
			r.scopes.SetGlobal("LOG LEVEL", lvl)
			r.Log("DEBUG", fmt.Sprintf("Log level changed from %s to %s.", old, lvl), false)
			return old, nil
		}),
		kw("Reset Log Level", "", "Resets the log level to the value it was originally.", func(r *Runner, a *Bound) (any, error) {
			old := levelName(r.threshold)
			r.threshold = r.initialThreshold
			r.scopes.SetGlobal("LOG LEVEL", levelName(r.threshold))
			r.Log("DEBUG", fmt.Sprintf("Log level changed from %s to %s.", old, levelName(r.threshold)), false)
			return old, nil
		}),
		kw("Set Test Metadata", "name, value, append=False, separator=' '", "Sets metadata for the current test.", func(r *Runner, a *Bound) (any, error) {
			return nil, r.setTestMetadata(a)
		}),
		kw("Set Task Metadata", "name, value, append=False, separator=' '", "Sets metadata for the current task.", func(r *Runner, a *Bound) (any, error) {
			return nil, r.setTestMetadata(a)
		}),
		kw("Fail", "msg=None, *tags", "Fails the test with the given message and optionally alters its tags.", func(r *Runner, a *Bound) (any, error) {
			r.alterTags(a.VarArgs)
			msg, ok := optString(a.Get("msg"))
			if !ok || msg == "" {
				msg = "AssertionError"
			}
			return nil, &ExecError{Message: msg}
		}),
		kw("Fatal Error", "msg=None", "Stops the whole test execution.", func(r *Runner, a *Bound) (any, error) {
			msg, ok := optString(a.Get("msg"))
			if !ok || msg == "" {
				msg = "AssertionError"
			}
			r.fatal = true
			return nil, &ExecError{Message: msg, Kind: KindFatal}
		}),
		kw("Skip", "msg=Skipped with Skip keyword.", "Skips the rest of the current test.", func(r *Runner, a *Bound) (any, error) {
			return nil, &ExecError{Message: a.Str("msg"), Kind: KindSkip}
		}),
		kw("Skip If", "condition, msg=None", "Skips the rest of the current test if the condition is True.", func(r *Runner, a *Bound) (any, error) {
			ok, err := r.isTrue(a.Get("condition"))
			if err != nil || !ok {
				return nil, err
			}
			msg, has := optString(a.Get("msg"))
			if !has {
				msg = pyexpr.Str(a.Get("condition"))
			}
			return nil, &ExecError{Message: msg, Kind: KindSkip}
		}),
		kw("Pass Execution", "message, *tags", "Skips rest of the current test, setup, or teardown with PASS status.", func(r *Runner, a *Bound) (any, error) {
			msg := strings.TrimSpace(a.Str("message"))
			if msg == "" {
				return nil, failf("Message cannot be empty.")
			}
			r.alterTags(a.VarArgs)
			r.Log("INFO", "Execution passed with message:\n"+msg, false)
			return nil, &ExecError{Message: msg, Kind: KindPassExecution}
		}),
		lazy("Pass Execution If", "Conditionally skips rest of the current test, setup, or teardown with PASS status.", func(r *Runner, raw []string) (any, error) {
			// run_keyword_variant(resolve=1): message and tags are resolved
			// only when the condition is true.
			if len(raw) < 2 {
				return nil, dataErrorf("Keyword 'BuiltIn.Pass Execution If' expected at least 2 arguments, got %d.", len(raw))
			}
			cond, err := r.res.ReplaceScalar(raw[0])
			if err != nil {
				return nil, err
			}
			ok, err := r.isTrue(cond)
			if err != nil || !ok {
				return nil, err
			}
			rest, err := r.res.ReplaceList(raw[1:])
			if err != nil {
				return nil, err
			}
			if len(rest) == 0 {
				return nil, dataErrorf("Keyword 'BuiltIn.Pass Execution If' expected at least 2 arguments, got 1.")
			}
			msg := strings.TrimSpace(pyexpr.Str(rest[0]))
			if msg == "" {
				return nil, failf("Message cannot be empty.")
			}
			r.alterTags(rest[1:])
			r.Log("INFO", "Execution passed with message:\n"+msg, false)
			return nil, &ExecError{Message: msg, Kind: KindPassExecution}
		}),
		kw("Should Be Equal", "first, second, msg=None, values=True, ignore_case=False, formatter=str, strip_spaces=False, collapse_spaces=False, type=None, types=None", "Fails if the given objects are unequal.", func(r *Runner, a *Bound) (any, error) {
			fname, err := literalArg(a, "formatter", "str", "repr", "ascii")
			if err != nil {
				return nil, err
			}
			first, second := a.Get("first"), a.Get("second")
			typ, hasType := typeSpecArg(a.Get("type"))
			types, hasTypes := typeSpecArg(a.Get("types"))
			hasType, hasTypes = hasType && typ != "", hasTypes && types != ""
			if hasType || hasTypes {
				if first, second, err = typeConvertCompare(first, second, typ, types, hasType, hasTypes); err != nil {
					return nil, err
				}
			} else if second, err = ensureBytes(first, second); err != nil {
				return nil, err
			}
			ic, strip, coll := a.Bool("ignore_case"), stripArg(a, "strip_spaces"), a.Bool("collapse_spaces")
			first = normalizeValue(first, ic, strip, coll)
			second = normalizeValue(second, ic, strip, coll)
			return nil, r.shouldBeEqual(first, second, a.Get("msg"), a.Get("values"), fname)
		}),
		kw("Should Not Be Equal", "first, second, msg=None, values=True, ignore_case=False, strip_spaces=False, collapse_spaces=False", "Fails if the given objects are equal.", func(r *Runner, a *Bound) (any, error) {
			first, second, err := a.Get("first"), a.Get("second"), error(nil)
			if second, err = ensureBytes(first, second); err != nil {
				return nil, err
			}
			ic, strip, coll := a.Bool("ignore_case"), stripArg(a, "strip_spaces"), a.Bool("collapse_spaces")
			first = normalizeValue(first, ic, strip, coll)
			second = normalizeValue(second, ic, strip, coll)
			if !pyexpr.Equal(first, second) {
				return nil, nil
			}
			return nil, reportInequality(first, second, "==", a.Get("msg"), a.Get("values"), variables.SafeStr)
		}),
		kw("Should Be Equal As Integers", "first, second, msg=None, values=True, base=None", "Fails if objects are unequal after converting them to integers.", func(r *Runner, a *Bound) (any, error) {
			f, err := ToInteger(a.Get("first"), a.Get("base"))
			if err != nil {
				return nil, err
			}
			s, err := ToInteger(a.Get("second"), a.Get("base"))
			if err != nil {
				return nil, err
			}
			return nil, r.shouldBeEqual(f, s, a.Get("msg"), a.Get("values"), "str")
		}),
		kw("Should Not Be Equal As Integers", "first, second, msg=None, values=True, base=None", "Fails if objects are equal after converting them to integers.", func(r *Runner, a *Bound) (any, error) {
			f, err := ToInteger(a.Get("first"), a.Get("base"))
			if err != nil {
				return nil, err
			}
			s, err := ToInteger(a.Get("second"), a.Get("base"))
			if err != nil {
				return nil, err
			}
			if f != s {
				return nil, nil
			}
			return nil, reportInequality(f, s, "==", a.Get("msg"), a.Get("values"), variables.SafeStr)
		}),
		kw("Should Be Equal As Numbers", "first, second, msg=None, values=True, precision=6", "Fails if objects are unequal after converting them to real numbers.", func(r *Runner, a *Bound) (any, error) {
			f, err := ToNumber(a.Get("first"), a.Get("precision"))
			if err != nil {
				return nil, err
			}
			s, err := ToNumber(a.Get("second"), a.Get("precision"))
			if err != nil {
				return nil, err
			}
			if f == s {
				return nil, nil
			}
			return nil, reportInequality(f, s, "!=", a.Get("msg"), a.Get("values"), pyexpr.Repr)
		}),
		kw("Should Not Be Equal As Numbers", "first, second, msg=None, values=True, precision=6", "Fails if objects are equal after converting them to real numbers.", func(r *Runner, a *Bound) (any, error) {
			f, err := ToNumber(a.Get("first"), a.Get("precision"))
			if err != nil {
				return nil, err
			}
			s, err := ToNumber(a.Get("second"), a.Get("precision"))
			if err != nil {
				return nil, err
			}
			if f != s {
				return nil, nil
			}
			return nil, reportInequality(f, s, "==", a.Get("msg"), a.Get("values"), pyexpr.Repr)
		}),
		kw("Should Be Equal As Strings", "first, second, msg=None, values=True, ignore_case=False, strip_spaces=False, formatter=str, collapse_spaces=False", "Fails if objects are unequal after converting them to strings.", func(r *Runner, a *Bound) (any, error) {
			ic, strip, coll := a.Bool("ignore_case"), stripArg(a, "strip_spaces"), a.Bool("collapse_spaces")
			f := normalizeStr(variables.SafeStr(a.Get("first")), ic, strip, coll)
			s := normalizeStr(variables.SafeStr(a.Get("second")), ic, strip, coll)
			return nil, r.shouldBeEqual(f, s, a.Get("msg"), a.Get("values"), a.Str("formatter"))
		}),
		kw("Should Not Be Equal As Strings", "first, second, msg=None, values=True, ignore_case=False, strip_spaces=False, collapse_spaces=False", "Fails if objects are equal after converting them to strings.", func(r *Runner, a *Bound) (any, error) {
			ic, strip, coll := a.Bool("ignore_case"), stripArg(a, "strip_spaces"), a.Bool("collapse_spaces")
			f := normalizeStr(variables.SafeStr(a.Get("first")), ic, strip, coll)
			s := normalizeStr(variables.SafeStr(a.Get("second")), ic, strip, coll)
			if f != s {
				return nil, nil
			}
			return nil, reportInequality(f, s, "==", a.Get("msg"), a.Get("values"), variables.SafeStr)
		}),
		kw("Should Be True", "condition, msg=None", "Fails if the given condition is not true.", func(r *Runner, a *Bound) (any, error) {
			ok, err := r.isTrue(a.Get("condition"))
			if err != nil {
				return nil, err
			}
			if !ok {
				if m, has := optString(a.Get("msg")); has {
					return nil, &ExecError{Message: m}
				}
				return nil, failf("'%s' should be true.", pyexpr.Str(a.Get("condition")))
			}
			return nil, nil
		}),
		kw("Should Not Be True", "condition, msg=None", "Fails if the given condition is true.", func(r *Runner, a *Bound) (any, error) {
			ok, err := r.isTrue(a.Get("condition"))
			if err != nil {
				return nil, err
			}
			if ok {
				if m, has := optString(a.Get("msg")); has {
					return nil, &ExecError{Message: m}
				}
				return nil, failf("'%s' should not be true.", pyexpr.Str(a.Get("condition")))
			}
			return nil, nil
		}),
		kw("Should Contain", "container, item, msg=None, values=True, ignore_case=False, strip_spaces=False, collapse_spaces=False", "Fails if container does not contain item one or more times.", func(r *Runner, a *Bound) (any, error) {
			orig := a.Get("container")
			ic, strip, coll := a.Bool("ignore_case"), stripArg(a, "strip_spaces"), a.Bool("collapse_spaces")
			_, items, found, err := containCheck(orig, []any{a.Get("item")}, ic, strip, coll)
			if err != nil || found[0] {
				return nil, err
			}
			return nil, getMsg(orig, items[0], a.Get("msg"), a.Get("values"), "does not contain", true, true)
		}),
		kw("Should Not Contain", "container, item, msg=None, values=True, ignore_case=False, strip_spaces=False, collapse_spaces=False", "Fails if container contains item one or more times.", func(r *Runner, a *Bound) (any, error) {
			orig := a.Get("container")
			ic, strip, coll := a.Bool("ignore_case"), stripArg(a, "strip_spaces"), a.Bool("collapse_spaces")
			_, items, found, err := containCheck(orig, []any{a.Get("item")}, ic, strip, coll)
			if err != nil || !found[0] {
				return nil, err
			}
			return nil, getMsg(orig, items[0], a.Get("msg"), a.Get("values"), "contains", true, true)
		}),
		kw("Should Contain Any", "container, *items, msg=None, values=True, ignore_case=False, strip_spaces=False, collapse_spaces=False", "Fails if container does not contain any of the *items.", func(r *Runner, a *Bound) (any, error) {
			msg, values := a.Get("msg"), a.Get("values")
			ic, strip, coll := a.Bool("ignore_case"), stripArg(a, "strip_spaces"), a.Bool("collapse_spaces")
			if len(a.VarArgs) == 0 {
				return nil, failf("One or more item required.")
			}
			orig := a.Get("container")
			_, items, found, err := containCheck(orig, a.VarArgs, ic, strip, coll)
			if err != nil {
				return nil, err
			}
			for _, f := range found {
				if f {
					return nil, nil
				}
			}
			return nil, getMsg(orig, seq2strOr(items), msg, values, "does not contain any of", true, false)
		}),
		kw("Should Not Contain Any", "container, *items, msg=None, values=True, ignore_case=False, strip_spaces=False, collapse_spaces=False", "Fails if container contains one or more of the *items.", func(r *Runner, a *Bound) (any, error) {
			msg, values := a.Get("msg"), a.Get("values")
			ic, strip, coll := a.Bool("ignore_case"), stripArg(a, "strip_spaces"), a.Bool("collapse_spaces")
			if len(a.VarArgs) == 0 {
				return nil, failf("One or more item required.")
			}
			orig := a.Get("container")
			_, items, found, err := containCheck(orig, a.VarArgs, ic, strip, coll)
			if err != nil {
				return nil, err
			}
			for _, f := range found {
				if f {
					return nil, getMsg(orig, seq2strOr(items), msg, values, "contains one or more of", true, false)
				}
			}
			return nil, nil
		}),
		kw("Should Contain X Times", "container, item, count, msg=None, ignore_case=False, strip_spaces=False, collapse_spaces=False", "Fails if container does not contain item count times.", func(r *Runner, a *Bound) (any, error) {
			name := "count"
			cv, err := newTypeInfo("int").Convert(a.Get("count"), &name, "Argument")
			if err != nil {
				return nil, failf("ValueError: %s", err.Error())
			}
			n, _ := cv.(int64)
			ic, strip, coll := a.Bool("ignore_case"), stripArg(a, "strip_spaces"), a.Bool("collapse_spaces")
			orig := a.Get("container")
			item, err := ensureBytes(orig, a.Get("item"))
			if err != nil {
				return nil, err
			}
			item = normalizeValue(item, ic, strip, coll)
			x, err := countOf(normalizeContainer(orig, ic, strip, coll), item)
			if err != nil {
				return nil, err
			}
			r.Log("INFO", fmt.Sprintf("Item found from container %d time%s.", x, plural1(int(x))), false)
			if x == n {
				return nil, nil
			}
			if m, ok := optString(a.Get("msg")); ok && m != "" {
				return nil, &ExecError{Message: m}
			}
			return nil, failf("%s contains '%s' %d time%s, not %d time%s.", pyexpr.Repr(orig), pyexpr.Str(item), x, plural1(int(x)), n, plural1(int(n)))
		}),
		kw("Get Count", "container, item", "Returns and logs how many times item is found from container.", func(r *Runner, a *Bound) (any, error) {
			n, err := countOf(a.Get("container"), a.Get("item"))
			if err != nil {
				return nil, err
			}
			r.Log("INFO", fmt.Sprintf("Item found from container %d time%s.", n, plural1(int(n))), false)
			return n, nil
		}),
		kw("Should Be Empty", "item, msg=None", "Verifies that the given item is empty.", func(r *Runner, a *Bound) (any, error) {
			n, err := getLength(a.Get("item"))
			if err != nil {
				return nil, err
			}
			if n > 0 {
				if m, ok := optString(a.Get("msg")); ok {
					return nil, &ExecError{Message: m}
				}
				return nil, failf("'%s' should be empty.", pyexpr.Str(a.Get("item")))
			}
			return nil, nil
		}),
		kw("Should Not Be Empty", "item, msg=None", "Verifies that the given item is not empty.", func(r *Runner, a *Bound) (any, error) {
			n, err := getLength(a.Get("item"))
			if err != nil {
				return nil, err
			}
			if n == 0 {
				if m, ok := optString(a.Get("msg")); ok {
					return nil, &ExecError{Message: m}
				}
				return nil, failf("'%s' should not be empty.", pyexpr.Str(a.Get("item")))
			}
			return nil, nil
		}),
		kw("Length Should Be", "item, length, msg=None", "Verifies that the length of the given item is correct.", func(r *Runner, a *Bound) (any, error) {
			want, err := ToInteger(a.Get("length"), nil)
			if err != nil {
				return nil, err
			}
			n, err := getLength(a.Get("item"))
			if err != nil {
				return nil, err
			}
			if int64(n) != want {
				if m, ok := optString(a.Get("msg")); ok {
					return nil, &ExecError{Message: m}
				}
				return nil, failf("Length of '%s' should be %d but is %d.", pyexpr.Str(a.Get("item")), want, n)
			}
			return nil, nil
		}),
		kw("Get Length", "item", "Returns and logs the length of the given item as an integer.", func(r *Runner, a *Bound) (any, error) {
			n, err := getLength(a.Get("item"))
			if err != nil {
				return nil, err
			}
			r.Log("INFO", fmt.Sprintf("Length is %d.", n), false)
			return int64(n), nil
		}),
		strCmp("Should Start With", "does not start with", false, strings.HasPrefix),
		strCmp("Should Not Start With", "starts with", true, strings.HasPrefix),
		strCmp("Should End With", "does not end with", false, strings.HasSuffix),
		strCmp("Should Not End With", "ends with", true, strings.HasSuffix),
		kw("Should Match", "string, pattern, msg=None, values=True, ignore_case=False", "Fails if the given string does not match the given pattern.", func(r *Runner, a *Bound) (any, error) {
			if MatchGlob(a.Str("pattern"), a.Str("string"), a.Bool("ignore_case")) {
				return nil, nil
			}
			return nil, stringMsg(a.Get("string"), a.Get("pattern"), a.Get("msg"), a.Get("values"), "does not match", true, true)
		}),
		kw("Should Not Match", "string, pattern, msg=None, values=True, ignore_case=False", "Fails if the given string matches the given pattern.", func(r *Runner, a *Bound) (any, error) {
			if !MatchGlob(a.Str("pattern"), a.Str("string"), a.Bool("ignore_case")) {
				return nil, nil
			}
			return nil, stringMsg(a.Get("string"), a.Get("pattern"), a.Get("msg"), a.Get("values"), "matches", true, true)
		}),
		kw("Should Match Regexp", "string, pattern, msg=None, values=True, flags=None", "Fails if string does not match pattern as a regular expression.", func(r *Runner, a *Bound) (any, error) {
			re, err := compileFlags(a.Str("pattern"), a.Get("flags"))
			if err != nil {
				return nil, err
			}
			s := a.Str("string")
			m := re.FindStringSubmatch(s)
			if m == nil {
				return nil, stringMsg(s, a.Get("pattern"), a.Get("msg"), a.Get("values"), "does not match", true, true)
			}
			if len(m) == 1 {
				return m[0], nil
			}
			out := []any{m[0]}
			for _, g := range m[1:] {
				out = append(out, g)
			}
			return pyexpr.NewList(out...), nil
		}),
		kw("Should Not Match Regexp", "string, pattern, msg=None, values=True, flags=None", "Fails if string matches pattern as a regular expression.", func(r *Runner, a *Bound) (any, error) {
			re, err := compileFlags(a.Str("pattern"), a.Get("flags"))
			if err != nil {
				return nil, err
			}
			if re.MatchString(a.Str("string")) {
				return nil, stringMsg(a.Get("string"), a.Get("pattern"), a.Get("msg"), a.Get("values"), "matches", true, true)
			}
			return nil, nil
		}),
		kw("Set Variable", "*values", "Returns the given values which can then be assigned to a variables.", func(r *Runner, a *Bound) (any, error) {
			switch len(a.VarArgs) {
			case 0:
				return "", nil
			case 1:
				return a.VarArgs[0], nil
			}
			return pyexpr.NewList(a.VarArgs...), nil
		}),
		lazy("Set Variable If", "Sets variable based on the given condition.", func(r *Runner, raw []string) (any, error) {
			items, err := r.variantItems(raw, 1, 1, "Set Variable If")
			if err != nil {
				return nil, err
			}
			return r.setVariableIf(items[0].value, items[1:])
		}),
		lazy("Set Test Variable", "Makes a variable available everywhere within the scope of the current test.", func(r *Runner, raw []string) (any, error) {
			return nil, r.setScopedVariable(raw, "Test")
		}),
		lazy("Set Task Variable", "Makes a variable available everywhere within the scope of the current task.", func(r *Runner, raw []string) (any, error) {
			return nil, r.setScopedVariable(raw, "Task")
		}),
		lazy("Set Suite Variable", "Makes a variable available everywhere within the scope of the current suite.", func(r *Runner, raw []string) (any, error) {
			return nil, r.setScopedVariable(raw, "Suite")
		}),
		lazy("Set Global Variable", "Makes a variable available globally in all tests and suites.", func(r *Runner, raw []string) (any, error) {
			return nil, r.setScopedVariable(raw, "Global")
		}),
		lazy("Set Local Variable", "Makes a variable available everywhere within the local scope.", func(r *Runner, raw []string) (any, error) {
			return nil, r.setScopedVariable(raw, "Local")
		}),
		lazy("Variable Should Exist", "Fails unless the given variable exists within the current scope.", func(r *Runner, raw []string) (any, error) {
			return nil, r.variableShouldExist(raw, false)
		}),
		lazy("Variable Should Not Exist", "Fails if the given variable exists within the current scope.", func(r *Runner, raw []string) (any, error) {
			return nil, r.variableShouldExist(raw, true)
		}),
		lazy("Get Variable Value", "Returns variable value or default if the variable does not exist.", func(r *Runner, raw []string) (any, error) {
			if len(raw) == 0 || len(raw) > 2 {
				return nil, failf("Keyword 'BuiltIn.Get Variable Value' expected 1 to 2 arguments, got %d.", len(raw))
			}
			name, ident, err := r.variableName(raw[0])
			if err != nil {
				return nil, err
			}
			if v, err := r.res.Resolve(variables.Match{Identifier: ident, Base: name}); err == nil {
				return v, nil
			}
			if len(raw) == 2 {
				return r.res.ReplaceScalar(raw[1])
			}
			return nil, nil
		}),
		kw("Get Variables", "no_decoration=False", "Returns a dictionary containing all variables in the current scope.", func(r *Runner, a *Bound) (any, error) {
			d := pyexpr.NewDict()
			seen := map[string]bool{}
			add := func(st *variables.Store) {
				names := st.Names()
				sort.Strings(names)
				for _, n := range names {
					key := normName(n)
					if seen[key] {
						continue
					}
					seen[key] = true
					v, _ := r.scopes.Get(n)
					if a.Bool("no_decoration") {
						d.Set(n, v)
					} else {
						d.Set("${"+n+"}", v)
					}
				}
			}
			add(r.scopes.Current())
			add(r.scopes.Suite())
			add(r.scopes.Global)
			return d, nil
		}),
		kw("Log Variables", "level=INFO", "Logs all variables in the current scope with given log level.", func(r *Runner, a *Bound) (any, error) {
			names := r.scopes.Global.Names()
			names = append(names, r.scopes.Suite().Names()...)
			names = append(names, r.scopes.Current().Names()...)
			sort.Strings(names)
			seen := map[string]bool{}
			for _, n := range names {
				if seen[normName(n)] {
					continue
				}
				seen[normName(n)] = true
				v, _ := r.scopes.Get(n)
				r.Log(a.Str("level"), fmt.Sprintf("${%s} = %s", n, pyexpr.Str(v)), false)
			}
			return nil, nil
		}),
		kw("Replace Variables", "text", "Replaces variables in the given text with their current values.", func(r *Runner, a *Bound) (any, error) {
			return r.res.ReplaceScalar(a.Str("text"))
		}),
		kw("Catenate", "*items", "Catenates the given items together and returns the resulted string.", func(r *Runner, a *Bound) (any, error) {
			items := a.VarArgs
			sep := " "
			if len(items) > 0 {
				if s, ok := items[0].(string); ok && strings.HasPrefix(s, "SEPARATOR=") {
					sep, items = s[10:], items[1:]
				}
			}
			parts := make([]string, len(items))
			for i, it := range items {
				parts[i] = pyexpr.Str(it)
			}
			res := strings.Join(parts, sep)
			r.Log("INFO", res, false)
			return res, nil
		}),
		kw("Create List", "*items", "Returns a list containing given items.", func(r *Runner, a *Bound) (any, error) {
			return pyexpr.NewList(append([]any{}, a.VarArgs...)...), nil
		}),
		// run_keyword_variant(resolve=0): items are resolved here so that
		// keys and values keep their types.
		lazy("Create Dictionary", "Creates and returns a dictionary based on the given items.", func(r *Runner, raw []string) (any, error) {
			split := len(raw)
			for i, it := range raw {
				if _, _, ok := splitFromEquals(it); ok || isDictVariable(it) {
					split = i
					break
				}
			}
			separate, err := r.res.ReplaceList(raw[:split])
			if err != nil {
				return nil, err
			}
			if len(separate)%2 != 0 {
				return nil, failf("Expected even number of keys and values, got %d.", len(separate))
			}
			d := pyexpr.NewDict()
			for i := 0; i < len(separate); i += 2 {
				d.Set(separate[i], separate[i+1])
			}
			combined, err := r.variableValue('&', raw[split:])
			if err != nil {
				return nil, err
			}
			cd := combined.(*pyexpr.Dict)
			for _, k := range cd.Keys() {
				v, _ := cd.Get(k)
				d.Set(k, v)
			}
			return pyexpr.ToDotDict(d), nil
		}),
		kw("Evaluate", "expression, modules=None, namespace=None", "Evaluates the given expression in Python and returns the result.", func(r *Runner, a *Bound) (any, error) {
			expr := a.Get("expression")
			src, isStr := expr.(string)
			if !isStr {
				return nil, failf("Evaluating expression %s failed: TypeError: Expression must be string, got %s.", pyexpr.Repr(expr), typeNameRF(expr))
			}
			names, err := r.evaluationNamespace(a.Get("namespace"))
			if err != nil {
				return nil, failf("Evaluating expression %s failed: %v", pyexpr.Repr(src), err)
			}
			if mods, ok := optString(a.Get("modules")); ok && mods != "" {
				imported, err := r.importModules(mods)
				if err != nil {
					return nil, failf("Evaluating expression %s failed: %v", pyexpr.Repr(src), err)
				}
				if names == nil {
					names = map[string]any{}
				}
				for k, v := range imported {
					names[k] = v
				}
			}
			return r.Evaluate(src, names)
		}),
		kw("Convert To Integer", "item, base=None", "Converts the given item to an integer number.", func(r *Runner, a *Bound) (any, error) {
			if err := optionalInts(a, "base"); err != nil {
				return nil, err
			}
			return ToInteger(a.Get("item"), a.Get("base"))
		}),
		kw("Convert To Number", "item, precision=None", "Converts the given item to a floating point number.", func(r *Runner, a *Bound) (any, error) {
			if err := optionalInts(a, "precision"); err != nil {
				return nil, err
			}
			return ToNumber(a.Get("item"), a.Get("precision"))
		}),
		kw("Convert To String", "item", "Converts the given item to a Unicode string.", func(r *Runner, a *Bound) (any, error) {
			return pyexpr.Str(a.Get("item")), nil
		}),
		kw("Convert To Boolean", "item", "Converts the given item to Boolean true or false.", func(r *Runner, a *Bound) (any, error) {
			return toBoolean(a.Get("item")), nil
		}),
		kw("Convert To Hex", "item, base=None, prefix=None, length=None, lowercase=False", "Converts the given item to a hexadecimal string.", func(r *Runner, a *Bound) (any, error) {
			if err := optionalInts(a, "base", "length"); err != nil {
				return nil, err
			}
			return convertBase(a, 16)
		}),
		kw("Convert To Octal", "item, base=None, prefix=None, length=None", "Converts the given item to an octal string.", func(r *Runner, a *Bound) (any, error) {
			if err := optionalInts(a, "base", "length"); err != nil {
				return nil, err
			}
			return convertBase(a, 8)
		}),
		kw("Convert To Binary", "item, base=None, prefix=None, length=None", "Converts the given item to a binary string.", func(r *Runner, a *Bound) (any, error) {
			if err := optionalInts(a, "base", "length"); err != nil {
				return nil, err
			}
			return convertBase(a, 2)
		}),
		kw("Convert To Bytes", "input, input_type=text", "Converts the given input to bytes according to the input_type.", func(r *Runner, a *Bound) (any, error) {
			inputType, err := convertTyped(a.Str("input_type"), "Literal['text', 'int', 'hex', 'bin']")
			if err != nil {
				return nil, failf("ValueError: Argument 'input_type' got value '%s' that cannot be converted to 'text', 'int', 'hex' or 'bin'.", a.Str("input_type"))
			}
			out, err := convertToBytes(a.Get("input"), inputType.(string))
			if err != nil {
				return nil, failf("Creating bytes failed: %s", errorText(err))
			}
			return out, nil
		}),
		kw("Get Time", "format=timestamp, time_=NOW", "Returns the given time in the requested format.", func(r *Runner, a *Bound) (any, error) {
			return getTime(a.Str("format"), a.Str("time_"))
		}),
		kw("Sleep", "time_, reason=None", "Pauses the test executed for the given time.", func(r *Runner, a *Bound) (any, error) {
			d, err := ParseTime(a.Str("time_"))
			if err != nil {
				return nil, failf("%v", err)
			}
			if d < 0 {
				d = 0
			}
			select {
			case <-time.After(d):
			case <-r.ctx.Done():
				return nil, r.checkTimeout()
			}
			r.Log("INFO", "Slept "+SecsToTimestr(d)+".", false)
			if reason, ok := optString(a.Get("reason")); ok {
				r.Log("INFO", reason, false)
			}
			return nil, nil
		}),
		kw("Set Tags", "*tags", "Adds given tags for the current test or all tests in a suite.", func(r *Runner, a *Bound) (any, error) {
			if r.test == nil {
				return nil, nil
			}
			for _, t := range a.VarArgs {
				r.test.Tags = AddTag(r.test.Tags, pyexpr.Str(t))
			}
			r.refreshTags()
			r.Log("INFO", "Set tag"+plural1(len(a.VarArgs))+" "+seq2str(a.VarArgs)+".", false)
			return nil, nil
		}),
		kw("Remove Tags", "*tags", "Removes given tags from the current test or all tests in a suite.", func(r *Runner, a *Bound) (any, error) {
			if r.test == nil {
				return nil, nil
			}
			var kept []string
			for _, t := range r.test.Tags {
				remove := false
				for _, p := range a.VarArgs {
					if globMatch(pyexpr.Str(p), t, true) {
						remove = true
					}
				}
				if !remove {
					kept = append(kept, t)
				}
			}
			r.test.Tags = kept
			r.refreshTags()
			r.Log("INFO", "Removed tag"+plural1(len(a.VarArgs))+" "+seq2str(a.VarArgs)+".", false)
			return nil, nil
		}),
		kw("Set Test Message", "message, append=False, separator=' '", "Sets message for the current test case.", func(r *Runner, a *Bound) (any, error) {
			if r.testMessage == nil || r.test == nil {
				return nil, failf("'Set Test Message' keyword cannot be used in suite setup or teardown.")
			}
			*r.testMessage = newText(*r.testMessage, a.Str("message"), a.Bool("append"), true, a.Str("separator"))
			if r.inTestTeardown {
				r.scopes.SetTest("TEST MESSAGE", *r.testMessage)
			}
			if rest, ok := strings.CutPrefix(*r.testMessage, "*HTML*"); ok {
				r.Log("INFO", "Set test message to:\n"+strings.TrimLeft(rest, " \t\n\r\v\f"), true)
			} else {
				r.Log("INFO", "Set test message to:\n"+*r.testMessage, false)
			}
			return nil, nil
		}),
		kw("Set Test Documentation", "doc, append=False, separator=' '", "Sets documentation for the current test case.", func(r *Runner, a *Bound) (any, error) {
			if r.test == nil {
				return nil, failf("'Set Test Documentation' keyword cannot be used in suite setup or teardown.")
			}
			doc := a.Str("doc")
			if a.Bool("append") && r.test.Doc != "" {
				doc = r.test.Doc + a.Str("separator") + doc
			}
			r.test.Doc = doc
			r.scopes.SetTest("TEST DOCUMENTATION", doc)
			return nil, nil
		}),
		kw("Set Suite Documentation", "doc, append=False, top=False, separator=' '", "Sets documentation for the current test suite.", func(r *Runner, a *Bound) (any, error) {
			s := r.suite
			if a.Bool("top") {
				for s.Parent != nil {
					s = s.Parent
				}
			}
			doc := a.Str("doc")
			if a.Bool("append") && s.Doc != "" {
				doc = s.Doc + a.Str("separator") + doc
			}
			s.Doc = doc
			r.scopes.SetSuite("SUITE DOCUMENTATION", doc)
			return nil, nil
		}),
		kw("Set Suite Metadata", "name, value, append=False, top=False, separator=' '", "Sets metadata for the current test suite.", func(r *Runner, a *Bound) (any, error) {
			s := r.suite
			if a.Bool("top") {
				for s.Parent != nil {
					s = s.Parent
				}
			}
			name, value := a.Str("name"), a.Str("value")
			s.Metadata = setMetadataItem(s.Metadata, name, value, a.Bool("append"), a.Str("separator"))
			md := metadataDict(s.Metadata)
			if a.Bool("top") {
				r.scopes.SetTopSuite("SUITE_METADATA", md)
			} else {
				r.scopes.SetSuite("SUITE_METADATA", md)
			}
			v, _ := md.Get(name)
			r.Log("INFO", fmt.Sprintf("Set suite metadata '%s' to value '%s'.", name, v), false)
			return nil, nil
		}),
		kw("Set Library Search Order", "*search_order", "Sets the resolution order to use when a name matches multiple keywords.", func(r *Runner, a *Bound) (any, error) {
			old := make([]any, len(r.ns.order))
			for i, s := range r.ns.order {
				old[i] = s
			}
			r.ns.order = nil
			for _, s := range a.VarArgs {
				r.ns.order = append(r.ns.order, pyexpr.Str(s))
			}
			return pyexpr.NewList(old...), nil
		}),
		kw("Keyword Should Exist", "name, msg=None", "Fails unless the given keyword exists in the current scope.", func(r *Runner, a *Bound) (any, error) {
			h, err := r.findKeyword(a.Str("name"))
			if err != nil {
				if m, ok := optString(a.Get("msg")); ok {
					return nil, &ExecError{Message: m}
				}
				return nil, err
			}
			if h == nil {
				if m, ok := optString(a.Get("msg")); ok {
					return nil, &ExecError{Message: m}
				}
				return nil, failf("No keyword with name '%s' found.", a.Str("name"))
			}
			if kwErr := h.keywordError(); kwErr != "" {
				if m, ok := optString(a.Get("msg")); ok {
					return nil, &ExecError{Message: m}
				}
				return nil, failf("%s", kwErr)
			}
			return nil, nil
		}),
		kw("Import Resource", "path", "Imports a resource file with the given path.", func(r *Runner, a *Bound) (any, error) {
			from := r.suiteModel.Source
			return nil, r.importOne(r.ns, &ResourceFile{Source: from}, Import{Kind: "Resource", Name: a.Str("path")}, true)
		}),
		importLibraryKeyword(),
		kw("Import Variables", "path, *args", "Imports a variable file with the given path and optional arguments.", func(r *Runner, a *Bound) (any, error) {
			return nil, r.importVariableFile(resolvePath(a.Str("path"), r.suiteModel.Source), a.Str("path"), a.VarArgs, true)
		}),
		kw("Regexp Escape", "*patterns", "Returns each argument string escaped for use as a regular expression.", func(r *Runner, a *Bound) (any, error) {
			out := make([]any, len(a.VarArgs))
			for i, p := range a.VarArgs {
				out[i] = pyRegexpEscape(pyexpr.Str(p))
			}
			if len(out) == 1 {
				return out[0], nil
			}
			return pyexpr.NewList(out...), nil
		}),
		kw("Call Method", "object, method_name, *args, **kwargs", "Calls the named method of the given object with the provided arguments.", func(r *Runner, a *Bound) (any, error) {
			m, err := pyexpr.GetAttr(a.Get("object"), a.Str("method_name"))
			if err != nil {
				return nil, failf("Object '%s' does not have method '%s'.", pyexpr.Str(a.Get("object")), a.Str("method_name"))
			}
			kwargs := map[string]any{}
			if a.KwArgs != nil {
				for _, k := range a.KwArgs.Keys() {
					v, _ := a.KwArgs.Get(k)
					kwargs[pyexpr.Str(k)] = v
				}
			}
			v, err := pyexpr.Call(m, a.VarArgs, kwargs)
			if err != nil {
				return nil, failf("Calling method '%s' failed: %v", a.Str("method_name"), err)
			}
			return v, nil
		}),
		lazy("Return From Keyword", "Returns from the enclosing user keyword.", func(r *Runner, raw []string) (any, error) {
			vals := make([]any, len(raw))
			for i, v := range raw {
				vals[i] = v
			}
			r.Log("INFO", "Returning from the enclosing user keyword.", false)
			return nil, &ExecError{Kind: KindReturn, Returns: vals, ResolveReturns: true}
		}),
		lazy("Return From Keyword If", "Returns from the enclosing user keyword if condition is true.", func(r *Runner, raw []string) (any, error) {
			if len(raw) < 1 {
				return nil, dataErrorf("Keyword 'BuiltIn.Return From Keyword If' expected at least 1 argument, got 0.")
			}
			cond, err := r.res.ReplaceScalar(raw[0])
			if err != nil {
				return nil, err
			}
			ok, err := r.isTrue(cond)
			if err != nil || !ok {
				return nil, err
			}
			vals := make([]any, len(raw)-1)
			for i, v := range raw[1:] {
				vals[i] = v
			}
			r.Log("INFO", "Returning from the enclosing user keyword.", false)
			return nil, &ExecError{Kind: KindReturn, Returns: vals, ResolveReturns: true}
		}),
		kw("Exit For Loop", "", "Stops executing the enclosing FOR loop.", func(r *Runner, a *Bound) (any, error) {
			return nil, r.loopControl("Exit For Loop", KindBreak)
		}),
		kw("Exit For Loop If", "condition", "Stops executing the enclosing FOR loop if the condition is true.", func(r *Runner, a *Bound) (any, error) {
			ok, err := r.isTrue(a.Get("condition"))
			if err != nil || !ok {
				return nil, err
			}
			return nil, r.loopControl("Exit For Loop", KindBreak)
		}),
		kw("Continue For Loop", "", "Skips the current FOR loop iteration and continues from the next.", func(r *Runner, a *Bound) (any, error) {
			return nil, r.loopControl("Continue For Loop", KindContinue)
		}),
		kw("Continue For Loop If", "condition", "Skips the current FOR loop iteration if the condition is true.", func(r *Runner, a *Bound) (any, error) {
			ok, err := r.isTrue(a.Get("condition"))
			if err != nil || !ok {
				return nil, err
			}
			return nil, r.loopControl("Continue For Loop", KindContinue)
		}),
		lazy("Run Keyword", "Executes the given keyword with the given arguments.", func(r *Runner, raw []string) (any, error) {
			items, err := r.variantItems(raw, 0, 1, "Run Keyword")
			if err != nil {
				return nil, err
			}
			return r.runKeyword(items[0], items[1:])
		}),
		lazy("Run Keywords", "Executes all the given keywords in a sequence.", func(r *Runner, raw []string) (any, error) {
			calls, err := r.splitRunKeywords(lazyItems(raw))
			if err != nil {
				return nil, err
			}
			return nil, r.runKeywords(calls)
		}),
		lazy("Run Keyword If", "Runs the given keyword with the given arguments, if condition is true.", func(r *Runner, raw []string) (any, error) {
			items, err := r.variantItems(raw, 1, 2, "Run Keyword If")
			if err != nil {
				return nil, err
			}
			return r.runKeywordIf(items)
		}),
		lazy("Run Keyword Unless", "*DEPRECATED since RF 5.0. Use native IF/ELSE or `Run Keyword If` instead.*\n\nRuns the given keyword with the given arguments if condition is false.", func(r *Runner, raw []string) (any, error) {
			items, err := r.variantItems(raw, 1, 2, "Run Keyword Unless")
			if err != nil {
				return nil, err
			}
			ok, err := r.isTrue(items[0].value)
			if err != nil || ok {
				return nil, err
			}
			return r.runKeyword(items[1], items[2:])
		}),
		lazy("Run Keyword And Ignore Error", "Runs the given keyword with the given arguments and ignores possible error.", func(r *Runner, raw []string) (any, error) {
			v, err := r.runNested(raw, 0)
			if err != nil {
				e := asExec(err)
				if !catchable(e) {
					return nil, e
				}
				return &pyexpr.List{Items: []any{"FAIL", e.Message}, Tuple: true}, nil
			}
			return &pyexpr.List{Items: []any{"PASS", v}, Tuple: true}, nil
		}),
		lazy("Run Keyword And Warn On Failure", "Runs the specified keyword logs a warning if the keyword fails.", func(r *Runner, raw []string) (any, error) {
			v, err := r.runNested(raw, 0)
			if err != nil {
				e := asExec(err)
				if !catchable(e) {
					return nil, e
				}
				r.Log("WARN", "Executing keyword '"+raw[0]+"' failed:\n"+e.Message, false)
				return &pyexpr.List{Items: []any{"FAIL", e.Message}, Tuple: true}, nil
			}
			return &pyexpr.List{Items: []any{"PASS", v}, Tuple: true}, nil
		}),
		lazy("Run Keyword And Return Status", "Runs the given keyword with given arguments and returns the status as a Boolean value.", func(r *Runner, raw []string) (any, error) {
			_, err := r.runNested(raw, 0)
			if err != nil {
				e := asExec(err)
				if !catchable(e) {
					return nil, e
				}
				return false, nil
			}
			return true, nil
		}),
		lazy("Run Keyword And Continue On Failure", "Runs the keyword and continues execution even if a failure occurs.", func(r *Runner, raw []string) (any, error) {
			v, err := r.runNested(raw, 0)
			if err != nil {
				e := asExec(err)
				if e.Kind == KindFail && !e.Exit {
					e.Continuable = true
				}
				return nil, e
			}
			return v, nil
		}),
		lazy("Run Keyword And Expect Error", "Runs the keyword and checks that the expected error occurred.", func(r *Runner, raw []string) (any, error) {
			vals, _, err := r.resolveFirst(raw, 1)
			if err != nil {
				return nil, err
			}
			if len(vals) == 0 {
				return nil, failf("Keyword 'BuiltIn.Run Keyword And Expect Error' expected at least 2 arguments, got 0.")
			}
			expected := pyexpr.Str(vals[0])
			_, kerr := r.runNested(raw, 1)
			if kerr == nil {
				return nil, failf("Expected error '%s' did not occur.", expected)
			}
			e := asExec(kerr)
			if !catchable(e) {
				return nil, e
			}
			if !r.expectError(expected, e.Message) {
				return nil, failf("Expected error '%s' but got '%s'.", expected, e.Message)
			}
			return e.Message, nil
		}),
		lazy("Run Keyword And Return", "Runs the specified keyword and returns from the enclosing user keyword.", func(r *Runner, raw []string) (any, error) {
			v, err := r.runNested(raw, 0)
			if err != nil {
				return nil, err
			}
			return nil, &ExecError{Kind: KindReturn, Returns: []any{v}}
		}),
		lazy("Run Keyword And Return If", "Runs the specified keyword and returns from the enclosing user keyword.", func(r *Runner, raw []string) (any, error) {
			if len(raw) < 2 {
				return nil, failf("Keyword 'BuiltIn.Run Keyword And Return If' expected at least 2 arguments, got %d.", len(raw))
			}
			cond, err := r.res.ReplaceScalar(raw[0])
			if err != nil {
				return nil, err
			}
			ok, err := r.isTrue(cond)
			if err != nil || !ok {
				return nil, err
			}
			v, err := r.runNested(raw, 1)
			if err != nil {
				return nil, err
			}
			return nil, &ExecError{Kind: KindReturn, Returns: []any{v}}
		}),
		lazy("Repeat Keyword", "Executes the specified keyword multiple times.", func(r *Runner, raw []string) (any, error) {
			return nil, r.repeatKeyword(raw)
		}),
		lazy("Wait Until Keyword Succeeds", "Runs the specified keyword and retries if it fails.", func(r *Runner, raw []string) (any, error) {
			return r.waitUntilSucceeds(raw)
		}),
		lazy("Run Keyword If Test Failed", "Runs the given keyword with the given arguments, if the test failed.", func(r *Runner, raw []string) (any, error) {
			return r.runIfTestStatus(raw, FAIL, "Run Keyword If Test Failed")
		}),
		lazy("Run Keyword If Test Passed", "Runs the given keyword with the given arguments, if the test passed.", func(r *Runner, raw []string) (any, error) {
			return r.runIfTestStatus(raw, PASS, "Run Keyword If Test Passed")
		}),
		lazy("Run Keyword If Timeout Occurred", "Runs the given keyword if either a test or a keyword timeout has occurred.", func(r *Runner, raw []string) (any, error) {
			if r.test == nil || r.teardown == 0 {
				return nil, failf("Keyword 'Run Keyword If Timeout Occurred' can only be used in test teardown.")
			}
			if msg, ok := r.scopes.Get("TEST MESSAGE"); ok && strings.Contains(pyexpr.Str(msg), "timeout") && strings.Contains(pyexpr.Str(msg), "exceeded") {
				return r.runNested(raw, 0)
			}
			return nil, nil
		}),
		lazy("Run Keyword If All Tests Passed", "Runs the given keyword with the given arguments, if all tests passed.", func(r *Runner, raw []string) (any, error) {
			if r.test != nil {
				return nil, failf("Keyword 'Run Keyword If All Tests Passed' can only be used in suite teardown.")
			}
			if r.suite.Stats().Fail == 0 {
				return r.runNested(raw, 0)
			}
			return nil, nil
		}),
		lazy("Run Keyword If Any Tests Failed", "Runs the given keyword with the given arguments, if one or more tests failed.", func(r *Runner, raw []string) (any, error) {
			if r.test != nil {
				return nil, failf("Keyword 'Run Keyword If Any Tests Failed' can only be used in suite teardown.")
			}
			if r.suite.Stats().Fail > 0 {
				return r.runNested(raw, 0)
			}
			return nil, nil
		}),
		kw("Get Library Instance", "name=None, all=False", "Returns the currently active instance of the specified library.", func(r *Runner, a *Bound) (any, error) {
			if a.Bool("all") {
				d := pyexpr.NewDict()
				for _, lib := range r.ns.libraries {
					v, err := r.libraryInstance(lib)
					if err != nil {
						return nil, err
					}
					d.Set(lib.Name, v)
				}
				return d, nil
			}
			lib, err := r.ns.libraryByName(a.Get("name"))
			if err != nil {
				return nil, err
			}
			return r.libraryInstance(lib)
		}),
		kw("Reload Library", "name_or_instance", "Rechecks what keywords the specified library provides.", func(r *Runner, a *Bound) (any, error) {
			return nil, nil
		}),
	}
	return NewLibrary("BuiltIn", true, k)
}

func strCmp(name, delim string, negate bool, f func(string, string) bool) *LibKeyword {
	return kw(name, "str1, str2, msg=None, values=True, ignore_case=False, strip_spaces=False, collapse_spaces=False", "", func(r *Runner, a *Bound) (any, error) {
		ic, strip, coll := a.Bool("ignore_case"), stripArg(a, "strip_spaces"), a.Bool("collapse_spaces")
		v1, v2 := a.Get("str1"), a.Get("str2")
		v2, err := ensureBytes(v1, v2)
		if err != nil {
			return nil, err
		}
		if normalizerActive(ic, strip, coll) {
			v1, v2 = normalizeValue(v1, ic, strip, coll), normalizeValue(v2, ic, strip, coll)
		}
		b1, isBytes1 := v1.([]byte)
		b2, isBytes2 := v2.([]byte)
		var ok bool
		switch {
		case isBytes1 && isBytes2:
			ok = f(string(b1), string(b2))
		case isBytes1 || isBytes2:
			return nil, failf("TypeError: a bytes-like object is required, not 'str'")
		default:
			ok = f(pyexpr.Str(v1), pyexpr.Str(v2))
		}
		if ok != negate {
			return nil, nil
		}
		return nil, getMsg(v1, v2, a.Get("msg"), a.Get("values"), delim, true, true)
	})
}

func countOf(container, item any) (int64, error) {
	switch c := container.(type) {
	case string:
		s, ok := item.(string)
		if !ok {
			s = pyexpr.Str(item)
		}
		if s == "" {
			return int64(len([]rune(c)) + 1), nil
		}
		return int64(strings.Count(c, s)), nil
	case *pyexpr.List:
		n := int64(0)
		for _, it := range c.Items {
			if pyexpr.Equal(it, item) {
				n++
			}
		}
		return n, nil
	case *pyexpr.Dict:
		if _, ok := c.Get(item); ok {
			return 1, nil
		}
		return 0, nil
	case []byte:
		switch n := item.(type) {
		case []byte:
			if len(n) == 0 {
				return int64(len(c) + 1), nil
			}
			return int64(bytes.Count(c, n)), nil
		case int64:
			return int64(bytes.Count(c, []byte{byte(n)})), nil
		}
		return 0, failf("TypeError: argument should be integer or bytes-like object, not '%s'", pyexpr.TypeName(item))
	}
	return 0, failf("Converting '%s' to list failed: TypeError: '%s' object is not iterable", pyexpr.Str(container), pyexpr.TypeName(container))
}

func compileFlags(pattern string, flags any) (*regexp.Regexp, error) {
	f := int64(0)
	if s, ok := optString(flags); ok {
		for _, part := range strings.Split(s, "|") {
			switch strings.ToUpper(strings.TrimSpace(strings.TrimPrefix(strings.TrimSpace(part), "re."))) {
			case "IGNORECASE", "I":
				f |= 2
			case "MULTILINE", "M":
				f |= 8
			case "DOTALL", "S":
				f |= 16
			}
		}
	}
	re, err := pyexpr.CompileRegexp(pattern, f)
	if err != nil {
		return nil, failf("Invalid regular expression '%s': %v", pattern, err)
	}
	return re, nil
}

func pyRegexpEscape(s string) string {
	var b strings.Builder
	for _, r := range s {
		if r < 128 && !(r >= 'a' && r <= 'z' || r >= 'A' && r <= 'Z' || r >= '0' && r <= '9' || r == '_') {
			b.WriteByte('\\')
		}
		b.WriteRune(r)
	}
	return b.String()
}

func convertBase(a *Bound, base int) (any, error) {
	n, err := ToInteger(a.Get("item"), a.Get("base"))
	if err != nil {
		return nil, err
	}
	neg := n < 0
	if neg {
		n = -n
	}
	s := strings.ToUpper(strconv.FormatInt(n, base))
	if a.Bool("lowercase") {
		s = strings.ToLower(s)
	}
	if l, ok := optString(a.Get("length")); ok {
		ln, err := strconv.Atoi(l)
		if err == nil && len(s) < ln {
			s = strings.Repeat("0", ln-len(s)) + s
		}
	}
	if p, ok := optString(a.Get("prefix")); ok {
		s = p + s
	}
	if neg {
		s = "-" + s
	}
	return s, nil
}

// typeConvertCompare is BuiltIn._type_convert used by Should Be Equal.
func typeConvertCompare(first, second any, typ, types string, hasType, hasTypes bool) (any, any, error) {
	if hasType && hasTypes {
		return nil, nil, failf("TypeError: Cannot use both 'type' and 'types' arguments.")
	}
	spec := typ
	if hasTypes {
		spec = types
	} else if strings.EqualFold(typ, "AUTO") {
		spec = autoTypeName(first)
	}
	info, err := ParseType(spec)
	if err != nil {
		return nil, nil, err
	}
	if err := info.validateVarType(); err != nil {
		return nil, nil, failf("TypeError: %s", err.Error())
	}
	firstName, secondName := "first", "second"
	if hasTypes {
		if first, err = convertNamed(info, first, &firstName, "Argument"); err != nil {
			return nil, nil, err
		}
	} else if !info.noConversionNeeded(first) {
		return nil, nil, failf("ValueError: Argument 'first' got value %s that does not match type %s.", pyexpr.Repr(first), pyexpr.Repr(typ))
	}
	if second, err = convertNamed(info, second, &secondName, "Argument"); err != nil {
		return nil, nil, err
	}
	return first, second, nil
}

// autoTypeName maps a value to the type used by type=AUTO.
func autoTypeName(v any) string {
	switch pyexpr.TypeName(v) {
	case "NoneType":
		return "None"
	case "builtin_function_or_method":
		return "Any"
	}
	return pyexpr.TypeName(v)
}

func getTime(format, when string) (any, error) {
	t := time.Now()
	w := strings.ToUpper(strings.ReplaceAll(when, " ", ""))
	switch {
	case w == "" || w == "NOW":
	case strings.HasPrefix(w, "NOW+") || strings.HasPrefix(w, "NOW-"):
		d, err := ParseTime(when[strings.IndexAny(when, "+-")+1:])
		if err != nil {
			return nil, err
		}
		if w[3] == '-' {
			d = -d
		}
		t = t.Add(d)
	case w == "UTC":
		t = t.UTC()
	default:
		if n, err := strconv.ParseFloat(when, 64); err == nil {
			t = time.Unix(0, int64(n*1e9))
		} else if pt, err := time.ParseInLocation("2006-01-02 15:04:05", when, time.Local); err == nil {
			t = pt
		} else {
			return nil, failf("Invalid time format '%s'.", when)
		}
	}
	f := strings.ToLower(format)
	if strings.Contains(f, "epoch") {
		return t.Unix(), nil
	}
	parts := map[string]string{
		"year": t.Format("2006"), "month": t.Format("01"), "day": t.Format("02"),
		"hour": t.Format("15"), "min": t.Format("04"), "sec": t.Format("05"),
	}
	var out []any
	for _, key := range []string{"year", "month", "day", "hour", "min", "sec"} {
		if strings.Contains(f, key) {
			out = append(out, parts[key])
		}
	}
	if len(out) == 0 {
		return t.Format("2006-01-02 15:04:05"), nil
	}
	if len(out) == 1 {
		return out[0], nil
	}
	return pyexpr.NewList(out...), nil
}

func (r *Runner) isTrue(v any) (bool, error) {
	if s, ok := v.(string); ok {
		val, err := r.Evaluate(s, nil)
		if err != nil {
			return false, err
		}
		return pyexpr.Truthy(val), nil
	}
	return pyexpr.Truthy(v), nil
}

func (r *Runner) refreshTags() {
	tags := make([]any, len(r.test.Tags))
	for i, t := range r.test.Tags {
		tags[i] = t
	}
	r.scopes.SetTest("TEST TAGS", pyexpr.NewList(tags...))
}

// loopControl implements Exit/Continue For Loop: they are allowed only when
// the closest enclosing step that is not a BuiltIn keyword is a loop
// iteration (ExecutionContext.allow_loop_control).
func (r *Runner) loopControl(name string, kind int) error {
	for i := len(r.stack) - 1; i >= 0; i-- {
		res := r.stack[i]
		if res.Type == "ITERATION" {
			return &ExecError{Kind: kind}
		}
		if res.Type == "KEYWORD" && res.Owner != "BuiltIn" {
			break
		}
	}
	return failf("'%s' can only be used inside a loop.", name)
}

// alterTags is BuiltIn._set_and_remove_tags: "-pattern" tags are removed
// first, then the others are added.
func (r *Runner) alterTags(tags []any) {
	if r.test == nil || len(tags) == 0 {
		return
	}
	for _, t := range tags {
		s := pyexpr.Str(t)
		if !strings.HasPrefix(s, "-") {
			continue
		}
		var kept []string
		for _, x := range r.test.Tags {
			if !MatchTagPattern(s[1:], []string{x}) {
				kept = append(kept, x)
			}
		}
		r.test.Tags = kept
	}
	for _, t := range tags {
		if s := pyexpr.Str(t); !strings.HasPrefix(s, "-") {
			r.test.Tags = AddTag(r.test.Tags, s)
		}
	}
	r.refreshTags()
}

func (r *Runner) runIfTestStatus(raw []string, status, name string) (any, error) {
	if r.test == nil || r.teardown == 0 {
		return nil, failf("Keyword '%s' can only be used in test teardown.", name)
	}
	st, _ := r.scopes.Get("TEST STATUS")
	if pyexpr.Str(st) == status {
		return r.runNested(raw, 0)
	}
	return nil, nil
}

func (r *Runner) waitUntilSucceeds(raw []string) (any, error) {
	vals, rest, err := r.resolveFirst(raw, 2)
	if err != nil {
		return nil, err
	}
	if len(vals) < 2 || len(rest) == 0 {
		return nil, failf("Keyword 'BuiltIn.Wait Until Keyword Succeeds' expected at least 3 arguments, got %d.", len(raw))
	}
	retry, interval := vals[0], vals[1]
	count := int64(-1)
	var maxtime time.Time
	var message string
	if n, err := repeatCount(retry, true); err == nil {
		count = n
		if count <= 0 {
			return nil, failf("ValueError: Retry count %d is not positive.", count)
		}
		message = fmt.Sprintf("%d time%s", count, plural1(int(count)))
	} else {
		timeout, err := timeValue(retry)
		if err != nil {
			return nil, failf("ValueError: Invalid retry value '%s'.", pyexpr.Str(retry))
		}
		maxtime = time.Now().Add(timeout)
		message = "for " + SecsToTimestr(timeout)
	}
	strict := false
	if s, ok := interval.(string); ok && strings.HasPrefix(normName(s), "strict:") {
		interval = strings.TrimSpace(strings.SplitN(s, ":", 2)[1])
		strict = true
	}
	retryInterval, err := timeValue(interval)
	if err != nil {
		return nil, failf("ValueError: Invalid time string '%s'.", pyexpr.Str(interval))
	}
	name := rest[0]
	nameValue := name.value
	if name.lazy && variables.IsVariable(name.raw) && strings.HasPrefix(name.raw, "$") {
		if v, err := r.res.ReplaceScalar(name.raw); err == nil {
			nameValue = v
		} else {
			nameValue = name.raw
		}
	} else if name.lazy {
		nameValue = name.raw
	}
	if _, ok := nameValue.(string); !ok {
		return nil, failf("Keyword name must be a string.")
	}
	for {
		start := time.Now()
		v, err := r.RunKeywordItems(itemName(name, r), rest[1:])
		if err == nil {
			return v, nil
		}
		e := asExec(err)
		if !catchable(e) || e.Kind == KindTimeout {
			return nil, e
		}
		count--
		if (!maxtime.IsZero() && time.Now().After(maxtime)) || count == 0 {
			return nil, failf("Keyword '%s' failed after retrying %s. The last error was: %s", itemName(name, r), message, e.Message)
		}
		sleep := retryInterval
		if strict {
			elapsed := time.Since(start)
			sleep = retryInterval - elapsed
			if sleep < 0 {
				r.Log("WARN", fmt.Sprintf("Keyword execution time %s is longer than retry interval %s.", SecsToTimestr(elapsed), SecsToTimestr(retryInterval)), false)
			}
		}
		if sleep > 0 {
			select {
			case <-time.After(sleep):
			case <-r.ctx.Done():
				return nil, r.checkTimeout()
			}
		}
	}
}

// repeatKeyword ports BuiltIn.repeat_keyword.
func (r *Runner) repeatKeyword(raw []string) error {
	items, err := r.variantItems(raw, 1, 2, "Repeat Keyword")
	if err != nil {
		return err
	}
	repeat, name, args := items[0].value, items[1], items[2:]
	call := []argItem{name}
	call = append(call, args...)
	count, countErr := repeatCount(repeat, false)
	if countErr == nil {
		if count <= 0 {
			r.Log("INFO", fmt.Sprintf("Keyword '%s' repeated zero times.", itemText(name)), false)
		}
		done := int64(0)
		return r.runRepeated(func() string {
			done++
			return fmt.Sprintf("Repeating keyword, round %d/%d.", done, count)
		}, func() ([]argItem, bool) { return call, done < count })
	}
	timeout, ok := repeatTimeout(repeat)
	if !ok {
		return countErr
	}
	if timeout <= 0 {
		r.Log("INFO", fmt.Sprintf("Keyword '%s' repeated zero times.", itemText(name)), false)
	}
	end := time.Now().Add(timeout)
	round := 0
	return r.runRepeated(func() string {
		round++
		return fmt.Sprintf("Repeating keyword, round %d, %s remaining.", round, compactTimestr(time.Until(end)))
	}, func() ([]argItem, bool) { return call, time.Now().Before(end) })
}

// runRepeated is BuiltIn._run_keywords over repeated calls: continuable
// failures are collected and execution stops at other failures.
func (r *Runner) runRepeated(message func() string, next func() ([]argItem, bool)) error {
	var errs []*ExecError
	for {
		call, ok := next()
		if !ok {
			break
		}
		r.Log("INFO", message(), false)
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

// repeatTimeout is BuiltIn._get_repeat_timeout: plain numbers are not
// accepted as timeouts.
func repeatTimeout(v any) (time.Duration, bool) {
	s := pyexpr.Str(v)
	if _, err := strconv.ParseFloat(strings.TrimSpace(s), 64); err == nil {
		return 0, false
	}
	switch v.(type) {
	case int64, float64:
		return 0, false
	}
	d, err := ParseTime(s)
	if err != nil {
		return 0, false
	}
	return d, true
}

func itemText(it argItem) string {
	if it.lazy {
		return it.raw
	}
	return pyexpr.Str(it.value)
}

// repeatCount ports BuiltIn._get_repeat_count.
func repeatCount(times any, requirePostfix bool) (int64, error) {
	t := normName(pyexpr.Str(times))
	switch {
	case strings.HasSuffix(t, "times"):
		t = t[:len(t)-5]
	case strings.HasSuffix(t, "x"):
		t = t[:len(t)-1]
	case requirePostfix:
		return 0, failf("no postfix")
	}
	return ToInteger(t, nil)
}

// timeValue is timestr_to_secs for strings and numbers.
func timeValue(v any) (time.Duration, error) {
	switch x := v.(type) {
	case int64:
		return time.Duration(x) * time.Second, nil
	case float64:
		return time.Duration(x * float64(time.Second)), nil
	case bool:
		return 0, failf("Invalid time string '%s'.", pyexpr.Str(v))
	}
	return ParseTime(pyexpr.Str(v))
}

func itemName(it argItem, r *Runner) string {
	if it.lazy {
		if s, err := r.res.ReplaceString(it.raw); err == nil {
			return s
		}
		return it.raw
	}
	return pyexpr.Str(it.value)
}

func (r *Runner) console(text string, noNewline bool) {
	w := r.opts.Console
	if w == nil {
		w = os.Stdout
	}
	if noNewline {
		fmt.Fprint(w, text)
		return
	}
	fmt.Fprintln(w, text)
}

func levelName(n int) string {
	for name, v := range levels {
		if v == n {
			return name
		}
	}
	return "INFO"
}

func (r *Runner) setTestMetadata(a *Bound) error {
	if r.test == nil {
		return failf("'Set Test Metadata' keyword cannot be used in suite setup or teardown.")
	}
	name, value := a.Str("name"), a.Str("value")
	r.test.Metadata = setMetadataItem(r.test.Metadata, name, value, a.Bool("append"), a.Str("separator"))
	md := metadataDict(r.test.Metadata)
	r.scopes.SetTest("TEST_METADATA", md)
	v, _ := md.Get(name)
	r.Log("INFO", fmt.Sprintf("Set test metadata '%s' to value '%s'.", name, v), false)
	return nil
}

// setMetadataItem sets metadata[name] = _get_new_text(original, value, ...)
// using NormalizedDict semantics (the first spelling of a name is kept).
func setMetadataItem(md [][2]string, name, value string, appendText bool, sep string) [][2]string {
	for i, m := range md {
		if normName(m[0]) == normName(name) {
			md[i][1] = newText(m[1], value, appendText, false, sep)
			return md
		}
	}
	return append(md, [2]string{name, value})
}

// convertToBytes ports BuiltIn.convert_to_bytes.
func convertToBytes(input any, inputType string) ([]byte, error) {
	test := func(n int64, original any, kind string) (byte, error) {
		if n < 0 || n > 255 {
			return 0, failf("%s '%s' cannot be represented as a byte.", kind, pyexpr.Str(original))
		}
		return byte(n), nil
	}
	var out []byte
	switch strings.ToLower(inputType) {
	case "text":
		switch x := input.(type) {
		case []byte:
			return append([]byte{}, x...), nil
		case string:
			for _, c := range x {
				b, err := test(int64(c), string(c), "Character")
				if err != nil {
					return nil, err
				}
				out = append(out, b)
			}
		default:
			items, err := listLike(input)
			if err != nil {
				return nil, failf("'%s' object is not iterable", pyexpr.TypeName(input))
			}
			for _, it := range items {
				n, ok := it.(int64)
				if !ok {
					str := []rune(pyexpr.Str(it))
					if len(str) != 1 {
						return nil, failf("ord() expected a character, but string of length %d found", len(str))
					}
					n = int64(str[0])
				}
				b, err := test(n, it, "Character")
				if err != nil {
					return nil, err
				}
				out = append(out, b)
			}
		}
	case "int":
		var items []any
		switch x := input.(type) {
		case string:
			for _, f := range strings.Fields(x) {
				items = append(items, f)
			}
		case int64:
			items = []any{x}
		default:
			l, err := listLike(input)
			if err != nil {
				return nil, err
			}
			items = l
		}
		for _, it := range items {
			n, err := ToInteger(it, nil)
			if err != nil {
				return nil, err
			}
			b, err := test(n, it, "Integer")
			if err != nil {
				return nil, err
			}
			out = append(out, b)
		}
	case "hex", "bin":
		length, base, kind := 2, int64(16), "Hex value"
		if strings.ToLower(inputType) == "bin" {
			length, base, kind = 8, 2, "Binary value"
		}
		var tokens []any
		if str, ok := input.(string); ok {
			str = strings.Join(strings.Fields(str), "")
			if len(str)%length != 0 {
				return nil, failf("Expected input to be multiple of %d.", length)
			}
			for i := 0; i < len(str); i += length {
				tokens = append(tokens, str[i:i+length])
			}
		} else {
			l, err := listLike(input)
			if err != nil {
				return nil, err
			}
			tokens = l
		}
		for _, t := range tokens {
			n, err := ToInteger(t, base)
			if err != nil {
				return nil, err
			}
			b, err := test(n, t, kind)
			if err != nil {
				return nil, err
			}
			out = append(out, b)
		}
	default:
		return nil, failf("Invalid input type '%s'.", inputType)
	}
	if out == nil {
		out = []byte{}
	}
	return out, nil
}

// optionalInts converts arguments typed "int | None" in Robot Framework:
// None, "" and "NONE" become None, other values must be integers.
func optionalInts(a *Bound, names ...string) error {
	for _, n := range names {
		v, ok := a.Values[n]
		if !ok || v == nil {
			continue
		}
		if str, isStr := v.(string); isStr {
			if strings.TrimSpace(str) == "" || strings.EqualFold(str, "NONE") {
				a.Values[n] = nil
				continue
			}
		}
		i, err := convertTyped(v, "int")
		if err != nil {
			return failf("ValueError: Argument '%s' got value '%s' that cannot be converted to integer or None.", n, pyexpr.Str(v))
		}
		a.Values[n] = i
	}
	return nil
}

// typeSpecArg accepts a type given as a string or as a type object.
func typeSpecArg(v any) (string, bool) {
	if t, ok := v.(*pyexpr.Type); ok {
		if t.Name == "NoneType" {
			return "None", true
		}
		return t.Name, true
	}
	return optString(v)
}
