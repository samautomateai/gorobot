package runtimeintegrity

import (
	"context"
	"net/http"
	"net/http/httptest"
	"os"
	"testing"
)

func TestCache(t *testing.T) {
	const digest = "ba7816bf8f01cfea414140de5dae2223b00361a396177a9cb410ff61f20015ad"
	s := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write([]byte("abc"))
	}))
	defer s.Close()
	c := Cache{Root: t.TempDir(), MaxBytes: 3, Client: s.Client()}
	ctx := context.Background()
	if _, err := c.Fetch(ctx, s.URL, digest, true); err == nil {
		t.Fatal("accepted offline miss")
	}
	path, err := c.Fetch(ctx, s.URL, digest, false)
	if err != nil {
		t.Fatal(err)
	}
	if got, err := c.Fetch(ctx, "", digest, true); err != nil || got != path {
		t.Fatalf("offline reuse: %s %v", got, err)
	}
	if err := os.WriteFile(path, []byte("bad"), 0600); err != nil {
		t.Fatal(err)
	}
	if _, err := c.Fetch(ctx, s.URL, digest, false); err == nil {
		t.Fatal("accepted corrupt cache")
	}
	c.Root, c.MaxBytes = t.TempDir(), 2
	if _, err := c.Fetch(ctx, s.URL, digest, false); err == nil {
		t.Fatal("accepted oversized download")
	}
}
