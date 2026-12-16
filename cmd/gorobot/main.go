package main

import (
	"encoding/json"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"github.com/samautomateai/gorobot/internal/output"
	"github.com/samautomateai/gorobot/internal/running"
	_ "github.com/samautomateai/gorobot/internal/stdlibs"
	"github.com/samautomateai/gorobot/internal/syntax"
)

const usage = `Usage: gorobot --version
       gorobot parse FILE
       gorobot run [options] PATH...
       gorobot rebot [options] OUTPUT.xml...
       gorobot libdoc [options] LIBRARY_OR_RESOURCE OUTPUT|list|show

Run options:
  -t --test name *        Select tests by name or long name (glob).
  -s --suite name *       Select suites by name or long name (glob).
  -i --include tag *      Select tests by tag pattern (AND/OR/NOT, wildcards).
  -e --exclude tag *      Exclude tests by tag pattern.
  -v --variable name:value *  Set a global variable.
  -d --outputdir dir      Output directory (default: current directory).
  -o --output file        Output XML file, NONE to disable (default: output.xml).
  -l --log file           HTML log file, NONE to disable (default: log.html).
  -r --report file        HTML report file, NONE to disable (default: report.html).
  -L --loglevel level     Log level threshold (TRACE, DEBUG, INFO, WARN, NONE).
  -N --name name          Override the top-level suite name.
  -F --extension ext      Parse only files with this extension (default: robot).
  -X --exitonfailure      Stop execution after the first failed test.
     --dryrun             Validate keywords and arguments without running library keywords.
  -R --rerunfailed xml    Select tests that failed in an earlier output.xml.
     --variablefile file[;args]  Read global variables from a JSON, Python or YAML file.
  -A --argumentfile file  Read options and paths from a file (one per line).
     --listener name[:args] *  Python listener class, module or path.
     --processes n        Run child suites concurrently in n workers.
  --language lang *       Additional language for parsing (code or name).
  -P --pythonpath path *  Additional locations for Python keyword libraries.
  -x --xunit file         xUnit compatible result file.
  -G --settag tag *       Add tag to all executed tests.
  -D --doc text           Top-level suite documentation.
  -M --metadata name:value *  Top-level suite metadata.
     --randomize all|suites|tests|none[:seed]  Randomize execution order.
     --console type       verbose (default), dotted, quiet or none.
     --dotted / --quiet   Shortcuts for --console dotted / quiet.
     --nostatusrc         Always return zero on test failures.

Rebot options: -d, -o (default NONE), -l, -r, -N as above.
     --skip tag *         Skip tests matching the tag pattern.
     --skiponfailure tag *  Mark failed tests matching the tag pattern skipped.
     --rpa / --norpa      Force task or test terminology.
  -W --consolewidth n     Console width (default: 78).
  -C --consolecolors on|off  Console colours (default: off).
`

func run(args []string, out, stderr io.Writer) int {
	if len(args) == 1 && args[0] == "--version" {
		fmt.Fprintln(out, "GoRobot 0.0.1-dev (RF target 7.5.1)")
		return 0
	}
	if len(args) == 2 && args[0] == "parse" {
		return parse(args[1], out, stderr)
	}
	if len(args) >= 1 && args[0] == "run" {
		return execute(args[1:], out, stderr)
	}
	if len(args) >= 1 && args[0] == "rebot" {
		return rebot(args[1:], out, stderr)
	}
	if len(args) >= 1 && args[0] == "libdoc" {
		return libdoc(args[1:], out, stderr)
	}
	fmt.Fprint(stderr, usage)
	return 2
}

func parse(path string, out, stderr io.Writer) int {
	raw, err := os.ReadFile(path)
	if err == nil {
		var doc syntax.Document
		doc, err = syntax.Parse(string(raw))
		if err == nil {
			var model syntax.Model
			model, err = syntax.BuildModel(doc)
			if err == nil {
				enc := json.NewEncoder(out)
				enc.SetIndent("", "  ")
				err = enc.Encode(model)
			}
		}
	}
	if err != nil {
		fmt.Fprintln(stderr, err)
		return 1
	}
	return 0
}

