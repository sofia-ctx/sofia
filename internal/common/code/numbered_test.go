package code

import (
	"bytes"
	"encoding/json"
	"strings"
	"testing"
)

func numberedCLI(t *testing.T, args ...string) (string, error) {
	t.Helper()
	c := NewCommand()
	c.SetArgs(args)
	var out bytes.Buffer
	c.SetOut(&out)
	c.SilenceErrors = true
	err := c.Execute()
	return out.String(), err
}

func TestNumberedPHP(t *testing.T) {
	t.Setenv("SOFIA_FOOTER", "off")
	a := writeTmp(t, "a file.php", "<?php\r\nclass A {\r\n function go() {\r\n  echo 1;\r\n }\r\n function end() {}\r\n}\r\n")
	b := writeTmp(t, "b.php", "<?php function go() {}")
	want := a + ":3-5\n3:function go() {\n4:  echo 1;\n5: }\n" + a + ":6-6\n6:function end() {}\n"
	out, err := numberedCLI(t, "--lines", a, "A::go", "end")
	if err != nil || out != want {
		t.Fatalf("single: %q, %v", out, err)
	}
	out, err = numberedCLI(t, a+"::A::go", b+"::go", a+"::end")
	if err != nil || out != want+b+":1-1\n1:function go() {}\n" {
		t.Fatalf("batch: %q, %v", out, err)
	}
}

func TestNumberedPHPErrors(t *testing.T) {
	a := writeTmp(t, "a.php", "<?php function go() {}")
	b := writeTmp(t, "b.php", "<?php function invalid( {")
	out, err := numberedCLI(t, "--json", a+"::missing", a+"::go", b+"::go", a+".php::go")
	var results []map[string]any
	if err == nil || json.Unmarshal([]byte(out), &results) != nil || len(results) != 4 ||
		results[0]["symbol"] != "missing" || results[0]["error"] == nil || results[1]["symbol"] != "go" || results[1]["text"] != "function go() {}" || results[1]["start_line"] != float64(1) ||
		results[2]["error"] == nil || results[3]["error"] == nil {
		t.Fatalf("batch: %q, %v", out, err)
	}
	for _, args := range [][]string{{"-n", a}, {"--lines", "a.ts", "go"}, {a + "::"}, {a + "::go", b}, {"--lines", a, b + "::go"}, {a + "::go", "--brief"}, {"--lines", "*.php", "f"}} {
		if out, err := numberedCLI(t, args...); err == nil || out != "" {
			t.Errorf("%v: %q, %v", args, out, err)
		}
	}
}

func TestNumberedDedup(t *testing.T) {
	dedupEnv(t, "numbered")
	src := "<?php function go() {} function end() {}"
	a, b := writeTmp(t, "a.php", src), writeTmp(t, "b.php", src)
	for _, args := range [][]string{{a, "go"}, {"-n", a, "go"}, {a + "::go", b + "::end"}, {a + "::end", b + "::go"}, {b + "::go", a + "::end"}} {
		out, err := numberedCLI(t, args...)
		if err != nil || !strings.Contains(out, "function go") {
			t.Fatalf("%v: %q, %v", args, out, err)
		}
	}
}

func TestCodeRejectsMixedFileAndQualifiedSelections(t *testing.T) {
	a := writeTmp(t, "a.php", "<?php function first() {}")
	b := writeTmp(t, "b.php", "<?php class B { function second() {} }")
	for _, args := range [][]string{
		{a, b + "::second"},
		{a, "first", b + "::B::second"},
		{b + "::second", a},
		{"--lines", a, b + "::second"},
		{"missing.php", b + "::second"},
	} {
		out, err := numberedCLI(t, args...)
		if out != "" || err == nil || !strings.Contains(err.Error(), "a.php::first b.php::second") {
			t.Errorf("%v: want a batch syntax hint only, got %q, %v", args, out, err)
		}
	}
	out, err := numberedCLI(t, b, "B::second")
	if err != nil || !strings.Contains(out, "function second()") {
		t.Errorf("class-qualified selector: %q, %v", out, err)
	}
}

func TestCodeScriptSelectorHint(t *testing.T) {
	for _, ext := range scriptExts {
		p := writeTmp(t, "panel"+ext, "")
		for _, args := range [][]string{{"-n", p, "open", "close"}, {p + "::open", p + "::close"}} {
			out, err := numberedCLI(t, args...)
			if err == nil || out != "" || !strings.Contains(err.Error(), "sf code "+p+" open close") {
				t.Errorf("%v: %q, %v", args, out, err)
			}
		}
	}
}
func TestCodeMissingSliceFile(t *testing.T) {
	_, err := numberedCLI(t, "absent.php", "read")
	if err == nil || !strings.Contains(err.Error(), "absent.php") || strings.Contains(err.Error(), "supports Go") {
		t.Fatal(err)
	}
}
func TestCodeSliceJSONOperators(t *testing.T) {
	t.Setenv("SOFIA_FOOTER", "off")
	p := writeTmp(t, "b.php", "<?php function check($obj) { return $obj->age <= 3 && $obj->count > 0; }")
	for _, args := range [][]string{{"--json", p, "check"}, {"--json", "-n", p, "check"}, {"--json", p + "::check"}} {
		out, err := numberedCLI(t, append(args, "--force")...)
		if err != nil || !json.Valid([]byte(out)) || !strings.Contains(out, "$obj->age <= 3 && $obj->count > 0") {
			t.Fatalf("%v: %q, %v", args, out, err)
		}
	}
}
