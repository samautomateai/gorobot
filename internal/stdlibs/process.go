package stdlibs

import (
	"bytes"
	"context"
	"os"
	"os/exec"
	"runtime"
	"strconv"
	"strings"
	"sync"
	"syscall"
	"time"

	"github.com/samautomateai/gorobot/internal/pyexpr"
	"github.com/samautomateai/gorobot/internal/running"
)

type proc struct {
	cmd     *exec.Cmd
	stdout  *bytes.Buffer
	stderr  *bytes.Buffer
	done    chan struct{}
	result  *pyexpr.Dict
	alias   string
	outPath string
	errPath string
}

type processLib struct {
	mu      sync.Mutex
	procs   []*proc
	current *proc
}

func init() {
	running.RegisterLibrary("Process", func(r *running.Runner, args []any) (*running.Library, error) {
		return running.NewLibrary("Process", true, (&processLib{}).keywords()), nil
	})
}

// splitCommandLine mirrors shlex.split (POSIX mode).
func splitCommandLine(s string) ([]string, error) {
	var out []string
	var cur strings.Builder
	inWord := false
	quote := rune(0)
	escape := false
	for _, r := range s {
		switch {
		case escape:
			cur.WriteRune(r)
			escape = false
		case r == '\\' && quote != '\'':
			escape = true
			inWord = true
		case quote != 0:
			if r == quote {
				quote = 0
			} else {
				cur.WriteRune(r)
			}
		case r == '"' || r == '\'':
			quote = r
			inWord = true
		case r == ' ' || r == '\t' || r == '\n':
			if inWord {
				out = append(out, cur.String())
				cur.Reset()
				inWord = false
			}
		default:
			cur.WriteRune(r)
			inWord = true
		}
	}
	if quote != 0 {
		return nil, fail("ValueError: No closing quotation")
	}
	if inWord {
		out = append(out, cur.String())
	}
	return out, nil
}

func (l *processLib) start(r *running.Runner, a *running.Bound) (*proc, error) {
	command := a.Str("command")
	var args []string
	for _, v := range a.VarArgs {
		args = append(args, pyexpr.Str(v))
	}
	conf := map[string]any{}
	if a.KwArgs != nil {
		for _, key := range a.KwArgs.Keys() {
			v, _ := a.KwArgs.Get(key)
			conf[pyexpr.Str(key)] = v
		}
	}
	shell := running.IsTruthy(conf["shell"])
	var cmd *exec.Cmd
	if shell {
		full := strings.Join(append([]string{command}, args...), " ")
		if runtime.GOOS == "windows" {
			cmd = exec.Command("cmd", "/c", full)
		} else {
			cmd = exec.Command("sh", "-c", full)
		}
	} else {
		cmd = exec.Command(command, args...)
	}
	if cwd, ok := conf["cwd"]; ok {
		cmd.Dir = pyexpr.Str(cwd)
	}
	env := os.Environ()
	if e, ok := conf["env"].(*pyexpr.Dict); ok {
		env = nil
		for _, key := range e.Keys() {
			v, _ := e.Get(key)
			env = append(env, pyexpr.Str(key)+"="+pyexpr.Str(v))
		}
	}
	for key, v := range conf {
		if strings.HasPrefix(key, "env:") {
			env = append(env, key[4:]+"="+pyexpr.Str(v))
		}
	}
	cmd.Env = env
	p := &proc{cmd: cmd, stdout: &bytes.Buffer{}, stderr: &bytes.Buffer{}, done: make(chan struct{})}
	cmd.Stdout = p.stdout
	if s, ok := conf["stderr"]; ok && strings.EqualFold(pyexpr.Str(s), "STDOUT") {
		cmd.Stderr = p.stdout
	} else {
		cmd.Stderr = p.stderr
	}
	if s, ok := conf["stdout"]; ok && pyexpr.Str(s) != "" && !strings.EqualFold(pyexpr.Str(s), "PIPE") {
		p.outPath = pyexpr.Str(s)
	}
	if s, ok := conf["stderr"]; ok && pyexpr.Str(s) != "" && !strings.EqualFold(pyexpr.Str(s), "PIPE") && !strings.EqualFold(pyexpr.Str(s), "STDOUT") {
		p.errPath = pyexpr.Str(s)
	}
	if in, ok := conf["stdin"]; ok && !strings.EqualFold(pyexpr.Str(in), "NONE") && !strings.EqualFold(pyexpr.Str(in), "PIPE") {
		cmd.Stdin = strings.NewReader(pyexpr.Str(in))
	}
	if alias, ok := conf["alias"]; ok {
		p.alias = pyexpr.Str(alias)
	}
	r.Log("INFO", "Starting process:\n"+strings.Join(append([]string{command}, args...), " "), false)
	if err := cmd.Start(); err != nil {
		return nil, fail("FileNotFoundError: [Errno 2] No such file or directory: '%s'", command)
	}
	go func() {
		_ = cmd.Wait()
		close(p.done)
	}()
	l.mu.Lock()
	l.procs = append(l.procs, p)
	l.current = p
	l.mu.Unlock()
	return p, nil
}

