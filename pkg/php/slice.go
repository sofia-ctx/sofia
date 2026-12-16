package php

import (
	"cmp"
	"fmt"
	"slices"

	"github.com/dimasma0305/php-parser-go/ast"
)

// SourceSlice holds original PHP source and its one-based, inclusive line range.
type SourceSlice struct {
	Symbol    string `json:"symbol"`
	Text      string `json:"text"`
	StartLine int    `json:"start_line"`
	EndLine   int    `json:"end_line"`
	Err       error  `json:"-"`
}

// Slice returns original source for a type, function, method, property or hook.
// Examples: Example, Example::run, $value, Example::$value, Example::$value::get.
// Bare names must be unambiguous. Parse errors are never normalized or ignored.
func Slice(src []byte, symbol string) (text string, names []string, err error) {
	results, names, err := SliceMany(src, []string{symbol})
	if err != nil {
		return "", nil, err
	}
	return results[0].Text, names, results[0].Err
}

// SliceMany parses the original PHP source once and returns a result for each
// requested selector in order. Missing and ambiguous selectors have Err set
// and return the available names. A parse error prevents all selections.
func SliceMany(src []byte, symbols []string) ([]SourceSlice, []string, error) {
	type match struct {
		node  ast.Node
		count int
	}
	matches := make(map[string]match, len(symbols))
	for _, symbol := range symbols {
		matches[symbol] = match{}
	}
	add := func(symbol string, n ast.Node) {
		if m, ok := matches[symbol]; ok {
			matches[symbol] = match{node: n, count: m.count + 1}
		}
	}
	var available []string
	err := walkSliceSymbols(src, func(bare, qualified string, n ast.Node) {
		available = append(available, qualified)
		if !validSlicePosition(src, n) {
			return
		}
		add(bare, n)
		if qualified != bare {
			add(qualified, n)
		}
	})
	if err != nil {
		return nil, nil, err
	}

	results := make([]SourceSlice, 0, len(symbols))
	var names []string
	for _, symbol := range symbols {
		m := matches[symbol]
		if m.count == 1 {
			results = append(results, newSourceSlice(src, symbol, m.node))
			continue
		}
		names = available
		err := fmt.Errorf("symbol %q not found", symbol)
		if m.count > 1 {
			err = fmt.Errorf("symbol %q is ambiguous; use a qualified name", symbol)
		}
		results = append(results, SourceSlice{Symbol: symbol, Err: err})
	}
	return results, names, nil
}

// Declarations returns all named function and method declarations that match
// symbol exactly by bare name. It requires a clean original parse.
func Declarations(src []byte, symbol string) ([]SourceSlice, error) {
	type declaration struct {
		offset int
		source SourceSlice
	}
	var found []declaration
	err := walkSliceSymbols(src, func(bare, qualified string, n ast.Node) {
		if symbol != bare {
			return
		}
		switch n.(type) {
		case *ast.StmtFunction, *ast.StmtClassMethod:
			if validSlicePosition(src, n) {
				found = append(found, declaration{offset: n.StartFilePos(), source: newSourceSlice(src, qualified, n)})
			}
		}
	})
	if err != nil {
		return nil, err
	}
	slices.SortFunc(found, func(a, b declaration) int { return cmp.Compare(a.offset, b.offset) })
	var results []SourceSlice
	for _, d := range found {
		results = append(results, d.source)
	}
	return results, nil
}

func walkSliceSymbols(src []byte, consider func(bare, qualified string, n ast.Node)) error {
	nodes, diagnostics, err := parsePHP(src)
	if err != nil {
		return err
	}
	if len(diagnostics) > 0 {
		return parseError("source", diagnostics)
	}
	s := slicer{consider: consider}
	for _, n := range nodes {
		ast.Walk(n, s.visit)
	}
	return nil
}

type slicer struct {
	consider func(bare, qualified string, n ast.Node)
}

func (s *slicer) visit(n ast.Node) bool {
	switch t := n.(type) {
	case *ast.StmtFunction:
		s.consider(nameToString(t.Name), nameToString(t.Name), n)
	case *ast.StmtClass:
		if t.Name == nil {
			return false
		}
		s.typeNode(nameToString(t.Name), n, t.Stmts)
	case *ast.StmtInterface:
		s.typeNode(nameToString(t.Name), n, t.Stmts)
	case *ast.StmtTrait:
		s.typeNode(nameToString(t.Name), n, t.Stmts)
	case *ast.StmtEnum:
		s.typeNode(nameToString(t.Name), n, t.Stmts)
	}
	return true
}

func (s *slicer) typeNode(class string, n ast.Node, stmts []ast.Node) {
	s.consider(class, class, n)
	for _, n := range stmts {
		switch m := n.(type) {
		case *ast.StmtClassMethod:
			name := nameToString(m.Name)
			s.consider(name, class+"::"+name, m)
			if name == "__construct" {
				for _, n := range m.Params {
					if p, ok := n.(*ast.Param); ok && p.Flags != 0 {
						s.property(class, paramName(p), p, p.Hooks)
					}
				}
			}
		case *ast.StmtProperty:
			for _, n := range m.Props {
				if p, ok := n.(*ast.PropertyItem); ok {
					s.property(class, nameToString(p.Name), m, m.Hooks)
				}
			}
		}
	}
}

func (s *slicer) property(class, name string, n ast.Node, hooks []ast.Node) {
	bare := "$" + name
	s.consider(bare, class+"::"+bare, n)
	for _, n := range hooks {
		if h, ok := n.(*ast.PropertyHook); ok {
			hook := bare + "::" + nameToString(h.Name)
			s.consider(hook, class+"::"+hook, h)
		}
	}
}

func validSlicePosition(src []byte, n ast.Node) bool {
	start, end := n.StartFilePos(), n.EndFilePos()
	return start >= 0 && start <= end && end < len(src)
}

func newSourceSlice(src []byte, symbol string, n ast.Node) SourceSlice {
	return SourceSlice{
		Symbol:    symbol,
		Text:      string(src[n.StartFilePos() : n.EndFilePos()+1]),
		StartLine: n.StartLine(),
		EndLine:   n.EndLine(),
	}
}

// Outline lists selectable declarations with their inclusive source lines.
// Unlike SliceMany it does not copy the source of each nested declaration.
func Outline(src []byte) ([]SourceSlice, error) {
	var result []SourceSlice
	err := walkSliceSymbols(src, func(_, qualified string, n ast.Node) {
		if validSlicePosition(src, n) {
			result = append(result, SourceSlice{Symbol: qualified, StartLine: n.StartLine(), EndLine: n.EndLine()})
		}
	})
	if err != nil {
		return nil, err
	}
	return result, nil
}
