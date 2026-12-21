// Package walker enumerates files in a directory tree, applying include/exclude rules.
package walker

import (
	"io/fs"
	"os"
	"path/filepath"
	"strings"
)

type Options struct {
	Root       string
	IgnoreDirs map[string]bool
	IgnoreRels map[string]bool
	Exts       map[string]bool
}

// Files walks Root and emits absolute paths of files that pass the filters.
// Errors during walk are sent on the returned error channel and the producer
// closes both channels when done.
func Files(opts Options) (<-chan string, <-chan error) {
	return files(opts, []string{opts.Root}, false)
}

// FilesUnder walks only the specified paths relative to Root and emits regular
// files. It skips symbolic links, applies the usual filters relative to Root,
// and walks overlapping selections once. An empty selection emits nothing.
func FilesUnder(opts Options, paths []string) (<-chan string, <-chan error) {
	selected := make(map[string]bool, len(paths))
	for _, path := range paths {
		if filepath.IsLocal(path) {
			selected[filepath.Clean(path)] = true
		}
	}
	var roots []string
	for path := range selected {
		if reachable(opts, path, selected) {
			roots = append(roots, filepath.Join(opts.Root, path))
		}
	}
	return files(opts, roots, true)
}

func reachable(opts Options, path string, selected map[string]bool) bool {
	// WalkDir checks the selected root itself. Check parents too so a direct
	// file selection cannot bypass ignored directories or follow a link.
	for path != "." {
		path = filepath.Dir(path)
		parent := filepath.Join(opts.Root, path)
		if selected[path] || ignored(opts, parent, filepath.ToSlash(path)) {
			return false
		}
		info, err := os.Lstat(parent)
		if err != nil || !info.IsDir() {
			return false
		}
	}
	return true
}

func ignored(opts Options, path, rel string) bool {
	return opts.IgnoreDirs[filepath.Base(path)] || opts.IgnoreRels[rel]
}

func files(opts Options, roots []string, regularOnly bool) (<-chan string, <-chan error) {
	out := make(chan string, 64)
	errs := make(chan error, 1)
	go func() {
		defer close(out)
		defer close(errs)
		for _, root := range roots {
			err := filepath.WalkDir(root, func(path string, d fs.DirEntry, err error) error {
				if err != nil {
					return nil
				}
				if d.IsDir() {
					rel, _ := filepath.Rel(opts.Root, path)
					if ignored(opts, path, filepath.ToSlash(rel)) {
						return filepath.SkipDir
					}
					return nil
				}
				if regularOnly && !d.Type().IsRegular() {
					return nil
				}
				if len(opts.Exts) > 0 && !opts.Exts[strings.ToLower(filepath.Ext(path))] {
					return nil
				}
				out <- path
				return nil
			})
			if err != nil {
				errs <- err
			}
		}
	}()
	return out, errs
}
