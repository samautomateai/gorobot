package stdlibs

import (
	"bytes"
	"encoding/base64"
	"encoding/xml"
	"fmt"
	"io"
	"math"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/samautomateai/gorobot/internal/pyexpr"
	"github.com/samautomateai/gorobot/internal/running"
)

// Remote implements Robot Framework's remote library interface (XML-RPC).
func init() {
	running.RegisterLibrary("Remote", func(r *running.Runner, args []any) (*running.Library, error) {
		uri, timeout := "http://127.0.0.1:8270", 0*time.Second
		var pos []any
		for _, a := range args {
			if s, ok := a.(string); ok && strings.HasPrefix(s, "timeout=") {
				d, err := running.ParseTime(s[8:])
				if err != nil {
					return nil, fail("%v", err)
				}
				timeout = d
				continue
			}
			if s, ok := a.(string); ok && strings.HasPrefix(s, "uri=") {
				a = s[4:]
			}
			pos = append(pos, a)
		}
		if len(pos) > 0 {
			uri = pyexpr.Str(pos[0])
		}
		if len(pos) > 1 {
			d, err := running.ParseTime(pyexpr.Str(pos[1]))
			if err != nil {
				return nil, fail("%v", err)
			}
			timeout = d
		}
		if !strings.Contains(uri, "://") {
			uri = "http://" + uri
		}
		c := &xmlrpcClient{uri: strings.TrimSuffix(uri, "/"), http: &http.Client{Timeout: timeout}}
		names, err := c.call("get_keyword_names")
		if err != nil {
			return nil, fail("Connecting remote server at %s failed: %v", uri, err)
		}
		list, ok := names.(*pyexpr.List)
		if !ok {
			return nil, fail("Remote server returned invalid keyword names.")
		}
		var kws []*running.LibKeyword
		for _, n := range list.Items {
			kws = append(kws, c.keyword(pyexpr.Str(n)))
		}
		return running.NewLibrary("Remote", false, kws), nil
	})
}

type xmlrpcClient struct {
	uri  string
	http *http.Client
}

func (c *xmlrpcClient) keyword(name string) *running.LibKeyword {
	spec := "*args, **kwargs"
	if args, err := c.call("get_keyword_arguments", name); err == nil {
		if l, ok := args.(*pyexpr.List); ok {
			var parts []string
			for _, a := range l.Items {
				if t, ok := a.(*pyexpr.List); ok && len(t.Items) == 2 {
					parts = append(parts, pyexpr.Str(t.Items[0])+"="+pyexpr.Str(t.Items[1]))
					continue
				}
				parts = append(parts, pyexpr.Str(a))
			}
			spec = strings.Join(parts, ", ")
		}
	}
	doc := ""
	if d, err := c.call("get_keyword_documentation", name); err == nil {
		doc = pyexpr.Str(d)
	}
	parsed := running.ParseLibSpec(spec)
	return k(name, spec, doc, func(r *running.Runner, a *running.Bound) (any, error) {
		var args []any
		for _, p := range parsed.Positional {
			if a.Given(p) {
				args = append(args, a.Get(p))
			}
		}
		args = append(args, a.VarArgs...)
		kwargs := pyexpr.NewDict()
		for _, p := range parsed.NamedOnly {
			if a.Given(p) {
				kwargs.Set(p, a.Get(p))
			}
		}
		if a.KwArgs != nil {
			for _, key := range a.KwArgs.Keys() {
				v, _ := a.KwArgs.Get(key)
				kwargs.Set(key, v)
			}
		}
		params := []any{name, pyexpr.NewList(args...)}
		if kwargs.Len() > 0 {
			params = append(params, kwargs)
		}
		res, err := c.call("run_keyword", params...)
		if err != nil {
			return nil, fail("Connection to remote server broken: %v", err)
		}
		d, ok := res.(*pyexpr.Dict)
		if !ok {
			return nil, fail("Invalid remote result dictionary: %s", pyexpr.Str(res))
		}
		get := func(key string) any { v, _ := d.Get(key); return v }
		if out := pyexpr.Str(get("output")); get("output") != nil && out != "" {
			for _, line := range strings.Split(out, "\n") {
				r.Log("INFO", line, false)
			}
		}
		if pyexpr.Str(get("status")) != "PASS" {
			msg := pyexpr.Str(get("error"))
			if get("error") == nil {
				msg = ""
			}
			return nil, &running.ExecError{Message: msg, Continuable: running.IsTruthy(get("continuable")), Exit: running.IsTruthy(get("fatal"))}
		}
		return get("return"), nil
	})
}

