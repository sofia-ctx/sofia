package grep

import (
	"bytes"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"unicode/utf8"
)

func runCommand(t *testing.T, root string, args ...string) (string, error) {
	t.Helper()
	cmd := NewCommand()
	var out bytes.Buffer
	cmd.SetOut(&out)
	cmd.SetErr(&out)
	cmd.SilenceErrors = true
	cmd.SetArgs(append([]string{"--root", root}, args...))
	err := cmd.Execute()
	return out.String(), err
}

func TestGrepShorthands(t *testing.T) {
	root := t.TempDir()
	src := "NEEDLESS\nNEEDLE\nalpha,beta\n"
	if err := os.WriteFile(filepath.Join(root, "match.txt"), []byte(src), 0o600); err != nil {
		t.Fatal(err)
	}
	out, err := runCommand(t, root, "--json", "-iw", "-e", "needle", "-e", "alpha,beta", "needle", "--limit", "1")
	if err != nil {
		t.Fatal(err)
	}
	var result Result
	if err := json.Unmarshal([]byte(out), &result); err != nil {
		t.Fatal(err)
	}
	if len(result.Patterns) != 2 || result.Patterns[0].Pattern != "needle" || result.Patterns[1].Pattern != "alpha,beta" {
		t.Fatalf("patterns: %+v", result.Patterns)
	}
	if hit := result.Patterns[0].Hits[0]; hit.Line != 2 || hit.Text != "NEEDLE" {
		t.Fatalf("unexpected match: %+v", hit)
	}
	if p := result.Page; p.Total != 2 || p.Shown != 1 || p.NextOffset == nil || *p.NextOffset != 1 {
		t.Fatalf("page: %+v", p)
	}
}

