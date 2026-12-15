package pyexpr

import (
	"strconv"
	"strings"
	"unicode"
)

type tokKind int

const (
	tEOF tokKind = iota
	tNum
	tStr
	tName
	tVar
	tOp
)

type token struct {
	kind tokKind
	text string
	val  any
	pos  int
}

var operators = []string{"**=", "//=", "...", "**", "//", "==", "!=", "<=", ">=", "<<", ">>", "->",
	"+", "-", "*", "/", "%", "<", ">", "(", ")", "[", "]", "{", "}", ",", ":", ".", "|", "&", "^", "~", "="}

func tokenize(src string) ([]token, error) {
	var toks []token
	i := 0
	for i < len(src) {
		c := src[i]
		switch {
		case c == ' ' || c == '\t' || c == '\n' || c == '\r':
			i++
			continue
		case c == '#':
			for i < len(src) && src[i] != '\n' {
				i++
			}
			continue
		case c == '$' && i+1 < len(src) && isIdentStart(rune(src[i+1])):
			j := i + 1
			for j < len(src) && isIdentPart(rune(src[j])) {
				j++
			}
			toks = append(toks, token{kind: tVar, text: src[i+1 : j], pos: i})
			i = j
			continue
		case c >= '0' && c <= '9' || c == '.' && i+1 < len(src) && src[i+1] >= '0' && src[i+1] <= '9':
			t, n, err := lexNumber(src, i)
			if err != nil {
				return nil, err
			}
			toks = append(toks, t)
			i = n
			continue
		}
		if prefix, quote, ok := stringStart(src, i); ok {
			t, n, err := lexString(src, i, prefix, quote)
			if err != nil {
				return nil, err
			}
			toks = append(toks, t)
			i = n
			continue
		}
		r := rune(c)
		if c >= 0x80 {
			r = []rune(src[i:])[0]
		}
		if isIdentStart(r) {
			j := i
			for j < len(src) {
				rr := rune(src[j])
				size := 1
				if src[j] >= 0x80 {
					rr = []rune(src[j:])[0]
					size = len(string(rr))
				}
				if !isIdentPart(rr) {
					break
				}
				j += size
			}
			toks = append(toks, token{kind: tName, text: src[i:j], pos: i})
			i = j
			continue
		}
		matched := false
		for _, op := range operators {
			if strings.HasPrefix(src[i:], op) {
				toks = append(toks, token{kind: tOp, text: op, pos: i})
				i += len(op)
				matched = true
				break
			}
		}
		if !matched {
			if r < 128 {
				return nil, errorf("SyntaxError", "invalid syntax")
			}
			return nil, errorf("SyntaxError", "invalid character '%c' (U+%04X)", r, r)
		}
	}
	if err := checkBrackets(toks); err != nil {
		return nil, err
	}
	return append(toks, token{kind: tEOF, pos: len(src)}), nil
}

// checkBrackets reports the bracket errors of Python's tokenizer.
func checkBrackets(toks []token) error {
	pairs := map[string]string{")": "(", "]": "[", "}": "{"}
	var stack []string
	for _, t := range toks {
		if t.kind != tOp {
			continue
		}
		switch t.text {
		case "(", "[", "{":
			stack = append(stack, t.text)
		case ")", "]", "}":
			if len(stack) == 0 {
				return errorf("SyntaxError", "unmatched '%s'", t.text)
			}
			if open := stack[len(stack)-1]; open != pairs[t.text] {
				return errorf("SyntaxError", "closing parenthesis '%s' does not match opening parenthesis '%s'", t.text, open)
			}
			stack = stack[:len(stack)-1]
		}
	}
	if len(stack) > 0 {
		return errorf("SyntaxError", "'%s' was never closed", stack[len(stack)-1])
	}
	return nil
}

func isIdentStart(r rune) bool { return r == '_' || unicode.IsLetter(r) }
func isIdentPart(r rune) bool  { return r == '_' || unicode.IsLetter(r) || unicode.IsDigit(r) }

func stringStart(src string, i int) (string, byte, bool) {
	j := i
	for j < len(src) && j-i < 2 && strings.ContainsRune("rRbBuUfF", rune(src[j])) {
		j++
	}
	if j < len(src) && (src[j] == '\'' || src[j] == '"') {
		return strings.ToLower(src[i:j]), src[j], true
	}
	return "", 0, false
}

