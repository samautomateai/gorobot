package stdlibs

import (
	"bufio"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"sort"
	"strings"
	"time"

	"github.com/samautomateai/gorobot/internal/pyexpr"
	"github.com/samautomateai/gorobot/internal/running"
)

func init() {
	running.RegisterLibrary("OperatingSystem", func(r *running.Runner, args []any) (*running.Library, error) {
		return running.NewLibrary("OperatingSystem", true, osKeywords()), nil
	})
}

func absPath(p string) string {
	p = filepath.FromSlash(p)
	if strings.HasPrefix(p, "~") {
		if home, err := os.UserHomeDir(); err == nil {
			p = home + p[1:]
		}
	}
	a, err := filepath.Abs(p)
	if err != nil {
		return p
	}
	return a
}

func globPaths(pattern string) []string {
	m, _ := filepath.Glob(absPath(pattern))
	return m
}

func exists(p string) bool { return len(globPaths(p)) > 0 }

func isFile(p string) bool {
	for _, m := range globPaths(p) {
		if st, err := os.Stat(m); err == nil && !st.IsDir() {
			return true
		}
	}
	return false
}

func isDir(p string) bool {
	for _, m := range globPaths(p) {
		if st, err := os.Stat(m); err == nil && st.IsDir() {
			return true
		}
	}
	return false
}

func listDir(path, pattern string, absolute bool, kind string) ([]any, error) {
	dir := absPath(path)
	st, err := os.Stat(dir)
	if err != nil || !st.IsDir() {
		return nil, fail("Directory '%s' does not exist.", dir)
	}
	entries, _ := os.ReadDir(dir)
	var names []string
	for _, e := range entries {
		if kind == "file" && e.IsDir() || kind == "dir" && !e.IsDir() {
			continue
		}
		if pattern != "" && !running.GlobMatch(pattern, e.Name()) {
			continue
		}
		names = append(names, e.Name())
	}
	sort.Strings(names)
	out := make([]any, len(names))
	for i, n := range names {
		if absolute {
			out[i] = filepath.Join(dir, n)
		} else {
			out[i] = n
		}
	}
	return out, nil
}

func optStr(v any) string {
	if v == nil {
		return ""
	}
	return pyexpr.Str(v)
}

func writeFile(path, content string, appendMode bool) (string, error) {
	p := absPath(path)
	parent := filepath.Dir(p)
	if st, err := os.Stat(parent); err != nil || !st.IsDir() {
		if err := os.MkdirAll(parent, 0o755); err != nil {
			return p, fail("%v", err)
		}
	}
	flags := os.O_CREATE | os.O_WRONLY | os.O_TRUNC
	if appendMode {
		flags = os.O_CREATE | os.O_WRONLY | os.O_APPEND
	}
	f, err := os.OpenFile(p, flags, 0o644)
	if err != nil {
		return p, fail("%v", err)
	}
	defer f.Close()
	_, err = io.WriteString(f, content)
	return p, err
}

func runShell(command string) (int64, string) {
	var cmd *exec.Cmd
	if runtime.GOOS == "windows" {
		cmd = exec.Command("cmd", "/c", command)
	} else {
		cmd = exec.Command("sh", "-c", command)
	}
	out, err := cmd.CombinedOutput()
	rc := int64(0)
	if err != nil {
		if ee, ok := err.(*exec.ExitError); ok {
			rc = int64(ee.ExitCode())
		} else {
			rc = 127
		}
	}
	return rc, strings.TrimRight(strings.ReplaceAll(string(out), "\r\n", "\n"), "\n")
}

