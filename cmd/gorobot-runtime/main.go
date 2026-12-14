package main

import (
	"flag"
	"fmt"
	"os"

	"github.com/samautomateai/gorobot/internal/runtimeintegrity"
)

func run() error {
	path := flag.String("file", "", "local runtime artifact")
	digest := flag.String("sha256", "", "trusted expected SHA-256")
	manifest := flag.String("manifest", "", "runtime manifest to validate")
	release := flag.Bool("release", false, "require resolved manifest metadata")
	flag.Parse()
	if *manifest != "" {
		if *path != "" || *digest != "" {
			return fmt.Errorf("manifest and artifact modes are exclusive")
		}
		f, err := os.Open(*manifest)
		if err != nil {
			return err
		}
		defer f.Close()
		m, err := runtimeintegrity.Decode(f)
		if err != nil {
			return err
		}
		return m.Validate(*release)
	}
	if *release || *path == "" || *digest == "" {
		return fmt.Errorf("provide manifest or file and sha256")
	}
	f, err := os.Open(*path)
	if err != nil {
		return err
	}
	defer f.Close()
	return runtimeintegrity.Verify(f, *digest)
}

func main() {
	if err := run(); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
	fmt.Println("Validation passed")
}
