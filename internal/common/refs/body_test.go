package refs

import (
	"bytes"
	"encoding/json"
	"fmt"
	"strings"
	"testing"
)

func TestBodyFindsOriginalDeclarationBeforeReferenceCap(t *testing.T) {
	dir := t.TempDir()
	writeFile(t, dir, "a.go", "package sample\nfunc Target() {}\n")
	decl := "public function\r\n        /* by reference */ & Target(): int {\r\n        return $this->value;\r\n    }"
	writeFile(t, dir, "src/Example.PHP", "<?php\r\nclass Example {\r\n    "+decl+"\r\n}\r\n")

	res, err := Scan(Options{Root: dir, Symbol: "Target", Max: 1, Body: true})
	if err != nil {
		t.Fatal(err)
	}
	if len(res.Refs) != 1 || res.Refs[0].File != "a.go" || res.Truncated != 1 {
		t.Fatalf("unexpected refs: %+v", res)
	}
	want := BodyDeclaration{BodyLocation{"src/Example.PHP", "Example::Target", 3, 6}, decl}
	if res.Body.Status != "found" || res.Body.Declaration == nil || *res.Body.Declaration != want {
		t.Fatalf("body = %+v, declaration = %+v, want %+v", res.Body, res.Body.Declaration, want)
	}
}

func TestBodyReportsAmbiguityWithBoundedSortedCandidates(t *testing.T) {
	dir := t.TempDir()
	writeFile(t, dir, "b.php", "<?php\nfunction Target() { return 'body-b'; }\n")
	for i := 6; i > 0; i-- {
		name := fmt.Sprintf("Example%d", i)
		writeFile(t, dir, name+".php", "<?php\nclass "+name+" {\n    function Target() { return '"+name+"'; }\n}\n")
	}

	res, err := Scan(Options{Root: dir, Symbol: "Target", Max: 1, Body: true})
	if err != nil {
		t.Fatal(err)
	}
	body := res.Body
	if body.Status != "ambiguous" || body.Declaration != nil || len(body.Candidates) != 5 || body.CandidateCount != 7 {
		t.Fatalf("unexpected body: %+v", body)
	}
	if want := (BodyLocation{"Example1.php", "Example1::Target", 3, 3}); body.Candidates[0] != want {
		t.Errorf("first candidate = %+v, want %+v", body.Candidates[0], want)
	}
	if !strings.Contains(body.Message, "sf code --lines FILE SYMBOL") || !strings.Contains(body.Message, dir) {
		t.Errorf("missing disambiguation hint: %s", body.Message)
	}
}

func TestBodyReportsUnavailability(t *testing.T) {
	for _, tt := range []struct {
		name, source, status, issue string
	}{
		{"use only in broken file", "<?php\nfunction caller( { Target();\n", "missing", ""},
		{"class only", "<?php\nclass Target {}\n", "missing", ""},
		{"declaration in string", "<?php\n$template = 'function Target() {}';\n", "missing", ""},
		{"large declaration", "<?php\nfunction Target() { /* " + strings.Repeat("x", maxBodyBytes) + " */ }\n", "too_large", ""},
		{"large candidate file", "<?php\nfunction Target() {}\n/*\n" + strings.Repeat(strings.Repeat("x", 1023)+"\n", maxBodySourceBytes/1024) + "*/", "incomplete", "PHP source exceeds"},
		{"broken declaration", "<?php\nfunction Target( {\n", "incomplete", "cannot parse PHP source"},
		{"skipped file", "<?php\n\x00function Target() {}\n", "incomplete", "file skipped"},
	} {
		t.Run(tt.name, func(t *testing.T) {
			dir := t.TempDir()
			writeFile(t, dir, "source.php", tt.source)
			res, err := Scan(Options{Root: dir, Symbol: "Target", Body: true})
			if err != nil {
				t.Fatal(err)
			}
			body := res.Body
			if body.Status != tt.status || body.Declaration != nil {
				t.Fatalf("body = %+v, want %s without declaration", body, tt.status)
			}
			if tt.issue != "" && (len(body.Issues) != 1 || !strings.Contains(body.Issues[0].Error, tt.issue)) {
				t.Fatalf("issues = %+v, want %q", body.Issues, tt.issue)
			}
			if tt.issue == "" && len(body.Issues) != 0 {
				t.Fatalf("unexpected issues: %+v", body.Issues)
			}
		})
	}
}

func TestBodyRespectsSearchExtensions(t *testing.T) {
	dir := t.TempDir()
	writeFile(t, dir, "a.php", "<?php\nfunction Target() {}\n")
	writeFile(t, dir, "b.go", "package test\nfunc Target() {}\n")
	res, err := Scan(Options{Root: dir, Exts: []string{"go"}, Symbol: "Target", Body: true})
	if err != nil {
		t.Fatal(err)
	}
	if res.Body.Status != "missing" || len(res.Refs) != 1 || res.Refs[0].File != "b.go" {
		t.Fatalf("unexpected result with --ext go: %+v, body %+v", res, res.Body)
	}
}

func TestBodyWithholdsDeclarationWhenAnotherCandidateCannotBeParsed(t *testing.T) {
	dir := t.TempDir()
	writeFile(t, dir, "a.php", "<?php\nfunction Target() {}\n")
	writeFile(t, dir, "b.php", "<?php\nfunction Target( {\n")

	res, err := Scan(Options{Root: dir, Symbol: "Target", Body: true})
	if err != nil {
		t.Fatal(err)
	}
	if res.Body.Status != "incomplete" || res.Body.Declaration != nil || len(res.Body.Candidates) != 1 || len(res.Body.Issues) != 1 {
		t.Fatalf("unexpected result with an unparsed candidate: %+v", res.Body)
	}
}

func TestBodyOutputFormats(t *testing.T) {
	setLogDir(t)
	t.Setenv("SOFIA_FOOTER", "off")
	dir := t.TempDir()
	writeFile(t, dir, "lib.php", "<?php\n\nfunction Target() {\n    return 42;\n}\n")
	for _, format := range []string{"toon", "md", "json"} {
		t.Run(format, func(t *testing.T) {
			var out bytes.Buffer
			if err := Run(Options{Root: dir, Symbol: "Target", Body: true, Format: format}, &out); err != nil {
				t.Fatal(err)
			}
			if format == "json" {
				var res Result
				if err := json.Unmarshal(out.Bytes(), &res); err != nil {
					t.Fatal(err)
				}
				if len(res.Refs) != 1 || res.Body == nil || res.Body.Declaration == nil || res.Body.Declaration.StartLine != 3 || res.Body.Declaration.EndLine != 5 {
					t.Fatalf("unexpected JSON output: %s", out.String())
				}
				return
			}
			if !strings.Contains(out.String(), "lib.php:3-5\n3:function Target() {\n4:    return 42;\n5:}") {
				t.Fatalf("missing numbered declaration: %s", out.String())
			}
		})
	}
}

func TestBodyRejectsMissingRootAndExtraNames(t *testing.T) {
	if _, err := Scan(Options{Root: t.TempDir() + "/missing", Symbol: "Target", Body: true}); err == nil {
		t.Fatal("missing root reported as a successful search")
	}
	c := NewCommand()
	c.SetArgs([]string{"--body", "Target", "Another"})
	c.SilenceErrors = true
	if err := c.Execute(); err == nil {
		t.Fatal("extra name silently ignored")
	}
}
