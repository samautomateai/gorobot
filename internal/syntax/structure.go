package syntax

import (
	"fmt"
	"regexp"
	"strings"
)

// BuildTreeLenient builds control structures the way Robot Framework's lexer,
// block parser and model validation do: structural problems never abort
// parsing. Instead they are attached to the affected node as Errors, using
// Robot Framework's messages, and execution fails when that node is reached.
//
// Control words that are not valid in their context (for example END with no
// open block, or EXCEPT directly inside IF) become error statements. Blocks
// collect errors in the order Robot Framework reports them: header, block
// validation (empty body, structure, missing END), later branches, END.
func BuildTreeLenient(instructions []Instruction, inKeyword bool) []Node {
	b := &treeBuilder{inKeyword: inKeyword}
	var roots []*bnode
	for _, in := range instructions {
		b.add(&roots, in)
	}
	out := make([]Node, 0, len(roots))
	for _, n := range roots {
		out = append(out, n.toNode(b))
	}
	return out
}

type bnode struct {
	in       Instruction
	block    bool
	body     []*bnode
	branches []*bnode // IF and TRY branches after the first
	hasEnd   bool
	end      Instruction
	errors   []string // statement-level errors
}

type tframe struct {
	root *bnode
	cur  *bnode // the root or the current branch
}

type treeBuilder struct {
	inKeyword bool
	stack     []tframe
}

func (b *treeBuilder) body(roots *[]*bnode) *[]*bnode {
	if len(b.stack) == 0 {
		return roots
	}
	return &b.stack[len(b.stack)-1].cur.body
}

func (b *treeBuilder) add(roots *[]*bnode, in Instruction) {
	body := b.body(roots)
	if in.Kind != "control" {
		*body = append(*body, &bnode{in: in})
		return
	}
	var top *tframe
	if len(b.stack) > 0 {
		top = &b.stack[len(b.stack)-1]
	}
	notAllowed := func() {
		*body = append(*body, &bnode{in: in, errors: []string{in.Name + " is not allowed in this context."}})
	}
	switch in.Name {
	case "IF", "FOR", "WHILE", "TRY", "GROUP":
		if in.Name == "IF" && (len(in.Arguments) > 1 || len(in.Assignments) > 0) {
			*body = append(*body, &bnode{in: in})
			return
		}
		n := &bnode{in: in, block: true}
		*body = append(*body, n)
		b.stack = append(b.stack, tframe{root: n, cur: n})
	case "ELSE IF", "ELSE", "EXCEPT", "FINALLY":
		valid := false
		if top != nil {
			switch top.root.in.Name {
			case "IF":
				valid = in.Name == "ELSE IF" || in.Name == "ELSE"
			case "TRY":
				valid = in.Name == "EXCEPT" || in.Name == "FINALLY" || in.Name == "ELSE"
			}
		}
		if !valid {
			notAllowed()
			return
		}
		br := &bnode{in: in}
		top.root.branches = append(top.root.branches, br)
		top.cur = br
	case "END":
		if top == nil {
			notAllowed()
			return
		}
		top.root.hasEnd, top.root.end = true, in
		b.stack = b.stack[:len(b.stack)-1]
	case "BREAK", "CONTINUE":
		if top == nil {
			notAllowed()
			return
		}
		var errs []string
		if len(in.Arguments) > 0 {
			errs = append(errs, fmt.Sprintf("%s does not accept arguments, got %s.", in.Name, seq2str(in.Arguments)))
		}
		if !b.inLoop() {
			errs = append(errs, in.Name+" can only be used inside a loop.")
		}
		if top.inFinally() {
			errs = append(errs, in.Name+" cannot be used in FINALLY branch.")
		}
		*body = append(*body, &bnode{in: in, errors: errs})
	case "RETURN":
		if top == nil {
			if !b.inKeyword {
				notAllowed()
				return
			}
			*body = append(*body, &bnode{in: in})
			return
		}
		var errs []string
		if !b.inKeyword {
			errs = append(errs, "RETURN can only be used inside a user keyword.")
		}
		if top.inFinally() {
			errs = append(errs, "RETURN cannot be used in FINALLY branch.")
		}
		*body = append(*body, &bnode{in: in, errors: errs})
	default:
		*body = append(*body, &bnode{in: in})
	}
}

