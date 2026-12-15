// Package sourcelines renders source excerpts with their original coordinates.
package sourcelines

import (
	"fmt"
	"strings"

	"github.com/sofia-ctx/sofia/pkg/php"
)

// Format renders a single range without a trailing newline.
func Format(path string, s php.SourceSlice) string {
	var out strings.Builder
	fmt.Fprintf(&out, "%s:%d-%d", path, s.StartLine, s.EndLine)
	n := s.StartLine
	for line := range strings.SplitSeq(s.Text, "\n") {
		fmt.Fprintf(&out, "\n%d:%s", n, strings.TrimSuffix(line, "\r"))
		n++
	}
	return out.String()
}
