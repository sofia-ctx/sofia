package code

import (
	"errors"
	"os"
	"regexp"
	"slices"
	"strings"

	"github.com/spf13/cobra"

	"github.com/sofia-ctx/sofia/pkg/cliflags"
)

// NewCommand returns the `code` Cobra command (`sf code`).
func NewCommand() *cobra.Command {
	var (
		format   string
		exported bool
		api      bool
		brief    bool
		force    bool
		lines    bool
	)
	cmd := &cobra.Command{
		Use:   "code <file|dir|glob...> | <file> <symbol...> | <file.php::symbol...>",
		Short: "Structural summary of source files, without bodies",
		Long: `code prints a compact structure of a source file — without function
bodies — so you needn't cat the whole file just to see its shape/API
(the same files get re-read many times per session, and that's where read
tokens go). It dispatches by extension and summarises several files in
parallel, aggregating the output.

  Go   (.go):  package, imports, types (struct fields+tags, interface
               methods), function/method signatures, consts, vars.
  PHP  (.php): namespace, class/interface/trait/enum, extends/implements,
               attributes, constructor deps, properties, method signatures.
               Native PHP 8.5 parsing, property hooks, asymmetric visibility,
               complete DNF types. Recovered summaries are marked partial.
               --api flattens the effective public surface (own + trait +
               inherited methods, each tagged with its source) so you needn't
               chase a class across its traits and parents to learn its API.
  Py   (.py):  imports, top-level classes (with bases) and their methods,
               module-level functions and assignments (line/indentation-based,
               approximate — no full parser; nested defs and docstring text are
               skipped).
  TS/Vue (.ts/.tsx/.vue): imports, top-level declarations, interface/type/enum
               members, and for Vue SFCs props/emits/models, the stores and
               API calls used, and components rendered (line-based, approximate).

Pass MULTIPLE files to summarise them together, or a directory to summarise
every supported file under it (recursively, skipping vendor/node_modules/.git
and friends — same defaults as sf grep), or a glob pattern (*, ?, [) — a
whole-package map in one call. --brief drops field/member/value detail
(struct fields, PHP properties, TS interface/type members) and keeps just
names and signatures, for when the map covers many files. Expansion caps at
250 files — narrow the path if you hit that.

An explicit .twig path returns the complete template source. No Twig symbol
slicing or summary flags. Directory and glob searches skip templates.

Or pass one file and one or more symbol names to slice their full source
(signature + body) instead of the whole file — Go, PHP, Python, TS/JS/Vue; match a
func/type/const/var by name, or a method by name or Recv.Method /
Class::method / Class.method (Python, TS/JS). TS/JS also accepts object.member
for named object literals. Vue searches both inline script blocks, excluding
template/style. Script slicing is lexical, not a type checker; JSX bodies
and external Vue scripts are unsupported and produce an explicit error.
A requested symbol that isn't found doesn't fail the whole
call: whatever's found still comes back, with a comment marking what's
missing (and the available names) — unless NONE of the requested symbols
exist, which errors. Symbol slicing needs a single real file, not a
directory or glob. With --json, a successful selection returns an ordered
array with file, symbol and text or error, including available names on misses.

PHP also accepts '$property' and 'Class::$property::get' (quote the $).
PHP slices require a clean parse of the original source, without recovery.
Use --lines for PHP slices with source coordinates. For multiple files,
use file.php::symbol for each selection (implies --lines). Results are
grouped by file. Unresolved selections give a nonzero exit status while
successful slices remain visible. With --json, returns an array of ranges
or per-selection errors. Do not mix this with summary flags.

  sf code internal/server/server.go
  sf code frontend/src/api/types.ts frontend/src/router/index.ts   # several at once
  sf code internal/plugin/ --brief                  # whole-package map, signatures only
  sf code src/User/Entity/User.php --exported       # public API only
  sf code vendor/acme/lib/src/FluentThing.php --api  # full surface across traits/parents
  sf code internal/server/server.go Server.Routes   # slice one method
  sf code internal/cc/cc.go Parse ingestEntry        # slice several symbols at once
  sf code src/Sales/Entity/Task.php complete         # slice one PHP method
  sf code --lines src/Task.php start complete
  sf code src/Task.php::Task::complete src/User.php::notify
  sf code frontend/Track.ts FleetTrack.draw calcT    # TS method and function
  sf code frontend/Editor.vue save                  # inline Vue script binding
  sf code internal/server/server.go --json`,
		Args:         cliflags.MinArgs(1, "code needs a file; try: sf code <file> [symbol...]"),
		SilenceUsage: true,
	}
	cmd.Flags().BoolVar(&exported, "exported", false, "show only exported/public symbols")
	cmd.Flags().BoolVar(&api, "api", false, "PHP: effective public API — own + trait + inherited methods (implies --exported)")
	cmd.Flags().BoolVar(&brief, "brief", false, "names and signatures only — drop field/member/value detail (for multi-file/directory maps)")
	cmd.Flags().BoolVar(&force, "force", false, "re-emit the full output even if this exact call was answered moments ago (skip the dedup stub)")
	cmd.Flags().BoolVarP(&lines, "lines", "n", false, "PHP slices: include original path, range and line numbers")
	cliflags.AttachFormatFlags(cmd, &format)

	cmd.RunE = func(cmd *cobra.Command, args []string) error {
		opts := Options{Format: format, ExportedOnly: exported, API: api, Brief: brief, Force: force}
		if err := scriptSelectorHint(args, lines); err != nil {
			return err
		}
		// Inspect every argument before classifying a bare path as the
		// only file. A later file.php::method is never a symbol in it.
		if lines || slices.ContainsFunc(args, isFileSelector) {
			var err error
			opts.Inputs, opts.numbered, err = numberedInputs(args)
			if err != nil {
				return err
			}
			return Run(opts, cmd.OutOrStdout())
		}
		files, symbols, err := classifyArgs(args)
		if err != nil {
			return err
		}
		opts.Inputs = files
		opts.Symbols = symbols
		return Run(opts, cmd.OutOrStdout())
	}
	return cmd
}