func lexNumber(src string, i int) (token, int, error) {
	j := i
	if strings.HasPrefix(strings.ToLower(src[i:]), "0x") || strings.HasPrefix(strings.ToLower(src[i:]), "0o") || strings.HasPrefix(strings.ToLower(src[i:]), "0b") {
		j += 2
		for j < len(src) && (isHex(src[j]) || src[j] == '_') {
			j++
		}
		n, err := strconv.ParseInt(strings.ReplaceAll(src[i:j], "_", ""), 0, 64)
		if err != nil {
			return token{}, 0, errorf("SyntaxError", "invalid number literal %q", src[i:j])
		}
		return token{kind: tNum, text: src[i:j], val: n, pos: i}, j, nil
	}
	isFloat := false
	for j < len(src) {
		c := src[j]
		switch {
		case c >= '0' && c <= '9' || c == '_':
		case c == '.':
			isFloat = true
		case (c == 'e' || c == 'E') && j > i:
			isFloat = true
			if j+1 < len(src) && (src[j+1] == '+' || src[j+1] == '-') {
				j++
			}
		default:
			goto done
		}
		j++
	}
done:
	text := strings.ReplaceAll(src[i:j], "_", "")
	if isFloat {
		f, err := strconv.ParseFloat(text, 64)
		if err != nil {
			return token{}, 0, errorf("SyntaxError", "invalid number literal %q", text)
		}
		return token{kind: tNum, text: text, val: f, pos: i}, j, nil
	}
	n, err := strconv.ParseInt(text, 10, 64)
	if err != nil {
		f, ferr := strconv.ParseFloat(text, 64)
		if ferr != nil {
			return token{}, 0, errorf("SyntaxError", "invalid number literal %q", text)
		}
		return token{kind: tNum, text: text, val: f, pos: i}, j, nil
	}
	return token{kind: tNum, text: text, val: n, pos: i}, j, nil
}

func isHex(c byte) bool {
	return c >= '0' && c <= '9' || c >= 'a' && c <= 'f' || c >= 'A' && c <= 'F'
}

func lexString(src string, start int, prefix string, quote byte) (token, int, error) {
	i := start + len(prefix)
	triple := strings.HasPrefix(src[i:], strings.Repeat(string(quote), 3))
	delim := string(quote)
	if triple {
		delim = strings.Repeat(string(quote), 3)
	}
	i += len(delim)
	raw := strings.Contains(prefix, "r")
	var b strings.Builder
	for {
		if i >= len(src) {
			return token{}, 0, errorf("SyntaxError", "unterminated string literal (detected at line 1)")
		}
		if strings.HasPrefix(src[i:], delim) {
			i += len(delim)
			break
		}
		c := src[i]
		if !triple && c == '\n' {
			return token{}, 0, errorf("SyntaxError", "unterminated string literal (detected at line 1)")
		}
		if c == '\\' && i+1 < len(src) {
			if raw {
				b.WriteByte(c)
				b.WriteByte(src[i+1])
				i += 2
				continue
			}
			n, s := unescape(src[i+1:])
			b.WriteString(s)
			i += 1 + n
			continue
		}
		b.WriteByte(c)
		i++
	}
	kind := "str"
	if strings.Contains(prefix, "f") {
		kind = "f"
	} else if strings.Contains(prefix, "b") {
		kind = "b"
	}
	return token{kind: tStr, text: kind, val: b.String(), pos: start}, i, nil
}

func unescape(s string) (int, string) {
	switch s[0] {
	case 'n':
		return 1, "\n"
	case 't':
		return 1, "\t"
	case 'r':
		return 1, "\r"
	case '0':
		return 1, "\x00"
	case '\\', '\'', '"':
		return 1, s[:1]
	case '\n':
		return 1, ""
	case 'x':
		if len(s) >= 3 {
			if n, err := strconv.ParseUint(s[1:3], 16, 32); err == nil {
				return 3, string(rune(n))
			}
		}
	case 'u':
		if len(s) >= 5 {
			if n, err := strconv.ParseUint(s[1:5], 16, 32); err == nil {
				return 5, string(rune(n))
			}
		}
	case 'U':
		if len(s) >= 9 {
			if n, err := strconv.ParseUint(s[1:9], 16, 32); err == nil {
				return 9, string(rune(n))
			}
		}
	}
	return 1, "\\" + s[:1]
}

