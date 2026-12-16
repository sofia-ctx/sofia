package code

import (
	"encoding/json"
	"path/filepath"
	"strings"
	"testing"
)

func TestExplicitTwigSource(t *testing.T) {
	t.Setenv("SOFIA_FOOTER", "off")
	t.Setenv("SOFIA_CODE_RAW_BELOW", "0")
	for _, body := range []string{"", "<p>{{ count > 0 ? 'a & b' : 'c' }}</p>\r\n", strings.Repeat("{{ value }}\n", 900)} {
		p := writeTmp(t, "some view.html.twig", body)
		out, err := numberedCLI(t, "--force", p)
		if err != nil || !strings.HasPrefix(out, "# raw: ") || !strings.HasSuffix(out, "\n"+body) {
			t.Fatalf("text: %v, %d bytes", err, len(out))
		}
		out, err = numberedCLI(t, "--json", "--force", p)
		var raw rawFile
		if err != nil || json.Unmarshal([]byte(out), &raw) != nil || raw.File != p || !raw.Raw || raw.Content != body || strings.Contains(out, "\\u003e") {
			t.Fatalf("json: %v, %d bytes", err, len(out))
		}
	}
}

func TestTwigRequiresExplicitPathWithoutSymbols(t *testing.T) {
	p := writeTmp(t, "panel.twig", "{{ hidden }}")
	if SupportedExt(p) {
		t.Fatal("Twig has no symbol reader")
	}
	for _, args := range [][]string{{filepath.Dir(p)}, {filepath.Join(filepath.Dir(p), "*.twig")}, {p, "hidden"}, {"--api", p}, {"--brief", p}, {"--exported", p}, {"-n", p, "x"}, {p + ".txt"}} {
		out, err := numberedCLI(t, args...)
		if err == nil || strings.Contains(out, "{{ hidden }}") {
			t.Errorf("%v: %q, %v", args, out, err)
		}
	}
}

func TestTwigBatchKeepsReadableFiles(t *testing.T) {
	p := writeTmp(t, "part.twig", "{{ name }}")
	out, err := numberedCLI(t, "--json", p+".twig", p)
	if err == nil || !strings.Contains(out, "{{ name }}") || !strings.Contains(out, "\"error\"") {
		t.Fatalf("%v: %q", err, out)
	}
}
