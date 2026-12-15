package php

import (
	"strings"

	"github.com/dimasma0305/php-parser-go/ast"
)

// EnclosingLines returns the innermost named PHP scope for each source line.
// A declaration's name belongs to its parent, even when attributes precede it.
// Unreliable source positions are not used on a failed or partial parse.
func EnclosingLines(lines []string) []string {
	nodes, diagnostics, err := parsePHP([]byte(strings.Join(lines, "\n")))
	if err != nil || len(diagnostics) != 0 {
		return nil
	}

	labels := make([]string, len(lines))
	for _, root := range nodes {
		ast.Walk(root, func(n ast.Node) bool {
			var kind string
			var name ast.Node
			switch t := n.(type) {
			case *ast.StmtClass:
				kind, name = "class", t.Name
			case *ast.StmtInterface:
				kind, name = "interface", t.Name
			case *ast.StmtTrait:
				kind, name = "trait", t.Name
			case *ast.StmtEnum:
				kind, name = "enum", t.Name
			case *ast.StmtFunction:
				kind, name = "function", t.Name
			case *ast.StmtClassMethod:
				kind, name = "function", t.Name
			default:
				return true
			}
			// AST lines are one-based. The first index after the name line
			// is the line number itself. Nested scopes replace outer labels.
			start, end := n.StartLine(), n.EndLine()
			label := ""
			if name != nil {
				start = name.StartLine()
				label = kind + " " + nameToString(name)
			}
			if start < 1 || end > len(labels) {
				return true
			}
			for i := start; i < end; i++ {
				labels[i] = label
			}
			return true
		})
	}
	return labels
}