func (b *treeBuilder) inLoop() bool {
	for _, f := range b.stack {
		if f.root.in.Name == "FOR" || f.root.in.Name == "WHILE" {
			return true
		}
	}
	return false
}

func (f *tframe) inFinally() bool {
	return f.root.in.Name == "TRY" && f.cur.in.Name == "FINALLY"
}

// bodyIsEmpty mirrors Block._body_is_empty: settings do not count.
func bodyIsEmpty(body []*bnode) bool {
	for _, n := range body {
		if n.in.Kind != "setting" || n.in.Name == "[Return]" {
			return false
		}
	}
	return true
}

func (n *bnode) toNode(b *treeBuilder) Node {
	_ = b
	out := Node{Instruction: n.in, Errors: n.errors}
	if !n.block {
		return out
	}
	for _, c := range n.body {
		out.Body = append(out.Body, c.toNode(b))
	}
	for _, br := range n.branches {
		bn := Node{Instruction: br.in}
		for _, c := range br.body {
			bn.Body = append(bn.Body, c.toNode(b))
		}
		out.Branches = append(out.Branches, bn)
	}
	if n.hasEnd {
		out.EndLine = n.end.Line
	}
	out.Errors = n.blockErrors()
	return out
}

func (n *bnode) blockErrors() []string {
	var errs []string
	name := n.in.Name
	args := n.in.Arguments
	endErrors := func() []string {
		if n.hasEnd && len(n.end.Arguments) > 0 {
			return []string{fmt.Sprintf("END does not accept arguments, got %s.", seq2str(n.end.Arguments))}
		}
		return nil
	}
	switch name {
	case "IF":
		errs = append(errs, conditionErrors("IF", args)...)
		if bodyIsEmpty(n.body) {
			errs = append(errs, "IF branch cannot be empty.")
		}
		elseSeen := false
		for _, br := range n.branches {
			if elseSeen {
				msg := "ELSE IF not allowed after ELSE."
				if br.in.Name == "ELSE" {
					msg = "Only one ELSE allowed."
				}
				if !containsString(errs, msg) {
					errs = append(errs, msg)
				}
			}
			elseSeen = elseSeen || br.in.Name == "ELSE"
		}
		if !n.hasEnd {
			errs = append(errs, "IF must have closing END.")
		}
		for _, br := range n.branches {
			if br.in.Name == "ELSE IF" {
				errs = append(errs, conditionErrors("ELSE IF", br.in.Arguments)...)
			} else if len(br.in.Arguments) > 0 {
				errs = append(errs, fmt.Sprintf("ELSE does not accept arguments, got %s.", seq2str(br.in.Arguments)))
			}
			if bodyIsEmpty(br.body) {
				errs = append(errs, br.in.Name+" branch cannot be empty.")
			}
		}
	case "FOR":
		errs = append(errs, forHeaderErrors(args)...)
		if bodyIsEmpty(n.body) {
			errs = append(errs, "FOR loop cannot be empty.")
		}
		if !n.hasEnd {
			errs = append(errs, "FOR loop must have closing END.")
		}
	case "WHILE":
		errs = append(errs, whileHeaderErrors(args)...)
		if bodyIsEmpty(n.body) {
			errs = append(errs, "WHILE loop cannot be empty.")
		}
		if !n.hasEnd {
			errs = append(errs, "WHILE loop must have closing END.")
		}
	case "GROUP":
		if len(args) > 1 {
			errs = append(errs, fmt.Sprintf("GROUP accepts only one argument as name, got %d arguments %s.", len(args), seq2str(args)))
		}
		if bodyIsEmpty(n.body) {
			errs = append(errs, "GROUP cannot be empty.")
		}
		if !n.hasEnd {
			errs = append(errs, "GROUP must have closing END.")
		}
	case "TRY":
		if len(args) > 0 {
			errs = append(errs, fmt.Sprintf("TRY does not accept arguments, got %s.", seq2str(args)))
		}
		if bodyIsEmpty(n.body) {
			errs = append(errs, "TRY branch cannot be empty.")
		}
		errs = append(errs, n.tryStructureErrors()...)
		if !n.hasEnd {
			errs = append(errs, "TRY must have closing END.")
		}
		for _, br := range n.branches {
			switch br.in.Name {
			case "EXCEPT":
				errs = append(errs, exceptHeaderErrors(br.in.Arguments)...)
			default:
				if len(br.in.Arguments) > 0 {
					errs = append(errs, fmt.Sprintf("%s does not accept arguments, got %s.", br.in.Name, seq2str(br.in.Arguments)))
				}
			}
			if bodyIsEmpty(br.body) {
				errs = append(errs, br.in.Name+" branch cannot be empty.")
			}
		}
	}
	return append(errs, endErrors()...)
}

