package refs

import (
	"os"
	"strings"

	"github.com/spf13/cobra"

	"github.com/sofia-ctx/sofia/pkg/cliflags"
)

// NewCommand returns the `sf refs` Cobra command.
func NewCommand() *cobra.Command {
	var (
		opts       Options
		extFlag    string
		ignoreFlag string
		rootFlag   string
	)

	cmd := &cobra.Command{
		Use:   "refs <symbol> [--body]",
		Short: "Where a symbol is defined and used, each hit labeled with its enclosing function/type",
		Long: `refs answers "who defines/uses this symbol across the tree, and from
where" in one call — a deterministic, no-toolchain alternative to
grep -rn <symbol> followed by opening every caller to see what function
it's in.

Matching is a literal, word-boundary search (not regex — SYMBOL must be a
bare identifier), across Go/PHP/Python/TS/JS/Vue by default. Every hit is
labeled with its enclosing function/type: AST-derived for Go and PHP,
the same text heuristics sf grep uses elsewhere. A hit is classified "def" or "use"
textually (a language-appropriate declaration pattern on that line), not by
type-checking — a symbol declared in several places shows several defs.

Output is capped at 30 hits by default, defs first, then file, then line;
a positive --max sets a different cap and a negative --max removes it.

Use --body to include the original source of a unique PHP method or function
(up to 16 KiB). It checks declarations within the search scope before applying
the hit cap. The reference search still includes all selected languages.
Ambiguous names show candidate locations for sf code --lines <file> <symbol>.`,
		Args: cobra.MatchAll(
			cliflags.MinArgs(1, `refs needs a symbol; try: sf refs <name> [--root DIR]`),
			cobra.MaximumNArgs(1),
		),
		SilenceUsage: true,
	}

	cmd.Flags().StringVar(&rootFlag, "root", ".", "directory to search (default: cwd)")
	cmd.Flags().StringVar(&extFlag, "ext", "", "comma-separated extensions to include (default: Go, PHP, Python, TS/JS, Vue)")
	cmd.Flags().StringVar(&ignoreFlag, "ignore-dir", "", "comma-separated extra directory names to skip")
	cmd.Flags().IntVar(&opts.Max, "max", 0, "cap on refs shown, defs first (0 = default 30; negative = unlimited)")
	cmd.Flags().BoolVar(&opts.Body, "body", false, "show the numbered source of a unique PHP method or function")
	cliflags.AttachFormatFlags(cmd, &opts.Format)

	_ = cmd.RegisterFlagCompletionFunc("root", cliflags.DirOnly)

	cmd.RunE = func(_ *cobra.Command, args []string) error {
		opts.Root = rootFlag
		opts.Symbol = args[0]
		opts.Exts = splitCSV(extFlag)
		opts.IgnoreDirs = splitCSV(ignoreFlag)
		return Run(opts, os.Stdout)
	}

	return cmd
}

func splitCSV(s string) []string {
	if s == "" {
		return nil
	}
	parts := strings.Split(s, ",")
	out := make([]string, 0, len(parts))
	for _, p := range parts {
		p = strings.TrimSpace(p)
		if p != "" {
			out = append(out, p)
		}
	}
	return out
}
