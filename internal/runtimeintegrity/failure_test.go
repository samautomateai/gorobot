package runtimeintegrity

import (
	"context"
	"crypto/sha256"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestCacheFailurePaths(t *testing.T) {
	const digest = "ba7816bf8f01cfea414140de5dae2223b00361a396177a9cb410ff61f20015ad"
	s := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/redirect":
			http.Redirect(w, r, "http://example.invalid", http.StatusFound)
		case "/error":
			w.WriteHeader(http.StatusServiceUnavailable)
		case "/large":
			w.WriteHeader(http.StatusOK)
			w.(http.Flusher).Flush()
			_, _ = w.Write([]byte("oversized"))
		default:
			_, _ = w.Write([]byte("bad"))
		}
	}))
	defer s.Close()
	c := Cache{Root: t.TempDir(), MaxBytes: 3, Client: s.Client()}
	ctx := context.Background()
	for _, tc := range []struct{ source, hash string }{
		{s.URL, "bad"},
		{"http://example.invalid", digest},
		{s.URL + "/redirect", digest},
		{s.URL + "/error", digest},
		{s.URL + "/large", digest},
		{s.URL, digest},
	} {
		if _, err := c.Fetch(ctx, tc.source, tc.hash, false); err == nil {
			t.Errorf("accepted %v", tc)
		}
	}
	cancelled, cancel := context.WithCancel(ctx)
	cancel()
	if _, err := c.Fetch(cancelled, s.URL, digest, false); err == nil {
		t.Fatal("cancelled download accepted")
	}
	if _, err := (Cache{}).Fetch(ctx, s.URL, digest, false); err == nil {
		t.Fatal("invalid configuration accepted")
	}
}

func TestExtractionFailurePaths(t *testing.T) {
	root := t.TempDir()
	p := filepath.Join(root, "invalid")
	raw := []byte("not an archive")
	if err := os.WriteFile(p, raw, 0600); err != nil {
		t.Fatal(err)
	}
	digest := fmt.Sprintf("%x", sha256.Sum256(raw))
	limits := ExtractLimits{Entries: 10, Bytes: 100}
	for _, tc := range []struct {
		path, hash, format, parent string
		limit                      ExtractLimits
	}{
		{p, digest, "zip", root, ExtractLimits{}},
		{p + "missing", digest, "zip", root, limits},
		{p, strings.Repeat("0", 64), "zip", root, limits},
		{p, digest, "zip", p, limits},
		{p, digest, "zip", root, limits},
		{p, digest, "tar.gz", root, limits},
		{p, digest, "unknown", root, limits},
	} {
		if stage, err := Extract(tc.path, tc.hash, tc.format, tc.parent, tc.limit); err == nil || stage != "" {
			t.Errorf("invalid extraction accepted: %v", tc)
		}
	}
}

func TestEntryFailurePaths(t *testing.T) {
	root := t.TempDir()
	e := extractor{root: root, left: ExtractLimits{Entries: 30, Bytes: 100}}
	for _, name := range []string{"../escape", "a/../b", "a//b", "a/./b", "a.", "CON", "LPT1.txt", "a:b", "a\\b"} {
		if err := e.entry(name, 0600, 0, strings.NewReader("")); err == nil {
			t.Errorf("unsafe path accepted: %s", name)
		}
	}
	if err := e.entry("link", os.ModeSymlink, 0, strings.NewReader("")); err == nil {
		t.Fatal("symlink accepted")
	}
	if err := e.entry("directory", os.ModeDir, 0, strings.NewReader("")); err != nil {
		t.Fatal(err)
	}
	if err := e.entry("file", 0600, 1, strings.NewReader("a")); err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{"file", "file/child", "directory"} {
		if err := e.entry(name, 0600, 1, strings.NewReader("a")); err == nil {
			t.Errorf("collision accepted: %s", name)
		}
	}
	if err := e.entry("short", 0600, 2, strings.NewReader("a")); err == nil {
		t.Fatal("short entry accepted")
	}
}