type runConfig struct {
	opts      running.Options
	outputDir string
	languages []string
	output    string
	log       string
	report    string
	name      string
	exts      []string
	rpa       *bool
	width     int
	colors    bool
	paths     []string
	rerun     string
	varFiles  []string
	xunit     string
	console   string
	noRC      bool
}

// expandArgumentFiles replaces -A/--argumentfile options with file contents.
func expandArgumentFiles(args []string) ([]string, error) {
	var out []string
	for i := 0; i < len(args); i++ {
		a := args[i]
		name, value, inline := strings.Cut(a, "=")
		if (a == "-A" || a == "--argumentfile") && i+1 < len(args) {
			i++
			value, inline = args[i], true
			name = "--argumentfile"
		}
		if !inline || name != "--argumentfile" {
			out = append(out, a)
			continue
		}
		data, err := os.ReadFile(value)
		if err != nil {
			return nil, fmt.Errorf("opening argument file '%s' failed: %v", value, err)
		}
		for _, line := range strings.Split(strings.ReplaceAll(string(data), "\r\n", "\n"), "\n") {
			line = strings.TrimSpace(line)
			if line == "" || strings.HasPrefix(line, "#") {
				continue
			}
			if strings.HasPrefix(line, "-") {
				opt, rest, found := strings.Cut(line, " ")
				if !found {
					opt, rest, found = strings.Cut(line, "\t")
				}
				out = append(out, opt)
				if found && strings.TrimSpace(rest) != "" {
					out = append(out, strings.TrimSpace(rest))
				}
				continue
			}
			out = append(out, line)
		}
	}
	return out, nil
}

