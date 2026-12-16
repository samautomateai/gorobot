package main

import (
	"flag"
	"fmt"
	"os"

	"github.com/samautomateai/gorobot/internal/runtimeintegrity"
)

func run(args []string) error {
	flags := flag.NewFlagSet("gorobot-runtime", flag.ContinueOnError)
	path := flags.String("file", "", "local runtime artifact")
	digest := flags.String("sha256", "", "trusted expected SHA-256")
	manifest := flags.String("manifest", "", "runtime manifest to validate")
	release := flags.Bool("release", false, "require resolved manifest metadata")
	if err := flags.Parse(args); err != nil {
		return err
	}
	if flags.NArg() != 0 {
		return fmt.Errorf("unexpected positional arguments")
	}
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
	if err := run(os.Args[1:]); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
	fmt.Println("Validation passed")
}
