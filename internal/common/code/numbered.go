package code

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"strings"

	"github.com/sofia-ctx/sofia/internal/common/sourcelines"
	"github.com/sofia-ctx/sofia/pkg/php"
	"github.com/sofia-ctx/sofia/pkg/tokens"
)

func isFileSelector(arg string) bool {
	return strings.Contains(arg, ".php::")
}

// numberedInputs accepts either --lines a.php f g or a.php::f b.php::B::g.
// Group by file in first-seen order so each original file is parsed once.
func numberedInputs(args []string) ([]string, map[string][]string, error) {
	const usage = "use sf code -n file.php first second or qualify every file: sf code a.php::first b.php::second"
	var files []string
	groups := make(map[string][]string)
	if !isFileSelector(args[0]) {
		if !strings.HasSuffix(args[0], ".php") || len(args) < 2 {
			return nil, nil, errors.New(usage)
		}
		for _, name := range args[1:] {
			if name == "" || isFileSelector(name) || strings.HasSuffix(name, ".php") {
				return nil, nil, errors.New(usage)
			}
		}
		groups[args[0]] = args[1:]
		return args[:1], groups, nil
	}
	for _, arg := range args {
		prefix, name, ok := strings.Cut(arg, ".php::")
		if !ok || name == "" {
			return nil, nil, errors.New(usage)
		}
		path := prefix + ".php"
		if _, ok := groups[path]; !ok {
			files = append(files, path)
		}
		groups[path] = append(groups[path], name)
	}
	if len(files) > maxExpandedFiles {
		return nil, nil, fmt.Errorf("sf code: too many files (limit %d)", maxExpandedFiles)
	}
	return files, groups, nil
}

type excerpt struct {
	File string `json:"file"`
	*php.SourceSlice
	Symbol string `json:"symbol"`
	Error  string `json:"error,omitempty"`
}

// Coordinates are part of the requested answer. A raw fallback would lose
// them, and could hide an unresolved selector behind an unrelated full file.
func runNumbered(w io.Writer, opts Options) (int, int64, error) {
	var results []excerpt
	var failures []error
	var rawTok int64
	found := 0
	for _, path := range opts.Inputs {
		raw, err := os.ReadFile(path)
		var slices []php.SourceSlice
		if err == nil {
			rawTok += tokens.Estimate(string(raw))
			slices, _, err = php.SliceMany(raw, opts.numbered[path])
		}
		if err != nil {
			failures = append(failures, fmt.Errorf("%s: %w", path, err))
			for _, name := range opts.numbered[path] {
				results = append(results, excerpt{File: path, Symbol: name, Error: err.Error()})
			}
			continue
		}
		for i := range slices {
			s := &slices[i]
			if s.Err != nil {
				failures = append(failures, fmt.Errorf("%s: %w", path, s.Err))
				results = append(results, excerpt{File: path, Symbol: s.Symbol, Error: s.Err.Error()})
				continue
			}
			found++
			results = append(results, excerpt{File: path, Symbol: s.Symbol, SourceSlice: s})
		}
	}
	if opts.Format == "json" {
		if err := json.NewEncoder(w).Encode(results); err != nil {
			return found, rawTok, err
		}
	} else {
		for _, r := range results {
			if r.SourceSlice != nil {
				if _, err := fmt.Fprintln(w, sourcelines.Format(r.File, *r.SourceSlice)); err != nil {
					return found, rawTok, err
				}
			}
		}
	}
	return found, rawTok, errors.Join(failures...)
}
