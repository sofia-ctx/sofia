// Package grep implements a generic, language-agnostic TOON-emitting
// search across a project tree, built on the same walker + matcher +
// enclosing infrastructure as this toolkit's other structural tools.
// Useful when the AI needs any substring or regex hit (class names, SQL
// fragments, magic strings) surfaced in a token-cheap, structured form.
package grep

import (
	"errors"
	"fmt"
	"io"
	"path/filepath"
	"runtime"
	"slices"
	"sort"
	"strings"
	"sync"
	"sync/atomic"

	"github.com/sofia-ctx/sofia/internal/calllog"
	"github.com/sofia-ctx/sofia/pkg/codectx"
	"github.com/sofia-ctx/sofia/pkg/matcher"
	"github.com/sofia-ctx/sofia/pkg/tokens"
	"github.com/sofia-ctx/sofia/pkg/walker"
)

type Options struct {
	Paths           []string
	Root            string
	Patterns        []string
	Format          string // "toon" | "md" | "json"
	CaseSensitive   bool
	WordBound       bool
	Regex           bool
	FilesOnly       bool
	Context         int
	Group           bool
	Exts            []string // file extensions to include (".php" etc.); empty = all
	ExtraIgnore     []string // extra directory names to skip in addition to defaults
	MaxPerPattern   int      // explicit cap across all pages, 0 = unlimited
	BalancePatterns bool     // share pages across patterns when no explicit cap was requested
	MaxTotal        int      // 0 = unlimited; CLI defaults to 60
	MaxBytes        int      // 0 = unlimited; CLI defaults to 16 KiB
	Offset          int      // offset in search order
}

type Hit struct {
	File      string `json:"file"`
	Line      int    `json:"line"`
	Col       int    `json:"col"`
	Enclosing string `json:"enclosing,omitempty"`
	Text      string `json:"text"`
	endCol    int
}

type PatternResult struct {
	Pattern   string `json:"pattern"`
	Files     int    `json:"files"`
	Hits      []Hit  `json:"hits"`
	Total     int    `json:"total"`
	Shown     int    `json:"shown"`
	Truncated int    `json:"truncated"`
}

type Result struct {
	PathErrors []string         `json:"path_errors,omitempty"`
	Patterns   []*PatternResult `json:"patterns"`
	Empty      []string         `json:"empty,omitempty"`
	Skipped    int              `json:"skipped,omitempty"` // files skipped: binary or over-long lines
	Page       *Page            `json:"page,omitempty"`

	matchingFiles []string
	contextLines  map[string][]string
}

// DefaultIgnoreDirs are the directories every project's grep should skip
// by default (heavy, machine-managed). Extra entries can be added via
// Options.ExtraIgnore. Exported so `sf code`'s directory expansion walks the
// same tree grep does, rather than drifting with a second copy.
var DefaultIgnoreDirs = []string{
	"vendor", "node_modules", "var", ".git", ".idea", ".vscode",
	".svn", ".hg", "dist", "build", "target", "__pycache__",
}

// Scan runs the search and returns the structured result without rendering or
// logging anything — the building block a caller that wants to post-process
// hits (group them by layer, feed another tool) uses instead of Run, which
// renders and writes telemetry. It shares the same unexported scan Run drives,
// so the two never drift.
func Scan(opts Options) (*Result, error) {
	if len(opts.Patterns) == 0 {
		return nil, fmt.Errorf("no patterns to search")
	}
	if opts.Root == "" {
		opts.Root = "."
	}
	absRoot, err := filepath.Abs(opts.Root)
	if err != nil {
		return nil, err
	}
	return scan(opts, absRoot)
}

// Run executes the scan and renders the result to w.
func Run(opts Options, w io.Writer) error {
	_, err := run(opts, w)
	return err
}

