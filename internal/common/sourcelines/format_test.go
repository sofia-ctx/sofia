package sourcelines

import (
	"testing"

	"github.com/sofia-ctx/sofia/pkg/php"
)

func TestFormat(t *testing.T) {
	s := php.SourceSlice{StartLine: 10, EndLine: 12, Text: "f {\r\n\r\n  }"}
	if got := Format("lib/a.php", s); got != "lib/a.php:10-12\n10:f {\n11:\n12:  }" {
		t.Fatalf("unexpected range %q", got)
	}
}
