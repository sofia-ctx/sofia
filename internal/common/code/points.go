package code

import (
	"errors"
	"fmt"
	"io"
	"os"
	"slices"
	"strconv"
	"strings"

	"github.com/sofia-ctx/sofia/internal/common/sourcelines"
	"github.com/sofia-ctx/sofia/pkg/tokens"
)

type pointOptions struct {
	context int
	whole   bool
}

func (p pointOptions) key() string {
	return fmt.Sprintf("--at(context=%d,whole=%t)", p.context, p.whole)
}

func pointInputs(args []string) ([]string, map[string][]string, error) {
	var files []string
	groups := map[string][]string{}
	for _, arg := range args {
		i := strings.LastIndexByte(arg, ':')
		if i < 1 || !supportsLines(arg[:i]) {
			return nil, nil, fmt.Errorf("expected PHP/TS/JS/Vue FILE:LINE, got %q", arg)
		}
		file, line := arg[:i], arg[i+1:]
		if n, err := strconv.Atoi(line); err != nil || n <= 0 || strconv.Itoa(n) != line {
			return nil, nil, fmt.Errorf("invalid line in %q (one-based)", arg)
		}
		if _, ok := groups[file]; !ok {
			files = append(files, file)
		}
		groups[file] = append(groups[file], line)
	}
	if len(files) > maxExpandedFiles {
		return nil, nil, fmt.Errorf("sf code: too many files (limit %d)", maxExpandedFiles)
	}
	return files, groups, nil
}

type pointBlock struct {
	File  string    `json:"file"`
	Lines []int     `json:"lines"`
	Scope *location `json:"scope,omitempty"`
	Start int       `json:"start_line,omitempty"`
	End   int       `json:"end_line,omitempty"`
	Text  string    `json:"text,omitempty"`
	Error string    `json:"error,omitempty"`
}

// Don't guess a symbol for ambiguous one-line declarations.
func enclosing(ds []location, n int) *location {
	var best *location
	ambiguous := false
	for i := range ds {
		d := &ds[i]
		if n < d.StartLine || n > d.EndLine {
			continue
		}
		if best == nil || d.EndLine-d.StartLine < best.EndLine-best.StartLine {
			best = d
			ambiguous = false
		} else if d.EndLine-d.StartLine == best.EndLine-best.StartLine && d.Symbol != best.Symbol {
			ambiguous = true
		}
	}
	if ambiguous {
		return nil
	}
	return best
}

func pointBlocks(path string, raw []byte, numbers []string, o pointOptions) []pointBlock {
	var lines []string
	if len(raw) > 0 {
		lines = strings.Split(strings.TrimSuffix(string(raw), "\n"), "\n")
	}
	ds := declarations(path, raw)
	ns := make([]int, len(numbers))
	for i, x := range numbers {
		ns[i], _ = strconv.Atoi(x)
	}
	slices.Sort(ns)
	var blocks []pointBlock
	for _, n := range slices.Compact(ns) {
		p := pointBlock{File: path, Lines: []int{n}, Scope: enclosing(ds, n)}
		if p.Scope != nil && (p.Scope.StartLine < 1 || p.Scope.EndLine > len(lines)) {
			p.Scope = nil
		}
		switch {
		case n > len(lines):
			p.Error = fmt.Sprintf("line %d outside file (%d lines)", n, len(lines))
		case o.whole && p.Scope == nil:
			p.Error = fmt.Sprintf("no unique declaration at line %d; omit --whole for context", n)
		case o.whole:
			p.Start, p.End = p.Scope.StartLine, p.Scope.EndLine
		default:
			p.Start = n - min(o.context, n-1)
			p.End = n + min(o.context, len(lines)-n)
		}
		if len(blocks) > 0 && p.Error == "" {
			prev := &blocks[len(blocks)-1]
			if prev.Error == "" && prev.Scope == p.Scope && p.Start <= prev.End+1 {
				prev.End = max(prev.End, p.End)
				prev.Lines = append(prev.Lines, n)
				continue
			}
		}
		blocks = append(blocks, p)
	}
	for i := range blocks {
		b := &blocks[i]
		if b.Error == "" {
			b.Text = strings.Join(lines[b.Start-1:b.End], "\n")
		}
	}
	return blocks
}

func runPoints(w io.Writer, o Options) (int, int64, error) {
	var blocks []pointBlock
	var failures []error
	var cost int64
	found := 0
	for _, path := range o.Inputs {
		raw, err := os.ReadFile(path)
		if err != nil {
			blocks = append(blocks, pointBlock{File: path, Error: err.Error()})
			continue
		}
		cost += tokens.Estimate(string(raw))
		blocks = append(blocks, pointBlocks(path, raw, o.numbered[path], *o.at)...)
	}
	for _, b := range blocks {
		if b.Error != "" {
			failures = append(failures, fmt.Errorf("%s: %s", b.File, b.Error))
			continue
		}
		found += len(b.Lines)
		if o.Format == "json" {
			continue
		}
		scope := "scope unknown"
		if b.Scope != nil {
			scope = fmt.Sprintf("%s %d-%d", b.Scope.Symbol, b.Scope.StartLine, b.Scope.EndLine)
		}
		snippet := sourcelines.Format(b.File, sourcelines.Slice{Text: b.Text, StartLine: b.Start, EndLine: b.End})
		if _, err := fmt.Fprintf(w, "%s @%v\n%s\n", scope, b.Lines, snippet); err != nil {
			return found, cost, err
		}
	}
	if o.Format == "json" {
		failures = append(failures, writeCodeJSON(w, blocks))
	}
	return found, cost, errors.Join(failures...)
}
