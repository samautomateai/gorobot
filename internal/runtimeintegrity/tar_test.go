package runtimeintegrity

import (
	"archive/tar"
	"bytes"
	"compress/gzip"
	"crypto/sha256"
	"fmt"
	"os"
	"path/filepath"
	"testing"
)

func TestExtractTar(t *testing.T) {
	for _, tc := range []struct {
		name  string
		kind  byte
		limit int64
		ok    bool
	}{
		{"bin/python", tar.TypeReg, 3, true},
		{"../escape", tar.TypeReg, 3, false},
		{"bin/link", tar.TypeSymlink, 3, false},
		{"bin/link", tar.TypeLink, 3, false},
		{"bin/python", tar.TypeReg, 2, false},
	} {
		t.Run(fmt.Sprintf("%s-%d-%d", tc.name, tc.kind, tc.limit), func(t *testing.T) {
			var b bytes.Buffer
			g := gzip.NewWriter(&b)
			w := tar.NewWriter(g)
			h := &tar.Header{Name: tc.name, Typeflag: tc.kind, Mode: 0755}
			if tc.kind == tar.TypeReg {
				h.Size = 3
			} else {
				h.Linkname = "../escape"
			}
			if err := w.WriteHeader(h); err != nil {
				t.Fatal(err)
			}
			if tc.kind == tar.TypeReg {
				if _, err := w.Write([]byte("abc")); err != nil {
					t.Fatal(err)
				}
			}
			if err := w.Close(); err != nil {
				t.Fatal(err)
			}
			if err := g.Close(); err != nil {
				t.Fatal(err)
			}
			root := t.TempDir()
			p := filepath.Join(root, "runtime.tar.gz")
			if err := os.WriteFile(p, b.Bytes(), 0600); err != nil {
				t.Fatal(err)
			}
			stage, err := Extract(p, fmt.Sprintf("%x", sha256.Sum256(b.Bytes())), "tar.gz", root, ExtractLimits{10, tc.limit})
			if (err == nil) != tc.ok {
				t.Fatalf("unexpected result: %v", err)
			}
			if tc.ok {
				got, err := os.ReadFile(filepath.Join(stage, "bin", "python"))
				if err != nil || string(got) != "abc" {
					t.Fatalf("unexpected content: %q %v", got, err)
				}
			} else {
				entries, err := os.ReadDir(root)
				if err != nil || len(entries) != 1 {
					t.Fatalf("staging cleanup failed: %v %v", entries, err)
				}
			}
		})
	}
}
