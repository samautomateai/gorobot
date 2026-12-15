package syntax

import "fmt"

type Node struct {
	Instruction Instruction `json:"instruction"`
	Body        []Node      `json:"body,omitempty"`
	Branches    []Node      `json:"branches,omitempty"`
	EndLine     int         `json:"end_line,omitempty"`
	// Errors are Robot Framework style structural errors (lenient builds only).
	Errors []string `json:"errors,omitempty"`
}

type frame struct {
	node *Node
	body *[]Node
	last string
}

func BuildTree(instructions []Instruction) ([]Node, error) {
	var roots []Node
	stack := []frame{{body: &roots}}
	for _, in := range instructions {
		top := &stack[len(stack)-1]
		if in.Kind != "control" {
			*top.body = append(*top.body, Node{Instruction: in})
			continue
		}
		switch in.Name {
		case "IF", "FOR", "WHILE", "TRY", "GROUP":
			if in.Name == "IF" && (len(in.Arguments) > 1 || len(in.Assignments) > 0) {
				// Inline IF: the whole construct lives on one logical row.
				*top.body = append(*top.body, Node{Instruction: in})
				continue
			}
			*top.body = append(*top.body, Node{Instruction: in})
			n := &(*top.body)[len(*top.body)-1]
			stack = append(stack, frame{node: n, body: &n.Body, last: in.Name})
		case "ELSE IF", "ELSE", "EXCEPT", "FINALLY":
			if top.node == nil {
				return nil, fmt.Errorf("line %d: unexpected %s", in.Line, in.Name)
			}
			owner := top.node.Instruction.Name
			valid := false
			switch owner {
			case "IF":
				valid = (in.Name == "ELSE IF" || in.Name == "ELSE") && top.last != "ELSE"
			case "TRY":
				valid = (in.Name == "EXCEPT" && (top.last == "TRY" || top.last == "EXCEPT")) ||
					(in.Name == "ELSE" && top.last == "EXCEPT") ||
					(in.Name == "FINALLY" && (top.last == "TRY" || top.last == "EXCEPT" || top.last == "ELSE"))
			}
			if !valid {
				return nil, fmt.Errorf("line %d: invalid %s in %s", in.Line, in.Name, owner)
			}
			top.node.Branches = append(top.node.Branches, Node{Instruction: in})
			top.body = &top.node.Branches[len(top.node.Branches)-1].Body
			top.last = in.Name
		case "END":
			if top.node == nil || len(in.Arguments) != 0 {
				return nil, fmt.Errorf("line %d: invalid END", in.Line)
			}
			if top.node.Instruction.Name == "TRY" && top.last == "TRY" {
				return nil, fmt.Errorf("line %d: TRY requires EXCEPT or FINALLY", in.Line)
			}
			top.node.EndLine = in.Line
			stack = stack[:len(stack)-1]
		case "BREAK", "CONTINUE":
			loop := false
			for _, f := range stack {
				if f.node != nil && (f.node.Instruction.Name == "FOR" || f.node.Instruction.Name == "WHILE") {
					loop = true
					break
				}
			}
			if !loop {
				return nil, fmt.Errorf("line %d: %s outside loop", in.Line, in.Name)
			}
			*top.body = append(*top.body, Node{Instruction: in})
		default:
			*top.body = append(*top.body, Node{Instruction: in})
		}
	}
	if len(stack) != 1 {
		n := stack[len(stack)-1].node
		return nil, fmt.Errorf("line %d: unclosed %s", n.Instruction.Line, n.Instruction.Name)
	}
	return roots, nil
}
