// Package syntax implements the native Robot Framework language front end.
package syntax

import (
	"fmt"
	"strings"
	"unicode"
	"unicode/utf8"
)

// Cell retains raw text and one-based byte column.
type Cell struct {
	Text   string
	Column int
}

type Row struct {
	Line  int
	Cells []Cell
}

// Lex handles space-separated rows. Empty leading cells represent indentation.
// Pipe syntax, localisation and semantic interpretation are not yet supported.
func Lex(source string) ([]Row, error) {
	if !utf8.ValidString(source) {
		return nil, fmt.Errorf("invalid UTF-8")
	}
	source = strings.TrimPrefix(source, "\ufeff")
	var rows []Row
	for i, line := range strings.Split(source, "\n") {
		line = strings.TrimSuffix(line, "\r")
		if isPipeRow(line) {
			row, err := lexPipe(line, i+1)
			if err != nil {
				return nil, err
			}
			rows = append(rows, row)
			continue
		}
		rows = append(rows, splitSpaces(line, i+1))
	}
	return rows, nil
}

// isPySpace is Python's str.isspace() for one character, which is what the
// `\s` of Robot Framework's separator regexp matches.
func isPySpace(r rune) bool {
	switch r {
	case 0x1c, 0x1d, 0x1e, 0x1f:
		return true
	}
	return unicode.IsSpace(r)
}

// splitSpaces is Tokenizer._split_from_spaces on the right-stripped line:
// cells are separated by two or more whitespace characters or a tab.
// Backslashes do not protect whitespace from being a separator.
func splitSpaces(line string, number int) Row {
	row := Row{Line: number}
	line = strings.TrimRightFunc(line, isPySpace)
	start := 0
	for j := 0; j < len(line); {
		r, size := utf8.DecodeRuneInString(line[j:])
		if !isPySpace(r) {
			j += size
			continue
		}
		end := j
		count, tab := 0, false
		for j < len(line) {
			r, size = utf8.DecodeRuneInString(line[j:])
			if !isPySpace(r) {
				break
			}
			count++
			tab = tab || r == '\t'
			j += size
		}
		if count >= 2 || tab {
			row.Cells = append(row.Cells, Cell{Text: line[start:end], Column: start + 1})
			start = j
		}
	}
	if start < len(line) {
		row.Cells = append(row.Cells, Cell{Text: line[start:], Column: start + 1})
	}
	return row
}

// isPipeRow is Tokenizer._tokenize_line's check: a pipe in the first column
// followed by whitespace or the end of the line.
func isPipeRow(line string) bool {
	if !strings.HasPrefix(line, "|") {
		return false
	}
	if len(line) == 1 {
		return true
	}
	r, _ := utf8.DecodeRuneInString(line[1:])
	return isPySpace(r)
}

// lexPipe is Tokenizer._split_from_pipes on the right-stripped line: cells
// are separated by a pipe surrounded by whitespace (or line start/end).
func lexPipe(line string, number int) (Row, error) {
	row := Row{Line: number}
	line = strings.TrimRightFunc(line, isPySpace)
	start := skipSpaces(line, 1)
	segment := start // where the current split's string (\A) begins
	for i := start; i < len(line); {
		r, size := utf8.DecodeRuneInString(line[i:])
		if r != '|' {
			i += size
			continue
		}
		wsStart := i
		for wsStart > segment {
			pr, psize := utf8.DecodeLastRuneInString(line[:wsStart])
			if !isPySpace(pr) {
				break
			}
			wsStart -= psize
		}
		atStart := i == segment
		after := i + 1
		nextIsSpace := after == len(line)
		if !nextIsSpace {
			nr, _ := utf8.DecodeRuneInString(line[after:])
			nextIsSpace = isPySpace(nr)
		}
		if (wsStart == i && !atStart) || !nextIsSpace {
			i += size
			continue
		}
		row.Cells = append(row.Cells, Cell{Text: line[start:wsStart], Column: start + 1})
		start = skipSpaces(line, after)
		segment = start
		i = start
	}
	if start < len(line) {
		row.Cells = append(row.Cells, Cell{Text: line[start:], Column: start + 1})
	}
	// Tokenizer._remove_trailing_empty
	for len(row.Cells) > 0 && row.Cells[len(row.Cells)-1].Text == "" {
		row.Cells = row.Cells[:len(row.Cells)-1]
	}
	return row, nil
}

func skipSpaces(line string, i int) int {
	for i < len(line) {
		r, size := utf8.DecodeRuneInString(line[i:])
		if !isPySpace(r) {
			break
		}
		i += size
	}
	return i
}