func (n *bnode) tryStructureErrors() []string {
	var errs []string
	elseCount, finallyCount, exceptCount, emptyExcept := 0, 0, 0, 0
	for _, br := range n.branches {
		switch br.in.Name {
		case "EXCEPT":
			patterns := exceptPatterns(br.in.Arguments)
			if elseCount > 0 {
				errs = append(errs, "EXCEPT not allowed after ELSE.")
			}
			if finallyCount > 0 {
				errs = append(errs, "EXCEPT not allowed after FINALLY.")
			}
			if len(patterns) > 0 && emptyExcept > 0 {
				errs = append(errs, "EXCEPT without patterns must be last.")
			}
			if len(patterns) == 0 {
				emptyExcept++
			}
			exceptCount++
		case "ELSE":
			if finallyCount > 0 {
				errs = append(errs, "ELSE not allowed after FINALLY.")
			}
			elseCount++
		case "FINALLY":
			finallyCount++
		}
	}
	if finallyCount > 1 {
		errs = append(errs, "Only one FINALLY allowed.")
	}
	if elseCount > 1 {
		errs = append(errs, "Only one ELSE allowed.")
	}
	if emptyExcept > 1 {
		errs = append(errs, "Only one EXCEPT without patterns allowed.")
	}
	if exceptCount == 0 && finallyCount == 0 {
		errs = append(errs, "TRY structure must have EXCEPT or FINALLY branch.")
	}
	return errs
}

func conditionErrors(kind string, args []string) []string {
	switch {
	case len(args) == 0:
		return []string{kind + " must have a condition."}
	case len(args) > 1:
		return []string{fmt.Sprintf("%s cannot have more than one condition, got %s.", kind, seq2str(args))}
	}
	return nil
}

// splitOptions mirrors StatementLexer._lex_options: trailing name=value
// tokens with known names, each name at most once.
func splitOptions(args []string, names ...string) ([]string, [][2]string) {
	seen := map[string]bool{}
	i := len(args)
	for i > 0 {
		name, value, ok := strings.Cut(args[i-1], "=")
		if !ok || !containsString(names, name) || seen[name] {
			break
		}
		seen[name] = true
		_ = value
		i--
	}
	var opts [][2]string
	for _, a := range args[i:] {
		name, value, _ := strings.Cut(a, "=")
		opts = append(opts, [2]string{name, value})
	}
	return args[:i], opts
}

var variableRe = regexp.MustCompile(`[$@&%]\{.*\}`)

func optionErrors(kind string, opts [][2]string, valid map[string][]string) []string {
	var errs []string
	values := map[string]string{}
	var order []string
	for _, o := range opts {
		if _, ok := values[o[0]]; !ok {
			order = append(order, o[0])
		}
		values[o[0]] = o[1]
	}
	for _, name := range order {
		expected, ok := valid[name]
		if !ok || expected == nil {
			continue
		}
		value := values[name]
		if !containsString(expected, strings.ToUpper(value)) && !variableRe.MatchString(value) {
			errs = append(errs, fmt.Sprintf("%s option '%s' does not accept value '%s'. Valid values are %s.", kind, name, value, seq2str(expected)))
		}
	}
	return errs
}

