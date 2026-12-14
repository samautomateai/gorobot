package runtimeintegrity

import (
	"context"
	"encoding/hex"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"time"
)

type Cache struct {
	Root     string
	MaxBytes int64
	Client   *http.Client
}

func verifyFile(path, digest string) error {
	f, err := os.Open(path)
	if err != nil {
		return err
	}
	defer f.Close()
	return Verify(f, digest)
}

// Fetch uses a caller-owned trusted cache directory and a trusted expected digest.
func (c Cache) Fetch(ctx context.Context, source, digest string, offline bool) (string, error) {
	b, err := hex.DecodeString(digest)
	if err != nil || len(b) != 32 || c.Root == "" || c.MaxBytes <= 0 || c.MaxBytes >= 1<<62 {
		return "", fmt.Errorf("invalid cache configuration or digest")
	}
	digest = strings.ToLower(digest)
	dir := filepath.Join(c.Root, "sha256")
	dst := filepath.Join(dir, digest)
	if err := verifyFile(dst, digest); err == nil {
		return dst, nil
	} else if !os.IsNotExist(err) {
		return "", fmt.Errorf("invalid cached artifact: %w", err)
	}
	if offline {
		return "", fmt.Errorf("offline cache miss")
	}
	u, err := url.Parse(source)
	if err != nil || u.Scheme != "https" || u.Hostname() == "" || u.User != nil {
		return "", fmt.Errorf("HTTPS runtime source required")
	}
	client := http.Client{Timeout: 15 * time.Minute}
	if c.Client != nil {
		client = *c.Client
	}
	client.CheckRedirect = func(req *http.Request, via []*http.Request) error {
		if len(via) >= 10 || req.URL.Scheme != "https" || req.URL.User != nil {
			return fmt.Errorf("unsafe redirect")
		}
		return nil
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, source, nil)
	if err != nil {
		return "", err
	}
	resp, err := client.Do(req)
	if err != nil {
		return "", err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK || resp.ContentLength > c.MaxBytes {
		return "", fmt.Errorf("unexpected response: %d or oversized artifact", resp.StatusCode)
	}
	if err := os.MkdirAll(dir, 0700); err != nil {
		return "", err
	}
	tmp, err := os.CreateTemp(dir, ".download-*")
	if err != nil {
		return "", err
	}
	defer os.Remove(tmp.Name())
	n, copyErr := io.Copy(tmp, io.LimitReader(resp.Body, c.MaxBytes+1))
	closeErr := tmp.Close()
	if copyErr != nil || closeErr != nil || n > c.MaxBytes {
		return "", fmt.Errorf("incomplete or oversized download: %v %v", copyErr, closeErr)
	}
	if err := verifyFile(tmp.Name(), digest); err != nil {
		return "", err
	}
	if err := os.Rename(tmp.Name(), dst); err != nil {
		if verifyFile(dst, digest) != nil {
			return "", err
		}
	}
	return dst, nil
}