func run(opts Options, w io.Writer) (*Page, error) {
	tracker := calllog.Start("grep", append([]string{"--format=" + opts.Format}, opts.Patterns...))
	if opts.MaxBytes < 0 || (opts.MaxBytes > 0 && opts.MaxBytes < minMaxBytes) {
		err := fmt.Errorf("max-bytes must be 0 (unlimited) or at least %d", minMaxBytes)
		tracker.Finish(err)
		return nil, err
	}
	if opts.MaxTotal < 0 || opts.Offset < 0 || opts.MaxPerPattern < 0 {
		err := fmt.Errorf("search limits and offset must be nonnegative (0 limit = unlimited)")
		tracker.Finish(err)
		return nil, err
	}
	if err := validateOutputOptions(opts); err != nil {
		tracker.Finish(err)
		return nil, err
	}
	if len(opts.Patterns) == 0 {
		err := fmt.Errorf("no patterns to search")
		tracker.Finish(err)
		return nil, err
	}
	if opts.Root == "" {
		opts.Root = "."
	}
	absRoot, err := filepath.Abs(opts.Root)
	if err != nil {
		tracker.Finish(err)
		return nil, err
	}

	result, err := scan(opts, absRoot)
	if err != nil {
		tracker.SetSummary(map[string]any{"patterns": opts.Patterns})
		tracker.Finish(err)
		return nil, err
	}
	stats := summary(opts, result)
	output, result, renderErr := boundedOutput(result, opts)
	stats["inputs"] = opts.Patterns
	stats["shown"] = result.Page.Shown
	stats["truncated"] = result.Page.Truncated
	stats["offset"] = opts.Offset
	stats["max_total"] = opts.MaxTotal
	stats["max_bytes"] = opts.MaxBytes
	stats["byte_limited"] = result.Page.ByteLimited
	if renderErr != nil {
		stats["shown"] = 0
		stats["truncated"] = result.Page.Total
	}
	tracker.SetSummary(stats)

	cw := &calllog.Counter{W: w}
	if _, err := cw.Write(output); err != nil {
		renderErr = errors.Join(renderErr, err)
	}
	tracker.RecordOutput(cw)
	if len(result.PathErrors) > 0 {
		renderErr = errors.Join(renderErr, fmt.Errorf("incomplete search, invalid --path: %s", strings.Join(result.PathErrors, ", ")))
	}
	tracker.Finish(renderErr)
	return result.Page, renderErr
}

func validateOutputOptions(opts Options) error {
	if opts.Context < 0 {
		return fmt.Errorf("--context must be nonnegative")
	}
	if opts.FilesOnly && (opts.Group || opts.Context > 0) {
		return fmt.Errorf("--files-with-matches cannot be combined with --group or positive --context")
	}
	if (opts.FilesOnly || opts.Group || opts.Context > 0) && opts.Format != "" && opts.Format != "toon" {
		return fmt.Errorf("--files-with-matches, --group and --context require the default text format")
	}
	return nil
}

func summary(opts Options, r *Result) map[string]any {
	if opts.FilesOnly {
		return map[string]any{
			"patterns": opts.Patterns, "format": opts.Format, "skipped": r.Skipped,
			"files_only": true, "total_files": len(r.matchingFiles),
		}
	}
	total := 0
	for _, p := range r.Patterns {
		total += len(p.Hits)
	}
	return map[string]any{
		"patterns":   opts.Patterns,
		"format":     opts.Format,
		"empty":      r.Empty,
		"total_hits": total,
		"regex":      opts.Regex,
		"skipped":    r.Skipped,
		"raw_tokens": plainTokens(r), // bare `grep -rn` equivalent, vs the TOON out_tokens
		"group":      opts.Group,
		"context":    opts.Context,
	}
}

// plainTokens estimates the cost of the bare `grep -rn` equivalent
// (file:line:text per hit). Logged alongside the actual TOON out_tokens so
// `sf history` can track whether sf grep's enclosing is paying off vs raw
// grep over real usage.
func plainTokens(r *Result) int64 {
	var b strings.Builder
	for _, pr := range r.Patterns {
		for _, h := range pr.Hits {
			fmt.Fprintf(&b, "%s:%d:%s\n", h.File, h.Line, h.Text)
		}
	}
	return tokens.Estimate(b.String())
}