func parseArgs(args []string) (*runConfig, error) {
	args, err := expandArgumentFiles(args)
	if err != nil {
		return nil, err
	}
	c := &runConfig{output: "output.xml", log: "log.html", report: "report.html", width: 78, console: "verbose"}
	takes := map[string]bool{"-t": true, "--test": true, "--task": true, "-s": true, "--suite": true, "-i": true, "--include": true,
		"-e": true, "--exclude": true, "-v": true, "--variable": true, "-d": true, "--outputdir": true, "-o": true, "--output": true, "-l": true, "--log": true, "-r": true, "--report": true,
		"-L": true, "--loglevel": true, "-N": true, "--name": true, "-F": true, "--extension": true, "--skip": true,
		"--skiponfailure": true, "-P": true, "--pythonpath": true, "-x": true, "--xunit": true, "-G": true, "--settag": true,
		"-D": true, "--doc": true, "--listener": true, "--processes": true, "-M": true, "--metadata": true, "--randomize": true, "--console": true, "-R": true, "--rerunfailed": true, "--variablefile": true, "-W": true, "--consolewidth": true, "-C": true, "--consolecolors": true, "--language": true, "--maxerrorlines": true}
	for i := 0; i < len(args); i++ {
		a := args[i]
		if !strings.HasPrefix(a, "-") || a == "-" {
			c.paths = append(c.paths, args[i:]...)
			break
		}
		if a == "--" {
			c.paths = append(c.paths, args[i+1:]...)
			break
		}
		name, value, inline := strings.Cut(a, "=")
		if !strings.HasPrefix(name, "--") {
			inline = false
			name = a
		}
		if takes[name] && !inline {
			if i+1 >= len(args) {
				return nil, fmt.Errorf("option %s requires an argument", name)
			}
			i++
			value = args[i]
		}
		switch name {
		case "-t", "--test", "--task":
			c.opts.Tests = append(c.opts.Tests, value)
		case "-s", "--suite":
			c.opts.Suites = append(c.opts.Suites, value)
		case "-i", "--include":
			c.opts.Include = append(c.opts.Include, value)
		case "-e", "--exclude":
			c.opts.Exclude = append(c.opts.Exclude, value)
		case "-v", "--variable":
			if !strings.Contains(value, ":") {
				return nil, fmt.Errorf("invalid variable '%s': expected format 'name:value'", value)
			}
			c.opts.Variables = append(c.opts.Variables, value)
		case "-d", "--outputdir":
			c.outputDir = value
		case "-o", "--output":
			c.output = value
		case "-l", "--log":
			c.log = value
		case "-r", "--report":
			c.report = value
		case "-L", "--loglevel":
			c.opts.LogLevel = value
		case "-N", "--name":
			c.name = value
		case "-F", "--extension":
			for _, e := range strings.Split(value, ":") {
				c.exts = append(c.exts, "."+strings.TrimPrefix(e, "."))
			}
		case "-X", "--exitonfailure":
			c.opts.ExitOnFailure = true
		case "--dryrun":
			c.opts.DryRun = true
		case "--maxerrorlines":
			if strings.EqualFold(value, "NONE") {
				running.MaxErrorLines = 0
			} else if n, err := strconv.Atoi(value); err != nil || n < 10 {
				//lint:ignore ST1005 Robot Framework's error message
				return nil, fmt.Errorf("Invalid value for option '--maxerrorlines': Expected integer greater than 10, got %s.", value)
			} else {
				running.MaxErrorLines = n
			}
		case "-R", "--rerunfailed":
			c.rerun = value
		case "--variablefile":
			c.varFiles = append(c.varFiles, value)
		case "-P", "--pythonpath":
			c.opts.PythonPath = append(c.opts.PythonPath, value)
		case "-x", "--xunit":
			c.xunit = value
		case "-G", "--settag":
			c.opts.SetTags = append(c.opts.SetTags, value)
		case "-D", "--doc":
			c.opts.Doc = value
		case "-M", "--metadata":
			k, v, _ := strings.Cut(value, ":")
			c.opts.Metadata = append(c.opts.Metadata, [2]string{k, v})
		case "--randomize":
			c.opts.Randomize = value
		case "--console":
			c.console = strings.ToLower(value)
		case "--dotted", "--quiet":
			c.console = name[2:]
		case "--nostatusrc":
			c.noRC = true
		case "--processes":
			if _, err := fmt.Sscan(value, &c.opts.Processes); err != nil || c.opts.Processes < 1 {
				return nil, fmt.Errorf("invalid process count '%s'", value)
			}
		case "--listener":
			c.opts.Listeners = append(c.opts.Listeners, value)
		case "--skip":
			c.opts.Skip = append(c.opts.Skip, value)
		case "--skiponfailure":
			c.opts.SkipOnFailure = append(c.opts.SkipOnFailure, value)
		case "--language":
			c.languages = append(c.languages, value)
		case "--rpa", "--norpa":
			v := name == "--rpa"
			c.rpa = &v
		case "-W", "--consolewidth":
			if _, err := fmt.Sscan(value, &c.width); err != nil {
				return nil, fmt.Errorf("invalid console width '%s'", value)
			}
		case "-C", "--consolecolors":
			c.colors = strings.EqualFold(value, "on") || strings.EqualFold(value, "force") || strings.EqualFold(value, "ansi")
		default:
			return nil, fmt.Errorf("option '%s' not recognized", a)
		}
	}
	if len(c.paths) == 0 {
		return nil, fmt.Errorf("expected at least 1 argument, got 0")
	}
	return c, nil
}

