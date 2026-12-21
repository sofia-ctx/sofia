package grep

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestScopeSelection(t *testing.T) {
	dir := t.TempDir()
	for _, name := range []string{"a/x.php", "a/sub/y.php", "aa/other.php", "a/z.js", "a/vendor/skip.php", "a,b.php"} {
		path := filepath.Join(dir, name)
		if err := os.MkdirAll(filepath.Dir(path), 0755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte("match"), 0600); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.Symlink(filepath.Join(dir, "aa/other.php"), filepath.Join(dir, "a/link.php")); err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		names []string
		want  int
	}{
		{[]string{"a"}, 2}, {[]string{"a/x.php", "a", "a,b.php"}, 3}, {[]string{"a/x.php"}, 1}, {[]string{"."}, 4}, {[]string{"a/z.js"}, 0},
		{[]string{"a/missing.php"}, -1}, {[]string{"a/link.php"}, -1}, {[]string{"/tmp"}, -1}, {[]string{".."}, -1}, {[]string{""}, -1},
	} {
		r, err := Scan(Options{Root: dir, Patterns: []string{"match"}, Exts: []string{"php"}, Paths: tc.names})
		if tc.want < 0 {
			if err == nil {
				t.Fatalf("expected error %q", tc.names)
			}
			continue
		}
		if err != nil {
			t.Fatal(err)
		}
		count := 0
		for _, p := range r.Patterns {
			count += len(p.Hits)
		}
		if count != tc.want {
			t.Fatalf("%v: %d != %d", tc.names, count, tc.want)
		}
	}
}

func TestPartialPaths(t *testing.T) {
	t.Setenv("SOFIA_FOOTER", "off")
	root := t.TempDir()
	for _, name := range []string{"a.php", "b.php"} {
		if err := os.WriteFile(filepath.Join(root, name), []byte("match\nmatch\n"), 0600); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.Symlink(root, filepath.Join(root, "outside")); err != nil {
		t.Fatal(err)
	}
	args := []string{"match", "--path", "missing", "--path", "a.php", "--path", "outside/b.php", "--path", "../escape", "--path", "missing", "--limit", "1"}
	for _, flags := range [][]string{{}, {"-l"}, {"--group", "-C", "2"}, {"--md"}, {"--json"}} {
		for _, offset := range []string{"0", "1"} {
			out, err := runCommand(t, root, append(append([]string{"--offset", offset}, flags...), args...)...)
			if err == nil || !strings.Contains(err.Error(), "incomplete") || !strings.Contains(out, "a.php") || !strings.Contains(out, "missing") || strings.Contains(out, "b.php:1") {
				t.Fatalf("%v: %s %v", flags, out, err)
			}
			if len(flags) > 0 && flags[0] == "--json" {
				var r Result
				if e := json.Unmarshal([]byte(out), &r); e != nil || len(r.PathErrors) != 3 || r.Page.Total != 2 || r.Page.Shown != 1 || r.Patterns[0].Hits[0].File != "a.php" {
					t.Fatalf("invalid result %v %s", e, out)
				}
			}
			if flags != nil && len(flags) > 0 && flags[0] == "-l" {
				break
			}
		}
	}
	out, err := runCommand(t, root, "match", "--path", "absent", "--path", "missing")
	if err == nil || !strings.Contains(err.Error(), "absent") || !strings.Contains(err.Error(), "missing") || out != "" {
		t.Fatalf("unexpected fallback %s %v", out, err)
	}
	out, err = runCommand(t, root, "match", "--path", "a.php", "--path", strings.Repeat("x", 700), "--json", "--max-bytes", "512")
	if err == nil || len(out) > 512 || !json.Valid([]byte(out)) {
		t.Fatalf("budget %v %s", err, out)
	}
}
