package main

import (
	"errors"
	"os"
	"path/filepath"
	"testing"
)

func TestGenerate(t *testing.T) {
	p := filepath.Join(t.TempDir(), "manifest.json")
	good := `{"schemaVersion":1,"tasks":[{"id":"future","status":"planned"},{"id":"now","status":"active","command":["go","version"]}]}`
	for _, tc := range []struct {
		raw                                      string
		check, execFail, statusFail, dirty, pass bool
	}{
		{"", false, false, false, false, false},
		{"{}", false, false, false, false, false},
		{`{"schemaVersion":1,"tasks":[{"status":"bad"}]}`, false, false, false, false, false},
		{`{"schemaVersion":1,"tasks":[{"status":"active"}]}`, false, false, false, false, false},
		{good, false, false, false, false, true},
		{good, true, false, false, false, true},
		{good, true, true, false, false, false},
		{good, true, false, true, false, false},
		{good, true, false, false, true, false},
	} {
		if err := os.WriteFile(p, []byte(tc.raw), 0600); err != nil {
			t.Fatal(err)
		}
		err := generate(p, tc.check, func(args []string) error {
			if len(args) != 2 || args[0] != "go" || args[1] != "version" {
				t.Fatal(args)
			}
			if tc.execFail {
				return errors.New("execution failed")
			}
			return nil
		}, func() ([]byte, error) {
			if tc.statusFail {
				return nil, errors.New("git failed")
			}
			if tc.dirty {
				return []byte(" M file"), nil
			}
			return nil, nil
		})
		if (err == nil) != tc.pass {
			t.Errorf("%+v: %v", tc, err)
		}
	}
	if err := generate(p+"missing", false, nil, nil); err == nil {
		t.Fatal("missing manifest accepted")
	}
}