func execute(args []string, out, stderr io.Writer) int {
	c, err := parseArgs(args)
	if err != nil {
		fmt.Fprintf(stderr, "[ ERROR ] %v\n\nTry --help for usage information.\n", err)
		return 252
	}
	if err := syntax.Active.Reset(c.languages...); err != nil {
		fmt.Fprintf(stderr, "[ ERROR ] Invalid value for option '--language': %v\n\nTry --help for usage information.\n", err)
		return 252
	}
	outDir := c.outputDir
	if outDir == "" {
		outDir, _ = os.Getwd()
	}
	outDir, _ = filepath.Abs(outDir)
	if c.rerun != "" && !strings.EqualFold(c.rerun, "NONE") {
		failed, err := failedFrom(c.rerun)
		if err != nil {
			fmt.Fprintf(stderr, "[ ERROR ] Collecting failed tests from '%s' failed: %v\n\nTry --help for usage information.\n", c.rerun, err)
			return 252
		}
		if len(failed) == 0 {
			fmt.Fprintf(stderr, "[ ERROR ] Collecting failed tests from '%s' failed: All tests passed.\n\nTry --help for usage information.\n", c.rerun)
			return 252
		}
		c.opts.Tests = append(c.opts.Tests, failed...)
	}
	for _, vf := range c.varFiles {
		path, _, _ := strings.Cut(vf, ";")
		if _, err := os.Stat(path); err != nil {
			fmt.Fprintf(stderr, "[ ERROR ] Variable file '%s' does not exist.\n\nTry --help for usage information.\n", path)
			return 252
		}
		c.opts.VariableFiles = append(c.opts.VariableFiles, vf)
	}
	suite, err := running.Build(c.paths, running.BuildOptions{Extensions: c.exts, Name: c.name, RPA: c.rpa})
	if err != nil {
		fmt.Fprintf(stderr, "[ ERROR ] %v\n\nTry --help for usage information.\n", err)
		return 252
	}
	console := output.NewConsole(out, stderr, c.width)
	console.Colors = c.colors
	console.Mode = c.console
	c.opts.Console = out
	c.opts.Listener = console
	c.opts.OutputDir = outDir
	c.opts.ResultFiles = map[string]string{}
	for name, value := range map[string]string{"OUTPUT FILE": c.output, "LOG FILE": c.log, "REPORT FILE": c.report, "DEBUG FILE": ""} {
		path := resolveOut(value, outDir)
		if path == "" {
			path = "NONE"
		} else if abs, err := filepath.Abs(path); err == nil {
			path = abs
		}
		c.opts.ResultFiles[name] = path
	}
	r := running.NewRunner(c.opts)
	result := r.Run(suite)
	if result.Stats().Total() == 0 && (len(c.opts.Include) > 0 || len(c.opts.Exclude) > 0 || len(c.opts.Tests) > 0 || len(c.opts.Suites) > 0) {
		fmt.Fprintf(stderr, "[ ERROR ] Suite '%s' contains no tests matching the given criteria.\n\nTry --help for usage information.\n", suite.Name)
		return 252
	}
	now := time.Now()
	logPath := resolveOut(c.log, outDir)
	writers := []struct {
		label, name string
		write       func(io.Writer) error
	}{
		{"Output", c.output, func(w io.Writer) error { return output.WriteXML(w, result, r.Errors(), now) }},
		{"Log", c.log, func(w io.Writer) error { return output.WriteLog(w, result, r.Errors(), now) }},
		{"Report", c.report, func(w io.Writer) error {
			link := ""
			if logPath != "" {
				reportPath := resolveOut(c.report, outDir)
				if rel, err := filepath.Rel(filepath.Dir(reportPath), logPath); err == nil {
					link = filepath.ToSlash(rel)
				}
			}
			return output.WriteReport(w, result, link, now)
		}},
	}
	writers = append(writers, struct {
		label, name string
		write       func(io.Writer) error
	}{"XUnit", c.xunit, func(w io.Writer) error { return output.WriteXUnit(w, result) }})
	for _, wr := range writers {
		path := resolveOut(wr.name, outDir)
		if path == "" {
			continue
		}
		if err := writeFile(path, wr.write); err != nil {
			fmt.Fprintf(stderr, "[ ERROR ] Writing %s file '%s' failed: %v\n", strings.ToLower(wr.label), path, err)
			r.Finish()
			return 252
		}
		fmt.Fprintf(out, "%-8s %s\n", wr.label+":", path)
		r.OutputWritten(strings.ToLower(wr.label), path)
	}
	r.Finish()
	// ExecutionResult.return_code: the number of failed tests.
	failed := result.FailedAfterTeardowns()
	if c.noRC {
		failed = 0
	}
	if failed > 250 {
		failed = 250
	}
	return failed
}

