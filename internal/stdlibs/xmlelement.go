package stdlibs

import (
	"bytes"
	"encoding/xml"
	"fmt"
	"io"
	"os"
	"regexp"
	"strconv"
	"strings"

	"github.com/samautomateai/gorobot/internal/pyexpr"
)

// Element is an ElementTree compatible XML element exposed to Robot data.
type Element struct {
	Tag      string
	Attrib   *pyexpr.Dict
	Text     *string
	Tail     *string
	Children []*Element
}

func strPtr(s string) *string { return &s }

func optional(s *string) any {
	if s == nil {
		return nil
	}
	return *s
}

// String mirrors ElementTree's repr.
func (e *Element) String() string { return "<Element '" + e.Tag + "'>" }

// TypeName implements pyexpr.Object.
func (e *Element) TypeName() string { return "Element" }

// GetAttr implements pyexpr.Object for ${elem.tag}, ${elem.text} and friends.
func (e *Element) GetAttr(name string) (any, error) {
	switch name {
	case "tag":
		return e.Tag, nil
	case "text":
		return optional(e.Text), nil
	case "tail":
		return optional(e.Tail), nil
	case "attrib":
		return e.Attrib, nil
	case "get":
		return pyexpr.Callable(func(args []any, _ map[string]any) (any, error) {
			if len(args) == 0 {
				return nil, &pyexpr.Error{Type: "TypeError", Message: "get() missing required argument"}
			}
			if v, ok := e.Attrib.Get(args[0]); ok {
				return v, nil
			}
			if len(args) > 1 {
				return args[1], nil
			}
			return nil, nil
		}), nil
	}
	return nil, &pyexpr.Error{Type: "AttributeError", Message: fmt.Sprintf("'Element' object has no attribute '%s'", name)}
}

// Call implements pyexpr.Object.
func (e *Element) Call([]any, map[string]any) (any, error) {
	return nil, &pyexpr.Error{Type: "TypeError", Message: "'Element' object is not callable"}
}

func (e *Element) copyDeep() *Element {
	c := &Element{Tag: e.Tag, Attrib: e.Attrib.Copy()}
	if e.Text != nil {
		c.Text = strPtr(*e.Text)
	}
	if e.Tail != nil {
		c.Tail = strPtr(*e.Tail)
	}
	for _, ch := range e.Children {
		c.Children = append(c.Children, ch.copyDeep())
	}
	return c
}

func appendText(p **string, s string) {
	if *p == nil {
		*p = strPtr(s)
		return
	}
	**p += s
}

// parseXML builds an element tree. Namespaces are stripped from tag names and
// kept as xmlns attributes unless stripNS is set.
func parseXML(r io.Reader, stripNS bool) (*Element, error) {
	dec := xml.NewDecoder(r)
	dec.Strict = true
	var stack []*Element
	var root, last *Element
	nsStack := []string{""}
	for {
		tok, err := dec.Token()
		if err == io.EOF {
			break
		}
		if err != nil {
			return nil, err
		}
		switch t := tok.(type) {
		case xml.StartElement:
			el := &Element{Tag: t.Name.Local, Attrib: pyexpr.NewDict()}
			ns := t.Name.Space
			if ns != nsStack[len(nsStack)-1] && !stripNS && ns != "" {
				el.Attrib.Set("xmlns", ns)
			}
			nsStack = append(nsStack, ns)
			for _, a := range t.Attr {
				if a.Name.Space == "xmlns" || a.Name.Space == "" && a.Name.Local == "xmlns" {
					continue
				}
				name := a.Name.Local
				if a.Name.Space != "" && a.Name.Space != ns {
					if a.Name.Space == "http://www.w3.org/XML/1998/namespace" {
						name = "{" + a.Name.Space + "}" + name
					} else if !stripNS {
						name = "{" + a.Name.Space + "}" + name
					}
				}
				el.Attrib.Set(name, a.Value)
			}
			if len(stack) == 0 {
				if root != nil {
					return nil, fmt.Errorf("junk after document element")
				}
				root = el
			} else {
				parent := stack[len(stack)-1]
				parent.Children = append(parent.Children, el)
			}
			stack = append(stack, el)
			last = nil
		case xml.EndElement:
			last = stack[len(stack)-1]
			stack = stack[:len(stack)-1]
			nsStack = nsStack[:len(nsStack)-1]
		case xml.CharData:
			if len(stack) == 0 {
				continue
			}
			if last != nil && last != stack[len(stack)-1] {
				appendText(&last.Tail, string(t))
				continue
			}
			cur := stack[len(stack)-1]
			if len(cur.Children) > 0 {
				appendText(&cur.Children[len(cur.Children)-1].Tail, string(t))
			} else {
				appendText(&cur.Text, string(t))
			}
		}
	}
	if root == nil {
		return nil, fmt.Errorf("no element found")
	}
	return root, nil
}