func (c *xmlrpcClient) call(method string, params ...any) (any, error) {
	var b bytes.Buffer
	b.WriteString(`<?xml version="1.0"?><methodCall><methodName>` + xmlEscape(method) + `</methodName><params>`)
	for _, p := range params {
		b.WriteString("<param>")
		writeValue(&b, p)
		b.WriteString("</param>")
	}
	b.WriteString("</params></methodCall>")
	resp, err := c.http.Post(c.uri, "text/xml", &b)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	body, err := io.ReadAll(resp.Body)
	if err != nil {
		return nil, err
	}
	return parseResponse(body)
}

func xmlEscape(s string) string {
	var b bytes.Buffer
	xml.EscapeText(&b, []byte(s))
	return b.String()
}

func writeValue(b *bytes.Buffer, v any) {
	b.WriteString("<value>")
	switch x := v.(type) {
	case nil:
		b.WriteString("<string></string>")
	case bool:
		if x {
			b.WriteString("<boolean>1</boolean>")
		} else {
			b.WriteString("<boolean>0</boolean>")
		}
	case int64:
		if x > math.MaxInt32 || x < math.MinInt32 {
			b.WriteString("<string>" + strconv.FormatInt(x, 10) + "</string>")
		} else {
			b.WriteString("<int>" + strconv.FormatInt(x, 10) + "</int>")
		}
	case float64:
		b.WriteString("<double>" + strconv.FormatFloat(x, 'g', -1, 64) + "</double>")
	case []byte:
		b.WriteString("<base64>" + base64.StdEncoding.EncodeToString(x) + "</base64>")
	case *pyexpr.List:
		b.WriteString("<array><data>")
		for _, it := range x.Items {
			writeValue(b, it)
		}
		b.WriteString("</data></array>")
	case *pyexpr.Dict:
		b.WriteString("<struct>")
		for _, key := range x.Keys() {
			val, _ := x.Get(key)
			b.WriteString("<member><name>" + xmlEscape(pyexpr.Str(key)) + "</name>")
			writeValue(b, val)
			b.WriteString("</member>")
		}
		b.WriteString("</struct>")
	default:
		b.WriteString("<string>" + xmlEscape(pyexpr.Str(v)) + "</string>")
	}
	b.WriteString("</value>")
}

type xnode struct {
	XMLName  xml.Name
	Content  string  `xml:",chardata"`
	Children []xnode `xml:",any"`
}

func parseResponse(body []byte) (any, error) {
	var root xnode
	if err := xml.Unmarshal(body, &root); err != nil {
		return nil, err
	}
	if root.XMLName.Local != "methodResponse" || len(root.Children) == 0 {
		return nil, fmt.Errorf("invalid XML-RPC response")
	}
	first := root.Children[0]
	if first.XMLName.Local == "fault" && len(first.Children) > 0 {
		v := decodeValue(first.Children[0])
		if d, ok := v.(*pyexpr.Dict); ok {
			msg, _ := d.Get("faultString")
			return nil, fmt.Errorf("%s", pyexpr.Str(msg))
		}
		return nil, fmt.Errorf("remote fault")
	}
	if len(first.Children) == 0 || len(first.Children[0].Children) == 0 {
		return nil, nil
	}
	return decodeValue(first.Children[0].Children[0]), nil
}

func decodeValue(n xnode) any {
	if n.XMLName.Local != "value" {
		return nil
	}
	if len(n.Children) == 0 {
		return n.Content
	}
	c := n.Children[0]
	text := strings.TrimSpace(c.Content)
	switch c.XMLName.Local {
	case "string":
		return c.Content
	case "int", "i4", "i8":
		v, _ := strconv.ParseInt(text, 10, 64)
		return v
	case "boolean":
		return text == "1"
	case "double":
		f, _ := strconv.ParseFloat(text, 64)
		return f
	case "base64":
		data, _ := base64.StdEncoding.DecodeString(text)
		return data
	case "nil":
		return nil
	case "array":
		var items []any
		if len(c.Children) > 0 {
			for _, v := range c.Children[0].Children {
				items = append(items, decodeValue(v))
			}
		}
		return pyexpr.NewList(items...)
	case "struct":
		d := pyexpr.NewDict()
		type kv struct {
			k string
			v any
		}
		var pairs []kv
		for _, m := range c.Children {
			var name string
			var val any
			for _, part := range m.Children {
				switch part.XMLName.Local {
				case "name":
					name = part.Content
				case "value":
					val = decodeValue(part)
				}
			}
			pairs = append(pairs, kv{name, val})
		}
		for _, p := range pairs {
			d.Set(p.k, p.v)
		}
		return d
	}
	return c.Content
}
