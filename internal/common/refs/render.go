package refs

import (
	"encoding/json"
	"fmt"
	"io"
	"strings"

	"github.com/sofia-ctx/sofia/internal/common/sourcelines"
	"github.com/sofia-ctx/sofia/pkg/php"
	"github.com/sofia-ctx/sofia/pkg/toon"
)

var refFields = []string{"kind", "file", "line", "enclosing", "text"}

// header is the one-line summary every format leads with: true totals (not
// the possibly-capped list below it), plus a truncation note when the cap
// dropped entries.
func header(r *Result) string {
	h := fmt.Sprintf("# refs: %s — %d def(s), %d use(s)", r.Symbol, r.Defs, r.Uses)
	if r.Truncated > 0 {
		h += fmt.Sprintf(" (+%d more, --max to widen)", r.Truncated)
	}
	return h
}

func renderTOON(w io.Writer, r *Result) {
	fmt.Fprintln(w, header(r))
	fmt.Fprintf(w, "refs[%d]{%s}:\n", len(r.Refs), strings.Join(refFields, ","))
	for _, ref := range r.Refs {
		fmt.Fprintf(w, "%s%s,%s,%d,%s,%s\n",
			toon.Indent,
			toon.Scalar(ref.Kind), toon.Scalar(ref.File), ref.Line,
			toon.Scalar(ref.Enclosing), toon.Scalar(trim(ref.Text, 200)))
	}
	if len(r.Skipped) > 0 {
		fmt.Fprintf(w, "# skipped %d binary/unreadable files\n", len(r.Skipped))
	}
	renderBody(w, r.Body, false)
}

func renderMarkdown(w io.Writer, r *Result) {
	fmt.Fprintln(w, header(r))
	fmt.Fprintln(w)
	fmt.Fprintln(w, "| kind | file:line | enclosing | text |")
	fmt.Fprintln(w, "|---|---|---|---|")
	for _, ref := range r.Refs {
		fmt.Fprintf(w, "| %s | %s:%d | %s | %s |\n", ref.Kind, ref.File, ref.Line, ref.Enclosing, trim(ref.Text, 200))
	}
	if len(r.Skipped) > 0 {
		fmt.Fprintf(w, "\nskipped %d file(s): binary or unreadable\n", len(r.Skipped))
	}
	renderBody(w, r.Body, true)
}

func renderBody(w io.Writer, body *Body, markdown bool) {
	if body == nil {
		return
	}
	if d := body.Declaration; d != nil {
		if markdown {
			fmt.Fprintf(w, "\n### PHP declaration: %s\n\n```text\n", d.Symbol)
		} else {
			fmt.Fprintf(w, "# body: %s\n", d.Symbol)
		}
		fmt.Fprintln(w, sourcelines.Format(d.File, php.SourceSlice{
			Symbol: d.Symbol, Text: d.Text, StartLine: d.StartLine, EndLine: d.EndLine,
		}))
		if markdown {
			fmt.Fprintln(w, "```")
		}
		return
	}

	if markdown {
		fmt.Fprintf(w, "\n### PHP declaration\n\n%s\n", body.Message)
		if len(body.Candidates) > 0 || len(body.Issues) > 0 {
			fmt.Fprintln(w)
		}
	} else {
		fmt.Fprintf(w, "# body: %s\n", body.Message)
	}
	for _, candidate := range body.Candidates {
		fmt.Fprintf(w, "- %s:%d %s\n", candidate.File, candidate.StartLine, candidate.Symbol)
	}
	if more := body.CandidateCount - len(body.Candidates); more > 0 {
		fmt.Fprintf(w, "- %d more candidate(s)\n", more)
	}
	for _, issue := range body.Issues {
		fmt.Fprintf(w, "- %s: %s\n", issue.File, issue.Error)
	}
	if more := body.IssueCount - len(body.Issues); more > 0 {
		fmt.Fprintf(w, "- %d more unchecked file(s)\n", more)
	}
}

func renderJSON(w io.Writer, r *Result) error {
	enc := json.NewEncoder(w)
	enc.SetIndent("", "  ")
	enc.SetEscapeHTML(false)
	return enc.Encode(r)
}

func trim(s string, max int) string {
	s = strings.TrimSpace(s)
	if max <= 0 || len(s) <= max {
		return s
	}
	return s[:max] + "…"
}
