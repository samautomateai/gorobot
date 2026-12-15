package main

import (
	"bytes"
	"encoding/json"
	"flag"
	"fmt"
	"html/template"
	"os"
	"path/filepath"
)

type milestone struct {
	ID, Name, Status string
}

type progress struct {
	Milestones []milestone
	Ledger     []string
}

type view struct {
	Title, Page string
	Data        progress
	Closed      int
}

// milestoneCount is the size of the milestone catalogue: M0-M24 for the
// original plan plus M25 (integrated tooling) and M26 (multi-language SDKs).
const milestoneCount = 27

func generate(root string, check bool) error {
	raw, err := os.ReadFile(filepath.Join(root, "engineering/data/progress.json"))
	if err != nil {
		return err
	}
	var d progress
	if err := json.Unmarshal(raw, &d); err != nil {
		return err
	}
	if len(d.Milestones) != milestoneCount || len(d.Ledger) == 0 {
		return fmt.Errorf("invalid progress catalogue")
	}
	closed := 0
	for i, m := range d.Milestones {
		if m.ID != fmt.Sprintf("M%d", i) || m.Name == "" {
			return fmt.Errorf("invalid milestone %d", i)
		}
		switch m.Status {
		case "Closed":
			closed++
		case "Planned", "In progress", "Blocked":
		default:
			return fmt.Errorf("invalid milestone status %q", m.Status)
		}
	}
	t, err := template.ParseFiles(filepath.Join(root, "engineering/templates/report.html"))
	if err != nil {
		return err
	}
	for _, p := range []struct{ key, title string }{{"index", "Overview"}, {"roadmap", "Roadmap"}, {"ledger", "Implementation ledger"}} {
		var b bytes.Buffer
		if err := t.Execute(&b, view{p.title, p.key, d, closed}); err != nil {
			return err
		}
		path := filepath.Join(root, "reports", p.key+".html")
		if check {
			old, err := os.ReadFile(path)
			if err != nil || !bytes.Equal(old, b.Bytes()) {
				return fmt.Errorf("stale report: %s", path)
			}
		} else if err := os.WriteFile(path, b.Bytes(), 0644); err != nil {
			return err
		}
	}
	return nil
}

func main() {
	root := flag.String("root", ".", "repository root")
	check := flag.Bool("check", false, "verify generated reports")
	flag.Parse()
	if err := generate(*root, *check); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}
