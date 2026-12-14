// Package syntax implements the native Robot Framework language front end.
package syntax

import (
	"fmt"
	"strings"
	"unicode/utf8"
)

// Cell retains raw text and one-based byte column.
type Cell struct {
	Text string
	Column int
}

type Row struct {
	Line int
	Cells []Cell
}

// Lex handles space-separated rows. Empty leading cells represent indentation.
// Pipe syntax, localisation and semantic interpretation are not yet supported.
func Lex(source string) ([]Row,error) {
	if !utf8.ValidString(source) {
		return nil,fmt.Errorf("invalid UTF-8")
	}
	source=strings.TrimPrefix(source,"\ufeff")
	var rows []Row
	for i,line:=range strings.Split(source,"\n") {
		line=strings.TrimSuffix(line,"\r")
		if strings.HasPrefix(strings.TrimSpace(line),"|") {
			return nil,fmt.Errorf("line %d: pipe syntax not supported",i+1)
		}
		row:=Row{Line:i+1}
		start:=0
		for j:=0;j<len(line); {
			if line[j]=='\\' && j+1<len(line) {
				j+=2
				continue
			}
			if line[j]!=' ' && line[j]!='\t' {
				j++
				continue
			}
			end:=j
			for j<len(line)&&(line[j]==' '||line[j]=='\t'){j++}
			if j-end>=2 || strings.Contains(line[end:j],"\t") {
				row.Cells=append(row.Cells,Cell{Text:line[start:end],Column:start+1})
				start=j
			}
		}
		if start<len(line) {
			row.Cells=append(row.Cells,Cell{Text:strings.TrimRight(line[start:]," "),Column:start+1})
		}
		rows=append(rows,row)
	}
	return rows,nil
}
