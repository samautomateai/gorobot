package pybridge

import (
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"github.com/samautomateai/gorobot/internal/pyexpr"
)

func TestListenerVersionsAndCalls(t *testing.T) {
	cases := []struct {
		has  bool
		v    any
		want int
		err  string
	}{
		{false, nil, 3, ""},
		{true, int64(2), 2, ""},
		{true, " 3 ", 3, ""},
		{true, 2.9, 2, ""},
		{true, true, 0, "Unsupported API version '1'."},
		{true, "04", 0, "Unsupported API version '4'."},
		{true, "kekkonen", 0, "Unsupported API version 'kekkonen'."},
		{true, nil, 0, "Unsupported API version 'None'."},
		{true, "1__0", 0, "Unsupported API version '1__0'."},
	}
	for _, c := range cases {
		got, err := listenerVersion(c.has, c.v)
		if c.err != "" {
			if err == nil || err.Error() != c.err {
				t.Errorf("%v: err %v, want %q", c.v, err, c.err)
			}
		} else if err != nil || got != c.want {
			t.Errorf("%v: %d %v", c.v, got, err)
		}
	}
	if n, ok := pythonInt(false); !ok || n != 0 {
		t.Fatal("False")
	}
	calls := map[string][]string{
		"close/3": {}, "log_file/2": {"payload"}, "log_message/2": {"payload"}, "message/3": {"model"},
		"start_test/2": {"name", "payload"}, "end_suite/3": {"model", "model"},
	}
	for k, want := range calls {
		ev, v, _ := strings.Cut(k, "/")
		if got := listenerCall(ev, int(v[0]-'0')); !reflect.DeepEqual(got, want) {
			t.Errorf("%s: %v", k, got)
		}
	}
	if got := listenerMethodNames("start_suite", true); !reflect.DeepEqual(got, []string{"start_suite", "startSuite", "_start_suite", "_startSuite"}) {
		t.Errorf("names: %v", got)
	}
	if len(listenerCandidates(true)) != 2*len(listenerCandidates(false)) {
		t.Error("candidates")
	}
}

func TestListenerDescriptions(t *testing.T) {
	p := &Provider{}
	if _, err := p.listenerFromDescription("x", false); err == nil {
		t.Fatal("invalid description accepted")
	}
	d := pyexpr.NewDict()
	d.Set("handle", "1")
	d.Set("has_version", true)
	d.Set("version", "2")
	d.Set("methods", pyexpr.NewList("startTest", "_end_test", "close"))
	l, err := p.listenerFromDescription(d, true)
	if err != nil || l.Version != 2 || l.methods["start_test"] != "startTest" || l.methods["end_test"] != "_end_test" || !l.Events["close"] {
		t.Fatalf("%+v %v", l, err)
	}
	if l, _ := p.listenerFromDescription(d, false); l.Events["end_test"] {
		t.Fatal("underscore method used by a normal listener")
	}
	d.Set("version", int64(5))
	if _, err := p.listenerFromDescription(d, false); err == nil {
		t.Fatal("version 5 accepted")
	}
}

func TestSplitArgsFromNameOrPath(t *testing.T) {
	cases := map[string][]string{
		"name":          {"name"},
		"name:a:b":      {"name", "a", "b"},
		"name;a:b;c":    {"name", "a:b", "c"},
		`C:\x\l.py:arg`: {`C:\x\l.py`, "arg"},
		"C:/x/l.py":     {"C:/x/l.py"},
	}
	// An existing path is never split (colons are not valid in Windows names).
	if file := filepath.Join(t.TempDir(), "with:colon.py"); os.WriteFile(file, nil, 0o600) == nil {
		cases[file] = []string{file}
	}
	for in, want := range cases {
		name, args := SplitArgsFromNameOrPath(in)
		if got := append([]string{name}, args...); !reflect.DeepEqual(got, want) {
			t.Errorf("%q: %v", in, got)
		}
	}
}
