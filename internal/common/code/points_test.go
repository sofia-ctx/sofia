package code

import (
	"encoding/json"
	"strings"
	"testing"
)

func TestPointPreviewAndWhole(t *testing.T) {
	t.Setenv("SOFIA_FOOTER", "off")
	a := writeTmp(t, "file name.php", "<?php\r\nclass A {\r\n function go(){\r\n  echo 1;\r\n  echo 2;\r\n }\r\n}\r\n")
	b := writeTmp(t, "panel.vue", "<template/>\n<script setup>\nfunction load(){\n return 1\n}\n</script>")
	out, err := numberedCLI(t, "--at", "-C", "0", a+":5", b+":4", a+":4", a+":4", a+":8", "--json")
	var got []pointBlock
	if err == nil || json.Unmarshal([]byte(out), &got) != nil || len(got) != 3 || got[0].Scope == nil || got[0].Scope.Symbol != "A::go" || got[0].Text != "  echo 1;\r\n  echo 2;\r" || len(got[0].Lines) != 2 || got[1].Error == "" || got[2].Scope == nil || got[2].Scope.Symbol != "load" {
		t.Fatalf("%v %s", err, out)
	}
	out, err = numberedCLI(t, "--at", "--whole", a+":5", a+":3")
	if err != nil || !strings.Contains(out, "A::go 3-6") || strings.Count(out, "echo 1;") != 1 || strings.Contains(out, "class A") {
		t.Fatalf("%s %v", out, err)
	}
	for _, args := range [][]string{{"--at", a + ":0"}, {"--at", "x.go:1"}, {"--at", "--whole", b + ":1"}, {"--at", "-C", "-1", a + ":1"}, {"--at", "--brief", a + ":3"}, {"--whole", a}, {"--at", "--whole", "-C", "1", a + ":1"}} {
		if _, err := numberedCLI(t, args...); err == nil {
			t.Errorf("accepted %v", args)
		}
	}
}

func TestUnknownPointStillHasContext(t *testing.T) {
	p := writeTmp(t, "broken.php", "<?php\nclass {\nBROKEN\n")
	out, err := numberedCLI(t, "--at", p+":2")
	if err != nil || !strings.Contains(out, "scope unknown") || !strings.Contains(out, "3:BROKEN") {
		t.Fatal(out, err)
	}
}
