package runtimeintegrity

import (
	"strings"
	"testing"
)

func TestVerify(t *testing.T) {
	const digest = "ba7816bf8f01cfea414140de5dae2223b00361a396177a9cb410ff61f20015ad"
	for _, tc := range []struct {
		name, data, hash string
		ok               bool
	}{
		{"valid", "abc", digest, true},
		{"tampered", "abcd", digest, false},
		{"malformed", "abc", "bad", false},
		{"missing", "abc", "", false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if err := Verify(strings.NewReader(tc.data), tc.hash); (err == nil) != tc.ok {
				t.Fatalf("unexpected result: %v", err)
			}
		})
	}
}
