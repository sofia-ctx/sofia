package phpmove

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
)

func openJournal(plan *Plan, directory string) (*os.Root, string, error) {
	if directory == "" {
		r, err := os.OpenRoot(plan.Root)
		return r, ".sf-move", err
	}
	abs, err := filepath.Abs(directory)
	if err != nil {
		return nil, "", err
	}
	parent, err := filepath.EvalSymlinks(filepath.Dir(abs))
	if err != nil {
		return nil, "", err
	}
	abs = filepath.Join(parent, filepath.Base(abs))
	if containsPath(plan.Root, abs) {
		return nil, "", fmt.Errorf("--journal-dir must be outside the project")
	}
	parentRoot, err := os.OpenRoot(parent)
	if err != nil {
		return nil, "", err
	}
	defer func() { _ = parentRoot.Close() }()
	name := filepath.Base(abs)
	if err := noSymlinks(parentRoot, name); err != nil {
		return nil, "", err
	}
	if err := parentRoot.Mkdir(name, 0700); err != nil && !os.IsExist(err) {
		return nil, "", err
	}
	r, err := os.OpenRoot(abs)
	return r, ".", err
}

func containsPath(parent, child string) bool {
	rel, err := filepath.Rel(parent, child)
	return err == nil && rel != ".." && !strings.HasPrefix(rel, ".."+string(filepath.Separator))
}