func osKeywords() []*running.LibKeyword {
	return []*running.LibKeyword{
		k("Create File", "path, content=, encoding=UTF-8", "Creates a file with the given content and encoding.", func(r *running.Runner, a *running.Bound) (any, error) {
			p, err := writeFile(a.Str("path"), a.Str("content"), false)
			if err == nil {
				r.Log("INFO", fmt.Sprintf("Created file '%s'.", p), false)
			}
			return nil, err
		}),
		k("Append To File", "path, content, encoding=UTF-8", "Appends the given content to the specified file.", func(r *running.Runner, a *running.Bound) (any, error) {
			p, err := writeFile(a.Str("path"), a.Str("content"), true)
			if err == nil {
				r.Log("INFO", fmt.Sprintf("Appended to file '%s'.", p), false)
			}
			return nil, err
		}),
		k("Create Binary File", "path, content", "Creates a binary file with the given content.", func(r *running.Runner, a *running.Bound) (any, error) {
			content := a.Get("content")
			var data string
			if b, ok := content.([]byte); ok {
				data = string(b)
			} else {
				data = pyexpr.Str(content)
			}
			_, err := writeFile(a.Str("path"), data, false)
			return nil, err
		}),
		k("Get File", "path, encoding=UTF-8, encoding_errors=strict", "Returns the contents of a specified file.", func(r *running.Runner, a *running.Bound) (any, error) {
			p := absPath(a.Str("path"))
			data, err := os.ReadFile(p)
			if err != nil {
				return nil, fail("FileNotFoundError: [Errno 2] No such file or directory: '%s'", p)
			}
			return strings.ReplaceAll(string(data), "\r\n", "\n"), nil
		}),
		k("Get Binary File", "path", "Returns the contents of a specified file as bytes.", func(r *running.Runner, a *running.Bound) (any, error) {
			p := absPath(a.Str("path"))
			data, err := os.ReadFile(p)
			if err != nil {
				return nil, fail("FileNotFoundError: [Errno 2] No such file or directory: '%s'", p)
			}
			return data, nil
		}),
		k("Grep File", "path, pattern, encoding=UTF-8, encoding_errors=strict, regexp=False", "Returns the lines of the specified file that match the pattern.", func(r *running.Runner, a *running.Bound) (any, error) {
			p := absPath(a.Str("path"))
			f, err := os.Open(p)
			if err != nil {
				return nil, fail("FileNotFoundError: [Errno 2] No such file or directory: '%s'", p)
			}
			defer f.Close()
			pattern := a.Str("pattern")
			useRe := running.IsTruthy(a.Get("regexp"))
			re, rerr := pyexpr.CompileRegexp(pattern, 0)
			if useRe && rerr != nil {
				return nil, fail("%v", rerr)
			}
			var out []string
			total := 0
			sc := bufio.NewScanner(f)
			for sc.Scan() {
				line := strings.TrimSuffix(sc.Text(), "\r")
				total++
				match := false
				if useRe {
					match = re.MatchString(line)
				} else if strings.ContainsAny(pattern, "*?[") {
					match = running.GlobMatch("*"+pattern+"*", line)
				} else {
					match = strings.Contains(line, pattern)
				}
				if match {
					out = append(out, line)
				}
			}
			r.Log("INFO", fmt.Sprintf("%d out of %d lines matched.", len(out), total), false)
			return strings.Join(out, "\n"), nil
		}),
		k("Log File", "path, encoding=UTF-8, encoding_errors=strict", "Wrapper for Get File that also logs the returned file.", func(r *running.Runner, a *running.Bound) (any, error) {
			p := absPath(a.Str("path"))
			data, err := os.ReadFile(p)
			if err != nil {
				return nil, fail("FileNotFoundError: [Errno 2] No such file or directory: '%s'", p)
			}
			r.Log("INFO", string(data), false)
			return string(data), nil
		}),
		k("Should Exist", "path, msg=None", "Fails unless the given path (file or directory) exists.", func(r *running.Runner, a *running.Bound) (any, error) {
			if !exists(a.Str("path")) {
				return nil, defaultMsg(a.Get("msg"), fmt.Sprintf("Path '%s' does not exist.", absPath(a.Str("path"))))
			}
			return nil, nil
		}),
		k("Should Not Exist", "path, msg=None", "Fails if the given path (file or directory) exists.", func(r *running.Runner, a *running.Bound) (any, error) {
			if exists(a.Str("path")) {
				return nil, defaultMsg(a.Get("msg"), fmt.Sprintf("Path '%s' exists.", absPath(a.Str("path"))))
			}
			return nil, nil
		}),
		k("File Should Exist", "path, msg=None", "Fails unless the given path points to an existing file.", func(r *running.Runner, a *running.Bound) (any, error) {
			if !isFile(a.Str("path")) {
				return nil, defaultMsg(a.Get("msg"), fmt.Sprintf("File '%s' does not exist.", absPath(a.Str("path"))))
			}
			return nil, nil
		}),
		k("File Should Not Exist", "path, msg=None", "Fails if the given path points to an existing file.", func(r *running.Runner, a *running.Bound) (any, error) {
			if isFile(a.Str("path")) {
				return nil, defaultMsg(a.Get("msg"), fmt.Sprintf("File '%s' exists.", absPath(a.Str("path"))))
			}
			return nil, nil
		}),
		k("Directory Should Exist", "path, msg=None", "Fails unless the given path points to an existing directory.", func(r *running.Runner, a *running.Bound) (any, error) {
			if !isDir(a.Str("path")) {
				return nil, defaultMsg(a.Get("msg"), fmt.Sprintf("Directory '%s' does not exist.", absPath(a.Str("path"))))
			}
			return nil, nil
		}),
		k("Directory Should Not Exist", "path, msg=None", "Fails if the given path points to an existing directory.", func(r *running.Runner, a *running.Bound) (any, error) {
			if isDir(a.Str("path")) {
				return nil, defaultMsg(a.Get("msg"), fmt.Sprintf("Directory '%s' exists.", absPath(a.Str("path"))))
			}
			return nil, nil
		}),
		k("File Should Be Empty", "path, msg=None", "Fails unless the specified file is empty.", func(r *running.Runner, a *running.Bound) (any, error) {
			p := absPath(a.Str("path"))
			st, err := os.Stat(p)
			if err != nil || st.IsDir() {
				return nil, fail("File '%s' does not exist.", p)
			}
			if st.Size() > 0 {
				return nil, defaultMsg(a.Get("msg"), fmt.Sprintf("File '%s' is not empty. Size %d byte%s.", p, st.Size(), plural(int(st.Size()))))
			}
			return nil, nil
		}),
		k("File Should Not Be Empty", "path, msg=None", "Fails if the specified file is empty.", func(r *running.Runner, a *running.Bound) (any, error) {
			p := absPath(a.Str("path"))
			st, err := os.Stat(p)
			if err != nil || st.IsDir() {
				return nil, fail("File '%s' does not exist.", p)
			}
			if st.Size() == 0 {
				return nil, defaultMsg(a.Get("msg"), fmt.Sprintf("File '%s' is empty.", p))
			}
			return nil, nil
		}),
		k("Directory Should Be Empty", "path, msg=None", "Fails unless the specified directory is empty.", func(r *running.Runner, a *running.Bound) (any, error) {
			items, err := listDir(a.Str("path"), "", false, "")
			if err != nil {
				return nil, err
			}
			if len(items) > 0 {
				return nil, defaultMsg(a.Get("msg"), fmt.Sprintf("Directory '%s' is not empty. Contents: %s.", absPath(a.Str("path")), seq2str(items)))
			}
			return nil, nil
		}),
		k("Directory Should Not Be Empty", "path, msg=None", "Fails if the specified directory is empty.", func(r *running.Runner, a *running.Bound) (any, error) {
			items, err := listDir(a.Str("path"), "", false, "")
			if err != nil {
				return nil, err
			}
			if len(items) == 0 {
				return nil, defaultMsg(a.Get("msg"), fmt.Sprintf("Directory '%s' is empty.", absPath(a.Str("path"))))
			}
			return nil, nil
		}),
		k("Create Directory", "path", "Creates the specified directory.", func(r *running.Runner, a *running.Bound) (any, error) {
			p := absPath(a.Str("path"))
			if st, err := os.Stat(p); err == nil && !st.IsDir() {
				return nil, fail("Path '%s' is not a directory.", p)
			}
			if err := os.MkdirAll(p, 0o755); err != nil {
				return nil, fail("%v", err)
			}
			r.Log("INFO", fmt.Sprintf("Created directory '%s'.", p), false)
			return nil, nil
		}),
		k("Remove File", "path", "Removes a file with the given path.", func(r *running.Runner, a *running.Bound) (any, error) {
			matches := globPaths(a.Str("path"))
			if len(matches) == 0 {
				r.Log("INFO", fmt.Sprintf("File '%s' does not exist.", absPath(a.Str("path"))), false)
			}
			for _, m := range matches {
				if st, err := os.Stat(m); err == nil && st.IsDir() {
					return nil, fail("Path '%s' is not a file.", m)
				}
				if err := os.Remove(m); err != nil {
					return nil, fail("%v", err)
				}
				r.Log("INFO", fmt.Sprintf("Removed file '%s'.", m), false)
			}
			return nil, nil
		}),
		k("Remove Files", "*paths", "Uses Remove File to remove multiple files one-by-one.", func(r *running.Runner, a *running.Bound) (any, error) {
			for _, p := range a.VarArgs {
				for _, m := range globPaths(pyexpr.Str(p)) {
					os.Remove(m)
				}
			}
			return nil, nil
		}),
		k("Remove Directory", "path, recursive=False", "Removes the directory pointed to by the given path.", func(r *running.Runner, a *running.Bound) (any, error) {
			p := absPath(a.Str("path"))
			st, err := os.Stat(p)
			if err != nil {
				r.Log("INFO", fmt.Sprintf("Directory '%s' does not exist.", p), false)
				return nil, nil
			}
			if !st.IsDir() {
				return nil, fail("Path '%s' is not a directory.", p)
			}
			if running.IsTruthy(a.Get("recursive")) {
				err = os.RemoveAll(p)
			} else {
				entries, _ := os.ReadDir(p)
				if len(entries) > 0 {
					return nil, fail("Directory '%s' is not empty.", p)
				}
				err = os.Remove(p)
			}
			if err != nil {
				return nil, fail("%v", err)
			}
			r.Log("INFO", fmt.Sprintf("Removed directory '%s'.", p), false)
			return nil, nil
		}),
		k("Empty Directory", "path", "Deletes all the content from the given directory.", func(r *running.Runner, a *running.Bound) (any, error) {
			p := absPath(a.Str("path"))
			entries, err := os.ReadDir(p)
			if err != nil {
				return nil, fail("Directory '%s' does not exist.", p)
			}
			for _, e := range entries {
				os.RemoveAll(filepath.Join(p, e.Name()))
			}
			return nil, nil
		}),
		k("Copy File", "source, destination", "Copies the source file into the destination.", func(r *running.Runner, a *running.Bound) (any, error) {
			return copyOrMove(r, a.Str("source"), a.Str("destination"), false)
		}),
		k("Move File", "source, destination", "Moves the source file into the destination.", func(r *running.Runner, a *running.Bound) (any, error) {
			return copyOrMove(r, a.Str("source"), a.Str("destination"), true)
		}),
		k("Copy Files", "*sources_and_destination", "Copies specified files to the target directory.", func(r *running.Runner, a *running.Bound) (any, error) {
			return copyOrMoveFiles(r, a.VarArgs, false)
		}),
		k("Move Files", "*sources_and_destination", "Moves specified files to the target directory.", func(r *running.Runner, a *running.Bound) (any, error) {
			return copyOrMoveFiles(r, a.VarArgs, true)
		}),
		k("Set Modified Time", "path, mtime", "Sets the file modification and access times.", func(r *running.Runner, a *running.Bound) (any, error) {
			p := absPath(a.Str("path"))
			st, err := os.Stat(p)
			if err != nil || st.IsDir() {
				return nil, fail("File '%s' does not exist.", p)
			}
			t, err := modifiedTime(a.Get("mtime"))
			if err != nil {
				return nil, err
			}
			return nil, os.Chtimes(p, t, t)
		}),
		k("Log Environment Variables", "level=INFO", "Logs all environment variables using the given log level.", func(r *running.Runner, a *running.Bound) (any, error) {
			env := os.Environ()
			sort.Strings(env)
			d := pyexpr.NewDict()
			for _, kv := range env {
				key, v, _ := strings.Cut(kv, "=")
				r.Log(a.Str("level"), key+" = "+v, false)
				d.Set(key, v)
			}
			return d, nil
		}),
		k("Copy Directory", "source, destination", "Copies the source directory into the destination.", func(r *running.Runner, a *running.Bound) (any, error) {
			src, dst := absPath(a.Str("source")), absPath(a.Str("destination"))
			if !isDir(src) {
				return nil, fail("Source '%s' does not exist.", src)
			}
			if isDir(dst) {
				dst = filepath.Join(dst, filepath.Base(src))
			}
			return nil, copyTree(src, dst)
		}),
		k("Move Directory", "source, destination", "Moves the source directory into a destination.", func(r *running.Runner, a *running.Bound) (any, error) {
			src, dst := absPath(a.Str("source")), absPath(a.Str("destination"))
			if !isDir(src) {
				return nil, fail("Source '%s' does not exist.", src)
			}
			if isDir(dst) {
				dst = filepath.Join(dst, filepath.Base(src))
			}
			if err := os.Rename(src, dst); err != nil {
				return nil, fail("%v", err)
			}
			return nil, nil
		}),
		k("List Directory", "path, pattern=None, absolute=False", "Returns and logs items in a directory, optionally filtered with pattern.", func(r *running.Runner, a *running.Bound) (any, error) {
			items, err := listDir(a.Str("path"), optStr(a.Get("pattern")), running.IsTruthy(a.Get("absolute")), "")
			return pyexpr.NewList(items...), err
		}),
		k("List Files In Directory", "path, pattern=None, absolute=False", "Wrapper for List Directory that returns only files.", func(r *running.Runner, a *running.Bound) (any, error) {
			items, err := listDir(a.Str("path"), optStr(a.Get("pattern")), running.IsTruthy(a.Get("absolute")), "file")
			return pyexpr.NewList(items...), err
		}),
		k("List Directories In Directory", "path, pattern=None, absolute=False", "Wrapper for List Directory that returns only directories.", func(r *running.Runner, a *running.Bound) (any, error) {
			items, err := listDir(a.Str("path"), optStr(a.Get("pattern")), running.IsTruthy(a.Get("absolute")), "dir")
			return pyexpr.NewList(items...), err
		}),
		k("Count Items In Directory", "path, pattern=None", "Returns and logs the number of all items in the given directory.", func(r *running.Runner, a *running.Bound) (any, error) {
			items, err := listDir(a.Str("path"), optStr(a.Get("pattern")), false, "")
			return int64(len(items)), err
		}),
		k("Count Files In Directory", "path, pattern=None", "Wrapper for Count Items In Directory returning only file count.", func(r *running.Runner, a *running.Bound) (any, error) {
			items, err := listDir(a.Str("path"), optStr(a.Get("pattern")), false, "file")
			return int64(len(items)), err
		}),
		k("Count Directories In Directory", "path, pattern=None", "Wrapper for Count Items In Directory returning only directory count.", func(r *running.Runner, a *running.Bound) (any, error) {
			items, err := listDir(a.Str("path"), optStr(a.Get("pattern")), false, "dir")
			return int64(len(items)), err
		}),
		k("Get File Size", "path", "Returns and logs file size as an integer in bytes.", func(r *running.Runner, a *running.Bound) (any, error) {
			p := absPath(a.Str("path"))
			st, err := os.Stat(p)
			if err != nil || st.IsDir() {
				return nil, fail("File '%s' does not exist.", p)
			}
			r.Log("INFO", fmt.Sprintf("Size of file '%s' is %d byte%s.", p, st.Size(), plural(int(st.Size()))), false)
			return st.Size(), nil
		}),
		k("Get Modified Time", "path, format=timestamp", "Returns the last modification time of a file or directory.", func(r *running.Runner, a *running.Bound) (any, error) {
			p := absPath(a.Str("path"))
			st, err := os.Stat(p)
			if err != nil {
				return nil, fail("Path '%s' does not exist.", p)
			}
			if strings.EqualFold(a.Str("format"), "epoch") {
				return st.ModTime().Unix(), nil
			}
			return st.ModTime().Format("2006-01-02 15:04:05"), nil
		}),
		k("Touch", "path", "Emulates the UNIX touch command.", func(r *running.Runner, a *running.Bound) (any, error) {
			p := absPath(a.Str("path"))
			if isDir(p) {
				return nil, fail("Cannot touch '%s' because it is a directory.", p)
			}
			if _, err := os.Stat(p); err != nil {
				if _, err := writeFile(p, "", false); err != nil {
					return nil, err
				}
				return nil, nil
			}
			now := time.Now()
			return nil, os.Chtimes(p, now, now)
		}),
		k("Wait Until Created", "path, timeout=1 minute", "Waits until the given file or directory is created.", func(r *running.Runner, a *running.Bound) (any, error) {
			return waitPath(a, true)
		}),
		k("Wait Until Removed", "path, timeout=1 minute", "Waits until the given file or directory is removed.", func(r *running.Runner, a *running.Bound) (any, error) {
			return waitPath(a, false)
		}),
		k("Join Path", "base, *parts", "Joins the given path part(s) to the given base path.", func(r *running.Runner, a *running.Bound) (any, error) {
			parts := []string{a.Str("base")}
			for _, p := range a.VarArgs {
				parts = append(parts, pyexpr.Str(p))
			}
			return normPath(joinParts(parts)), nil
		}),
		k("Join Paths", "base, *paths", "Joins given paths with base and returns resulted paths.", func(r *running.Runner, a *running.Bound) (any, error) {
			var out []any
			for _, p := range a.VarArgs {
				out = append(out, normPath(joinParts([]string{a.Str("base"), pyexpr.Str(p)})))
			}
			return pyexpr.NewList(out...), nil
		}),
		k("Normalize Path", "path, case_normalize=False", "Normalizes the given path.", func(r *running.Runner, a *running.Bound) (any, error) {
			p := normPath(a.Str("path"))
			if running.IsTruthy(a.Get("case_normalize")) && runtime.GOOS == "windows" {
				p = strings.ToLower(p)
			}
			return p, nil
		}),
		k("Split Path", "path", "Splits the given path from the last path separator.", func(r *running.Runner, a *running.Bound) (any, error) {
			p := normPath(a.Str("path"))
			dir, base := filepath.Split(p)
			if dir != string(filepath.Separator) {
				dir = strings.TrimSuffix(dir, string(filepath.Separator))
			}
			return pyexpr.NewList(dir, base), nil
		}),
		k("Split Extension", "path", "Splits the extension from the given path.", func(r *running.Runner, a *running.Bound) (any, error) {
			p := normPath(a.Str("path"))
			base := filepath.Base(p)
			ext := filepath.Ext(base)
			if ext == base || strings.HasPrefix(base, ".") && strings.Count(base, ".") == 1 {
				ext = ""
			}
			return pyexpr.NewList(strings.TrimSuffix(p, ext), strings.TrimPrefix(ext, ".")), nil
		}),
		k("Get Environment Variable", "name, default=None", "Returns the value of an environment variable with the given name.", func(r *running.Runner, a *running.Bound) (any, error) {
			if v, ok := os.LookupEnv(a.Str("name")); ok {
				return v, nil
			}
			if a.Get("default") != nil {
				return a.Get("default"), nil
			}
			return nil, fail("Environment variable '%s' does not exist.", a.Str("name"))
		}),
		k("Set Environment Variable", "name, value", "Sets an environment variable to a specified value.", func(r *running.Runner, a *running.Bound) (any, error) {
			os.Setenv(a.Str("name"), a.Str("value"))
			r.Log("INFO", fmt.Sprintf("Environment variable '%s' set to value '%s'.", a.Str("name"), a.Str("value")), false)
			return nil, nil
		}),
		k("Append To Environment Variable", "name, *values, separator=", "Appends given values to environment variable name.", func(r *running.Runner, a *running.Bound) (any, error) {
			sep := string(os.PathListSeparator)
			if a.Given("separator") {
				sep = a.Str("separator")
			}
			var parts []string
			if v, ok := os.LookupEnv(a.Str("name")); ok {
				parts = append(parts, v)
			}
			for _, v := range a.VarArgs {
				parts = append(parts, pyexpr.Str(v))
			}
			os.Setenv(a.Str("name"), strings.Join(parts, sep))
			return nil, nil
		}),
		k("Remove Environment Variable", "*names", "Deletes the specified environment variable.", func(r *running.Runner, a *running.Bound) (any, error) {
			for _, n := range a.VarArgs {
				os.Unsetenv(pyexpr.Str(n))
			}
			return nil, nil
		}),
		k("Environment Variable Should Be Set", "name, msg=None", "Fails if the specified environment variable is not set.", func(r *running.Runner, a *running.Bound) (any, error) {
			if _, ok := os.LookupEnv(a.Str("name")); !ok {
				return nil, defaultMsg(a.Get("msg"), fmt.Sprintf("Environment variable '%s' is not set.", a.Str("name")))
			}
			return nil, nil
		}),
		k("Environment Variable Should Not Be Set", "name, msg=None", "Fails if the specified environment variable is set.", func(r *running.Runner, a *running.Bound) (any, error) {
			if v, ok := os.LookupEnv(a.Str("name")); ok {
				return nil, defaultMsg(a.Get("msg"), fmt.Sprintf("Environment variable '%s' is set to '%s'.", a.Str("name"), v))
			}
			return nil, nil
		}),
		k("Get Environment Variables", "", "Returns currently available environment variables as a dictionary.", func(r *running.Runner, a *running.Bound) (any, error) {
			d := pyexpr.NewDict()
			env := os.Environ()
			sort.Strings(env)
			for _, kv := range env {
				key, v, _ := strings.Cut(kv, "=")
				d.Set(key, v)
			}
			return d, nil
		}),
		k("Run", "command", "Runs the given command in the system and returns the output.", func(r *running.Runner, a *running.Bound) (any, error) {
			r.Log("INFO", fmt.Sprintf("Running command '%s'.", a.Str("command")), false)
			_, out := runShell(a.Str("command"))
			return out, nil
		}),
		k("Run And Return Rc", "command", "Runs the given command in the system and returns the RC.", func(r *running.Runner, a *running.Bound) (any, error) {
			r.Log("INFO", fmt.Sprintf("Running command '%s'.", a.Str("command")), false)
			rc, _ := runShell(a.Str("command"))
			return rc, nil
		}),
		k("Run And Return Rc And Output", "command", "Runs the given command in the system and returns the RC and output.", func(r *running.Runner, a *running.Bound) (any, error) {
			r.Log("INFO", fmt.Sprintf("Running command '%s'.", a.Str("command")), false)
			rc, out := runShell(a.Str("command"))
			return &pyexpr.List{Items: []any{rc, out}, Tuple: true}, nil
		}),
	}
}

