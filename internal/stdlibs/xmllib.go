package stdlibs

import (
	"fmt"
	"os"
	"regexp"
	"sort"
	"strings"

	"github.com/samautomateai/gorobot/internal/pyexpr"
	"github.com/samautomateai/gorobot/internal/running"
)

func init() {
	running.RegisterLibrary("XML", func(r *running.Runner, args []any) (*running.Library, error) {
		return running.NewLibrary("XML", true, xmlKeywords()), nil
	})
}

var wsRe = regexp.MustCompile(`\s+`)

func normalizeWS(s string) string { return strings.TrimSpace(wsRe.ReplaceAllString(s, " ")) }

// xmlSource returns the element for a source argument (element, XML text or path).
func xmlSource(v any) (*Element, error) {
	switch x := v.(type) {
	case *Element:
		return x, nil
	case []byte:
		return parseXMLString(string(x))
	}
	s := pyexpr.Str(v)
	if strings.HasPrefix(strings.TrimSpace(s), "<") {
		return parseXMLString(s)
	}
	if _, err := os.Stat(s); err != nil {
		return nil, fail("Source '%s' does not exist.", s)
	}
	el, err := readSource(s)
	if err != nil {
		return nil, fail("ParseError: %v", err)
	}
	return el, nil
}

func parseXMLString(s string) (*Element, error) {
	el, err := parseXML(strings.NewReader(s), false)
	if err != nil {
		return nil, fail("ParseError: %v", err)
	}
	return el, nil
}

func wrongCount(count int, xpath string) error {
	switch count {
	case 0:
		return fail("No element matching '%s' found.", xpath)
	case 1:
		return fail("One element matching '%s' found.", xpath)
	}
	return fail("Multiple elements (%d) matching '%s' found.", count, xpath)
}

func findAll(source any, xpath string) (*Element, []*Element, error) {
	root, err := xmlSource(source)
	if err != nil {
		return nil, nil, err
	}
	if xpath == "." {
		return root, []*Element{root}, nil
	}
	els, err := newPathCtx(root).find(root, xpath)
	if err != nil {
		return nil, nil, fail("%v", err)
	}
	return root, els, nil
}

func findOne(source any, xpath string) (*Element, *Element, error) {
	root, els, err := findAll(source, xpath)
	if err != nil {
		return nil, nil, err
	}
	if len(els) != 1 {
		return nil, nil, wrongCount(len(els), xpath)
	}
	return root, els[0], nil
}

func elementList(els []*Element) *pyexpr.List {
	out := make([]any, len(els))
	for i, e := range els {
		out[i] = e
	}
	return pyexpr.NewList(out...)
}

func xpathArg(a *running.Bound) string { return a.Str("xpath") }

func msgOr(a *running.Bound, def string) error {
	if m := a.Get("message"); m != nil {
		return fail("%s", pyexpr.Str(m))
	}
	return fail("%s", def)
}

func checkEqual(actual, expected any, a *running.Bound) error {
	if pyexpr.Equal(actual, expected) {
		return nil
	}
	return msgOr(a, pyexpr.Str(actual)+" != "+pyexpr.Str(expected))
}

func checkMatch(actual, pattern string, a *running.Bound) error {
	if running.GlobMatch(pattern, actual) {
		return nil
	}
	return msgOr(a, "'"+actual+"' does not match '"+pattern+"'")
}

func (e *Element) textOf(normalize bool) string {
	t := e.allText()
	if normalize {
		return normalizeWS(t)
	}
	return t
}

type xmlComparator struct {
	normalize, excludeChildren, match bool
}

type location struct {
	path     string
	root     bool
	children map[string]int
}

func (l *location) child(tag string) *location {
	if l.children == nil {
		l.children = map[string]int{}
	}
	l.children[tag]++
	if n := l.children[tag]; n > 1 {
		tag = fmt.Sprintf("%s[%d]", tag, n)
	}
	return &location{path: l.path + "/" + tag}
}

