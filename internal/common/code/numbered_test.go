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
	for _, args := range [][]string{{"-n", a, "--brief"}, {a + "::"}, {a + "::go", "--brief"}, {"--lines", "*.php", "f"}} {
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

func TestCodeRejectsAmbiguousSelections(t *testing.T) {
	a := writeTmp(t, "a.php", "<?php function first() {}")
	b := writeTmp(t, "b.php", "<?php class B { function second() {} }")
	for _, args := range [][]string{
		{a, "first", b + "::B::second", "other"},
		{a, "first", "missing.php", b + "::second"},
		{b + "::second", b},
		{a, a + "::first"},
		{"*.ts", b + "::second"},
		{a, b + "::"},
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
	for _, args := range [][]string{{"-n", p, "--api"}, {p + "::"}, {p + "::yes", "other"}, {p + "::yes", "--api"}, {p + "::yes", "--brief"}, {p + "::yes", "--exported"}, {"-n", "*.ts", "yes"}, {"-n", p, bad}, {"-n", p, p + "::yes"}, {"-n", "a.go", "f"}} {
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

func TestMixedSummaryAndNumberedSelection(t *testing.T) {
	t.Setenv("SOFIA_FOOTER", "off")
	t.Setenv("SOFIA_CODE_RAW_BELOW", "8192")
	a := writeTmp(t, "some file.ts", "export const x = 1")
	b := writeTmp(t, "b.php", "<?php class B { function run() {} function more() {} }")
	c := writeTmp(t, "c.js", "function first() {}")
	for _, prefix := range [][]string{{}, {"-n"}} {
		args := append(prefix, "--force", a, b+"::run", c+"::first", b+"::more")
		out, err := numberedCLI(t, args...)
		summary, _ := numberedCLI(t, "--force", a)
		body, _ := numberedCLI(t, "--force", b+"::run", b+"::more", c+"::first")
		if err != nil || out != summary+"\n"+body {
			t.Fatalf("%v: %q, %v", args, out, err)
		}
	}
	out, err := numberedCLI(t, "--force", "--json", b+"::run", a, c+"::missing", a+".ts")
	var rows []struct {
		File, Symbol, Error, Text string
		Summary                   rawFile
	}
	if err == nil || json.Unmarshal([]byte(out), &rows) != nil || len(rows) != 4 ||
		rows[0].Symbol != "run" || rows[0].Text != "function run() {}" ||
		rows[1].File != a || !rows[1].Summary.Raw || rows[1].Summary.Content != "export const x = 1" ||
		rows[2].Error == "" || rows[3].Error == "" || rows[3].File != a+".ts" {
		t.Fatalf("mixed JSON: %s %v", out, err)
	}
	out, err = numberedCLI(t, "--force", a+".ts", b+"::run")
	if err == nil || !strings.Contains(out, "1:function run() {}") || !strings.Contains(err.Error(), a+".ts") {
		t.Fatalf("missing file: %q %v", out, err)
	}
}

func TestNumberedScriptSuggestsCorrectOwner(t *testing.T) {
	file := writeTmp(t, "view.vue", "<script>class ActualView { show() {} }</script>")
	out, err := numberedCLI(t, "--json", file+"::View.show")
	if err == nil || !strings.Contains(err.Error(), "ActualView.show") || !strings.Contains(out, "ActualView.show") || strings.Contains(out, "show() {}") {
		t.Fatal(out, err)
	}
}

func TestMixedSummaryDedup(t *testing.T) {
	dedupEnv(t, "mixed")
	a := writeTmp(t, "a.ts", "export function go() {}")
	b := writeTmp(t, "b.php", "<?php function run() {}")
	for _, args := range [][]string{{b + "::run"}, {a, b + "::run"}, {b + "::run", a}} {
		out, err := numberedCLI(t, args...)
		if err != nil || !strings.Contains(out, "1:function run() {}") || (len(args) > 1 && !strings.Contains(out, "export function go")) {
			t.Fatalf("%v: %s %v", args, out, err)
		}
	}
}

func TestNumberedOverview(t *testing.T) {
	t.Setenv("SOFIA_FOOTER", "off")
	t.Setenv("SOFIA_CODE_RAW_BELOW", "8192")
	for _, ext := range []string{".ts", ".js", ".php", ".vue"} {
		path := writeTmp(t, "panel"+ext, "one\r\n\r\nthree\r\n")
		out, err := numberedCLI(t, "-n", path)
		if err != nil || out != path+":1-3\n1:one\n2:\n3:three\n" {
			t.Errorf("%s: %q, %v", ext, out, err)
		}
		out, err = numberedCLI(t, "-n", "--json", path)
		var rows []struct {
			Summary struct {
				Raw     bool
				Content string
				End     int `json:"end_line"`
			}
		}
		if err != nil || json.Unmarshal([]byte(out), &rows) != nil || len(rows) != 1 || !rows[0].Summary.Raw || rows[0].Summary.End != 3 || rows[0].Summary.Content != "one\r\n\r\nthree\r\n" {
			t.Errorf("raw: %s, %v", out, err)
		}
	}
	for _, args := range [][]string{{"-n", "absent.php"}, {"-n", "*.php"}, {"-n", "file.twig"}} {
		if out, err := numberedCLI(t, args...); err == nil || out != "" {
			t.Errorf("%v: %q %v", args, out, err)
		}
	}
}

func TestNumberedOverviewIndex(t *testing.T) {
	t.Setenv("SOFIA_CODE_RAW_BELOW", "0")
	for _, tt := range []struct{ ext, src, want string }{
		{".php", "<?php\nclass A {\n function go(){\n // hidden\n }\n}", "3-5:A::go"},
		{".vue", "<template/>\n<script>\nfunction go(){\n // hidden\n }\n</script>", "3-5:go"},
		{".ts", "class A {\n go(){\n // hidden\n }\n}", "2-4:A.go"},
		{".js", "const a = {\n go(){\n // hidden\n }\n}", "2-4:a.go"},
	} {
		path := writeTmp(t, "demo"+tt.ext, tt.src+strings.Repeat(" ", 8192))
		out, err := numberedCLI(t, "--lines", path)
		if err != nil || !strings.Contains(out, tt.want) || strings.Contains(out, "hidden") {
			t.Errorf("index %s: %.180s %v", tt.ext, out, err)
		}
		out, err = numberedCLI(t, "-n", "--json", path)
		if err != nil || !json.Valid([]byte(out)) || !strings.Contains(out, `"declarations":[`) || strings.Contains(out, "hidden") {
			t.Errorf("json %s: %.180s %v", tt.ext, out, err)
		}
	}
}

func TestNumberedLeadingSymbols(t *testing.T) {
	a := writeTmp(t, "a.php", "<?php class A {function go(){} function end(){}}")
	b := writeTmp(t, "b.ts", "export function run(){}")
	for _, flag := range []string{"--force", "--json"} {
		want, err := numberedCLI(t, flag, a+"::A::go", a+"::end", b+"::run")
		if err != nil {
			t.Fatal(err)
		}
		out, err := numberedCLI(t, flag, "-n", a, "A::go", "end", b+"::run")
		if err != nil || out != want {
			t.Errorf("mixed %q %v, want %q", out, err, want)
		}
	}
	out, err := numberedCLI(t, a, "unknown", b+"::run")
	if err == nil || !strings.Contains(out, "function run") || strings.Contains(out, "function go") || !strings.Contains(err.Error(), "unknown") {
		t.Fatal(out, err)
	}
}

func TestOverviewFallbackAndNoSyntheticLines(t *testing.T) {
	t.Setenv("SOFIA_CODE_RAW_BELOW", "0")
	t.Setenv("SOFIA_FOOTER", "off")
	for _, tt := range []struct{ name, src, want string }{
		{"empty.php", "", ": empty file\n"},
		{"newlines.ts", "\n\n", ":1-2\n1:\n2:\n"},
		{"bad.php", "<?php function broken( {", ":1-1\n1:<?php function broken( {\n"},
		{"plain.vue", "<template/>", ":1-1\n1:<template/>\n"},
	} {
		path := writeTmp(t, tt.name, tt.src)
		out, err := numberedCLI(t, "-n", path)
		if err != nil || out != path+tt.want {
			t.Errorf("%s: %q, %v", tt.name, out, err)
		}
	}
	out, err := numberedCLI(t, "-n", "--json", "absent.php")
	if err == nil || !json.Valid([]byte(out)) || !strings.Contains(out, `"error"`) {
		t.Fatal(out, err)
	}
}