func (p *proc) finish() *pyexpr.Dict {
	if p.result != nil {
		return p.result
	}
	<-p.done
	rc := int64(p.cmd.ProcessState.ExitCode())
	if rc == -1 {
		rc = -9
	}
	clean := func(b *bytes.Buffer) string {
		return strings.TrimSuffix(strings.ReplaceAll(b.String(), "\r\n", "\n"), "\n")
	}
	d := pyexpr.NewDict()
	d.Dot = true
	d.Set("rc", rc)
	d.Set("stdout", clean(p.stdout))
	d.Set("stderr", clean(p.stderr))
	d.Set("stdout_path", nil)
	d.Set("stderr_path", nil)
	if p.outPath != "" {
		os.WriteFile(p.outPath, p.stdout.Bytes(), 0o644)
		d.Set("stdout_path", p.outPath)
	}
	if p.errPath != "" {
		os.WriteFile(p.errPath, p.stderr.Bytes(), 0o644)
		d.Set("stderr_path", p.errPath)
	}
	p.result = d
	return d
}

func (p *proc) running() bool {
	select {
	case <-p.done:
		return false
	default:
		return true
	}
}

func (l *processLib) find(handle any) (*proc, error) {
	l.mu.Lock()
	defer l.mu.Unlock()
	if handle == nil || pyexpr.Str(handle) == "" {
		if l.current == nil {
			return nil, fail("No active process.")
		}
		return l.current, nil
	}
	h := pyexpr.Str(handle)
	for _, p := range l.procs {
		if p.alias == h {
			return p, nil
		}
	}
	return nil, fail("Non-existing index or alias '%s'.", h)
}

func (l *processLib) terminate(p *proc, kill bool) {
	if !p.running() {
		return
	}
	if kill || runtime.GOOS == "windows" {
		p.cmd.Process.Kill()
	} else {
		p.cmd.Process.Signal(os.Interrupt)
		select {
		case <-p.done:
			return
		case <-time.After(3 * time.Second):
			p.cmd.Process.Kill()
		}
	}
	<-p.done
}

func (l *processLib) wait(r *running.Runner, p *proc, timeout, onTimeout string) (any, error) {
	if timeout != "" && !strings.EqualFold(timeout, "NONE") {
		d, err := running.ParseTime(timeout)
		if err != nil {
			return nil, fail("%v", err)
		}
		ctx, cancel := context.WithTimeout(context.Background(), d)
		defer cancel()
		select {
		case <-p.done:
		case <-ctx.Done():
			r.Log("INFO", "Process did not complete in "+running.SecsToTimestr(d)+".", false)
			switch strings.ToLower(onTimeout) {
			case "continue":
				return nil, nil
			case "kill":
				l.terminate(p, true)
			default:
				l.terminate(p, false)
			}
		}
	}
	res := p.finish()
	rc, _ := res.Get("rc")
	r.Log("INFO", "Process completed.", false)
	r.Log("INFO", "Process rc: "+pyexpr.Str(rc), false)
	return res, nil
}

