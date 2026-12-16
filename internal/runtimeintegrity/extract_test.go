package runtimeintegrity

import (
	"archive/zip"
	"crypto/sha256"
	"fmt"
	"os"
	"path/filepath"
	"testing"
)

func TestExtractZIP(t *testing.T) {
	for _, tc := range []struct {
		name string
		size int64
		ok   bool
	}{
		{"bin/python", 10, true},
		{"../escape", 10, false},
		{"C:/escape", 10, false},
		{"bin/python", 1, false},
		{"CON", 10, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			root := t.TempDir()
			path := filepath.Join(root, "archive.zip")
			f, err := os.Create(path)
			if err != nil {
				t.Fatal(err)
			}
			z := zip.NewWriter(f)
			w, err := z.Create(tc.name)
			if err != nil {
				t.Fatal(err)
			}
			if _, err := w.Write([]byte("abc")); err != nil {
				t.Fatal(err)
			}
			if err := z.Close(); err != nil {
				t.Fatal(err)
			}
			if err := f.Close(); err != nil {
				t.Fatal(err)
			}
			raw, err := os.ReadFile(path)
			if err != nil {
				t.Fatal(err)
			}
			stage, err := Extract(path, fmt.Sprintf("%x", sha256.Sum256(raw)), "zip", root, ExtractLimits{10, tc.size})
			if (err == nil) != tc.ok {
				t.Fatalf("unexpected extraction result: %v", err)
			}
			if tc.ok {
				got, err := os.ReadFile(filepath.Join(stage, "bin", "python"))
				if err != nil || string(got) != "abc" {
					t.Fatalf("unexpected content: %q %v", got, err)
				}
			}
		})
	}
}
