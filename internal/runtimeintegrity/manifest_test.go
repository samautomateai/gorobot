package runtimeintegrity

import (
	"strings"
	"testing"
)

func fixture() Manifest {
	m := Manifest{SchemaVersion: 1}
	for _, p := range []string{"linux", "windows", "darwin"} {
		for _, a := range []string{"amd64", "arm64"} {
			m.Runtimes = append(m.Runtimes, Runtime{Name: "cpython", Version: "3.15", Platform: p, Arch: a, Status: "unresolved"})
		}
	}
	return m
}

func TestManifest(t *testing.T) {
	m := fixture()
	if err := m.Validate(false); err != nil {
		t.Fatal(err)
	}
	if m.Validate(true) == nil {
		t.Fatal("accepted unresolved release")
	}
	for i := range m.Runtimes {
		r := &m.Runtimes[i]
		r.Status, r.Version, r.Source, r.SHA256 = "resolved", "3.15.0", "https://example.invalid/runtime", strings.Repeat("ab", 32)
	}
	if err := m.Validate(true); err != nil {
		t.Fatal(err)
	}
	m.Runtimes[0].Source = "http://example.invalid/runtime"
	if m.Validate(true) == nil {
		t.Fatal("accepted insecure URL")
	}
	m = fixture()
	m.Runtimes[0] = m.Runtimes[1]
	if m.Validate(false) == nil {
		t.Fatal("accepted duplicate target")
	}
}

func TestDecode(t *testing.T) {
	for _, raw := range []string{`{"unknown":1}`, `{} {}`, `{`} {
		if _, err := Decode(strings.NewReader(raw)); err == nil {
			t.Fatalf("accepted %s", raw)
		}
	}
}
