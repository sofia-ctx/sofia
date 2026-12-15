package refs

import (
	"fmt"
	"io"
	"os"
	"regexp"
	"sort"

	"github.com/sofia-ctx/sofia/pkg/php"
	"github.com/sofia-ctx/sofia/pkg/tokens"
)

const (
	maxBodyBytes       = 16 * 1024
	maxBodySourceBytes = 4 * 1024 * 1024
	maxBodyLocations   = 5
)

// Body reports the result of looking up a PHP declaration independently of
// the reference list and its cap.
type Body struct {
	Status         string           `json:"status"`
	Declaration    *BodyDeclaration `json:"declaration,omitempty"`
	Message        string           `json:"message,omitempty"`
	Candidates     []BodyLocation   `json:"candidates,omitempty"`
	CandidateCount int              `json:"candidate_count,omitempty"`
	Issues         []BodyIssue      `json:"issues,omitempty"`
	IssueCount     int              `json:"issue_count,omitempty"`
}

type BodyLocation struct {
	File      string `json:"file"`
	Symbol    string `json:"symbol"`
	StartLine int    `json:"start_line"`
	EndLine   int    `json:"end_line"`
}

type BodyDeclaration struct {
	BodyLocation
	Text string `json:"text"`
}

type BodyIssue struct {
	File  string `json:"file"`
	Error string `json:"error"`
}

type fileBody struct {
	locations   []BodyLocation
	declaration *BodyDeclaration
	issue       *BodyIssue
	rawTokens   int64
}

// possiblePHPDeclaration is a prefilter, not a declaration parser. Allow a
// by-reference marker and any whitespace or comments before the name so
// split signatures find the same AST lookup as a single-line signature.
func possiblePHPDeclaration(symbol string) *regexp.Regexp {
	return regexp.MustCompile(`\b(?i:function)(?:[\s\v&]+|/\*[\s\S]*?\*/|//[^\n]*|#[^\n]*)*` + regexp.QuoteMeta(symbol))
}

func readPHPDeclarations(path, rel, symbol string) fileBody {
	f, err := os.Open(path)
	if err != nil {
		return fileBody{issue: &BodyIssue{rel, err.Error()}}
	}
	defer func() { _ = f.Close() }()

	// matcher returns normalized lines. Read the original bytes for source
	// output so it can retain CRLF and any trailing whitespace in the span.
	src, err := io.ReadAll(io.LimitReader(f, maxBodySourceBytes+1))
	if err != nil {
		return fileBody{issue: &BodyIssue{rel, err.Error()}}
	}
	if len(src) > maxBodySourceBytes {
		return fileBody{issue: &BodyIssue{rel, fmt.Sprintf("PHP source exceeds %d bytes", maxBodySourceBytes)}}
	}
	declarations, err := php.Declarations(src, symbol)
	if err != nil {
		return fileBody{issue: &BodyIssue{rel, fmt.Sprintf("cannot parse PHP source: %v", err)}}
	}

	var result fileBody
	for _, d := range declarations {
		result.locations = append(result.locations, BodyLocation{rel, d.Symbol, d.StartLine, d.EndLine})
	}
	if len(declarations) == 1 && len(declarations[0].Text) <= maxBodyBytes {
		result.declaration = &BodyDeclaration{result.locations[0], declarations[0].Text}
		result.rawTokens = tokens.Estimate(string(src))
	}
	return result
}

type bodyMatches struct {
	locations   []BodyLocation
	declaration *BodyDeclaration
	issues      []BodyIssue
	rawTokens   int64
}

func (b *bodyMatches) add(f fileBody) {
	if f.issue != nil {
		b.issues = append(b.issues, *f.issue)
	}
	if len(f.locations) == 0 {
		return
	}
	b.locations = append(b.locations, f.locations...)
	if len(b.locations) == 1 {
		b.declaration = f.declaration
		b.rawTokens = f.rawTokens
	} else {
		b.declaration = nil
	}
}

func (b *bodyMatches) result(root string) *Body {
	sort.SliceStable(b.locations, func(i, j int) bool {
		if b.locations[i].File != b.locations[j].File {
			return b.locations[i].File < b.locations[j].File
		}
		return b.locations[i].StartLine < b.locations[j].StartLine
	})
	sort.Slice(b.issues, func(i, j int) bool { return b.issues[i].File < b.issues[j].File })
	result := &Body{
		Issues:     b.issues[:min(len(b.issues), maxBodyLocations)],
		IssueCount: len(b.issues),
	}

	switch {
	case len(b.locations) > 1:
		result.Status = "ambiguous"
		result.Message = fmt.Sprintf("Multiple PHP declarations. Run sf code --lines FILE SYMBOL with a candidate from the search root %s.", root)
	case len(b.issues) > 0:
		result.Status = "incomplete"
		result.Message = "Could not verify a unique PHP declaration."
	case len(b.locations) == 0:
		result.Status = "missing"
		result.Message = "No matching PHP method or function declaration."
	case b.declaration == nil:
		result.Status = "too_large"
		result.Message = fmt.Sprintf("PHP declaration exceeds %d bytes. Run sf code --lines FILE SYMBOL from the search root %s.", maxBodyBytes, root)
	default:
		result.Status = "found"
		result.Declaration = b.declaration
		return result
	}

	result.CandidateCount = len(b.locations)
	result.Candidates = b.locations[:min(len(b.locations), maxBodyLocations)]
	return result
}
