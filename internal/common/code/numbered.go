package code

import (
	"errors"
	"fmt"
	"io"
	"os"
	"strings"

	"github.com/sofia-ctx/sofia/internal/common/code/tscode"
	"github.com/sofia-ctx/sofia/internal/common/sourcelines"
	"github.com/sofia-ctx/sofia/pkg/php"
	"github.com/sofia-ctx/sofia/pkg/tokens"
)

func supportsLines(path string) bool {
	return strings.HasSuffix(path, ".php") || hasSuffixAny(path, scriptExts...)
}

func splitSelector(arg string) (string, string, bool) {
	path, name, ok := strings.Cut(arg, "::")
	return path, name, ok && supportsLines(path) && !fileExists(arg)
}

func isFileSelector(arg string) bool {
	_, _, ok := splitSelector(arg)
	return ok
}

// numberedInputs accepts either --lines a.php f g or a.php::f b.php::B::g.
// Group by file in first-seen order so each original file is parsed once.
func numberedInputs(args []string) ([]string, map[string][]string, error) {
	const usage = "use sf code -n file.ts first second or qualify every file: sf code a.php::first b.php::second panel.vue::save"
	var files []string
	groups := make(map[string][]string)
	if !isFileSelector(args[0]) {
		if !supportsLines(args[0]) || len(args) < 2 {
			return nil, nil, errors.New(usage)
		}
		for _, name := range args[1:] {
			// A script member such as loader.js can look like a file name.
			phpPath := strings.HasSuffix(args[0], ".php") && strings.HasSuffix(name, ".php")
			if name == "" || isFileSelector(name) || phpPath || (SupportedExt(name) && fileExists(name)) {
				return nil, nil, errors.New(usage)
			}
		}
		groups[args[0]] = args[1:]
		return args[:1], groups, nil
	}
	for _, arg := range args {
		path, name, qualified := splitSelector(arg)
		if !qualified || name == "" {
			return nil, nil, errors.New(usage)
		}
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
	*sourcelines.Slice
	Symbol string `json:"symbol"`
	Error  string `json:"error,omitempty"`
}

func numberedSlices(path string, raw []byte, symbols []string) ([]sourcelines.Slice, error) {
	if !strings.HasSuffix(path, ".php") {
		return tscode.SliceMany(raw, symbols, strings.HasSuffix(path, ".vue"))
	}
	parts, _, err := php.SliceMany(raw, symbols)
	if err != nil {
		return nil, err
	}
	results := make([]sourcelines.Slice, len(parts))
	for i, part := range parts {
		results[i] = sourcelines.Slice(part)
	}
	return results, nil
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
		var slices []sourcelines.Slice
		if err == nil {
			rawTok += tokens.Estimate(string(raw))
			slices, err = numberedSlices(path, raw, opts.numbered[path])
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
			results = append(results, excerpt{File: path, Symbol: s.Symbol, Slice: s})
		}
	}
	if opts.Format == "json" {
		if err := writeCodeJSON(w, results); err != nil {
			return found, rawTok, err
		}
	} else {
		for _, r := range results {
			if r.Slice != nil {
				if _, err := fmt.Fprintln(w, sourcelines.Format(r.File, *r.Slice)); err != nil {
					return found, rawTok, err
				}
			}
		}
	}
	return found, rawTok, errors.Join(failures...)
}
