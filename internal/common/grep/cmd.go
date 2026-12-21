package grep

import (
	"errors"
	"fmt"
	"regexp"
	"slices"
	"strings"

	"github.com/spf13/cobra"
	"github.com/spf13/pflag"

	"github.com/sofia-ctx/sofia/pkg/cliflags"
)

// Restrict the hint to simple alternatives, excluding escaped pipes, empty
// branches and punctuation in literals such as code expressions.
var simpleAlternation = regexp.MustCompile(`^[\pL\pN_.-]+(?:\|[\pL\pN_.-]+)+$`)

// NewCommand returns the `sf grep` Cobra command.
func NewCommand() *cobra.Command {
	var (
		opts         Options
		extFlag      string
		ignoreFlag   string
		rootFlag     string
		ignoreCase   bool
		patternFlags []string
	)

	cmd := &cobra.Command{
		Use:   "grep PATTERN [PATTERN...]",
		Short: "Layer-agnostic TOON-emitting search across a project tree",
		Long: `grep is the generic cross-project search tool: scan a directory tree
in parallel and emit one TOON section per pattern, with enclosing
function/class/block for every hit (xref's superpower, minus the
constant resolution).

By default patterns are literal substrings (grep-style), so a stem like
"технолог" hits inside "технологии". Pass --word for whole-word matching,
or --regex for Go regular expressions. Default ignores cover vendor/,
node_modules/, var/, .git/ and friends.

A single pattern can fill the page. With several matching patterns, search
returns rounds of up to 30 hits per pattern. Follow the next offset to
reach every hit. Explicit --max-per-pattern N caps the entire result for
each pattern. Use 0 for uncapped pattern order without rounds.
All formats default to 60 hits per page and 16384 rendered bytes including
the footer. --max-bytes 0 disables the byte cap; otherwise the minimum is
512. Follow page.next_offset with --offset. Oversized individual results
return an error with required_bytes; retry the same offset with that limit.

TOON, Markdown and grouped/context hits show up to 200 source bytes around
the match. Longer matches show their beginning. JSON keeps the full line.

Use -e PATTERN for each explicit pattern, -i to ignore case, and --limit
as an alias for --max-total. -l lists unique matching files; its limits and
offset count files across all patterns, and --max-per-pattern does not apply.
-C N adds numbered neighboring lines, and --group groups hits by file and
enclosing scope. These three output options require the default text format;
-l cannot be combined with --group or positive -C.

For patterns starting with "-", use -e: sf grep --ext php -e "->method".
All arguments after "--" are patterns, including anything resembling a flag.`,
		SilenceUsage: true,
	}

	cmd.Flags().StringArrayVar(&opts.Paths, "path", nil, "restrict to a file or directory relative to --root (repeatable); positional arguments are patterns; invalid paths report an error and keep other results")
	cmd.Flags().StringVar(&rootFlag, "root", ".", "directory to search (default: cwd)")
	cmd.Flags().BoolVar(&opts.CaseSensitive, "case", true, "case-sensitive search")
	cmd.Flags().BoolVarP(&ignoreCase, "ignore-case", "i", false, "ignore case (same as --case=false)")
	cmd.Flags().BoolVarP(&opts.WordBound, "word", "w", false, "literal mode only: require whole-word match (word-char boundaries around the hit)")
	cmd.Flags().StringArrayVarP(&patternFlags, "pattern", "e", nil, "search for this pattern; repeat for more patterns")
	cmd.Flags().BoolVar(&opts.Regex, "regex", false, "treat patterns as Go regular expressions; --word is ignored")
	cmd.Flags().BoolVarP(&opts.FilesOnly, "files-with-matches", "l", false, "list unique matching files; pagination counts files (default text format only)")
	cmd.Flags().IntVarP(&opts.Context, "context", "C", 0, "show this many lines before and after each hit (default text format only)")
	cmd.Flags().BoolVar(&opts.Group, "group", false, "group hits by file and enclosing scope (default text format only)")
	cmd.Flags().StringVar(&extFlag, "ext", "", "comma-separated extensions to include (e.g. \"php,ts,vue\"); empty = all")
	cmd.Flags().StringVar(&ignoreFlag, "ignore-dir", "", "comma-separated extra directory names to skip")
	cmd.Flags().IntVar(&opts.MaxPerPattern, "max-per-pattern", 0, "explicit cap per pattern across all pages (0 = unlimited, no rounds)")
	cmd.Flags().IntVar(&opts.MaxTotal, "max-total", 60, "limit hits across all patterns, in every format (0 = unlimited)")
	cmd.Flags().IntVar(&opts.MaxTotal, "limit", 60, "alias for --max-total")
	cmd.Flags().IntVar(&opts.MaxBytes, "max-bytes", DefaultMaxBytes, "maximum UTF-8 stdout bytes including footer (0 = unlimited; otherwise at least 512)")
	cmd.Flags().IntVar(&opts.Offset, "offset", 0, "skip hits in search order; follow page.next_offset")
	cliflags.AttachFormatFlags(cmd, &opts.Format)

	_ = cmd.RegisterFlagCompletionFunc("root", cliflags.DirOnly)
	cmd.SetFlagErrorFunc(func(c *cobra.Command, err error) error {
		var unknown *pflag.NotExistError
		if errors.As(err, &unknown) && strings.HasPrefix(unknown.GetSpecifiedShortnames(), ">") {
			return fmt.Errorf("%w; use -- before a pattern beginning with '-': sf grep -- %q", err, "-"+unknown.GetSpecifiedShortnames())
		}
		if c.HasParent() {
			return c.Parent().FlagErrorFunc()(c, err)
		}
		return err
	})

	cmd.Args = func(c *cobra.Command, args []string) error {
		if len(patternFlags) > 0 {
			return nil
		}
		return cliflags.MinArgs(1, `grep needs a pattern; try: sf grep -e "<pattern>" [--root DIR]`)(c, args)
	}
	cmd.RunE = func(c *cobra.Command, args []string) error {
		runOpts := opts
		// Display modes request text even when the environment prefers JSON.
		// Leave incompatible explicit flags for the normal validation below.
		if (opts.Group || opts.FilesOnly || opts.Context > 0) && !c.Flags().Changed("format") && !c.Flags().Changed("json") && !c.Flags().Changed("md") {
			runOpts.Format = "toon"
		}
		runOpts.BalancePatterns = !c.Flags().Changed("max-per-pattern")
		runOpts.Root = rootFlag
		runOpts.Patterns = append(append([]string(nil), patternFlags...), args...)
		runOpts.Exts = splitCSV(extFlag)
		runOpts.ExtraIgnore = splitCSV(ignoreFlag)
		runOpts.CaseSensitive = opts.CaseSensitive && !ignoreCase
		if runOpts.Regex && runOpts.WordBound {
			fmt.Fprintln(c.ErrOrStderr(), "note: --regex overrides --word; use \\b in your pattern instead")
			runOpts.WordBound = false
		}
		page, err := run(runOpts, c.OutOrStdout())
		if err == nil && page.Total == 0 && runOpts.Offset == 0 && !runOpts.Regex &&
			runOpts.Format == "toon" && slices.ContainsFunc(runOpts.Patterns, simpleAlternation.MatchString) {
			fmt.Fprintln(c.ErrOrStderr(), "hint: use --regex for alternation, or pass separate -e patterns")
		}
		return err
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