func main() { os.Exit(run(os.Args[1:], os.Stdout, os.Stderr)) }

// failedTeardowns counts suites whose teardown failed; Robot Framework 7.5
// includes them in the return code because tests no longer fail with them.
func resolveOut(name, dir string) string {
	if name == "" || strings.EqualFold(name, "NONE") {
		return ""
	}
	if !filepath.IsAbs(name) {
		return filepath.Join(dir, name)
	}
	return name
}

func writeFile(path string, write func(io.Writer) error) error {
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return err
	}
	f, err := os.Create(path)
	if err != nil {
		return err
	}
	err = write(f)
	if cerr := f.Close(); err == nil {
		err = cerr
	}
	return err
}

func failedFrom(path string) ([]string, error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	res, _, err := output.ReadXML(f)
	if err != nil {
		return nil, err
	}
	var out []string
	for _, name := range output.FailedTests(res) {
		out = append(out, escapeGlob(name))
	}
	return out, nil
}

func escapeGlob(s string) string {
	var b strings.Builder
	for _, r := range s {
		switch r {
		case '*', '?', '[', ']':
			b.WriteString("[" + string(r) + "]")
		default:
			b.WriteRune(r)
		}
	}
	return b.String()
}

func rebot(args []string, out, stderr io.Writer) int {
	c, err := parseArgs(args)
	if err != nil {
		fmt.Fprintf(stderr, "[ ERROR ] %v\n\nTry --help for usage information.\n", err)
		return 252
	}
	if !containsArg(args, "-o", "--output") {
		c.output = "NONE"
	}
	outDir := c.outputDir
	if outDir == "" {
		outDir, _ = os.Getwd()
	}
	outDir, _ = filepath.Abs(outDir)
	var suites []*running.SuiteResult
	var errs running.Errors
	for _, p := range c.paths {
		f, err := os.Open(p)
		if err != nil {
			fmt.Fprintf(stderr, "[ ERROR ] Reading XML source '%s' failed: %v\n", p, err)
			return 252
		}
		s, e, err := output.ReadXML(f)
		f.Close()
		if err != nil {
			fmt.Fprintf(stderr, "[ ERROR ] Reading XML source '%s' failed: %v\n", p, err)
			return 252
		}
		suites = append(suites, s)
		errs = append(errs, e...)
	}
	result := suites[0]
	if len(suites) > 1 {
		result = output.Combine(c.name, suites)
	} else if c.name != "" {
		result.Name = c.name
	}
	now := time.Now()
	logPath := resolveOut(c.log, outDir)
	reportPath := resolveOut(c.report, outDir)
	link := ""
	if logPath != "" && reportPath != "" {
		if rel, err := filepath.Rel(filepath.Dir(reportPath), logPath); err == nil {
			link = filepath.ToSlash(rel)
		}
	}
	writers := []struct {
		label, path string
		write       func(io.Writer) error
	}{
		{"Output", resolveOut(c.output, outDir), func(w io.Writer) error { return output.WriteXML(w, result, errs, now) }},
		{"Log", logPath, func(w io.Writer) error { return output.WriteLog(w, result, errs, now) }},
		{"Report", reportPath, func(w io.Writer) error { return output.WriteReport(w, result, link, now) }},
	}
	for _, wr := range writers {
		if wr.path == "" {
			continue
		}
		if err := writeFile(wr.path, wr.write); err != nil {
			fmt.Fprintf(stderr, "[ ERROR ] Writing %s file '%s' failed: %v\n", strings.ToLower(wr.label), wr.path, err)
			return 252
		}
		fmt.Fprintf(out, "%-8s %s\n", wr.label+":", wr.path)
	}
	failed := result.FailedAfterTeardowns()
	if failed > 250 {
		failed = 250
	}
	return failed
}

func containsArg(args []string, names ...string) bool {
	for _, a := range args {
		for _, n := range names {
			if a == n || strings.HasPrefix(a, n+"=") {
				return true
			}
		}
	}
	return false
}
