package main

import (
	"fmt"
	"os"

	"github.com/samautomateai/gorobot/internal/quality"
)

func run() error {
	if len(os.Args) != 2 {
		return fmt.Errorf("usage: gorobot-quality COVERAGE_PROFILE")
	}
	f, err := os.Open(os.Args[1])
	if err != nil {
		return err
	}
	defer f.Close()
	all, core, err := quality.ReadCoverage(f)
	if err != nil {
		return err
	}
	fmt.Printf("Overall: %.2f%% (required 90%%)\nCore syntax: %.2f%% (required 95%%)\n", all.Percent(), core.Percent())
	if all.Percent() < 90 || core.Percent() < 95 {
		return fmt.Errorf("coverage acceptance thresholds not met")
	}
	return nil
}

func main() {
	if err := run(); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}