// Node kinds of the expression tree.
type node interface{}

type (
	litNode   struct{ v any }
	nameNode  struct{ name string }
	varNode   struct{ name string }
	fstrNode  struct{ parts []node }
	unaryNode struct {
		op string
		x  node
	}
	binNode struct {
		op   string
		l, r node
	}
	boolNode struct {
		op   string
		l, r node
	}
	cmpNode struct {
		ops   []string
		terms []node
	}
	condNode struct{ cond, a, b node }
	callNode struct {
		fn     node
		args   []node
		kwargs []kwarg
		star   node
	}
	kwarg struct {
		name string
		v    node
	}
	attrNode struct {
		x    node
		name string
	}
	indexNode struct {
		x, idx node
	}
	sliceNode struct{ lo, hi, step node }
	listNode  struct {
		items []node
		tuple bool
	}
	setNode  struct{ items []node }
	dictNode struct{ keys, vals []node }
	compNode struct {
		kind       string
		elt, val   node
		targets    []string
		iter, cond node
	}
	lambdaNode struct {
		params []string
		body   node
	}
)

type parser struct {
	toks []token
	pos  int
}

// Parse compiles an expression into an evaluable program.
func Parse(src string) (*Program, error) {
	toks, err := tokenize(src)
	if err != nil {
		return nil, err
	}
	p := &parser{toks: toks}
	if p.peek().kind == tEOF {
		return nil, errorf("SyntaxError", "invalid syntax")
	}
	n, err := p.exprList()
	if err != nil {
		return nil, err
	}
	if p.peek().kind != tEOF {
		return nil, errorf("SyntaxError", "invalid syntax")
	}
	return &Program{root: n, src: src}, nil
}

func (p *parser) peek() token { return p.toks[p.pos] }
func (p *parser) next() token {
	t := p.toks[p.pos]
	if t.kind != tEOF {
		p.pos++
	}
	return t
}

func (p *parser) isOp(s string) bool {
	t := p.peek()
	return t.kind == tOp && t.text == s
}

func (p *parser) isKw(s string) bool {
	t := p.peek()
	return t.kind == tName && t.text == s
}

func (p *parser) expect(s string) error {
	if !p.isOp(s) {
		return errorf("SyntaxError", "expected '%s'", s)
	}
	p.next()
	return nil
}

// exprList parses a possibly tuple-producing comma separated expression.
func (p *parser) exprList() (node, error) {
	first, err := p.expr()
	if err != nil {
		return nil, err
	}
	if !p.isOp(",") {
		return first, nil
	}
	items := []node{first}
	for p.isOp(",") {
		p.next()
		if p.endOfList() {
			break
		}
		n, err := p.expr()
		if err != nil {
			return nil, err
		}
		items = append(items, n)
	}
	return &listNode{items: items, tuple: true}, nil
}

func (p *parser) endOfList() bool {
	t := p.peek()
	return t.kind == tEOF || t.kind == tOp && (t.text == ")" || t.text == "]" || t.text == "}" || t.text == "=")
}

func (p *parser) expr() (node, error) {
	if p.isKw("lambda") {
		p.next()
		var params []string
		for !p.isOp(":") {
			t := p.next()
			if t.kind != tName {
				return nil, errorf("SyntaxError", "invalid lambda")
			}
			params = append(params, t.text)
			if p.isOp(",") {
				p.next()
			}
		}
		p.next()
		body, err := p.expr()
		if err != nil {
			return nil, err
		}
		return &lambdaNode{params: params, body: body}, nil
	}
	n, err := p.orExpr()
	if err != nil {
		return nil, err
	}
	if p.isKw("if") {
		p.next()
		cond, err := p.orExpr()
		if err != nil {
			return nil, err
		}
		if !p.isKw("else") {
			return nil, errorf("SyntaxError", "expected 'else' after 'if' expression")
		}
		p.next()
		other, err := p.expr()
		if err != nil {
			return nil, err
		}
		return &condNode{cond: cond, a: n, b: other}, nil
	}
	return n, nil
}

