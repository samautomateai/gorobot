package main

import (
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"strings"
	"testing"
)

type transport func(*http.Request) (*http.Response, error)

func (f transport) RoundTrip(r *http.Request) (*http.Response, error) { return f(r) }

func response(status int, body string) *http.Response {
	return &http.Response{StatusCode: status, Body: io.NopCloser(strings.NewReader(body)), Header: make(http.Header)}
}

func TestResolve(t *testing.T) {
	t.Setenv("GH_TOKEN", "test-token")
	var assets []asset
	for _, target := range []string{"x86_64-unknown-linux-gnu", "aarch64-unknown-linux-gnu", "x86_64-apple-darwin", "aarch64-apple-darwin", "x86_64-pc-windows-msvc", "aarch64-pc-windows-msvc"} {
		name := "cpython-" + version + "+" + tag + "-" + target + "-install_only.tar.gz"
		assets = append(assets, asset{Name: name, Digest: "sha256:" + strings.Repeat("a", 64), URL: upstream + name})
	}
	for _, scenario := range []string{"valid", "bad-release", "release-http", "asset-http", "missing", "duplicate", "bad-digest", "bad-url", "pagination", "bad-json", "transport-error"} {
		t.Run(scenario, func(t *testing.T) {
			client := &http.Client{Transport: transport(func(r *http.Request) (*http.Response, error) {
				if r.Header.Get("Authorization") != "Bearer test-token" || r.Header.Get("Accept") != "application/vnd.github+json" {
					t.Fatal("missing request headers")
				}
				if scenario == "transport-error" {
					return nil, errors.New("network failure")
				}
				if strings.Contains(r.URL.Path, "/tags/") {
					switch scenario {
					case "bad-release":
						return response(200, `{"id":1,"draft":true}`), nil
					case "release-http":
						return response(403, ""), nil
					case "bad-json":
						return response(200, "{"), nil
					}
					return response(200, `{"id":1,"tag_name":"`+tag+`"}`), nil
				}
				batch := append([]asset(nil), assets...)
				switch scenario {
				case "asset-http":
					return response(500, ""), nil
				case "missing":
					batch = batch[:5]
				case "duplicate":
					batch = append(batch, batch[0])
				case "bad-digest":
					batch[0].Digest = "invalid"
				case "bad-url":
					batch[0].URL = "https://example.invalid/file"
				case "pagination":
					batch = nil
					for i := 0; i < 100; i++ {
						batch = append(batch, asset{Name: r.URL.RawQuery + string(rune(1000+i))})
					}
				}
				raw, err := json.Marshal(batch)
				if err != nil {
					t.Fatal(err)
				}
				return response(200, string(raw)), nil
			})}
			m, err := resolve(client)
			if scenario == "valid" {
				if err != nil || len(m.Runtimes) != 6 {
					t.Fatalf("manifest=%v err=%v", m, err)
				}
			} else if err == nil {
				t.Fatal("invalid metadata accepted")
			}
		})
	}
}

func TestGetInvalidURL(t *testing.T) {
	if err := get(http.DefaultClient, "://invalid", nil); err == nil {
		t.Fatal("invalid URL accepted")
	}
}
