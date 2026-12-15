package syntax

import (
	"fmt"
	"strings"
)

type Statement struct {
	Rows []Row
}

type Section struct {
	Kind       string
	Header     Row
	Statements []Statement
}

type Document struct {
	Preamble []Row
	Sections []Section
	// Errors are non-fatal problems such as invalid language configuration.
	Errors []DocError
}

// DocError is a non-fatal parsing error tied to a line.
type DocError struct {
	Line    int
	Message string
}

func sectionKind(s string) string {
	s = strings.TrimSpace(s)
	if !strings.HasPrefix(s, "***") || !strings.HasSuffix(s, "***") {
		return ""
	}
	switch Active.Header(s) {
	case "Settings":
		return "settings"
	case "Variables":
		return "variables"
	case "Test Cases":
		return "tests"
	case "Tasks":
		return "tasks"
	case "Keywords":
		return "keywords"
	case "Comments":
		return "comments"
	}
	switch strings.ToLower(strings.TrimSpace(strings.Trim(s, "*"))) {
	case "settings", "setting":
		return "settings"
	case "variables", "variable":
		return "variables"
	case "test cases", "test case":
		return "tests"
	case "tasks", "task":
		return "tasks"
	case "keywords", "keyword":
		return "keywords"
	case "comments", "comment":
		return "comments"
	}
	return ""
}

// Parse builds a structural AST without executing or resolving keywords.
func Parse(source string) (Document, error) {
	var doc Document
	rows, err := Lex(source)
	if err != nil {
		return doc, err
	}
	for _, row := range rows {
		cells := row.Cells
		if len(cells) == 0 {
			continue
		}
		first := strings.TrimSpace(cells[0].Text)
		if kind := sectionKind(first); kind != "" {
			doc.Sections = append(doc.Sections, Section{Kind: kind, Header: row})
			continue
		}
		if strings.HasPrefix(first, "***") {
			return doc, fmt.Errorf("line %d: unknown section", row.Line)
		}
		if len(doc.Sections) == 0 {
			doc.Preamble = append(doc.Preamble, row)
			configureLanguage(&doc, row)
			continue
		}
		s := &doc.Sections[len(doc.Sections)-1]
		if s.Kind == "comments" {
			s.Statements = append(s.Statements, Statement{Rows: []Row{row}})
			continue
		}
		i := 0
		for i < len(cells) && strings.TrimSpace(cells[i].Text) == "" {
			i++
		}
		if i == len(cells) || strings.HasPrefix(cells[i].Text, "#") {
			continue
		}
		if cells[i].Text == "..." {
			if len(s.Statements) == 0 {
				return doc, fmt.Errorf("line %d: orphan continuation", row.Line)
			}
			st := &s.Statements[len(s.Statements)-1]
			st.Rows = append(st.Rows, row)
			continue
		}
		s.Statements = append(s.Statements, Statement{Rows: []Row{row}})
	}
	return doc, nil
}

// configureLanguage handles "language: X" rows before the first section.
func configureLanguage(doc *Document, row Row) {
	if !strings.Contains(row.Cells[0].Text, ":") {
		return
	}
	texts := make([]string, len(row.Cells))
	for i, c := range row.Cells {
		texts[i] = c.Text
	}
	config, value, _ := strings.Cut(strings.Join(texts, " "), ":")
	if strings.ToLower(config) != "language" {
		return
	}
	value = strings.TrimSpace(value)
	if err := Active.Add(value); err != nil {
		doc.Errors = append(doc.Errors, DocError{Line: row.Line, Message: fmt.Sprintf("Invalid language configuration: Language '%s' not found nor importable as a language module.", value)})
	}
}
