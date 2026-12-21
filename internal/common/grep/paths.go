package grep

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
)

type pathScope struct {
	files  map[string]bool
	dirs   []string
	issues []string
}

func (s *pathScope) add(root, name string) error {
	if !filepath.IsLocal(name) {
		return fmt.Errorf("expected a relative path under --root")
	}
	path := filepath.Join(root, name)
	// Reject links in every component before inspecting descendants.
	info, err := os.Lstat(root)
	if err != nil {
		return err
	}
	for _, part := range strings.Split(filepath.Clean(name), string(filepath.Separator)) {
		if part == "." {
			continue
		}
		root = filepath.Join(root, part)
		info, err = os.Lstat(root)
		if err != nil {
			if os.IsNotExist(err) {
				return fmt.Errorf("not found")
			}
			return err
		}
		if info.Mode()&os.ModeSymlink != 0 {
			return fmt.Errorf("symbolic link")
		}
	}
	switch {
	case info.IsDir():
		s.dirs = append(s.dirs, strings.TrimSuffix(path, string(filepath.Separator))+string(filepath.Separator))
	case info.Mode().IsRegular():
		s.files[path] = true
	default:
		return fmt.Errorf("expected file or directory")
	}
	return nil
}

func selectedPaths(root string, paths []string) (*pathScope, error) {
	if len(paths) == 0 {
		return nil, nil
	}
	s := &pathScope{files: make(map[string]bool)}
	seen := make(map[string]bool)
	for _, name := range paths {
		if seen[name] {
			continue
		}
		seen[name] = true
		if err := s.add(root, name); err != nil {
			s.issues = append(s.issues, fmt.Sprintf("%q: %v", name, err))
		}
	}
	if len(s.files) == 0 && len(s.dirs) == 0 {
		return nil, fmt.Errorf("no valid --path: %s", strings.Join(s.issues, ", "))
	}
	return s, nil
}

func (s *pathScope) matches(path string) bool {
	if s.files[path] {
		return true
	}
	for _, prefix := range s.dirs {
		if strings.HasPrefix(path, prefix) {
			info, err := os.Lstat(path)
			return err == nil && info.Mode().IsRegular()
		}
	}
	return false
}
