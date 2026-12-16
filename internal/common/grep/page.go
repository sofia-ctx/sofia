package grep

import (
	"fmt"
	"io"
	"sort"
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
	start, skip := 0, opts.Offset
	if opts.BalancePatterns {
		start, skip = patternRound(r.Patterns, opts.Offset)
	}
	for _, pr := range r.Patterns {
		p := *pr
		p.Total = len(pr.Hits)
		out.Page.Total += p.Total
		end := p.Total
		if opts.MaxPerPattern > 0 {
			end = min(end, opts.MaxPerPattern)
		}
		out.Page.Eligible += end
		if opts.BalancePatterns {
			end = min(end, start+roundSize)
		}
		first := min(start, end)
		skipped := min(skip, end-first)
		first += skipped
		skip -= skipped
		p.Shown = end - first
		if opts.MaxTotal > 0 {
			p.Shown = min(p.Shown, opts.MaxTotal-out.Page.Shown)
		}
		p.Hits = pr.Hits[first : first+p.Shown]
		p.Truncated = p.Total - p.Shown
		out.Page.Shown += p.Shown
		out.Patterns = append(out.Patterns, &p)
	}
	finishPage(out.Page)
	return &out
}

const roundSize = 30

// patternRound locates a global offset in rounds of 30 hits per pattern.
// A page ends at the round boundary so each pattern has a single section.
// The offset is independent of page size, including byte-limited retries.
func patternRound(patterns []*PatternResult, offset int) (start, skip int) {
	if offset < roundSize {
		return 0, offset
	}
	longest := 0
	for _, p := range patterns {
		longest = max(longest, len(p.Hits))
	}
	prefix := func(n int) int {
		total := 0
		for _, p := range patterns {
			total += min(n, len(p.Hits))
		}
		return total
	}
	round := sort.Search(longest/roundSize, func(i int) bool {
		return prefix((i+1)*roundSize) > offset
	})
	start = round * roundSize
	return start, offset - prefix(start)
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