func (p *parser) orExpr() (node, error) {
	l, err := p.andExpr()
	for err == nil && p.isKw("or") {
		p.next()
		var r node
		r, err = p.andExpr()
		l = &boolNode{op: "or", l: l, r: r}
	}
	return l, err
}

func (p *parser) andExpr() (node, error) {
	l, err := p.notExpr()
	for err == nil && p.isKw("and") {
		p.next()
		var r node
		r, err = p.notExpr()
		l = &boolNode{op: "and", l: l, r: r}
	}
	return l, err
}

func (p *parser) notExpr() (node, error) {
	if p.isKw("not") {
		p.next()
		x, err := p.notExpr()
		return &unaryNode{op: "not", x: x}, err
	}
	return p.comparison()
}

func (p *parser) comparison() (node, error) {
	first, err := p.bitOr()
	if err != nil {
		return nil, err
	}
	c := &cmpNode{terms: []node{first}}
	for {
		var op string
		t := p.peek()
		switch {
		case t.kind == tOp && (t.text == "==" || t.text == "!=" || t.text == "<" || t.text == ">" || t.text == "<=" || t.text == ">="):
			op = t.text
			p.next()
		case p.isKw("in"):
			op = "in"
			p.next()
		case p.isKw("not") && p.toks[p.pos+1].kind == tName && p.toks[p.pos+1].text == "in":
			op = "not in"
			p.pos += 2
		case p.isKw("is"):
			p.next()
			op = "is"
			if p.isKw("not") {
				p.next()
				op = "is not"
			}
		}
		if op == "" {
			break
		}
		r, err := p.bitOr()
		if err != nil {
			return nil, err
		}
		c.ops = append(c.ops, op)
		c.terms = append(c.terms, r)
	}
	if len(c.ops) == 0 {
		return first, nil
	}
	return c, nil
}

func (p *parser) binary(next func() (node, error), ops ...string) (node, error) {
	l, err := next()
	for err == nil {
		matched := ""
		for _, op := range ops {
			if p.isOp(op) {
				matched = op
				break
			}
		}
		if matched == "" {
			break
		}
		p.next()
		var r node
		r, err = next()
		l = &binNode{op: matched, l: l, r: r}
	}
	return l, err
}

func (p *parser) bitOr() (node, error)  { return p.binary(p.bitXor, "|") }
func (p *parser) bitXor() (node, error) { return p.binary(p.bitAnd, "^") }
func (p *parser) bitAnd() (node, error) { return p.binary(p.shift, "&") }
func (p *parser) shift() (node, error)  { return p.binary(p.arith, "<<", ">>") }
func (p *parser) arith() (node, error)  { return p.binary(p.term, "+", "-") }
func (p *parser) term() (node, error)   { return p.binary(p.unary, "*", "/", "//", "%") }

func (p *parser) unary() (node, error) {
	if p.isOp("-") || p.isOp("+") || p.isOp("~") {
		op := p.next().text
		x, err := p.unary()
		return &unaryNode{op: op, x: x}, err
	}
	return p.power()
}

func (p *parser) power() (node, error) {
	base, err := p.postfix()
	if err != nil {
		return nil, err
	}
	if p.isOp("**") {
		p.next()
		exp, err := p.unary()
		return &binNode{op: "**", l: base, r: exp}, err
	}
	return base, nil
}

func (p *parser) postfix() (node, error) {
	n, err := p.atom()
	for err == nil {
		switch {
		case p.isOp("("):
			p.next()
			n, err = p.callArgs(n)
		case p.isOp("["):
			p.next()
			var idx node
			idx, err = p.subscript()
			if err == nil {
				err = p.expect("]")
			}
			n = &indexNode{x: n, idx: idx}
		case p.isOp("."):
			p.next()
			t := p.next()
			if t.kind != tName {
				return nil, errorf("SyntaxError", "invalid syntax")
			}
			n = &attrNode{x: n, name: t.text}
		default:
			return n, nil
		}
	}
	return nil, err
}