func kwStr(a *running.Bound, key, def string) string {
	if a.KwArgs != nil {
		if v, ok := a.KwArgs.Get(key); ok {
			return pyexpr.Str(v)
		}
	}
	return def
}

func (l *processLib) keywords() []*running.LibKeyword {
	return []*running.LibKeyword{
		k("Run Process", "command, *arguments, **configuration", "Runs a process and waits for it to complete.", func(r *running.Runner, a *running.Bound) (any, error) {
			p, err := l.start(r, a)
			if err != nil {
				return nil, err
			}
			return l.wait(r, p, kwStr(a, "timeout", ""), kwStr(a, "on_timeout", "terminate"))
		}),
		k("Start Process", "command, *arguments, **configuration", "Starts a new process on background.", func(r *running.Runner, a *running.Bound) (any, error) {
			p, err := l.start(r, a)
			if err != nil {
				return nil, err
			}
			return int64(p.cmd.Process.Pid), nil
		}),
		k("Wait For Process", "handle=None, timeout=None, on_timeout=continue", "Waits for the process to complete or to reach the given timeout.", func(r *running.Runner, a *running.Bound) (any, error) {
			p, err := l.find(a.Get("handle"))
			if err != nil {
				return nil, err
			}
			return l.wait(r, p, optStr(a.Get("timeout")), a.Str("on_timeout"))
		}),
		k("Terminate Process", "handle=None, kill=False", "Stops the process gracefully or forcefully.", func(r *running.Runner, a *running.Bound) (any, error) {
			p, err := l.find(a.Get("handle"))
			if err != nil {
				return nil, err
			}
			l.terminate(p, running.IsTruthy(a.Get("kill")))
			return p.finish(), nil
		}),
		k("Terminate All Processes", "kill=False", "Terminates all still running processes started by this library.", func(r *running.Runner, a *running.Bound) (any, error) {
			for _, p := range l.procs {
				l.terminate(p, running.IsTruthy(a.Get("kill")))
			}
			return nil, nil
		}),
		k("Is Process Running", "handle=None", "Checks is the process running or not.", func(r *running.Runner, a *running.Bound) (any, error) {
			p, err := l.find(a.Get("handle"))
			if err != nil {
				return nil, err
			}
			return p.running(), nil
		}),
		k("Process Should Be Running", "handle=None, error_message=Process is not running.", "Verifies that the process is running.", func(r *running.Runner, a *running.Bound) (any, error) {
			p, err := l.find(a.Get("handle"))
			if err != nil {
				return nil, err
			}
			if !p.running() {
				return nil, fail("%s", a.Str("error_message"))
			}
			return nil, nil
		}),
		k("Process Should Be Stopped", "handle=None, error_message=Process is running.", "Verifies that the process is not running.", func(r *running.Runner, a *running.Bound) (any, error) {
			p, err := l.find(a.Get("handle"))
			if err != nil {
				return nil, err
			}
			if p.running() {
				return nil, fail("%s", a.Str("error_message"))
			}
			return nil, nil
		}),
		k("Get Process Result", "handle=None, rc=False, stdout=False, stderr=False, stdout_path=False, stderr_path=False", "Returns the specified result object or some of its attributes.", func(r *running.Runner, a *running.Bound) (any, error) {
			p, err := l.find(a.Get("handle"))
			if err != nil {
				return nil, err
			}
			if p.running() {
				return nil, fail("Getting results of unfinished processes is not supported.")
			}
			res := p.finish()
			var picked []any
			for _, key := range []string{"rc", "stdout", "stderr", "stdout_path", "stderr_path"} {
				if running.IsTruthy(a.Get(key)) {
					v, _ := res.Get(key)
					picked = append(picked, v)
				}
			}
			switch len(picked) {
			case 0:
				return res, nil
			case 1:
				return picked[0], nil
			}
			return pyexpr.NewList(picked...), nil
		}),
		k("Get Process Id", "handle=None", "Returns the process ID (pid) of the process as an integer.", func(r *running.Runner, a *running.Bound) (any, error) {
			p, err := l.find(a.Get("handle"))
			if err != nil {
				return nil, err
			}
			return int64(p.cmd.Process.Pid), nil
		}),
		k("Switch Process", "handle", "Makes the specified process the current active process.", func(r *running.Runner, a *running.Bound) (any, error) {
			p, err := l.find(a.Get("handle"))
			if err != nil {
				return nil, err
			}
			l.current = p
			return nil, nil
		}),
		k("Get Process Object", "handle=None", "Return the underlying process object.", func(r *running.Runner, a *running.Bound) (any, error) {
			pr, err := l.find(a.Get("handle"))
			if err != nil {
				return nil, err
			}
			d := pyexpr.NewDict()
			d.Dot = true
			d.Set("pid", int64(pr.cmd.Process.Pid))
			d.Set("args", strings.Join(pr.cmd.Args, " "))
			if !pr.running() {
				d.Set("returncode", int64(pr.cmd.ProcessState.ExitCode()))
			} else {
				d.Set("returncode", nil)
			}
			return d, nil
		}),
		k("Send Signal To Process", "signal, handle=None, group=False", "Sends the given signal to the specified process.", func(r *running.Runner, a *running.Bound) (any, error) {
			pr, err := l.find(a.Get("handle"))
			if err != nil {
				return nil, err
			}
			sig, err := parseSignal(a.Get("signal"))
			if err != nil {
				return nil, err
			}
			if err := pr.cmd.Process.Signal(sig); err != nil {
				return nil, fail("Sending signal failed: %v", err)
			}
			return nil, nil
		}),
		k("Split Command Line", "args, escaping=False", "Splits command line string into a list of arguments.", func(r *running.Runner, a *running.Bound) (any, error) {
			parts, err := splitCommandLine(a.Str("args"))
			if err != nil {
				return nil, err
			}
			items := make([]any, len(parts))
			for i, p := range parts {
				items[i] = p
			}
			return pyexpr.NewList(items...), nil
		}),
		k("Join Command Line", "*args", "Joins arguments into one command line string.", func(r *running.Runner, a *running.Bound) (any, error) {
			var parts []string
			for _, v := range a.VarArgs {
				if l, ok := v.(*pyexpr.List); ok {
					for _, it := range l.Items {
						parts = append(parts, quoteArg(pyexpr.Str(it)))
					}
					continue
				}
				parts = append(parts, quoteArg(pyexpr.Str(v)))
			}
			return strings.Join(parts, " "), nil
		}),
	}
}

func quoteArg(s string) string {
	if s == "" {
		return `""`
	}
	if strings.ContainsAny(s, " \t\"") {
		return `"` + strings.ReplaceAll(s, `"`, `\"`) + `"`
	}
	return s
}

var signalNames = map[string]syscall.Signal{"INT": syscall.SIGINT, "TERM": syscall.SIGTERM, "KILL": syscall.SIGKILL}

func parseSignal(v any) (os.Signal, error) {
	if n, ok := v.(int64); ok {
		return syscall.Signal(n), nil
	}
	s := strings.ToUpper(strings.TrimPrefix(strings.ToUpper(pyexpr.Str(v)), "SIG"))
	if n, err := strconv.Atoi(s); err == nil {
		return syscall.Signal(n), nil
	}
	if sig, ok := signalNames[s]; ok {
		return sig, nil
	}
	return nil, fail("Unsupported signal '%s'.", pyexpr.Str(v))
}
