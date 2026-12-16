// Package sourcelines renders source excerpts with their original coordinates.
package sourcelines

import (
	"fmt"
	"strings"
)

// Slice represents one contiguous declaration or one unresolved selector.
type Slice struct {
	Symbol    string `json:"symbol"`
	Text      string `json:"text"`
	StartLine int    `json:"start_line"`
	EndLine   int    `json:"end_line"`
	Err       error  `json:"-"`
}

// Format renders a single range without a trailing newline.
func Format(path string, s Slice) string {
	var out strings.Builder
	fmt.Fprintf(&out, "%s:%d-%d", path, s.StartLine, s.EndLine)
	n := s.StartLine
	for line := range strings.SplitSeq(s.Text, "\n") {
		fmt.Fprintf(&out, "\n%d:%s", n, strings.TrimSuffix(line, "\r"))
		n++
	}
	return out.String()
}