func joinParts(parts []string) string {
	out := ""
	for _, p := range parts {
		p = filepath.FromSlash(p)
		if filepath.IsAbs(p) || out == "" {
			out = p
			continue
		}
		out = filepath.Join(out, p)
	}
	return out
}

func normPath(p string) string {
	p = filepath.FromSlash(p)
	if strings.HasPrefix(p, "~") {
		if home, err := os.UserHomeDir(); err == nil {
			p = home + p[1:]
		}
	}
	if p == "" {
		return "."
	}
	return filepath.Clean(p)
}

func copyOrMove(r *running.Runner, src, dst string, move bool) (any, error) {
	matches := globPaths(src)
	if len(matches) == 0 || !isFile(matches[0]) {
		return nil, fail("Source file '%s' does not exist.", absPath(src))
	}
	if len(matches) > 1 {
		return nil, fail("Multiple matches with source pattern '%s'.", absPath(src))
	}
	s := matches[0]
	d := absPath(dst)
	if isDir(d) || strings.HasSuffix(dst, "/") || strings.HasSuffix(dst, string(filepath.Separator)) {
		os.MkdirAll(d, 0o755)
		d = filepath.Join(d, filepath.Base(s))
	}
	os.MkdirAll(filepath.Dir(d), 0o755)
	data, err := os.ReadFile(s)
	if err != nil {
		return nil, fail("%v", err)
	}
	if err := os.WriteFile(d, data, 0o644); err != nil {
		return nil, fail("%v", err)
	}
	if move {
		os.Remove(s)
	}
	verb := "Copied"
	if move {
		verb = "Moved"
	}
	r.Log("INFO", fmt.Sprintf("%s file from '%s' to '%s'.", verb, s, d), false)
	return d, nil
}