func (p *parser) callArgs(fn node) (node, error) {
	c := &callNode{fn: fn}
	for !p.isOp(")") {
		if p.isOp("*") {
			p.next()
			x, err := p.expr()
			if err != nil {
				return nil, err
			}
			c.star = x
		} else if p.peek().kind == tName && p.toks[p.pos+1].kind == tOp && p.toks[p.pos+1].text == "=" {
			name := p.next().text
			p.next()
			v, err := p.expr()
			if err != nil {
				return nil, err
			}
			c.kwargs = append(c.kwargs, kwarg{name: name, v: v})
		} else {
			v, err := p.expr()
			if err != nil {
				return nil, err
			}
			if p.isKw("for") {
				v, err = p.comprehension("gen", v, nil)
				if err != nil {
					return nil, err
				}
			}
			c.args = append(c.args, v)
		}
		if p.isOp(",") {
			p.next()
			continue
		}
		if !p.isOp(")") {
			return nil, errorf("SyntaxError", "invalid call syntax")
		}
	}
	p.next()
	return c, nil
}

func (p *parser) subscript() (node, error) {
	var parts [3]node
	idx := 0
	isSlice := false
	for {
		if p.isOp(":") {
			isSlice = true
			p.next()
			idx++
			if idx > 2 {
				return nil, errorf("SyntaxError", "invalid slice")
			}
			continue
		}
		if p.isOp("]") {
			break
		}
		n, err := p.exprList()
		if err != nil {
			return nil, err
		}
		parts[idx] = n
		if !p.isOp(":") {
			break
		}
	}
	if !isSlice {
		return parts[0], nil
	}
	return &sliceNode{lo: parts[0], hi: parts[1], step: parts[2]}, nil
}

func (p *parser) comprehension(kind string, elt, val node) (node, error) {
	p.next() // for
	c := &compNode{kind: kind, elt: elt, val: val}
	for {
		t := p.next()
		if t.kind != tName {
			return nil, errorf("SyntaxError", "invalid comprehension target")
		}
		c.targets = append(c.targets, t.text)
		if !p.isOp(",") {
			break
		}
		p.next()
	}
	if !p.isKw("in") {
		return nil, errorf("SyntaxError", "expected 'in' in comprehension")
	}
	p.next()
	iter, err := p.orExpr()
	if err != nil {
		return nil, err
	}
	c.iter = iter
	if p.isKw("if") {
		p.next()
		c.cond, err = p.orExpr()
	}
	return c, err
}

func (p *parser) atom() (node, error) {
	t := p.next()
	switch t.kind {
	case tNum:
		return &litNode{v: t.val}, nil
	case tStr:
		s := t.val.(string)
		kind := t.text
		var parts []node
		if kind == "f" {
			fs, err := parseFString(s)
			if err != nil {
				return nil, err
			}
			parts = append(parts, fs)
		} else {
			parts = append(parts, &litNode{v: s})
		}
		for p.peek().kind == tStr {
			nt := p.next()
			if nt.text == "f" {
				fs, err := parseFString(nt.val.(string))
				if err != nil {
					return nil, err
				}
				parts = append(parts, fs)
			} else {
				parts = append(parts, &litNode{v: nt.val.(string)})
			}
		}
		if len(parts) == 1 {
			if lit, ok := parts[0].(*litNode); ok && kind == "b" {
				// Escapes like \xe4 denote single bytes, not UTF-8.
				var raw []byte
				for _, r := range lit.v.(string) {
					raw = append(raw, byte(r))
				}
				if raw == nil {
					raw = []byte{}
				}
				return &litNode{v: raw}, nil
			}
			return parts[0], nil
		}
		return &fstrNode{parts: parts}, nil
	case tVar:
		return &varNode{name: t.text}, nil
	case tName:
		switch t.text {
		case "True":
			return &litNode{v: true}, nil
		case "False":
			return &litNode{v: false}, nil
		case "None":
			return &litNode{v: nil}, nil
		}
		return &nameNode{name: t.text}, nil
	case tOp:
		switch t.text {
		case "(":
			if p.isOp(")") {
				p.next()
				return &listNode{tuple: true}, nil
			}
			n, err := p.expr()
			if err != nil {
				return nil, err
			}
			if p.isKw("for") {
				n, err = p.comprehension("gen", n, nil)
				if err != nil {
					return nil, err
				}
				return n, p.expect(")")
			}
			if p.isOp(",") {
				items := []node{n}
				for p.isOp(",") {
					p.next()
					if p.isOp(")") {
						break
					}
					x, err := p.expr()
					if err != nil {
						return nil, err
					}
					items = append(items, x)
				}
				n = &listNode{items: items, tuple: true}
			}
			return n, p.expect(")")
		case "[":
			l := &listNode{}
			for !p.isOp("]") {
				x, err := p.expr()
				if err != nil {
					return nil, err
				}
				if p.isKw("for") {
					c, err := p.comprehension("list", x, nil)
					if err != nil {
						return nil, err
					}
					return c, p.expect("]")
				}
				l.items = append(l.items, x)
				if !p.isOp("]") {
					if err := p.expect(","); err != nil {
						return nil, err
					}
				}
			}
			p.next()
			return l, nil
		case "{":
			return p.braces()
		case "...":
			return &litNode{v: nil}, nil
		}
	case tEOF:
		return nil, errorf("SyntaxError", "unexpected EOF while parsing")
	}
	return nil, errorf("SyntaxError", "invalid syntax")
}

