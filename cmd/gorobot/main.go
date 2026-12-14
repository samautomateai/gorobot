package main

import (
	"encoding/json"
	"fmt"
	"io"
	"os"

	"github.com/samautomateai/gorobot/internal/syntax"
)

func run(args []string, out, stderr io.Writer) int {
	if len(args) == 1 && args[0] == "--version" {
		fmt.Fprintln(out, "GoRobot 0.0.1-dev (RF target 7.5.1)")
		return 0
	}
	if len(args) == 2 && args[0] == "parse" {
		raw, err := os.ReadFile(args[1])
		if err == nil {
			var doc syntax.Document
			doc, err = syntax.Parse(string(raw))
			if err == nil {
				var model syntax.Model
				model, err = syntax.BuildModel(doc)
				if err == nil {
					enc := json.NewEncoder(out)
					enc.SetIndent("", "  ")
					err = enc.Encode(model)
				}
			}
		}
		if err != nil {
			fmt.Fprintln(stderr, err)
			return 1
		}
		return 0
	}
	fmt.Fprintln(stderr, "Usage: gorobot --version | gorobot parse FILE (native execution not implemented)")
	return 2
}

func main() { os.Exit(run(os.Args[1:], os.Stdout, os.Stderr)) }
