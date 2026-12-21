package walker

import (
	"os"
	"path/filepath"
	"sort"
	"testing"
)

// drainFiles consumes the producer channels and returns the relative paths
// (POSIX-style) of every file the walker emitted, plus any walk error.
func drainFiles(t *testing.T, opts Options) []string {
	t.Helper()
	out, errs := Files(opts)
	var got []string
	for p := range out {
		rel, _ := filepath.Rel(opts.Root, p)
		got = append(got, filepath.ToSlash(rel))
	}
	for err := range errs {
		t.Errorf("walk error: %v", err)
	}
	sort.Strings(got)
	return got
}

func mkfile(t *testing.T, root, rel string) {
	t.Helper()
	full := filepath.Join(root, filepath.FromSlash(rel))
	if err := os.MkdirAll(filepath.Dir(full), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(full, []byte("x"), 0o644); err != nil {
		t.Fatal(err)
	}
}

func TestWalker_ExtensionFilter(t *testing.T) {
	root := t.TempDir()
	for _, r := range []string{
		"a.php", "b.ts", "c.txt", "d.go", "sub/e.ini", "sub/f.bin",
	} {
		mkfile(t, root, r)
	}
	got := drainFiles(t, Options{
		Root: root,
		Exts: map[string]bool{".php": true, ".ts": true, ".ini": true},
	})
	want := []string{"a.php", "b.ts", "sub/e.ini"}
	if !equal(got, want) {
		t.Errorf("got %v, want %v", got, want)
	}
}

func TestWalker_IgnoreDirs(t *testing.T) {
	root := t.TempDir()
	for _, r := range []string{
		"keep.php", "vendor/skip.php", "node_modules/x.ts", "src/keep.ts",
	} {
		mkfile(t, root, r)
	}
	got := drainFiles(t, Options{
		Root:       root,
		IgnoreDirs: map[string]bool{"vendor": true, "node_modules": true},
		Exts:       map[string]bool{".php": true, ".ts": true},
	})
	want := []string{"keep.php", "src/keep.ts"}
	if !equal(got, want) {
		t.Errorf("got %v, want %v", got, want)
	}
}

func TestWalker_IgnoreRels(t *testing.T) {
	root := t.TempDir()
	mkfile(t, root, "a.php")
	mkfile(t, root, "src/Model/keep.php")
	mkfile(t, root, "src/Model/Raw/skip.php")
	mkfile(t, root, "scripts/dto/skip.ts")
	mkfile(t, root, "scripts/keep.ts")

	got := drainFiles(t, Options{
		Root:       root,
		IgnoreRels: map[string]bool{"src/Model/Raw": true, "scripts/dto": true},
		Exts:       map[string]bool{".php": true, ".ts": true},
	})
	want := []string{"a.php", "scripts/keep.ts", "src/Model/keep.php"}
	if !equal(got, want) {
		t.Errorf("got %v, want %v", got, want)
	}
}

func TestWalker_NoExtsAcceptsAll(t *testing.T) {
	root := t.TempDir()
	for _, r := range []string{"a.x", "b.y", "c"} {
		mkfile(t, root, r)
	}
	got := drainFiles(t, Options{Root: root})
	want := []string{"a.x", "b.y", "c"}
	if !equal(got, want) {
		t.Errorf("got %v, want %v", got, want)
	}
}

func equal(a, b []string) bool {
	if len(a) != len(b) {
		return false
	}
	for i := range a {
		if a[i] != b[i] {
			return false
		}
	}
	return true
}

func TestFilesUnder(t *testing.T) {
	root := t.TempDir()
	for _, name := range []string{
		"a/first.php", "a/sub/second.PHP", "a/sub/skip.ts", "aa/other.php",
		"a/vendor/deep/skip.php", "a/raw/deep/skip.php", "b,special.php",
	} {
		mkfile(t, root, name)
	}
	outside := t.TempDir()
	mkfile(t, outside, "outside.php")
	if err := os.Symlink(outside, filepath.Join(root, "a", "linked")); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(filepath.Join(outside, "outside.php"), filepath.Join(root, "a", "linked.php")); err != nil {
		t.Fatal(err)
	}
	opts := Options{
		Root: root, Exts: map[string]bool{".php": true},
		IgnoreDirs: map[string]bool{"vendor": true},
		IgnoreRels: map[string]bool{"a/raw": true},
	}
	for _, tc := range []struct {
		name  string
		paths []string
		want  []string
	}{
		{"exact", []string{"a/sub/second.PHP"}, []string{"a/sub/second.PHP"}},
		{"overlap", []string{"a/sub/second.PHP", "a/", "a/sub", "./a", "b,special.php"}, []string{"a/first.php", "a/sub/second.PHP", "b,special.php"}},
		{"root", []string{".", "a/sub"}, []string{"a/first.php", "a/sub/second.PHP", "aa/other.php", "b,special.php"}},
		{"excluded parents", []string{"a/vendor/deep", "a/raw/deep/skip.php", "a/sub/skip.ts"}, nil},
		{"links and outside", []string{"a/linked", "a/linked.php", "a/linked/outside.php", "..", outside}, nil},
		{"empty", nil, nil},
	} {
		t.Run(tc.name, func(t *testing.T) {
			files, errs := FilesUnder(opts, tc.paths)
			var got []string
			for path := range files {
				rel, err := filepath.Rel(root, path)
				if err != nil {
					t.Fatal(err)
				}
				got = append(got, filepath.ToSlash(rel))
			}
			for err := range errs {
				t.Fatal(err)
			}
			sort.Strings(got)
			if !equal(got, tc.want) {
				t.Fatalf("got %v, want %v", got, tc.want)
			}
		})
	}
}
