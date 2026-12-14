package runtimeintegrity

import (
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"net/url"
	"regexp"
)

type Runtime struct {
	Name, Version, Platform, Arch, Status, Source, SHA256 string
}

type Manifest struct {
	SchemaVersion int
	Runtimes      []Runtime
}

var exactVersion = regexp.MustCompile(`^3\.15\.[0-9]+$`)

func Decode(r io.Reader) (Manifest, error) {
	var m Manifest
	d := json.NewDecoder(r)
	d.DisallowUnknownFields()
	if err := d.Decode(&m); err != nil {
		return m, err
	}
	if err := d.Decode(new(any)); err != io.EOF {
		return m, fmt.Errorf("unexpected trailing manifest data")
	}
	return m, nil
}

func (m Manifest) Validate(release bool) error {
	if m.SchemaVersion != 1 || len(m.Runtimes) != 6 {
		return fmt.Errorf("expected schema 1 and six runtime targets")
	}
	seen := map[string]bool{}
	for _, r := range m.Runtimes {
		key := r.Platform + "/" + r.Arch
		if seen[key] || r.Name != "cpython" {
			return fmt.Errorf("duplicate or unsupported runtime: %s", key)
		}
		seen[key] = true
		if r.Platform != "linux" && r.Platform != "windows" && r.Platform != "darwin" {
			return fmt.Errorf("unsupported platform: %s", key)
		}
		if r.Arch != "amd64" && r.Arch != "arm64" {
			return fmt.Errorf("unsupported architecture: %s", key)
		}
		switch r.Status {
		case "unresolved":
			if release || r.Version != "3.15" || r.Source != "" || r.SHA256 != "" {
				return fmt.Errorf("unresolved or inconsistent runtime: %s", key)
			}
		case "resolved":
			u, err := url.Parse(r.Source)
			if err != nil || u.Scheme != "https" || u.Hostname() == "" || u.User != nil || u.Fragment != "" || !exactVersion.MatchString(r.Version) {
				return fmt.Errorf("invalid runtime source or version: %s", key)
			}
			hash, err := hex.DecodeString(r.SHA256)
			if err != nil || len(hash) != 32 {
				return fmt.Errorf("invalid runtime digest: %s", key)
			}
		default:
			return fmt.Errorf("unknown runtime status: %s", key)
		}
	}
	return nil
}
