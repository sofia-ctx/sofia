package sourcelines

import (
	"testing"
)

func TestFormat(t *testing.T) {
	s := Slice{StartLine: 10, EndLine: 12, Text: "f {\r\n\r\n  }"}
	if got := Format("lib/a.php", s); got != "lib/a.php:10-12\n10:f {\n11:\n12:  }" {
		t.Fatalf("unexpected range %q", got)
	}
}
