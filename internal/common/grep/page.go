package grep

import (
	"fmt"
	"io"
)

// Page describes a stable window of hits, or of unique files in files-only
// mode. For hits, Eligible excludes those omitted by per-pattern limits.
type Page struct {
	Total       int  `json:"total"`
	Eligible    int  `json:"eligible"`
	Shown       int  `json:"shown"`
	Truncated   int  `json:"truncated"`
	Offset      int  `json:"offset"`
	NextOffset  *int `json:"next_offset,omitempty"`
	ByteLimited bool `json:"byte_limited,omitempty"`
}

func outputPage(r *Result, opts Options) *Result {
	out := *r
	if opts.FilesOnly {
		total := len(r.matchingFiles)
		start := min(opts.Offset, total)
		shown := total - start
		if opts.MaxTotal > 0 {
			shown = min(shown, opts.MaxTotal)
		}
		out.matchingFiles = r.matchingFiles[start : start+shown]
		out.Page = &Page{Total: total, Eligible: total, Shown: shown, Offset: opts.Offset}
		finishPage(out.Page)
		return &out
	}
	out.Patterns = make([]*PatternResult, 0, len(r.Patterns))
	out.Page = &Page{Offset: opts.Offset}
	index := 0
	for _, pr := range r.Patterns {
		p := *pr
		p.Total = len(pr.Hits)
		p.Hits = []Hit{}
		out.Page.Total += p.Total
		end := p.Total
		if opts.MaxPerPattern > 0 && end > opts.MaxPerPattern {
			end = opts.MaxPerPattern
		}
		out.Page.Eligible += end
		for _, h := range pr.Hits[:end] {
			if index >= opts.Offset && (opts.MaxTotal == 0 || out.Page.Shown < opts.MaxTotal) {
				p.Hits = append(p.Hits, h)
				out.Page.Shown++
			}
			index++
		}
		p.Shown = len(p.Hits)
		p.Truncated = p.Total - p.Shown
		out.Patterns = append(out.Patterns, &p)
	}
	finishPage(out.Page)
	return &out
}

func finishPage(page *Page) {
	page.Truncated = page.Total - page.Shown
	if next := page.Offset + page.Shown; next < page.Eligible {
		page.NextOffset = &next
	}
}

func writePage(w io.Writer, p *Page) {
	if p == nil {
		return
	}
	fmt.Fprintf(w, "page{total=%d,eligible=%d,shown=%d,truncated=%d,offset=%d}", p.Total, p.Eligible, p.Shown, p.Truncated, p.Offset)
	if p.NextOffset != nil {
		fmt.Fprintf(w, " next: --offset %d", *p.NextOffset)
	}
	if p.ByteLimited {
		fmt.Fprint(w, " byte_limited=true")
	}
	fmt.Fprintln(w)
}
