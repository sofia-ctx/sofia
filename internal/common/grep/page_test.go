package grep

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
)

func TestOutputLimitsAndContinuationInEveryFormat(t *testing.T) {
	root := t.TempDir()
	if err := os.WriteFile(filepath.Join(root, "a.php"), []byte("<?php\nA_one;\nA_two;\nA_three;\nB_one;\nB_two;\nB_three;\n"), 0600); err != nil {
		t.Fatal(err)
	}
	opts := Options{Root: root, Patterns: []string{"A_", "B_"}, CaseSensitive: true, MaxPerPattern: 2, MaxTotal: 3}
	for _, format := range []string{"json", "toon", "md"} {
		t.Run(format, func(t *testing.T) {
			opts.Format = format
			var out bytes.Buffer
			if err := Run(opts, &out); err != nil {
				t.Fatal(err)
			}
			for _, omitted := range []string{"A_three", "B_two", "B_three"} {
				if strings.Contains(out.String(), omitted) {
					t.Fatalf("unbounded %s: %s", format, out.String())
				}
			}
			if format == "json" {
				var r Result
				if err := json.Unmarshal(out.Bytes(), &r); err != nil {
					t.Fatal(err)
				}
				if r.Page.Total != 6 || r.Page.Eligible != 4 || r.Page.Shown != 3 || r.Page.NextOffset == nil || *r.Page.NextOffset != 3 {
					t.Fatalf("page: %+v", r.Page)
				}
				opts.Offset = *r.Page.NextOffset
				out.Reset()
				if err := Run(opts, &out); err != nil {
					t.Fatal(err)
				}
				r = Result{}
				if err := json.Unmarshal(out.Bytes(), &r); err != nil {
					t.Fatal(err)
				}
				if !strings.Contains(out.String(), "B_two") || strings.Contains(out.String(), "B_one") || r.Page.Shown != 1 || r.Page.NextOffset != nil {
					t.Fatalf("continuation: %s", out.String())
				}
				opts.Offset = 0
			}
		})
	}
}

func TestNegativeLimitsAreErrors(t *testing.T) {
	for _, o := range []Options{{MaxTotal: -1}, {Offset: -1}, {MaxPerPattern: -1}} {
		if Run(o, &bytes.Buffer{}) == nil {
			t.Fatal("negative limit accepted")
		}
	}
}

func TestImplicitPatternLimitsNeverHideContinuation(t *testing.T) {
	root := t.TempDir()
	if err := os.WriteFile(filepath.Join(root, "match.txt"), []byte(strings.Repeat("alpha\n", 95)+strings.Repeat("beta\n", 42)), 0600); err != nil {
		t.Fatal(err)
	}
	query := func(args ...string) Result {
		t.Helper()
		out, err := runCommand(t, root, append([]string{"--json"}, args...)...)
		var got Result
		if err != nil || json.Unmarshal([]byte(out), &got) != nil || got.Page == nil {
			t.Fatalf("%v: %s (%v)", args, out, err)
		}
		return got
	}
	for _, args := range [][]string{{"alpha"}, {"alpha", "alpha"}, {"alpha", "missing"}} {
		r := query(append(args, "--offset", "30")...)
		if r.Page.Eligible != 95 || r.Page.Shown != 60 || r.Patterns[0].Hits[0].Line != 31 || r.Page.NextOffset == nil || *r.Page.NextOffset != 90 {
			t.Fatalf("single pattern %v: %+v", args, r.Page)
		}
	}
	r := query("alpha", "beta")
	if r.Patterns[0].Shown != 30 || r.Patterns[1].Shown != 30 || r.Page.Eligible != 137 || r.Page.NextOffset == nil || *r.Page.NextOffset != 60 {
		t.Fatalf("first round: %+v", r.Page)
	}
	for _, budget := range []string{"0", "800"} {
		lines := []int{0, 95}
		for offset := 0; ; {
			r := query("alpha", "beta", "--limit", "41", "--offset", strconv.Itoa(offset), "--max-bytes", budget)
			if r.Page.Offset != offset || r.Page.Eligible != 137 || r.Page.Shown == 0 || r.Page.Shown > 41 {
				t.Fatalf("page: %+v", r.Page)
			}
			for i, p := range r.Patterns {
				for _, h := range p.Hits {
					lines[i]++
					if lines[i] != h.Line {
						t.Fatalf("pattern %s: got line %d, want %d", p.Pattern, h.Line, lines[i])
					}
				}
			}
			offset += r.Page.Shown
			if r.Page.NextOffset == nil {
				break
			}
			if *r.Page.NextOffset != offset {
				t.Fatalf("offset: %+v", r.Page)
			}
		}
		if lines[0] != 95 || lines[1] != 137 {
			t.Fatalf("missing hits: %v", lines)
		}
	}
	if r := query("alpha", "beta", "--max-per-pattern", "30"); r.Page.Eligible != 60 || r.Page.NextOffset != nil {
		t.Fatalf("explicit cap: %+v", r.Page)
	}
	if r := query("alpha", "beta", "--max-per-pattern", "0"); r.Patterns[0].Shown != 60 || r.Patterns[1].Shown != 0 {
		t.Fatal("explicit pattern-major order lost")
	}
	if r := query("alpha", "beta", "--limit", "0", "--max-bytes", "0"); r.Page.Shown != 137 {
		t.Fatalf("unlimited: %+v", r.Page)
	}
}
