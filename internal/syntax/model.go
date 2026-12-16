package syntax

import (
	"fmt"
	"strings"

	"github.com/samautomateai/gorobot/internal/variables"
)

type Model struct {
	Settings  []Instruction `json:"settings"`
	Variables []Instruction `json:"variables"`
	Tests     []Definition  `json:"tests"`
	Keywords  []Definition  `json:"keywords"`
}

type Definition struct {
	Name string        `json:"name"`
	Kind string        `json:"kind"`
	Line int           `json:"line"`
	Body []Instruction `json:"body"`
	Tree []Node        `json:"tree"`
}

type Instruction struct {
	Kind        string   `json:"kind"`
	Name        string   `json:"name"`
	Arguments   []string `json:"arguments"`
	Assignments []string `json:"assignments,omitempty"`
	Line        int      `json:"line"`
	// RowBreaks lists argument indexes that start a new physical row
	// (continuation lines); documentation joins such rows with newlines.
	RowBreaks []int `json:"-"`
	// Orig is the setting name as written, before translation.
	Orig string `json:"-"`
}

// statementCellsRows returns cell values and the value indexes where each
// continuation row starts.
func statementCellsRows(st Statement) ([]string, []int) {
	var values []string
	var breaks []int
	for i, row := range st.Rows {
		if i > 0 {
			breaks = append(breaks, len(values))
		}
		cells := row.Cells
		if i > 0 {
			for len(cells) > 0 && cells[0].Text == "" {
				cells = cells[1:]
			}
			if len(cells) > 0 && cells[0].Text == "..." {
				cells = cells[1:]
			}
		}
		for _, c := range cells {
			if strings.HasPrefix(c.Text, "#") {
				break
			}
			values = append(values, c.Text)
		}
	}
	return values, breaks
}

// assignment mirrors Robot Framework's is_assign with an optional assign
// mark, nested variables and item access: the whole cell must be exactly one
// $, @ or & variable.
func assignment(s string) bool { return variables.IsAssign(s, true) }

func instruction(cells []string, line int, kind string) (Instruction, error) {
	out := Instruction{Kind: kind, Line: line}
	// TestCaseSettingLexer looks at the first cell only, before assignments.
	isSetting := kind == "call" && len(cells) > 0 && strings.HasPrefix(cells[0], "[") && strings.HasSuffix(cells[0], "]")
	if kind == "call" && !isSetting {
		for len(cells) > 0 && assignment(cells[0]) {
			out.Assignments = append(out.Assignments, cells[0])
			cells = cells[1:]
		}
	}
	if len(cells) == 0 || cells[0] == "" {
		return out, fmt.Errorf("line %d: missing instruction name", line)
	}
	out.Name = cells[0]
	out.Arguments = cells[1:]
	if kind == "setting" {
		out.Orig = out.Name
		out.Name = Active.Setting(out.Name)
	}
	if kind == "call" {
		if isSetting {
			out.Kind = "setting"
			out.Orig = strings.TrimSpace(out.Name[1 : len(out.Name)-1])
			out.Name = "[" + Active.Setting(out.Orig) + "]"
		}
		switch out.Name {
		case "IF", "ELSE IF", "ELSE", "END", "FOR", "WHILE", "TRY", "EXCEPT", "FINALLY", "RETURN", "BREAK", "CONTINUE", "VAR", "GROUP":
			out.Kind = "control"
		}
	}
	return out, nil
}

// BuildModel classifies declarations and body rows without evaluating them.
// Structural errors in control structures are returned as errors.
func BuildModel(doc Document) (Model, error) { return buildModel(doc, false) }

// BuildModelLenient is BuildModel with Robot Framework's error recovery:
// control structure problems are attached to nodes (see BuildTreeLenient).
func BuildModelLenient(doc Document) (Model, error) { return buildModel(doc, true) }

func buildModel(doc Document, lenient bool) (Model, error) {
	var m Model
	for _, section := range doc.Sections {
		var current *Definition
		for _, st := range section.Statements {
			cells, breaks := statementCellsRows(st)
			total := len(cells)
			if len(cells) == 0 {
				continue
			}
			line := st.Rows[0].Line
			switch section.Kind {
			case "settings", "variables":
				kind := "setting"
				if section.Kind == "variables" {
					kind = "variable"
				}
				item, err := instruction(cells, line, kind)
				if err != nil {
					return m, err
				}
				item.RowBreaks = shiftBreaks(breaks, 1)
				if kind == "setting" {
					m.Settings = append(m.Settings, item)
				} else {
					m.Variables = append(m.Variables, item)
				}
			case "tests", "tasks", "keywords":
				if cells[0] != "" {
					kind := "test"
					if section.Kind == "tasks" {
						kind = "task"
					}
					if section.Kind == "keywords" {
						kind = "keyword"
					}
					def := Definition{Name: cells[0], Kind: kind, Line: line}
					if kind == "keyword" {
						m.Keywords = append(m.Keywords, def)
						current = &m.Keywords[len(m.Keywords)-1]
					} else {
						m.Tests = append(m.Tests, def)
						current = &m.Tests[len(m.Tests)-1]
					}
					cells = cells[1:]
				}
				for len(cells) > 0 && cells[0] == "" {
					cells = cells[1:]
				}
				if len(cells) == 0 {
					continue
				}
				if current == nil {
					if !lenient {
						return m, fmt.Errorf("line %d: body without declaration", line)
					}
					// Robot Framework creates a test or keyword with an empty
					// name, which is reported when it is used.
					kind := map[string]string{"tests": "test", "tasks": "task", "keywords": "keyword"}[section.Kind]
					def := Definition{Name: "", Kind: kind, Line: line}
					if kind == "keyword" {
						m.Keywords = append(m.Keywords, def)
						current = &m.Keywords[len(m.Keywords)-1]
					} else {
						m.Tests = append(m.Tests, def)
						current = &m.Tests[len(m.Tests)-1]
					}
				}
				dropped := total - len(cells)
				item, err := instruction(cells, line, "call")
				if err != nil && !(lenient && item.Kind == "call" && len(item.Assignments) > 0) {
					return m, err
				}
				item.RowBreaks = shiftBreaks(breaks, dropped+len(item.Assignments)+1)
				current.Body = append(current.Body, item)
			}
		}
	}
	for _, defs := range [][]Definition{m.Tests, m.Keywords} {
		for i := range defs {
			if lenient {
				defs[i].Tree = BuildTreeLenient(defs[i].Body, defs[i].Kind == "keyword")
				continue
			}
			tree, err := BuildTree(defs[i].Body)
			if err != nil {
				return m, err
			}
			defs[i].Tree = tree
		}
	}
	return m, nil
}

func shiftBreaks(breaks []int, by int) []int {
	var out []int
	for _, b := range breaks {
		if b-by > 0 {
			out = append(out, b-by)
		}
	}
	return out
}
