package main

import (
	"os"
	"testing"
)

func TestVerify(t *testing.T) {
	raw, err := os.ReadFile("../../LICENSE")
	if err != nil {
		t.Fatal(err)
	}
	if err := verify(raw); err != nil {
		t.Fatal(err)
	}
	if err := verify([]byte("Apache License")); err == nil {
		t.Fatal("incomplete licence accepted")
	}
}
