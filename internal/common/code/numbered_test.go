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
	for _, args := range [][]string{{"-n", a}, {a + "::"}, {a + "::go", b}, {"--lines", a, b + "::go"}, {a + "::go", "--brief"}, {"--lines", "*.php", "f"}} {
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

func TestNumberedScriptExtensions(t *testing.T) {
	t.Setenv("SOFIA_FOOTER", "off")
	for _, ext := range scriptExts {
		t.Run(ext, func(t *testing.T) {
			src := "function open() {}\r\nfunction close() {\r\n  return true;\r\n}"
			if ext == ".vue" {
				src = "<script>" + src + "</script>"
			}
			p := writeTmp(t, "my panel"+ext, src)
			want := p + ":1-1\n1:function open() {}\n" + p + ":2-4\n2:function close() {\n3:  return true;\n4:}\n"
			for _, args := range [][]string{{"-n", p, "open", "close"}, {p + "::open", p + "::close"}} {
				out, err := numberedCLI(t, append(args, "--force")...)
				if err != nil || out != want {
					t.Errorf("%v: %q, %v", args, out, err)
				}
			}
		})
	}
}

func TestNumberedMixedScriptsAndPHP(t *testing.T) {
	ts := writeTmp(t, "ui.ts", "class A { draw() {} }\nclass B { draw() {} }\nconst loader = {js() {}}")
	js := writeTmp(t, "api.js", "const api = {\n  load() { return 1; }\n}")
	vue := writeTmp(t, "page.vue", "<template>поля</template>\r\n<script>function helper() {}</script>\r\n<script setup lang=\"ts\">\r\n/** Save */\r\nconst save = () => {\r\n  helper();\r\n};\r\n</script>")
	php := writeTmp(t, "a.php", "<?php class A {function run() {}}")
	out, err := numberedCLI(t, "--json", ts+"::draw", js+"::api.load", ts+"::B.draw", php+"::A::run", vue+"::save", vue+"::helper", ts+"::absent")
	var got []struct {
		File, Symbol, Text, Error string
		Start                     int `json:"start_line"`
		End                       int `json:"end_line"`
	}
	if err == nil || json.Unmarshal([]byte(out), &got) != nil || len(got) != 7 {
		t.Fatalf("batch: %v %s", err, out)
	}
	if !strings.Contains(got[0].Error, "ambiguous") || got[0].Text != "" || got[2].Symbol != "absent" || got[2].Error == "" {
		t.Fatalf("errors: %s", out)
	}
	for _, q := range []struct {
		i, start, end      int
		file, symbol, text string
	}{
		{1, 2, 2, ts, "B.draw", "draw() {}"},
		{3, 2, 2, js, "api.load", "  load() { return 1; }"},
		{4, 1, 1, php, "A::run", "function run() {}"},
		{5, 4, 7, vue, "save", "/** Save */\r\nconst save = () => {\r\n  helper();\r\n};"},
		{6, 2, 2, vue, "helper", "function helper() {}"},
	} {
		v := got[q.i]
		if v.File != q.file || v.Symbol != q.symbol || v.Text != q.text || v.Start != q.start || v.End != q.end || v.Error != "" {
			t.Errorf("%+v: %+v", q, v)
		}
	}
	if out, err = numberedCLI(t, "--lines", ts, "loader.js"); err != nil || !strings.Contains(out, "3:js() {}") {
		t.Fatalf("member: %q %v", out, err)
	}
}

func TestNumberedScriptDisjointRanges(t *testing.T) {
	t.Setenv("SOFIA_FOOTER", "off")
	p := writeTmp(t, "values.ts", "class A {\n get v(){return 1;}\n other(){}\n set v(x){}\n}\nfunction run(x: number): void;\n\nfunction run(x: number) {}")
	want := p + ":2-2\n2: get v(){return 1;}\n" + p + ":4-4\n4: set v(x){}\n" + p + ":6-6\n6:function run(x: number): void;\n" + p + ":8-8\n8:function run(x: number) {}\n"
	if out, err := numberedCLI(t, "-n", p, "A.v", "run"); err != nil || out != want {
		t.Fatalf("%v: %q", err, out)
	}
}

func TestNumberedScriptRejectsInvalidInput(t *testing.T) {
	p := writeTmp(t, "a.ts", "function yes() {}")
	bad := writeTmp(t, "bad.vue", "<script src='external.js'></script>")
	for _, args := range [][]string{{"-n", p}, {p + "::"}, {p + "::yes", "other"}, {p + "::yes", "--api"}, {p + "::yes", "--brief"}, {p + "::yes", "--exported"}, {"-n", "*.ts", "yes"}, {"-n", p, bad}, {"-n", p, p + "::yes"}, {"-n", "a.go", "f"}} {
		if out, err := numberedCLI(t, args...); err == nil || out != "" {
			t.Errorf("%v: %q %v", args, out, err)
		}
	}
	out, err := numberedCLI(t, bad+"::no", p+"::yes")
	if err == nil || !strings.Contains(err.Error(), "external Vue") || !strings.Contains(out, "1:function yes() {}") {
		t.Fatalf("partial: %v %q", err, out)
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