func escapeXMLText(s string) string {
	s = strings.ReplaceAll(s, "&", "&amp;")
	s = strings.ReplaceAll(s, "<", "&lt;")
	return strings.ReplaceAll(s, ">", "&gt;")
}

func escapeXMLAttr(s string) string {
	s = escapeXMLText(s)
	s = strings.ReplaceAll(s, `"`, "&quot;")
	s = strings.ReplaceAll(s, "\r", "&#13;")
	s = strings.ReplaceAll(s, "\n", "&#10;")
	return strings.ReplaceAll(s, "\t", "&#09;")
}

// serialize mirrors ElementTree.tostring (including the element's tail).
func (e *Element) serialize(b *strings.Builder, withTail bool) {
	b.WriteString("<" + e.Tag)
	for _, k := range e.Attrib.Keys() {
		v, _ := e.Attrib.Get(k)
		b.WriteString(" " + pyexpr.Str(k) + `="` + escapeXMLAttr(pyexpr.Str(v)) + `"`)
	}
	if e.Text == nil && len(e.Children) == 0 {
		b.WriteString(" />")
	} else {
		b.WriteString(">")
		if e.Text != nil {
			b.WriteString(escapeXMLText(*e.Text))
		}
		for _, c := range e.Children {
			c.serialize(b, true)
		}
		b.WriteString("</" + e.Tag + ">")
	}
	if withTail && e.Tail != nil {
		b.WriteString(escapeXMLText(*e.Tail))
	}
}

func (e *Element) toString() string {
	var b strings.Builder
	e.serialize(&b, true)
	return b.String()
}

// texts yields the element text, descendant texts and tails (not own tail).
func (e *Element) allText() string {
	var b strings.Builder
	var walk func(*Element, bool)
	walk = func(x *Element, own bool) {
		if x.Text != nil {
			b.WriteString(*x.Text)
		}
		for _, c := range x.Children {
			walk(c, false)
		}
		if !own && x.Tail != nil {
			b.WriteString(*x.Tail)
		}
	}
	walk(e, true)
	return b.String()
}

// ---- ElementPath subset ----

type pathCtx struct {
	root    *Element
	parents map[*Element]*Element
}

func newPathCtx(root *Element) *pathCtx {
	c := &pathCtx{root: root, parents: map[*Element]*Element{}}
	var walk func(*Element)
	walk = func(e *Element) {
		for _, ch := range e.Children {
			c.parents[ch] = e
			walk(ch)
		}
	}
	walk(root)
	return c
}

func splitSteps(path string) ([]string, error) {
	var steps []string
	var cur strings.Builder
	depth := 0
	quote := byte(0)
	for i := 0; i < len(path); i++ {
		c := path[i]
		switch {
		case quote != 0:
			if c == quote {
				quote = 0
			}
		case c == '\'' || c == '"':
			quote = c
		case c == '[':
			depth++
		case c == ']':
			depth--
		case c == '/' && depth == 0:
			steps = append(steps, cur.String())
			cur.Reset()
			continue
		}
		cur.WriteByte(c)
	}
	if depth != 0 || quote != 0 {
		return nil, fmt.Errorf("invalid path")
	}
	return append(steps, cur.String()), nil
}

func (c *pathCtx) descendants(e *Element) []*Element {
	var out []*Element
	for _, ch := range e.Children {
		out = append(out, ch)
		out = append(out, c.descendants(ch)...)
	}
	return out
}