func TestGrepLeadingDashPattern(t *testing.T) {
	root := t.TempDir()
	if err := os.WriteFile(filepath.Join(root, "match.txt"), []byte("x->method()\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := runCommand(t, root, "->method"); err == nil || !strings.Contains(err.Error(), `sf grep -- "->method"`) {
		t.Fatalf("wanted flag terminator hint, got %v", err)
	}
	for _, args := range [][]string{{"--", "->method"}, {"-e", "->method"}} {
		if out, err := runCommand(t, root, args...); err != nil || !strings.Contains(out, "match.txt,1,1") {
			t.Fatalf("search with %v: %v\n%s", args, err, out)
		}
	}
}

func TestGrepFilesOnlyPaginatesUniquePaths(t *testing.T) {
	root := t.TempDir()
	for _, name := range []string{"a.txt", "b.txt", "c.txt"} {
		if err := os.WriteFile(filepath.Join(root, name), []byte("alpha beta alpha\n"), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	out, err := runCommand(t, root, "-l", "-e", "alpha", "-e", "beta", "--max-per-pattern", "1", "--limit", "2")
	if err != nil || !strings.HasPrefix(out, "a.txt\nb.txt\npage{total=3,eligible=3,shown=2,truncated=1,offset=0} next: --offset 2\n") {
		t.Fatalf("first page: %v\n%s", err, out)
	}
	out, err = runCommand(t, root, "-l", "-e", "alpha", "-e", "beta", "--offset", "2", "--limit", "2")
	if err != nil || !strings.HasPrefix(out, "c.txt\npage{total=3,eligible=3,shown=1,truncated=2,offset=2}\n") {
		t.Fatalf("second page: %v\n%s", err, out)
	}
}

func TestGrepGroupedContextNumbersMatchesAndNeighbors(t *testing.T) {
	root := t.TempDir()
	src := "<?php\nfunction example() {\n  before();\n  needle();\n  middle();\n  needle();\n  after();\n}\n"
	if err := os.WriteFile(filepath.Join(root, "a.php"), []byte(src), 0o600); err != nil {
		t.Fatal(err)
	}
	out, err := runCommand(t, root, "--group", "-C", "1", "needle")
	want := `needle{files=1,hits=2}:
  a.php:
    function example:
      3- before();
      4:2 needle();
      5- middle();
      6:2 needle();
      7- after();
page{total=2,eligible=2,shown=2,truncated=0,offset=0}
`
	if err != nil || !strings.HasPrefix(out, want) {
		t.Fatalf("grouped context: %v\n%s", err, out)
	}
	out, err = runCommand(t, root, "--group", "needle")
	want = "    function example:\n      4:2 needle();\n      6:2 needle();\n"
	if err != nil || !strings.Contains(out, want) || strings.Contains(out, "middle();") {
		t.Fatalf("grouped hits: %v\n%s", err, out)
	}
	out, err = runCommand(t, root, "-C", "1", "--limit", "1", "--offset", "1", "needle")
	if err != nil || !strings.Contains(out, "5- middle();\n    6:2 needle();\n    7- after();") || strings.Contains(out, "4:2 needle") {
		t.Fatalf("continued context: %v\n%s", err, out)
	}
}

func TestGrepTextModesRespectByteBudget(t *testing.T) {
	root := t.TempDir()
	src := "before " + strings.Repeat("Ж", 100) + "\nneedle\nafter " + strings.Repeat("Ж", 100) + "\n"
	for _, suffix := range []string{"a.txt", "b.txt", "c.txt", "d.txt"} {
		if err := os.WriteFile(filepath.Join(root, strings.Repeat("x", 160)+suffix), []byte(src), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	out, err := runCommand(t, root, "-l", "--max-bytes", "512", "needle")
	if err != nil || len(out) > 512 || !strings.Contains(out, "shown=2,truncated=2,offset=0} next: --offset 2 byte_limited=true") {
		t.Fatalf("files byte cap: %v (%d bytes)\n%s", err, len(out), out)
	}
	out, err = runCommand(t, root, "--group", "-C", "1", "--max-bytes", "512", "needle")
	var limitErr *outputLimitError
	if !errors.As(err, &limitErr) || limitErr.RequiredBytes <= 512 || len(out) > 512 {
		t.Fatalf("context byte cap: %v (%d bytes)\n%s", err, len(out), out)
	}
}

func TestGrepTextModeConflicts(t *testing.T) {
	root := t.TempDir()
	for _, args := range [][]string{
		{"--json", "-l", "needle"},
		{"--format=md", "--group", "needle"},
		{"--md", "-C", "1", "needle"},
		{"-l", "-C", "1", "needle"},
		{"-l", "--group", "needle"},
		{"-C", "-1", "needle"},
	} {
		if _, err := runCommand(t, root, args...); err == nil {
			t.Errorf("accepted incompatible flags: %v", args)
		}
	}
}

func TestGrepPrefersExplicitDisplayToEnvironment(t *testing.T) {
	root := t.TempDir()
	if err := os.WriteFile(filepath.Join(root, "input.txt"), []byte("before\nmatch\nafter\n"), 0600); err != nil {
		t.Fatal(err)
	}
	t.Setenv("SOFIA_FORMAT", "json")
	if out, err := runCommand(t, root, "match"); err != nil || !json.Valid([]byte(out)) {
		t.Fatalf("expected JSON, got %q, %v", out, err)
	}
	for _, args := range [][]string{{"--group", "match"}, {"-C", "1", "match"}, {"-l", "match"}} {
		out, err := runCommand(t, root, args...)
		if err != nil || json.Valid([]byte(out)) || !strings.Contains(out, "input.txt") {
			t.Fatalf("%v: expected text, got %q, %v", args, out, err)
		}
		if _, err := runCommand(t, root, append(args, "--json")...); err == nil {
			t.Errorf("%v should reject explicit --json", args)
		}
	}
}

func TestPreviewFollowsEachMatch(t *testing.T) {
	t.Setenv("SOFIA_FORMAT", "")
	root := t.TempDir()
	left := strings.Repeat("ж🚀", 60)
	line := "\t" + left + "первый Флот42 " + left + "второй Флот12345 " + left
	if err := os.WriteFile(filepath.Join(root, "input.txt"), []byte(line), 0600); err != nil {
		t.Fatal(err)
	}
	for _, args := range [][]string{{}, {"--group"}, {"-C", "1"}, {"--md"}} {
		out, err := runCommand(t, root, append(args, "--regex", "Флот[0-9]+")...)
		if err != nil || !strings.Contains(out, "первый Флот42") || !strings.Contains(out, "второй Флот12345") || !utf8.ValidString(out) || strings.Count(out, "…") != 4 {
			t.Fatalf("args %v: %v\n%s", args, err, out)
		}
	}
	out, err := runCommand(t, root, "--json", "Флот")
	var result Result
	if err != nil || json.Unmarshal([]byte(out), &result) != nil || len(result.Patterns) != 1 || len(result.Patterns[0].Hits) != 2 {
		t.Fatal(err, out)
	}
	for i, h := range result.Patterns[0].Hits {
		if h.Text != line || !strings.HasPrefix(line[h.Col:], "Флот") || (i == 1 && h.Col != strings.LastIndex(line, "Флот")) {
			t.Fatal(h)
		}
	}
}

func TestPreviewKeepsLongRegexAndLineEnd(t *testing.T) {
	root := t.TempDir()
	t.Setenv("SOFIA_FORMAT", "")
	match := strings.Repeat("д", 100)
	line := strings.Repeat("я", 124) + "🎯" + match + strings.Repeat("x", 130) + " финал"
	if err := os.WriteFile(filepath.Join(root, "input.txt"), []byte(line), 0600); err != nil {
		t.Fatal(err)
	}
	out, err := runCommand(t, root, "--regex", "д+|финал$")
	if err != nil || !strings.Contains(out, "…"+match+"…") || !strings.Contains(out, " финал") || !utf8.ValidString(out) {
		t.Fatal(err, out)
	}
}

func TestPreviewBounds(t *testing.T) {
	prefix := strings.Repeat("ж", 150)
	long := "начало" + strings.Repeat("☀", 100)
	for _, tc := range []struct {
		text     string
		col, end int
		want     string
	}{
		{"   short  ", 3, 8, "short"},
		{"\t  short  ", 0, 3, "\t  short"},
		{prefix, len(prefix), len(prefix), "…" + strings.Repeat("ж", 100)},
		{long, 0, len(long), "начало" + strings.Repeat("☀", 62) + "…"},
		{prefix + "  ", len(prefix), len(prefix) + 2, "…" + strings.Repeat("ж", 99) + "  "},
	} {
		if got := preview(Hit{Text: tc.text, Col: tc.col, endCol: tc.end}); got != tc.want {
			t.Errorf("preview %q, want %q", got, tc.want)
		}
	}
}