func (c xmlComparator) check(actual, expected any, message string, loc *location, exact bool) error {
	if !loc.root {
		message = fmt.Sprintf("%s at '%s'", message, loc.path)
	}
	if c.match && !exact {
		a, e := pyexpr.Str(actual), pyexpr.Str(expected)
		if !running.GlobMatch(e, a) {
			return fail("%s: '%s' does not match '%s'", message, a, e)
		}
		return nil
	}
	if !pyexpr.Equal(actual, expected) {
		return fail("%s: %s != %s", message, pyexpr.Str(actual), pyexpr.Str(expected))
	}
	return nil
}

func (c xmlComparator) text(s *string) string {
	if s == nil {
		return ""
	}
	if c.normalize {
		return normalizeWS(*s)
	}
	return *s
}

func (c xmlComparator) compare(actual, expected *Element, loc *location) error {
	if err := c.check(actual.Tag, expected.Tag, "Different tag name", loc, true); err != nil {
		return err
	}
	names := func(d *pyexpr.Dict) *pyexpr.List {
		keys := d.Keys()
		_ = pyexpr.SortValues(keys)
		return pyexpr.NewList(keys...)
	}
	if err := c.check(names(actual.Attrib), names(expected.Attrib), "Different attribute names", loc, true); err != nil {
		return err
	}
	keys := actual.Attrib.Keys()
	sort.Slice(keys, func(i, j int) bool { return pyexpr.Str(keys[i]) < pyexpr.Str(keys[j]) })
	for _, k := range keys {
		av, _ := actual.Attrib.Get(k)
		ev, _ := expected.Attrib.Get(k)
		if err := c.check(av, ev, fmt.Sprintf("Different value for attribute '%s'", pyexpr.Str(k)), loc, false); err != nil {
			return err
		}
	}
	if err := c.check(c.text(actual.Text), c.text(expected.Text), "Different text", loc, false); err != nil {
		return err
	}
	if !loc.root {
		if err := c.check(c.text(actual.Tail), c.text(expected.Tail), "Different tail text", loc, false); err != nil {
			return err
		}
	}
	if c.excludeChildren {
		return nil
	}
	if err := c.check(int64(len(actual.Children)), int64(len(expected.Children)), "Different number of child elements", loc, true); err != nil {
		return err
	}
	for i := range actual.Children {
		if err := c.compare(actual.Children[i], expected.Children[i], loc.child(actual.Children[i].Tag)); err != nil {
			return err
		}
	}
	return nil
}

func compareElements(a *running.Bound, match bool) error {
	src, err := xmlSource(a.Get("source"))
	if err != nil {
		return err
	}
	exp, err := xmlSource(a.Get("expected"))
	if err != nil {
		return err
	}
	c := xmlComparator{normalize: running.IsTruthy(a.Get("normalize_whitespace")), excludeChildren: running.IsTruthy(a.Get("exclude_children")), match: match}
	return c.compare(src, exp, &location{path: src.Tag, root: true})
}

func removeMatching(root *Element, targets map[*Element]bool, keepTail bool) {
	var kept []*Element
	for _, ch := range root.Children {
		if targets[ch] {
			if keepTail && ch.Tail != nil {
				if len(kept) > 0 {
					appendText(&kept[len(kept)-1].Tail, *ch.Tail)
				} else {
					appendText(&root.Text, *ch.Tail)
				}
			}
			continue
		}
		removeMatching(ch, targets, keepTail)
		kept = append(kept, ch)
	}
	root.Children = kept
}