func (p *parser) braces() (node, error) {
	if p.isOp("}") {
		p.next()
		return &dictNode{}, nil
	}
	first, err := p.expr()
	if err != nil {
		return nil, err
	}
	if p.isOp(":") {
		p.next()
		v, err := p.expr()
		if err != nil {
			return nil, err
		}
		if p.isKw("for") {
			c, err := p.comprehension("dict", first, v)
			if err != nil {
				return nil, err
			}
			return c, p.expect("}")
		}
		d := &dictNode{keys: []node{first}, vals: []node{v}}
		for p.isOp(",") {
			p.next()
			if p.isOp("}") {
				break
			}
			k, err := p.expr()
			if err != nil {
				return nil, err
			}
			if err := p.expect(":"); err != nil {
				return nil, err
			}
			v, err := p.expr()
			if err != nil {
				return nil, err
			}
			d.keys = append(d.keys, k)
			d.vals = append(d.vals, v)
		}
		return d, p.expect("}")
	}
	if p.isKw("for") {
		c, err := p.comprehension("set", first, nil)
		if err != nil {
			return nil, err
		}
		return c, p.expect("}")
	}
	s := &setNode{items: []node{first}}
	for p.isOp(",") {
		p.next()
		if p.isOp("}") {
			break
		}
		x, err := p.expr()
		if err != nil {
			return nil, err
		}
		s.items = append(s.items, x)
	}
	return s, p.expect("}")
}

func parseFString(s string) (node, error) {
	f := &fstrNode{}
	var lit strings.Builder
	for i := 0; i < len(s); i++ {
		c := s[i]
		if c == '{' && i+1 < len(s) && s[i+1] == '{' || c == '}' && i+1 < len(s) && s[i+1] == '}' {
			lit.WriteByte(c)
			i++
			continue
		}
		if c != '{' {
			lit.WriteByte(c)
			continue
		}
		depth := 1
		j := i + 1
		for j < len(s) && depth > 0 {
			switch s[j] {
			case '{':
				depth++
			case '}':
				depth--
			}
			j++
		}
		if depth != 0 {
			return nil, errorf("SyntaxError", "f-string: expecting '}'")
		}
		inner := s[i+1 : j-1]
		spec := ""
		if k := strings.LastIndex(inner, ":"); k >= 0 && !strings.ContainsAny(inner[k:], "]})'\"") {
			spec = inner[k+1:]
			inner = inner[:k]
		}
		prog, err := Parse(inner)
		if err != nil {
			return nil, err
		}
		if lit.Len() > 0 {
			f.parts = append(f.parts, &litNode{v: lit.String()})
			lit.Reset()
		}
		if spec != "" {
			f.parts = append(f.parts, &callNode{fn: &nameNode{name: "format"}, args: []node{prog.root, &litNode{v: spec}}})
		} else {
			f.parts = append(f.parts, &callNode{fn: &nameNode{name: "str"}, args: []node{prog.root}})
		}
		i = j - 1
	}
	if lit.Len() > 0 || len(f.parts) == 0 {
		f.parts = append(f.parts, &litNode{v: lit.String()})
	}
	return f, nil
}
