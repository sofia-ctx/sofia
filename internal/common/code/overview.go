package code

import (
	"errors"
	"fmt"
	"io"
	"os"
	"strings"

	"github.com/sofia-ctx/sofia/internal/common/code/tscode"
	"github.com/sofia-ctx/sofia/internal/common/sourcelines"
	"github.com/sofia-ctx/sofia/pkg/php"
	"github.com/sofia-ctx/sofia/pkg/tokens"
)

type location struct {
	Symbol    string `json:"symbol"`
	StartLine int    `json:"start_line"`
	EndLine   int    `json:"end_line"`
}

type overview struct {
	Raw          bool       `json:"raw"`
	Content      *string    `json:"content,omitempty"`
	StartLine    int        `json:"start_line,omitempty"`
	EndLine      int        `json:"end_line,omitempty"`
	Declarations []location `json:"declarations,omitempty"`
}

// Use the same coordinates and qualified names as explicit symbol requests.
// A file without a usable index can still be read with its original numbers.
func declarations(path string, raw []byte) []location {
	var result []location
	if strings.HasSuffix(path, ".php") {
		parts, err := php.Outline(raw)
		if err != nil {
			return nil
		}
		for _, s := range parts {
			result = append(result, location{s.Symbol, s.StartLine, s.EndLine})
		}
	} else {
		parts, err := tscode.Outline(raw, strings.HasSuffix(path, ".vue"))
		if err != nil {
			return nil
		}
		for _, s := range parts {
			result = append(result, location{s.Symbol, s.StartLine, s.EndLine})
		}
	}
	return result
}

func runOverview(w io.Writer, path, format string) (int, int64, error) {
	raw, err := os.ReadFile(path)
	if err != nil {
		if format == "json" {
			err = errors.Join(err, writeCodeJSON(w, []excerpt{{File: path, Error: err.Error()}}))
		}
		return 0, 0, err
	}
	src := string(raw)
	cost := tokens.Estimate(src)
	var summary overview
	var text strings.Builder
	if int64(len(raw)) >= rawBelow() {
		summary.Declarations = declarations(path, raw)
		if len(summary.Declarations) > 0 {
			fmt.Fprintln(&text, path)
			for _, d := range summary.Declarations {
				fmt.Fprintf(&text, "%d-%d:%s\n", d.StartLine, d.EndLine, d.Symbol)
			}
		}
	}
	if text.Len() == 0 || text.Len()-len(path)-1 > len(src) {
		summary = overview{Raw: true, Content: &src}
		if src != "" {
			summary.StartLine = 1
			summary.EndLine = 1 + strings.Count(strings.TrimSuffix(src, "\n"), "\n")
		}
	}
	if format == "json" {
		return len(summary.Declarations), cost, writeCodeJSON(w, []struct {
			File    string   `json:"file"`
			Summary overview `json:"summary"`
		}{{path, summary}})
	}
	if summary.Raw {
		if src == "" {
			_, err = fmt.Fprintln(w, path+": empty file")
		} else {
			_, err = fmt.Fprintln(w, sourcelines.Format(path, sourcelines.Slice{Text: strings.TrimSuffix(src, "\n"), StartLine: 1, EndLine: summary.EndLine}))
		}
	} else {
		_, err = io.WriteString(w, text.String())
	}
	return len(summary.Declarations), cost, err
}
