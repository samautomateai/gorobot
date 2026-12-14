package main

import (
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"os"
	"strings"
	"time"

	"github.com/samautomateai/gorobot/internal/runtimeintegrity"
)

const tag = "20261211"
const version = "3.15.3"
const upstream = "https://github.com/astral-sh/python-build-standalone/releases/download/" + tag + "/"

type asset struct {
	Name   string
	Digest string
	URL    string `json:"browser_download_url"`
}

func resolve(client *http.Client) (runtimeintegrity.Manifest, error) {
	m := runtimeintegrity.Manifest{SchemaVersion: 1}
	targets := map[string]string{"linux/amd64": "x86_64-unknown-linux-gnu", "linux/arm64": "aarch64-unknown-linux-gnu", "darwin/amd64": "x86_64-apple-darwin", "darwin/arm64": "aarch64-apple-darwin", "windows/amd64": "x86_64-pc-windows-msvc", "windows/arm64": "aarch64-pc-windows-msvc"}
	assets := map[string]asset{}
	for page := 1; page <= 20; page++ {
		endpoint := fmt.Sprintf("https://api.github.com/repos/astral-sh/python-build-standalone/releases/tags/%s", tag)
		if page == 1 {
			var release struct {
				ID         int64
				Draft      bool
				Prerelease bool
				Tag        string `json:"tag_name"`
			}
			if err := get(client, endpoint, &release); err != nil {
				return m, err
			}
			if release.ID <= 0 || release.Draft || release.Prerelease || release.Tag != tag {
				return m, fmt.Errorf("invalid upstream release")
			}
			for p := 1; p <= 20; p++ {
				var batch []asset
				if err := get(client, fmt.Sprintf("https://api.github.com/repos/astral-sh/python-build-standalone/releases/%d/assets?per_page=100&page=%d", release.ID, p), &batch); err != nil {
					return m, err
				}
				for _, a := range batch {
					if _, exists := assets[a.Name]; exists {
						return m, fmt.Errorf("duplicate asset")
					}
					assets[a.Name] = a
				}
				if len(batch) < 100 {
					break
				}
				if p == 20 {
					return m, fmt.Errorf("asset pagination limit")
				}
			}
			break
		}
	}
	for _, platform := range []string{"linux", "windows", "darwin"} {
		for _, arch := range []string{"amd64", "arm64"} {
			name := "cpython-" + version + "+" + tag + "-" + targets[platform+"/"+arch] + "-install_only.tar.gz"
			a, ok := assets[name]
			if !ok || !strings.HasPrefix(a.Digest, "sha256:") || (a.URL != upstream+name && a.URL != upstream+strings.ReplaceAll(name, "+", "%2B")) {
				return m, fmt.Errorf("missing or invalid asset: %s", name)
			}
			m.Runtimes = append(m.Runtimes, runtimeintegrity.Runtime{Name: "cpython", Version: version, Platform: platform, Arch: arch, Status: "resolved", Source: a.URL, SHA256: strings.TrimPrefix(a.Digest, "sha256:")})
		}
	}
	return m, m.Validate(true)
}

func get(client *http.Client, endpoint string, dst any) error {
	req, err := http.NewRequest("GET", endpoint, nil)
	if err != nil {
		return err
	}
	req.Header.Set("Accept", "application/vnd.github+json")
	if token := os.Getenv("GH_TOKEN"); token != "" {
		req.Header.Set("Authorization", "Bearer "+token)
	}
	resp, err := client.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	if resp.StatusCode != 200 {
		return fmt.Errorf("upstream HTTP %d", resp.StatusCode)
	}
	return json.NewDecoder(io.LimitReader(resp.Body, 32<<20)).Decode(dst)
}

func main() {
	client := &http.Client{Timeout: 30 * time.Second, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	m, err := resolve(client)
	if err == nil {
		e := json.NewEncoder(os.Stdout)
		e.SetIndent("", "  ")
		err = e.Encode(m)
	}
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}