// classifyArgs splits `sf code` positional args into either every-arg-a-file
// (multi-file summary) or one file plus one-or-more symbols (slice mode):
//
//   - a single arg is always a file (summary of that one file).
//   - args[0] is not an existing file → every arg is treated as a file, same
//     as the "otherwise all args are files" fallback this replaces; Run's own
//     validation reports a precise per-file error.
//   - args[0] is an existing file and none of args[1:] are → slice mode,
//     symbols = args[1:] in input order.
//   - every arg is an existing file → multi-file summary.
//   - args[1:] mixes files and non-files → ambiguous whether the caller wants
//     a summary or a slice, so it's a self-correcting usage error rather than
//     a silent guess.
func classifyArgs(args []string) (files, symbols []string, err error) {
	if len(args) == 1 || !fileExists(args[0]) {
		return args, nil, nil
	}
	var nonFiles []string
	for _, a := range args[1:] {
		if !fileExists(a) {
			nonFiles = append(nonFiles, a)
		}
	}
	switch len(nonFiles) {
	case 0:
		return args, nil, nil // every arg is a file
	case len(args) - 1:
		return args[:1], nonFiles, nil // args[0] is a file, nothing else is
	default:
		return nil, nil, errors.New("mixed files and symbols; try: sf code <file...> (summaries) or sf code <file> <symbol...> (bodies) or sf code a.php::foo b.php::bar")
	}
}

func fileExists(p string) bool {
	st, err := os.Stat(p)
	return err == nil && !st.IsDir()
}

var simpleArg = regexp.MustCompile(`^[[:alnum:]_./][[:alnum:]_./-]*$`)

// Only suggest a runnable replacement when all selectors refer to one file.
func scriptSelectorHint(args []string, lines bool) error {
	path, first, qualified := strings.Cut(args[0], "::")
	if (!lines && !qualified) || !hasSuffixAny(path, scriptExts...) || (qualified && fileExists(args[0])) {
		return nil
	}
	hint := "line numbers (-n) and file::symbol require PHP. For TS/JS/Vue use one file per call: sf code "
	symbols := args[1:]
	if qualified {
		symbols = []string{first}
		for _, arg := range args[1:] {
			other, name, ok := strings.Cut(arg, "::")
			if !ok || other != path {
				return errors.New(hint + "file.ts first second")
			}
			symbols = append(symbols, name)
		}
	}
	if !simpleArg.MatchString(path) || len(symbols) == 0 || len(symbols) > 8 {
		return errors.New(hint + "file.ts first second")
	}
	for _, name := range symbols {
		if !simpleArg.MatchString(name) || SupportedExt(name) {
			return errors.New(hint + "file.ts first second")
		}
	}
	return errors.New(hint + path + " " + strings.Join(symbols, " "))
}
