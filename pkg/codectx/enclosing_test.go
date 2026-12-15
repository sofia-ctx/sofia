package codectx

import "testing"

func TestEnclosing_PHP(t *testing.T) {
	lines := []string{
		`<?php`,
		`class UserService {`,
		`  public function deleteUser() {`,
		`    if ($x) {`,
		`      return;`,
		`    }`,
		`  }`,
		`}`,
	}
	if got := Enclosing(lines, 3, ".php"); got != "function deleteUser" {
		t.Errorf("got %q, want 'function deleteUser'", got)
	}
	if got := Enclosing(lines, 1, ".php"); got != "" {
		t.Errorf("expected no enclosing above class decl, got %q", got)
	}
}

func TestEnclosing_TS(t *testing.T) {
	lines := []string{
		`export class Foo {`,
		`  bar() {`,
		`    console.log('x');`,
		`  }`,
		`}`,
	}
	got := Enclosing(lines, 2, ".ts")
	if got != "class Foo" {
		t.Errorf("got %q, want 'class Foo'", got)
	}
}

func TestEnclosing_Twig(t *testing.T) {
	lines := []string{
		`{% block content %}`,
		`  <p>hello</p>`,
		`{% endblock %}`,
	}
	if got := Enclosing(lines, 1, ".twig"); got != "block content" {
		t.Errorf("got %q", got)
	}
}

func TestEnclosing_INI(t *testing.T) {
	lines := []string{
		`[section]`,
		`key = value`,
	}
	if got := Enclosing(lines, 1, ".ini"); got != "[section]" {
		t.Errorf("got %q", got)
	}
}

func TestEnclosing_UnknownExt(t *testing.T) {
	lines := []string{`anything`, `here`}
	if got := Enclosing(lines, 1, ".unknown"); got != "" {
		t.Errorf("expected empty for unsupported ext, got %q", got)
	}
}

func TestEnclosing_NoMatch(t *testing.T) {
	lines := []string{`just text`, `still text`}
	if got := Enclosing(lines, 1, ".php"); got != "" {
		t.Errorf("expected empty when no scope, got %q", got)
	}
}

func TestEnclosing_Python(t *testing.T) {
	src := []string{
		"class Repo:",               // 0
		"    def save(self):",       // 1
		"        return db.put()",   // 2
		"",                          // 3
		"    async def load(self):", // 4
		"        x = 1",             // 5
		"",                          // 6
		"def helper():",             // 7
		"    return Repo()",         // 8
		"",                          // 9
		"TOP = helper()",            // 10
	}
	cases := map[int]string{
		2:  "def save",
		5:  "def load",
		8:  "def helper",
		10: "", // top level: nothing encloses it
		1:  "class Repo",
	}
	for idx, want := range cases {
		if got := Enclosing(src, idx, ".py"); got != want {
			t.Errorf("line %d: got %q, want %q", idx, got, want)
		}
	}
}

func TestEnclosing_JS(t *testing.T) {
	src := []string{
		"export async function sweep(root) {",
		"  return walk(root);",
		"}",
	}
	for _, ext := range []string{".js", ".mjs", ".cjs", ".jsx", ".mts", ".cts"} {
		if got := Enclosing(src, 1, ext); got != "function sweep" {
			t.Errorf("%s: got %q", ext, got)
		}
	}
}

func TestEnclosingPHPScopeBoundaries(t *testing.T) {
	lines := []string{
		"<?php",
		"final class Example {",
		"    public function first(): void {",
		"        if (true) { echo '}'; }",
		"    }",
		"    /** function misleading() */",
		"    #[Marker]",
		"    public function second(",
		"        int $value",
		"    ): void {",
		"        // }",
		"        $this->first();",
		"    }",
		"    private const NAME = 'second';",
		"}",
		"function outside() {",
		"    return Example::class;",
		"}",
		"echo 'done';",
	}
	for idx, want := range map[int]string{
		1: "", 2: "class Example", 3: "function first",
		5: "class Example", 6: "class Example", 7: "class Example",
		8: "function second", 11: "function second", 13: "class Example",
		15: "", 16: "function outside", 18: "",
	} {
		if got := Enclosing(lines, idx, ".php"); got != want {
			t.Errorf("line %d: got %q, want %q", idx+1, got, want)
		}
	}
}

func TestEnclosingPHPInterface(t *testing.T) {
	lines := []string{"<?php", "interface Store {", "    function read();", "    function write();", "}"}
	if got := Enclosing(lines, 3, ".php"); got != "interface Store" {
		t.Errorf("got %q, want interface Store", got)
	}
}

func TestForFilePHPInvalidSource(t *testing.T) {
	lookup := ForFile([]string{"<?php", "function first() {}", "function incomplete("}, ".php")
	if got := lookup(2); got != "" {
		t.Errorf("invalid source should have no label, got %q", got)
	}
}

func TestForFilePHPNestedScopes(t *testing.T) {
	lookup := ForFile([]string{
		"<?php",
		"trait Factory {",
		"    public function create() {",
		"        return new class {",
		"            public function run() {",
		"                return true;",
		"            }",
		"        };",
		"    }",
		"}",
		"enum State {",
		"    case Ready;",
		"}",
	}, ".php")
	for idx, want := range map[int]string{
		2: "trait Factory", 3: "function create", 4: "", 5: "function run",
		8: "function create", 10: "", 11: "enum State",
	} {
		if got := lookup(idx); got != want {
			t.Errorf("line %d: got %q, want %q", idx+1, got, want)
		}
	}
}