var forSeparators = []string{"IN", "IN RANGE", "IN ENUMERATE", "IN ZIP"}

func forHeaderErrors(args []string) []string {
	var vars, values []string
	flavor := ""
	for _, a := range args {
		if flavor != "" {
			values = append(values, a)
		} else if norm := strings.Join(strings.Fields(a), " "); containsString(forSeparators, norm) {
			flavor = norm
		} else {
			vars = append(vars, a)
		}
	}
	var opts [][2]string
	switch flavor {
	case "IN ENUMERATE":
		values, opts = splitOptions(values, "start")
	case "IN ZIP":
		values, opts = splitOptions(values, "mode", "fill")
	}
	var errs []string
	if len(vars) == 0 {
		errs = append(errs, "FOR loop has no variables.")
	}
	if flavor == "" {
		return append(errs, "FOR loop has no 'IN' or other valid separator.")
	}
	for _, v := range vars {
		if !isScalarAssign(v) {
			errs = append(errs, fmt.Sprintf("Invalid FOR loop variable '%s'.", v))
		}
	}
	if len(values) == 0 {
		errs = append(errs, "FOR loop has no values.")
	}
	return append(errs, optionErrors("FOR", opts, map[string][]string{"mode": {"STRICT", "SHORTEST", "LONGEST"}})...)
}

func whileHeaderErrors(args []string) []string {
	conds, opts := splitOptions(args, "limit", "on_limit", "on_limit_message")
	var errs []string
	if len(conds) > 1 {
		errs = append(errs, fmt.Sprintf("WHILE accepts only one condition, got %d conditions %s.", len(conds), seq2str(conds)))
	}
	hasLimit, hasOnLimit := false, false
	for _, o := range opts {
		hasLimit = hasLimit || (o[0] == "limit" && o[1] != "")
		hasOnLimit = hasOnLimit || (o[0] == "on_limit" && o[1] != "")
	}
	if hasOnLimit && !hasLimit {
		errs = append(errs, "WHILE option 'on_limit' cannot be used without 'limit'.")
	}
	return append(errs, optionErrors("WHILE", opts, map[string][]string{"on_limit": {"PASS", "FAIL"}})...)
}

func exceptPatterns(args []string) []string {
	for i, a := range args {
		if a == "AS" {
			args = args[:i]
			break
		}
	}
	patterns, _ := splitOptions(args, "type")
	return patterns
}

func exceptHeaderErrors(args []string) []string {
	var errs []string
	before, assign := args, []string(nil)
	asSeen := false
	for i, a := range args {
		if a == "AS" {
			before, assign, asSeen = args[:i], args[i+1:], true
			break
		}
	}
	if asSeen {
		switch {
		case len(assign) == 0:
			errs = append(errs, "EXCEPT AS requires a value.")
		case len(assign) > 1:
			errs = append(errs, "EXCEPT AS accepts only one value.")
		case !isScalarAssign(assign[0]):
			errs = append(errs, fmt.Sprintf("EXCEPT AS variable '%s' is invalid.", assign[0]))
		}
	}
	_, opts := splitOptions(before, "type")
	return append(errs, optionErrors("EXCEPT", opts, map[string][]string{"type": {"GLOB", "REGEXP", "START", "LITERAL"}})...)
}

// isScalarAssign accepts ${name} and typed ${name: type} targets.
func isScalarAssign(s string) bool {
	if !strings.HasPrefix(s, "${") || !strings.HasSuffix(s, "}") || len(s) < 4 {
		return false
	}
	inner := s[2 : len(s)-1]
	return !strings.ContainsAny(inner, "{}")
}

// seq2str is robot.utils.seq2str with default quoting and separators.
func seq2str(items []string) string {
	q := make([]string, len(items))
	for i, s := range items {
		q[i] = "'" + s + "'"
	}
	if len(q) <= 1 {
		return strings.Join(q, "")
	}
	return strings.Join(q[:len(q)-1], ", ") + " and " + q[len(q)-1]
}

func containsString(list []string, s string) bool {
	for _, x := range list {
		if x == s {
			return true
		}
	}
	return false
}