func xmlKeywords() []*running.LibKeyword {
	return []*running.LibKeyword{
		k("Parse Xml", "source, keep_clark_notation=False, strip_namespaces=False", "Parses the given XML file or string into an element structure.", func(r *running.Runner, a *running.Bound) (any, error) {
			strip := running.IsTruthy(a.Get("strip_namespaces"))
			src := a.Get("source")
			s := pyexpr.Str(src)
			if b, ok := src.([]byte); ok {
				s = string(b)
			}
			var el *Element
			var err error
			if strings.HasPrefix(strings.TrimSpace(s), "<") {
				el, err = parseXML(strings.NewReader(s), strip)
			} else {
				data, rerr := os.ReadFile(s)
				if rerr != nil {
					return nil, fail("Source '%s' does not exist.", s)
				}
				el, err = parseXML(strings.NewReader(string(data)), strip)
			}
			if err != nil {
				return nil, fail("ParseError: %v", err)
			}
			return el, nil
		}),
		k("Evaluate Xpath", "source, expression, context=.", "Evaluates the given xpath expression and returns results.", func(r *running.Runner, a *running.Bound) (any, error) {
			_, ctx, err := findOne(a.Get("source"), a.Str("context"))
			if err != nil {
				return nil, err
			}
			expr := strings.TrimSpace(a.Str("expression"))
			if strings.HasPrefix(expr, "count(") && strings.HasSuffix(expr, ")") {
				els, err := newPathCtx(ctx).find(ctx, expr[6:len(expr)-1])
				if err != nil {
					return nil, fail("%v", err)
				}
				return float64(len(els)), nil
			}
			els, err := newPathCtx(ctx).find(ctx, expr)
			if err != nil {
				return nil, fail("%v", err)
			}
			return elementList(els), nil
		}),
		k("Get Element", "source, xpath=.", "Returns an element in the source matching the xpath.", func(r *running.Runner, a *running.Bound) (any, error) {
			_, el, err := findOne(a.Get("source"), xpathArg(a))
			return el, err
		}),
		k("Get Elements", "source, xpath", "Returns a list of elements in the source matching the xpath.", func(r *running.Runner, a *running.Bound) (any, error) {
			_, els, err := findAll(a.Get("source"), xpathArg(a))
			return elementList(els), err
		}),
		k("Get Child Elements", "source, xpath=.", "Returns the child elements of the specified element as a list.", func(r *running.Runner, a *running.Bound) (any, error) {
			_, el, err := findOne(a.Get("source"), xpathArg(a))
			if err != nil {
				return nil, err
			}
			return elementList(el.Children), nil
		}),
		k("Get Element Count", "source, xpath=.", "Returns and logs how many elements the given xpath matches.", func(r *running.Runner, a *running.Bound) (any, error) {
			_, els, err := findAll(a.Get("source"), xpathArg(a))
			if err != nil {
				return nil, err
			}
			r.Log("INFO", fmt.Sprintf("%d element%s matched '%s'.", len(els), plural(len(els)), xpathArg(a)), false)
			return int64(len(els)), nil
		}),
		k("Element Should Exist", "source, xpath=., message=None", "Verifies that one or more element match the given xpath.", func(r *running.Runner, a *running.Bound) (any, error) {
			_, els, err := findAll(a.Get("source"), xpathArg(a))
			if err != nil {
				return nil, err
			}
			if len(els) == 0 {
				if a.Get("message") != nil {
					return nil, msgOr(a, "")
				}
				return nil, wrongCount(0, xpathArg(a))
			}
			return nil, nil
		}),
		k("Element Should Not Exist", "source, xpath=., message=None", "Verifies that no element match the given xpath.", func(r *running.Runner, a *running.Bound) (any, error) {
			_, els, err := findAll(a.Get("source"), xpathArg(a))
			if err != nil {
				return nil, err
			}
			if len(els) > 0 {
				if a.Get("message") != nil {
					return nil, msgOr(a, "")
				}
				return nil, wrongCount(len(els), xpathArg(a))
			}
			return nil, nil
		}),
		k("Get Element Text", "source, xpath=., normalize_whitespace=False", "Returns all text of the element, possibly whitespace normalized.", func(r *running.Runner, a *running.Bound) (any, error) {
			_, el, err := findOne(a.Get("source"), xpathArg(a))
			if err != nil {
				return nil, err
			}
			return el.textOf(running.IsTruthy(a.Get("normalize_whitespace"))), nil
		}),
		k("Get Elements Texts", "source, xpath, normalize_whitespace=False", "Returns text of all elements matching xpath as a list.", func(r *running.Runner, a *running.Bound) (any, error) {
			_, els, err := findAll(a.Get("source"), xpathArg(a))
			if err != nil {
				return nil, err
			}
			out := make([]any, len(els))
			for i, e := range els {
				out[i] = e.textOf(running.IsTruthy(a.Get("normalize_whitespace")))
			}
			return pyexpr.NewList(out...), nil
		}),
		k("Element Text Should Be", "source, expected, xpath=., normalize_whitespace=False, message=None", "Verifies that the text of the specified element is expected.", func(r *running.Runner, a *running.Bound) (any, error) {
			_, el, err := findOne(a.Get("source"), xpathArg(a))
			if err != nil {
				return nil, err
			}
			return nil, checkEqual(el.textOf(running.IsTruthy(a.Get("normalize_whitespace"))), a.Get("expected"), a)
		}),
		k("Element Text Should Match", "source, pattern, xpath=., normalize_whitespace=False, message=None", "Verifies that the text of the specified element matches expected.", func(r *running.Runner, a *running.Bound) (any, error) {
			_, el, err := findOne(a.Get("source"), xpathArg(a))
			if err != nil {
				return nil, err
			}
			return nil, checkMatch(el.textOf(running.IsTruthy(a.Get("normalize_whitespace"))), a.Str("pattern"), a)
		}),
		k("Get Element Attribute", "source, name, xpath=., default=None", "Returns the named attribute of the specified element.", func(r *running.Runner, a *running.Bound) (any, error) {
			_, el, err := findOne(a.Get("source"), xpathArg(a))
			if err != nil {
				return nil, err
			}
			if v, ok := el.Attrib.Get(a.Str("name")); ok {
				return v, nil
			}
			return a.Get("default"), nil
		}),
		k("Get Element Attributes", "source, xpath=.", "Returns all attributes of the specified element.", func(r *running.Runner, a *running.Bound) (any, error) {
			_, el, err := findOne(a.Get("source"), xpathArg(a))
			if err != nil {
				return nil, err
			}
			return el.Attrib.Copy(), nil
		}),
		k("Element Attribute Should Be", "source, name, expected, xpath=., message=None", "Verifies that the specified attribute is expected.", func(r *running.Runner, a *running.Bound) (any, error) {
			_, el, err := findOne(a.Get("source"), xpathArg(a))
			if err != nil {
				return nil, err
			}
			v, _ := el.Attrib.Get(a.Str("name"))
			return nil, checkEqual(v, a.Get("expected"), a)
		}),
		k("Element Attribute Should Match", "source, name, pattern, xpath=., message=None", "Verifies that the specified attribute matches expected.", func(r *running.Runner, a *running.Bound) (any, error) {
			_, el, err := findOne(a.Get("source"), xpathArg(a))
			if err != nil {
				return nil, err
			}
			v, ok := el.Attrib.Get(a.Str("name"))
			if !ok {
				return nil, msgOr(a, fmt.Sprintf("Attribute '%s' does not exist.", a.Str("name")))
			}
			return nil, checkMatch(pyexpr.Str(v), a.Str("pattern"), a)
		}),
		k("Element Should Not Have Attribute", "source, name, xpath=., message=None", "Verifies that the specified element does not have attribute name.", func(r *running.Runner, a *running.Bound) (any, error) {
			_, el, err := findOne(a.Get("source"), xpathArg(a))
			if err != nil {
				return nil, err
			}
			if v, ok := el.Attrib.Get(a.Str("name")); ok {
				return nil, msgOr(a, fmt.Sprintf("Attribute '%s' exists and has value '%s'.", a.Str("name"), pyexpr.Str(v)))
			}
			return nil, nil
		}),
		k("Elements Should Be Equal", "source, expected, exclude_children=False, normalize_whitespace=False", "Verifies that the given source element is equal to expected.", func(r *running.Runner, a *running.Bound) (any, error) {
			return nil, compareElements(a, false)
		}),
		k("Elements Should Match", "source, expected, exclude_children=False, normalize_whitespace=False", "Verifies that the given source element matches expected.", func(r *running.Runner, a *running.Bound) (any, error) {
			return nil, compareElements(a, true)
		}),
		k("Set Element Tag", "source, tag, xpath=.", "Sets the tag of the specified element.", func(r *running.Runner, a *running.Bound) (any, error) {
			root, el, err := findOne(a.Get("source"), xpathArg(a))
			if err != nil {
				return nil, err
			}
			el.Tag = a.Str("tag")
			return root, nil
		}),
		k("Set Elements Tag", "source, tag, xpath=.", "Sets the tag of the specified elements.", func(r *running.Runner, a *running.Bound) (any, error) {
			root, els, err := findAll(a.Get("source"), xpathArg(a))
			for _, el := range els {
				el.Tag = a.Str("tag")
			}
			return root, err
		}),
		k("Set Element Text", "source, text=None, tail=None, xpath=.", "Sets text and/or tail text of the specified element.", func(r *running.Runner, a *running.Bound) (any, error) {
			root, el, err := findOne(a.Get("source"), xpathArg(a))
			if err != nil {
				return nil, err
			}
			if t := a.Get("text"); t != nil {
				el.Text = strPtr(pyexpr.Str(t))
			}
			if t := a.Get("tail"); t != nil {
				el.Tail = strPtr(pyexpr.Str(t))
			}
			return root, nil
		}),
		k("Set Elements Text", "source, text=None, tail=None, xpath=.", "Sets text and/or tail text of the specified elements.", func(r *running.Runner, a *running.Bound) (any, error) {
			root, els, err := findAll(a.Get("source"), xpathArg(a))
			for _, el := range els {
				if t := a.Get("text"); t != nil {
					el.Text = strPtr(pyexpr.Str(t))
				}
				if t := a.Get("tail"); t != nil {
					el.Tail = strPtr(pyexpr.Str(t))
				}
			}
			return root, err
		}),
		k("Set Element Attribute", "source, name, value, xpath=.", "Sets attribute name of the specified element to value.", func(r *running.Runner, a *running.Bound) (any, error) {
			if a.Str("name") == "" {
				return nil, fail("Attribute name can not be empty.")
			}
			root, el, err := findOne(a.Get("source"), xpathArg(a))
			if err != nil {
				return nil, err
			}
			el.Attrib.Set(a.Str("name"), a.Get("value"))
			return root, nil
		}),
		k("Set Elements Attribute", "source, name, value, xpath=.", "Sets attribute name of the specified elements to value.", func(r *running.Runner, a *running.Bound) (any, error) {
			if a.Str("name") == "" {
				return nil, fail("Attribute name can not be empty.")
			}
			root, els, err := findAll(a.Get("source"), xpathArg(a))
			for _, el := range els {
				el.Attrib.Set(a.Str("name"), a.Get("value"))
			}
			return root, err
		}),
		k("Remove Element Attribute", "source, name, xpath=.", "Removes attribute name from the specified element.", func(r *running.Runner, a *running.Bound) (any, error) {
			root, el, err := findOne(a.Get("source"), xpathArg(a))
			if err != nil {
				return nil, err
			}
			el.Attrib.Delete(a.Str("name"))
			return root, nil
		}),
		k("Remove Elements Attribute", "source, name, xpath=.", "Removes attribute name from the specified elements.", func(r *running.Runner, a *running.Bound) (any, error) {
			root, els, err := findAll(a.Get("source"), xpathArg(a))
			for _, el := range els {
				el.Attrib.Delete(a.Str("name"))
			}
			return root, err
		}),
		k("Remove Element Attributes", "source, xpath=.", "Removes all attributes from the specified element.", func(r *running.Runner, a *running.Bound) (any, error) {
			root, el, err := findOne(a.Get("source"), xpathArg(a))
			if err != nil {
				return nil, err
			}
			el.Attrib = pyexpr.NewDict()
			return root, nil
		}),
		k("Remove Elements Attributes", "source, xpath=.", "Removes all attributes from the specified elements.", func(r *running.Runner, a *running.Bound) (any, error) {
			root, els, err := findAll(a.Get("source"), xpathArg(a))
			for _, el := range els {
				el.Attrib = pyexpr.NewDict()
			}
			return root, err
		}),
		k("Add Element", "source, element, index=None, xpath=.", "Adds a child element to the specified element.", func(r *running.Runner, a *running.Bound) (any, error) {
			root, parent, err := findOne(a.Get("source"), xpathArg(a))
			if err != nil {
				return nil, err
			}
			child, err := xmlSource(a.Get("element"))
			if err != nil {
				return nil, err
			}
			child = child.copyDeep()
			if idx := a.Get("index"); idx != nil {
				i, err := toIndex(idx)
				if err != nil {
					return nil, err
				}
				if i < 0 {
					i += int64(len(parent.Children))
				}
				if i < 0 {
					i = 0
				}
				if i > int64(len(parent.Children)) {
					i = int64(len(parent.Children))
				}
				parent.Children = append(parent.Children[:i], append([]*Element{child}, parent.Children[i:]...)...)
			} else {
				parent.Children = append(parent.Children, child)
			}
			return root, nil
		}),
		k("Remove Element", "source, xpath=, remove_tail=False", "Removes the element matching xpath from the source structure.", func(r *running.Runner, a *running.Bound) (any, error) {
			root, el, err := findOne(a.Get("source"), xpathArg(a))
			if err != nil {
				return nil, err
			}
			if el == root {
				return nil, fail("Cannot remove root element.")
			}
			removeMatching(root, map[*Element]bool{el: true}, !running.IsTruthy(a.Get("remove_tail")))
			return root, nil
		}),
		k("Remove Elements", "source, xpath=, remove_tail=False", "Removes all elements matching xpath from the source structure.", func(r *running.Runner, a *running.Bound) (any, error) {
			root, els, err := findAll(a.Get("source"), xpathArg(a))
			if err != nil {
				return nil, err
			}
			targets := map[*Element]bool{}
			for _, el := range els {
				if el == root {
					return nil, fail("Cannot remove root element.")
				}
				targets[el] = true
			}
			removeMatching(root, targets, !running.IsTruthy(a.Get("remove_tail")))
			return root, nil
		}),
		k("Clear Element", "source, xpath=., clear_tail=False", "Clears the contents of the specified element.", func(r *running.Runner, a *running.Bound) (any, error) {
			root, el, err := findOne(a.Get("source"), xpathArg(a))
			if err != nil {
				return nil, err
			}
			tail := el.Tail
			*el = Element{Tag: el.Tag, Attrib: pyexpr.NewDict()}
			if !running.IsTruthy(a.Get("clear_tail")) {
				el.Tail = tail
			}
			return root, nil
		}),
		k("Copy Element", "source, xpath=.", "Returns a copy of the specified element.", func(r *running.Runner, a *running.Bound) (any, error) {
			_, el, err := findOne(a.Get("source"), xpathArg(a))
			if err != nil {
				return nil, err
			}
			return el.copyDeep(), nil
		}),
		k("Element To String", "source, xpath=., encoding=None", "Returns the string representation of the specified element.", func(r *running.Runner, a *running.Bound) (any, error) {
			_, el, err := findOne(a.Get("source"), xpathArg(a))
			if err != nil {
				return nil, err
			}
			s := el.toString()
			if enc := a.Get("encoding"); enc != nil {
				return []byte(s), nil
			}
			return s, nil
		}),
		k("Log Element", "source, level=INFO, xpath=.", "Logs the string representation of the specified element.", func(r *running.Runner, a *running.Bound) (any, error) {
			_, el, err := findOne(a.Get("source"), xpathArg(a))
			if err != nil {
				return nil, err
			}
			s := el.toString()
			r.Log(a.Str("level"), s, false)
			return s, nil
		}),
		k("Save Xml", "source, path, encoding=UTF-8", "Saves the given element to the specified file.", func(r *running.Runner, a *running.Bound) (any, error) {
			el, err := xmlSource(a.Get("source"))
			if err != nil {
				return nil, err
			}
			path := absPath(a.Str("path"))
			content := "<?xml version='1.0' encoding='" + a.Str("encoding") + "'?>\n" + el.toString()
			if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
				return nil, fail("%v", err)
			}
			r.Log("INFO", fmt.Sprintf("XML saved to '%s'.", path), false)
			return nil, nil
		}),
	}
}
