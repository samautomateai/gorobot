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

// sectionKind classifies a section header marker the way Robot Framework's
// FileContext._handles_section does: any first cell starting with "*" is a
// header; it is normalized by stripping "*" and spaces. Unknown headers
// return "invalid".
func sectionKind(s string) string {
	s = strings.TrimSpace(s)
	if !strings.HasPrefix(s, "*") {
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
	// Singular English headers are deprecated but still recognized.
	switch PyTitle(strings.Trim(strings.Join(strings.Fields(s), " "), "* ")) {
	case "Setting":
		return "settings"
	case "Variable":
		return "variables"
	case "Test Case":
		return "tests"
	case "Task":
		return "tasks"
	case "Keyword":
		return "keywords"
	case "Comment":
		return "comments"
	}
	return "invalid"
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
		if len(doc.Sections) == 0 {
			doc.Preamble = append(doc.Preamble, row)
			configureLanguage(&doc, row)
			continue
		}
		s := &doc.Sections[len(doc.Sections)-1]
		if s.Kind == "comments" || s.Kind == "invalid" {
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
				// Continues the section header row, which is ignored.
				continue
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
