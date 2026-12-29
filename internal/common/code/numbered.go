package code

import (
	"encoding/json"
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

// In a batch, a nil group requests the ordinary file summary.
// Group by file in first-seen order so each original file is parsed once.
func numberedInputs(args []string, batch bool) ([]string, map[string][]string, error) {
	const usage = "use sf code -n file.ts first second or use one mode per file: sf code a.php::first b.php::second panel.vue"
	var files []string
	groups := make(map[string][]string)
	if !batch {
		if !supportsLines(args[0]) {
			return nil, nil, errors.New(usage)
		}
		for _, name := range args[1:] {
			// A script member such as loader.js can look like a file name.
			phpPath := strings.HasSuffix(args[0], ".php") && strings.HasSuffix(name, ".php")
			if name == "" || phpPath || (SupportedExt(name) && fileExists(name)) {
				return nil, nil, errors.New(usage)
			}
		}
		groups[args[0]] = args[1:]
		return args[:1], groups, nil
	}
	// A leading file can have positional symbols before the first
	// qualified selector. After that boundary every selection is explicit.
	if supportsLines(args[0]) && !isFileSelector(args[0]) {
		end := 1
		for end < len(args) && !isFileSelector(args[end]) {
			if SupportedExt(args[end]) || fileExists(args[end]) {
				break
			}
			if args[end] == "" || strings.ContainsAny(args[end], "/\\") {
				return nil, nil, errors.New(usage)
			}
			end++
		}
		if end > 1 {
			if end == len(args) || !isFileSelector(args[end]) {
				return nil, nil, errors.New(usage)
			}
			files = append(files, args[0])
			groups[args[0]] = args[1:end:end]
			args = args[end:]
		}
	}
	for _, arg := range args {
		path, name, qualified := splitSelector(arg)
		if !qualified {
			if !SupportedExt(arg) || looksExpandable(arg) {
				return nil, nil, errors.New(usage)
			}
			path = arg
		} else if name == "" {
			return nil, nil, errors.New(usage)
		}
		names, seen := groups[path]
		wasSelector := len(names) > 0
		if seen && wasSelector != qualified {
			return nil, nil, errors.New(usage)
		}
		if !seen {
			files = append(files, path)
		}
		if qualified {
			names = append(names, name)
		}
		groups[path] = names
	}
	if len(files) > maxExpandedFiles {
		return nil, nil, fmt.Errorf("sf code: too many files (limit %d)", maxExpandedFiles)
	}
	return files, groups, nil
}

type excerpt struct {
	File string `json:"file"`
	*sourcelines.Slice
	Symbol      string          `json:"symbol,omitempty"`
	Summary     json.RawMessage `json:"summary,omitempty"`
	summaryText string
	Error       string `json:"error,omitempty"`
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
	if opts.at != nil {
		return runPoints(w, opts)
	}
	if len(opts.Inputs) == 1 && len(opts.numbered[opts.Inputs[0]]) == 0 {
		return runOverview(w, opts.Inputs[0], opts.Format)
	}
	var results []excerpt
	var failures []error
	var rawTok int64
	found := 0
	below := rawBelow()
	for _, path := range opts.Inputs {
		if len(opts.numbered[path]) == 0 {
			block := renderOne(path, opts.Format, false, false, false, below)
			rawTok += block.rawTok
			item := excerpt{File: path}
			switch {
			case block.err != nil:
				failures = append(failures, block.err)
				item.Error = block.err.Error()
			case opts.Format == "json":
				item.Summary = block.out
			default:
				item.summaryText = ensureNL(string(block.out))
			}
			results = append(results, item)
			continue
		}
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
			text := r.summaryText
			if r.Slice != nil {
				text = sourcelines.Format(r.File, *r.Slice) + "\n"
			}
			if text != "" {
				if _, err := io.WriteString(w, text); err != nil {
					return found, rawTok, err
				}
			}
		}
	}
	return found, rawTok, errors.Join(failures...)
}
