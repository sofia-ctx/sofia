package grep

import (
	"encoding/json"
	"fmt"
	"io"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/sofia-ctx/sofia/pkg/toon"
)

var hitFields = []string{"file", "line", "col", "enclosing", "text"}

func renderJSON(w io.Writer, r *Result) error {
	enc := json.NewEncoder(w)
	enc.SetEscapeHTML(false)
	return enc.Encode(r)
}

func renderTOON(w io.Writer, r *Result, maxPerPattern int) {
	for _, pr := range r.Patterns {
		shown := pr.Hits
		truncated := pr.Truncated
		if maxPerPattern > 0 && len(pr.Hits) > maxPerPattern {
			shown = pr.Hits[:maxPerPattern]
			truncated = len(pr.Hits) - maxPerPattern
		}
		fmt.Fprintf(w, "%s{files=%d,hits=%d}:\n",
			toon.Scalar(pr.Pattern), pr.Files, len(pr.Hits)+pr.Truncated)
		fmt.Fprintf(w, "%shits[%d]{%s}:\n",
			toon.Indent, len(shown), strings.Join(hitFields, ","))
		rowIndent := toon.Indent + toon.Indent
		for _, h := range shown {
			fmt.Fprintf(w, "%s%s,%d,%d,%s,%s\n",
				rowIndent,
				toon.Scalar(h.File),
				h.Line, h.Col,
				toon.Scalar(h.Enclosing),
				toon.Scalar(preview(h)),
			)
		}
		if truncated > 0 {
			fmt.Fprintf(w, "%s# +%d more truncated\n", rowIndent, truncated)
		}
	}
	writeTextTail(w, r)
}

func renderMarkdown(w io.Writer, r *Result, maxPerPattern int) {
	for i, pr := range r.Patterns {
		if i > 0 {
			fmt.Fprintln(w)
		}
		fmt.Fprintf(w, "# %s    files=%d hits=%d\n\n", pr.Pattern, pr.Files, len(pr.Hits)+pr.Truncated)
		shown := pr.Hits
		truncated := pr.Truncated
		if maxPerPattern > 0 && len(pr.Hits) > maxPerPattern {
			shown = pr.Hits[:maxPerPattern]
			truncated = len(pr.Hits) - maxPerPattern
		}
		for _, h := range shown {
			fmt.Fprintf(w, "  %s:%d", h.File, h.Line)
			if h.Enclosing != "" {
				fmt.Fprintf(w, "  %s", h.Enclosing)
			}
			fmt.Fprintln(w)
			fmt.Fprintf(w, "    %s\n", preview(h))
		}
		if truncated > 0 {
			fmt.Fprintf(w, "  ... (+%d more)\n", truncated)
		}
	}
	if len(r.Empty) > 0 {
		fmt.Fprintf(w, "\nno matches: %s\n", strings.Join(r.Empty, ", "))
	}
	if r.Skipped > 0 {
		fmt.Fprintf(w, "\nskipped %d file(s): binary or over-long lines\n", r.Skipped)
	}
	writePage(w, r.Page)
}

func renderFiles(w io.Writer, r *Result) {
	for _, path := range r.matchingFiles {
		fmt.Fprintln(w, toon.Scalar(path))
	}
	writeTextTail(w, r)
}

func renderContextual(w io.Writer, r *Result, opts Options) {
	for _, pr := range r.Patterns {
		fmt.Fprintf(w, "%s{files=%d,hits=%d}:\n",
			toon.Scalar(pr.Pattern), pr.Files, len(pr.Hits)+pr.Truncated)
		lastLine := 0
		for i, hit := range pr.Hits {
			indent := toon.Indent + toon.Indent
			sameGroup := opts.Group && i > 0 && sameScope(pr.Hits[i-1], hit)
			if !sameGroup {
				lastLine = 0
			}
			if opts.Group {
				if i == 0 || pr.Hits[i-1].File != hit.File {
					fmt.Fprintf(w, "%s%s:\n", toon.Indent, toon.Scalar(hit.File))
				}
				if hit.Enclosing != "" {
					if !sameGroup {
						fmt.Fprintf(w, "%s%s:\n", indent, toon.Scalar(hit.Enclosing))
					}
					indent += toon.Indent
				}
			} else {
				fmt.Fprintf(w, "%s%s", toon.Indent, toon.Scalar(hit.File))
				if hit.Enclosing != "" {
					fmt.Fprintf(w, " @ %s", toon.Scalar(hit.Enclosing))
				}
				fmt.Fprintln(w, ":")
			}
			lines := r.contextLines[hit.File]
			first := max(1, hit.Line-opts.Context, lastLine+1)
			last := hit.Line
			if opts.Context > 0 {
				last += min(opts.Context, len(lines)-hit.Line)
				if opts.Group && i+1 < len(pr.Hits) && sameScope(hit, pr.Hits[i+1]) {
					last = min(last, pr.Hits[i+1].Line-1)
				}
			}
			for line := first; line < hit.Line; line++ {
				fmt.Fprintf(w, "%s%d- %s\n", indent, line, toon.Scalar(trim(lines[line-1], previewBytes)))
			}
			fmt.Fprintf(w, "%s%d:%d %s\n", indent, hit.Line, hit.Col, toon.Scalar(preview(hit)))
			for line := hit.Line + 1; line <= last; line++ {
				fmt.Fprintf(w, "%s%d- %s\n", indent, line, toon.Scalar(trim(lines[line-1], previewBytes)))
			}
			lastLine = max(hit.Line, last)
		}
		if pr.Truncated > 0 {
			fmt.Fprintf(w, "%s# +%d more truncated\n", toon.Indent, pr.Truncated)
		}
	}
	writeTextTail(w, r)
}

func sameScope(a, b Hit) bool {
	return a.File == b.File && a.Enclosing == b.Enclosing
}

func writeTextTail(w io.Writer, r *Result) {
	if len(r.Empty) > 0 {
		fmt.Fprintf(w, "empty[%d]: %s\n", len(r.Empty), toon.JoinList(r.Empty))
	}
	if r.Skipped > 0 {
		fmt.Fprintf(w, "skipped: %d # binary or over-long lines\n", r.Skipped)
	}
	writePage(w, r.Page)
}

const previewBytes = 200

// Keep the full match when it fits. Otherwise start at the match and
// show its first previewBytes. All positions are in the original line.
func preview(h Hit) string {
	s := h.Text
	start := min(h.Col, len(s))
	end := min(max(start, h.endCol), len(s))
	left := start - len(strings.TrimLeftFunc(s[:start], unicode.IsSpace))
	right := end + len(strings.TrimRightFunc(s[end:], unicode.IsSpace))
	if right-left <= previewBytes {
		return s[left:right]
	}
	contextBytes := max(0, previewBytes-(end-start))
	from := min(max(left, start-contextBytes/2), right-previewBytes)
	for from < start && !utf8.RuneStart(s[from]) {
		from++
	}
	to := min(from+previewBytes, right)
	for to > from && to < right && !utf8.RuneStart(s[to]) {
		to--
	}
	text := s[from:to]
	if from > left {
		text = "…" + text
	}
	if to < right {
		text += "…"
	}
	return text
}

func trim(s string, max int) string {
	s = strings.TrimSpace(s)
	if max <= 0 || len(s) <= max {
		return s
	}
	for max > 0 && !utf8.RuneStart(s[max]) {
		max--
	}
	return s[:max] + "…"
}