func copyTree(src, dst string) error {
	return filepath.Walk(src, func(p string, info os.FileInfo, err error) error {
		if err != nil {
			return err
		}
		rel, _ := filepath.Rel(src, p)
		target := filepath.Join(dst, rel)
		if info.IsDir() {
			return os.MkdirAll(target, 0o755)
		}
		data, err := os.ReadFile(p)
		if err != nil {
			return err
		}
		return os.WriteFile(target, data, info.Mode())
	})
}

func waitPath(a *running.Bound, created bool) (any, error) {
	d, err := running.ParseTime(a.Str("timeout"))
	if err != nil {
		return nil, fail("%v", err)
	}
	deadline := time.Now().Add(d)
	for {
		if exists(a.Str("path")) == created {
			return nil, nil
		}
		if time.Now().After(deadline) {
			what := "created"
			if !created {
				what = "removed"
			}
			return nil, fail("'%s' was not %s in %s.", absPath(a.Str("path")), what, running.SecsToTimestr(d))
		}
		time.Sleep(10 * time.Millisecond)
	}
}

func copyOrMoveFiles(r *running.Runner, args []any, move bool) (any, error) {
	if len(args) < 2 {
		return nil, fail("Must contain destination and at least one source.")
	}
	dest := absPath(pyexpr.Str(args[len(args)-1]))
	if err := os.MkdirAll(dest, 0o755); err != nil {
		return nil, fail("%v", err)
	}
	var sources []string
	for _, a := range args[:len(args)-1] {
		matches := globPaths(pyexpr.Str(a))
		if len(matches) == 0 {
			return nil, fail("No matching source paths found.")
		}
		sources = append(sources, matches...)
	}
	for _, s := range sources {
		if _, err := copyOrMove(r, s, dest+string(filepath.Separator), move); err != nil {
			return nil, err
		}
	}
	return nil, nil
}

func modifiedTime(v any) (time.Time, error) {
	s := strings.TrimSpace(pyexpr.Str(v))
	if strings.EqualFold(s, "NOW") {
		return time.Now(), nil
	}
	if strings.EqualFold(s, "UTC") {
		return time.Now().UTC(), nil
	}
	if strings.HasPrefix(strings.ToUpper(s), "NOW") {
		rest := strings.ReplaceAll(s[3:], " ", "")
		d, err := running.ParseTime(rest[1:])
		if err != nil || rest == "" {
			return time.Time{}, fail("Invalid time format '%s'.", s)
		}
		if rest[0] == '-' {
			d = -d
		}
		return time.Now().Add(d), nil
	}
	if n, err := pyexpr.ToFloat(s); err == nil {
		f := n.(float64)
		return time.Unix(0, int64(f*1e9)), nil
	}
	t, err := time.ParseInLocation("2006-01-02 15:04:05", s, time.Local)
	if err != nil {
		return time.Time{}, fail("Invalid time format '%s'.", s)
	}
	return t, nil
}
