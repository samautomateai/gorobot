package main

import (
	"encoding/json"
	"flag"
	"fmt"
	"os"
	"os/exec"
)

type task struct {
	ID      string
	Status  string
	Command []string
}

func run(check bool) error {
	return generate("engineering/data/generation.json", check, execute, gitStatus)
}

func execute(args []string) error {
	cmd := exec.Command(args[0], args[1:]...)
	cmd.Stdout, cmd.Stderr = os.Stdout, os.Stderr
	return cmd.Run()
}

func gitStatus() ([]byte, error) {
	return exec.Command("git", "status", "--porcelain", "--untracked-files=all").Output()
}

func generate(path string, check bool, execute func([]string) error, status func() ([]byte, error)) error {
	raw, err := os.ReadFile(path)
	if err != nil {
		return err
	}
	var manifest struct {
		SchemaVersion int
		Tasks         []task
	}
	if err := json.Unmarshal(raw, &manifest); err != nil {
		return err
	}
	if manifest.SchemaVersion != 1 || len(manifest.Tasks) == 0 {
		return fmt.Errorf("invalid generation manifest")
	}
	for _, t := range manifest.Tasks {
		switch t.Status {
		case "planned":
			fmt.Printf("Planned: %s\n", t.ID)
			continue
		case "active":
		default:
			return fmt.Errorf("invalid task status: %s", t.Status)
		}
		if len(t.Command) == 0 {
			return fmt.Errorf("empty command: %s", t.ID)
		}
		if err := execute(t.Command); err != nil {
			return fmt.Errorf("%s: %w", t.ID, err)
		}
	}
	if check {
		out, err := status()
		if err != nil {
			return err
		}
		if len(out) != 0 {
			return fmt.Errorf("working tree differs after generation:\n%s", out)
		}
	}
	return nil
}

func main() {
	check := flag.Bool("check", false, "regenerate and require a clean working tree")
	flag.Parse()
	if err := run(*check); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}