// find evaluates an ElementTree path relative to e.
func (c *pathCtx) find(e *Element, path string) ([]*Element, error) {
	if strings.HasPrefix(path, "/") && !strings.HasPrefix(path, "//") {
		return nil, fmt.Errorf("SyntaxError: cannot use absolute path on element")
	}
	if strings.HasPrefix(path, "//") {
		path = "." + path
	}
	steps, err := splitSteps(path)
	if err != nil {
		return nil, fmt.Errorf("SyntaxError: invalid path")
	}
	current := []*Element{e}
	deep := false
	for i, step := range steps {
		if step == "" {
			if i == 0 || i == len(steps)-1 {
				return nil, fmt.Errorf("SyntaxError: invalid path")
			}
			deep = true
			continue
		}
		name := step
		preds := ""
		if j := strings.IndexByte(step, '['); j >= 0 {
			name, preds = step[:j], step[j:]
		}
		var next []*Element
		seen := map[*Element]bool{}
		add := func(x *Element) {
			if x != nil && !seen[x] {
				seen[x] = true
				next = append(next, x)
			}
		}
		for _, cur := range current {
			var cands []*Element
			switch name {
			case ".":
				if deep {
					cands = append([]*Element{cur}, c.descendants(cur)...)
				} else {
					cands = []*Element{cur}
				}
			case "..":
				cands = []*Element{c.parents[cur]}
			default:
				pool := cur.Children
				if deep {
					pool = c.descendants(cur)
				}
				for _, x := range pool {
					if name == "*" || x.Tag == name {
						cands = append(cands, x)
					}
				}
			}
			filtered, err := c.applyPredicates(cands, preds)
			if err != nil {
				return nil, err
			}
			for _, x := range filtered {
				add(x)
			}
		}
		deep = false
		current = next
	}
	return current, nil
}

func unquote(s string) (string, bool) {
	s = strings.TrimSpace(s)
	if len(s) >= 2 && (s[0] == '\'' || s[0] == '"') && s[len(s)-1] == s[0] {
		return s[1 : len(s)-1], true
	}
	return s, false
}

func (c *pathCtx) applyPredicates(items []*Element, preds string) ([]*Element, error) {
	for preds != "" {
		end := strings.IndexByte(preds, ']')
		if !strings.HasPrefix(preds, "[") || end < 0 {
			return nil, fmt.Errorf("SyntaxError: invalid predicate")
		}
		// Find the matching closing bracket outside quotes.
		quote := byte(0)
		for i := 1; i < len(preds); i++ {
			ch := preds[i]
			if quote != 0 {
				if ch == quote {
					quote = 0
				}
				continue
			}
			if ch == '\'' || ch == '"' {
				quote = ch
			} else if ch == ']' {
				end = i
				break
			}
		}
		pred := strings.TrimSpace(preds[1:end])
		preds = preds[end+1:]
		var out []*Element
		switch {
		case pred == "last()" || strings.HasPrefix(pred, "last()-"):
			off := 0
			if strings.HasPrefix(pred, "last()-") {
				n, err := strconv.Atoi(pred[7:])
				if err != nil {
					return nil, fmt.Errorf("SyntaxError: invalid predicate")
				}
				off = n
			}
			if idx := len(items) - 1 - off; idx >= 0 && idx < len(items) {
				out = []*Element{items[idx]}
			}
		case regexp.MustCompile(`^\d+$`).MatchString(pred):
			n, _ := strconv.Atoi(pred)
			if n < 1 {
				return nil, fmt.Errorf("SyntaxError: XPath position >= 1 expected")
			}
			if n <= len(items) {
				out = []*Element{items[n-1]}
			}
		case strings.HasPrefix(pred, "@"):
			name, val, hasVal := strings.Cut(pred[1:], "=")
			neg := false
			if hasVal && strings.HasSuffix(name, "!") {
				name, neg = strings.TrimSuffix(name, "!"), true
			}
			name = strings.TrimSpace(name)
			want, _ := unquote(val)
			for _, x := range items {
				v, ok := x.Attrib.Get(name)
				if !hasVal && ok || hasVal && ok && (pyexpr.Str(v) == want) != neg {
					out = append(out, x)
				}
			}
		default:
			name, val, hasVal := strings.Cut(pred, "=")
			neg := false
			if hasVal && strings.HasSuffix(name, "!") {
				name, neg = strings.TrimSuffix(name, "!"), true
			}
			name = strings.TrimSpace(name)
			want, _ := unquote(val)
			for _, x := range items {
				match := false
				if name == "." {
					match = !hasVal || (x.allText() == want) != neg
				} else {
					for _, ch := range x.Children {
						if ch.Tag == name && (!hasVal || (ch.allText() == want) != neg) {
							match = true
							break
						}
					}
				}
				if match {
					out = append(out, x)
				}
			}
		}
		items = out
	}
	return items, nil
}

func readSource(path string) (*Element, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	return parseXML(bytes.NewReader(data), false)
}