func scan(opts Options, root string) (*Result, error) {
	ignoreDirs := make(map[string]bool, len(DefaultIgnoreDirs)+len(opts.ExtraIgnore))
	for _, d := range DefaultIgnoreDirs {
		ignoreDirs[d] = true
	}
	for _, d := range opts.ExtraIgnore {
		d = strings.TrimSpace(d)
		if d != "" {
			ignoreDirs[d] = true
		}
	}

	var exts map[string]bool
	if len(opts.Exts) > 0 {
		exts = make(map[string]bool, len(opts.Exts))
		for _, e := range opts.Exts {
			e = strings.TrimSpace(e)
			if e == "" {
				continue
			}
			if !strings.HasPrefix(e, ".") {
				e = "." + e
			}
			exts[strings.ToLower(e)] = true
		}
	}

	scope, err := selectedPaths(root, opts.Paths)
	if err != nil {
		return nil, err
	}
	walkOptions := walker.Options{
		Root:       root,
		IgnoreDirs: ignoreDirs,
		Exts:       exts,
	}
	var files <-chan string
	var walkErrs <-chan error
	if scope == nil {
		files, walkErrs = walker.Files(walkOptions)
	} else {
		files, walkErrs = walker.FilesUnder(walkOptions, scope.paths)
	}

	type fileResult struct {
		path      string
		hits      []matcher.Hit
		enclosing func(int) string
		lines     []string
	}
	// Repeated patterns produce one result section and one set of hits.
	patterns := make([]string, 0, len(opts.Patterns))
	seen := make(map[string]bool, len(opts.Patterns))
	for _, pattern := range opts.Patterns {
		if !seen[pattern] {
			patterns = append(patterns, pattern)
			seen[pattern] = true
		}
	}
	results := make(chan fileResult, runtime.NumCPU()*2)
	mopts := matcher.Options{
		Patterns:  patterns,
		Case:      opts.CaseSensitive,
		WordBound: opts.WordBound,
		Regex:     opts.Regex,
	}

	var wg sync.WaitGroup
	var scanErr error
	var scanErrOnce sync.Once
	var skipped int64
	for i := 0; i < runtime.NumCPU(); i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for path := range files {
				hits, lines, err := matcher.ScanFile(path, mopts)
				if err != nil {
					// Binary / over-long-line files are skipped, not fatal —
					// one minified bundle must not kill the whole search.
					if errors.Is(err, matcher.ErrSkip) {
						atomic.AddInt64(&skipped, 1)
						continue
					}
					// regex compile errors surface here too — fail the whole run.
					scanErrOnce.Do(func() { scanErr = err })
					continue
				}
				if len(hits) == 0 {
					continue
				}
				if opts.FilesOnly {
					results <- fileResult{path: path}
					continue
				}
				ext := strings.ToLower(filepath.Ext(path))
				match := fileResult{path: path, hits: hits, enclosing: codectx.ForFile(lines, ext)}
				if opts.Context > 0 {
					match.lines = lines
				}
				results <- match
			}
		}()
	}
	go func() {
		wg.Wait()
		close(results)
	}()

	byPattern := make(map[string]*PatternResult, len(patterns))
	for _, p := range patterns {
		byPattern[p] = &PatternResult{Pattern: p}
	}
	fileSetByPattern := make(map[string]map[string]bool, len(patterns))
	for _, p := range patterns {
		fileSetByPattern[p] = make(map[string]bool)
	}

	final := &Result{}
	if scope != nil {
		final.PathErrors = scope.issues
	}
	if opts.Context > 0 {
		final.contextLines = make(map[string][]string)
	}
	for fr := range results {
		rel, _ := filepath.Rel(root, fr.path)
		rel = filepath.ToSlash(rel)
		if opts.FilesOnly {
			final.matchingFiles = append(final.matchingFiles, rel)
			continue
		}
		if opts.Context > 0 {
			final.contextLines[rel] = fr.lines
		}
		for _, h := range fr.hits {
			pr := byPattern[h.Pattern]
			if pr == nil {
				continue
			}
			pr.Hits = append(pr.Hits, Hit{
				File:      rel,
				Line:      h.Line,
				Col:       h.Col,
				endCol:    h.EndCol,
				Enclosing: fr.enclosing(h.Line - 1),
				Text:      h.Text,
			})
			fileSetByPattern[h.Pattern][rel] = true
		}
	}
	for range walkErrs {
		// best-effort scan; drain silently
	}
	if scanErr != nil {
		return nil, scanErr
	}

	final.Skipped = int(skipped)
	if opts.FilesOnly {
		slices.Sort(final.matchingFiles)
		return final, nil
	}
	for _, p := range patterns {
		pr := byPattern[p]
		if len(pr.Hits) == 0 {
			final.Empty = append(final.Empty, p)
			continue
		}
		pr.Files = len(fileSetByPattern[p])
		sort.SliceStable(pr.Hits, func(i, j int) bool {
			if pr.Hits[i].File != pr.Hits[j].File {
				return pr.Hits[i].File < pr.Hits[j].File
			}
			return pr.Hits[i].Line < pr.Hits[j].Line
		})
		final.Patterns = append(final.Patterns, pr)
	}
	return final, nil
}
