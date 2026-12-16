package main

import (
	"bytes"
	"encoding/json"
	"fmt"
	"html"
	"io"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/samautomateai/gorobot/internal/running"
)

const libdocUsage = `Usage: gorobot libdoc [--format json|html] [--pythonpath path] LIBRARY_OR_RESOURCE OUTPUT
       gorobot libdoc LIBRARY_OR_RESOURCE list|show [pattern]
`

func libdoc(args []string, out, stderr io.Writer) int {
	format := ""
	var pyPath []string
	for len(args) > 0 && strings.HasPrefix(args[0], "-") {
		switch {
		case (args[0] == "-f" || args[0] == "--format") && len(args) > 1:
			format, args = strings.ToLower(args[1]), args[2:]
		case (args[0] == "-P" || args[0] == "--pythonpath") && len(args) > 1:
			pyPath, args = append(pyPath, args[1]), args[2:]
		default:
			fmt.Fprint(stderr, libdocUsage)
			return 252
		}
	}
	if len(args) < 2 {
		fmt.Fprint(stderr, libdocUsage)
		return 252
	}
	name, libArgs := args[0], []any{}
	if parts := strings.Split(name, "::"); len(parts) > 1 {
		name = parts[0]
		for _, a := range parts[1:] {
			libArgs = append(libArgs, a)
		}
	}
	r := running.NewRunner(running.Options{Console: io.Discard, PythonPath: pyPath})
	defer r.Close()
	doc, err := r.Libdoc(name, libArgs)
	if err != nil {
		fmt.Fprintf(stderr, "[ ERROR ] %v\n", err)
		return 252
	}
	doc.Generated = time.Now().UTC().Format("2006-01-02T15:04:05+00:00")
	switch strings.ToLower(args[1]) {
	case "list", "show":
		pattern := "*"
		if len(args) > 2 {
			pattern = args[2]
		}
		for _, k := range doc.Keywords {
			if !running.GlobMatch(strings.ToLower(pattern), strings.ToLower(k.Name)) {
				continue
			}
			if strings.ToLower(args[1]) == "list" {
				fmt.Fprintln(out, k.Name)
				continue
			}
			reprs := make([]string, len(k.Args))
			for i, a := range k.Args {
				reprs[i] = a.Repr
			}
			fmt.Fprintf(out, "%s\n%s\nArguments: [%s]\n\n%s\n\n", k.Name, strings.Repeat("-", len(k.Name)), strings.Join(reprs, ", "), k.Doc)
		}
		return 0
	}
	path := args[1]
	if format == "" {
		format = strings.TrimPrefix(strings.ToLower(filepath.Ext(path)), ".")
	}
	var buf bytes.Buffer
	switch format {
	case "json":
		enc := json.NewEncoder(&buf)
		enc.SetIndent("", "  ")
		enc.SetEscapeHTML(false)
		err = enc.Encode(doc)
	case "html":
		writeLibdocHTML(&buf, doc)
	default:
		fmt.Fprintf(stderr, "[ ERROR ] Format must be 'JSON' or 'HTML', got '%s'.\n", format)
		return 252
	}
	if err == nil {
		err = os.WriteFile(path, buf.Bytes(), 0o644)
	}
	if err != nil {
		fmt.Fprintf(stderr, "[ ERROR ] %v\n", err)
		return 252
	}
	abs, _ := filepath.Abs(path)
	fmt.Fprintln(out, abs)
	return 0
}

func writeLibdocHTML(w io.Writer, doc *running.LibraryDoc) {
	esc := html.EscapeString
	fmt.Fprintf(w, `<!DOCTYPE html><html lang="en"><head><meta charset="utf-8"><title>%s</title><style>
body{font:14px/1.5 system-ui,sans-serif;margin:0;color:#1f2328;background:#fafafa}header{background:#24292f;color:#fff;padding:16px 24px}
main{display:grid;grid-template-columns:260px 1fr;gap:24px;padding:16px 24px}nav a{display:block;color:#0969da;text-decoration:none;padding:2px 0}
section{background:#fff;border:1px solid #d0d7de;border-radius:6px;padding:12px 16px;margin-bottom:12px}h2{margin:0 0 4px;font-size:17px}
.args{font-family:ui-monospace,monospace;color:#57606a}.doc{white-space:pre-wrap}input{width:100%%;padding:6px;margin-bottom:8px}
</style></head><body><header><h1>%s</h1><p>%s &middot; %d keywords</p></header><main><nav><input id="q" placeholder="Search keywords" oninput="f()">`,
		esc(doc.Name), esc(doc.Name), esc(strings.ToLower(doc.Type)), len(doc.Keywords))
	for _, k := range doc.Keywords {
		fmt.Fprintf(w, `<a href="#%s" data-n="%s">%s</a>`, esc(anchor(k.Name)), esc(strings.ToLower(k.Name)), esc(k.Name))
	}
	fmt.Fprint(w, `</nav><div>`)
	if doc.Doc != "" {
		fmt.Fprintf(w, `<section><h2>Introduction</h2><div class="doc">%s</div></section>`, esc(doc.Doc))
	}
	for _, k := range doc.Keywords {
		reprs := make([]string, len(k.Args))
		for i, a := range k.Args {
			reprs[i] = a.Repr
		}
		fmt.Fprintf(w, `<section id="%s" data-n="%s"><h2>%s</h2><div class="args">%s</div><div class="doc">%s</div></section>`,
			esc(anchor(k.Name)), esc(strings.ToLower(k.Name)), esc(k.Name), esc(strings.Join(reprs, ", ")), esc(k.Doc))
	}
	fmt.Fprint(w, `</div></main><script>function f(){var q=document.getElementById('q').value.toLowerCase();document.querySelectorAll('[data-n]').forEach(function(e){e.style.display=e.dataset.n.indexOf(q)<0?'none':''})}</script></body></html>`+"\n")
}

func anchor(name string) string { return strings.ReplaceAll(name, " ", "%20") }
