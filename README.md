# sofia

`sf` is a command-line toolkit for AI coding agents. Instead of raw file
dumps, it hands the agent compact, structured views of a codebase — a map of
one file's types and signatures, every place a symbol is used, a classified
git diff — so the agent spends fewer tokens (less money, less rate limit) to
get the same context. It ships as a set of small Go CLI tools plus the agent
instructions (a skill, a hook, an `AGENTS.md` block) that tell a model when to
reach for them.

The tools fall in two groups, both aimed at keeping what reaches the model
cheap and unambiguous:

- **Tools the agent runs to act** — search, inspect a file's structure,
  classify a diff, check CI, digest a PR.
- **Context providers** — collect just the relevant slice of code or git state
  and return it as **TOON** (Token-Oriented Object Notation: a compact,
  JSON-like format that costs far fewer tokens than raw JSON or a full file).

SF stands for Sophia Foundation / Source Fabric. Architecture and design
rationale — [PLAN.md](./PLAN.md).

## Install

Pick one:

```bash
# 1. Release binary (Linux/macOS, amd64/arm64) — verifies checksums.txt, installs to ~/.local/bin
curl -fsSL https://raw.githubusercontent.com/sofia-ctx/sofia/main/install.sh | sh
#    SF_VERSION=v0.20.0 pins a release; SF_INSTALL_DIR=/usr/local/bin changes the target.
#    Re-run to update.

# 2. With a Go toolchain (any OS, Windows included)
go install github.com/sofia-ctx/sofia/cmd/sf@latest      # or @v0.20.0

# 3. From source — see Build below.
```

Then, in a project: `sf init` wires the agent (AGENTS.md block, skill, hook,
MCP; `sf init --corporate` writes only the AGENTS.md block for locked-down
seats), and `sf doctor` checks the install.

For authenticated checksum verification, see [verifying a release](docs/release-verification.md).

## Requirements

- Linux/macOS (Windows via `go install`), shell — Fish or Bash (for completion)
- Go 1.26 or later to build from source (CI uses Go 1.26.12)

## Build

```bash
bash scripts/build.sh            # every binary into bin/** (one per tool)
# → bin/sf                              master CLI with all subcommands
# → bin/common/<tool>                   standalone binaries: grep, gripe, cc, code, changed,
#                                         doctor, composer, packagist, github, vue, worktrees
```

Install onto `$PATH` (symlink `~/.local/bin/sf`, no shell aliases needed):

```bash
make install     # build + ln -s bin/sf → $BINDIR (default ~/.local/bin)
                  # + regenerate bash/fish completion (kept in sync with the binary)
```

`make install` also refreshes shell completion (`~/.config/fish/completions/sf.fish`
and `~/.local/share/bash-completion/completions/sf`), so it always matches the
current command tree. Regenerate just the completions with `make completions`.

Update an already-installed `sf`:

```bash
make update      # git pull --ff-only + rebuild + regenerate completions
```

`make` with no target prints self-documented help for every target.

## Usage

A single entry point — `sf` (built on Cobra) — or a dedicated standalone
binary; they're equivalent:

```bash
# via the master CLI
./bin/sf grep --root=/path/to/project --ext=php "DeleteUser"

# directly (equivalent)
./bin/common/grep --root=/path/to/project --ext=php "DeleteUser"
```

### Machine output

Put `--machine` first, for example `sf --machine code --at Task.php:24`. The host requests JSON, disables the footer and emits one compact JSON object even when the command fails. Check `exit` (also the process status), keep any partial `data` and inspect `diagnostic` for stderr. Plain text or a stream of JSON documents appears in `text`. Empty fields may be absent. The wrapper consumes stdin normally and logs the underlying command once with its usual argument privacy settings. It buffers up to 64 MiB of stdout and 1 MiB of stderr. Beyond either bound it returns a nonzero diagnostic without a truncated document. Use the ordinary command for streaming output.

### `sf grep` — cross-project search with enclosing context

Cross-project TOON-grep for arbitrary searches (a class name, a chunk of SQL,
a regex): layered output with the enclosing function/class attached to every
hit, so a bare match comes with the context needed to understand it.

```bash
sf grep --root=/path/to/project --ext=php "DeleteUser"
sf grep --root=/path/to/project --ext=php --regex '#\[Route\('
sf grep --case=false --ignore-dir=storage 'TODO'
sf grep -iw --group --limit 20 -e loadUser -e saveUser
sf grep --ext php -C 2 -e '->save('
sf grep -l --ext php 'UserRepository'
sf grep --path src/Auth --path config/routes.php -C 2 'loadUser'
```

Use `--path` once per file or directory relative to `--root`. The search opens selected files directly and walks the descendants of selected directories. Overlapping paths do not duplicate hits. Extension filters and ignored directories still apply. Positional arguments are always search patterns. Absolute paths, paths outside the root and symbolic links are rejected. If some paths are invalid, the command keeps results for valid paths, reports errors (`path_errors` in JSON) and exits nonzero. If all paths are invalid, the command fails without searching the whole tree.

Use `-i` to ignore case, `-w` for literal whole words and repeated `-e` to pass patterns (including ones beginning with a dash). Explicit patterns precede positional ones. Identical patterns are merged. `--limit` aliases `--max-total`. For plain text, a targeted `rg` may suffice.

TOON, Markdown and grouped/context hit lines show up to 200 UTF-8 bytes of source around each match. An ellipsis marks each omitted side. Matches longer than 200 bytes show their beginning. The column remains a zero-based byte offset in the original line. JSON keeps the complete line for every returned hit.

The default text format also supports `--group` (share file and scope headings), `-C N` (numbered adjacent lines) and `-l` (sorted unique files with page metadata). Grouped context merges overlapping windows in a scope. Context lines count toward the byte budget, not the hit count. In files-only mode the page counts files, per-pattern caps are ignored and grouping and positive context are unavailable. These display modes cannot be combined with `--json` or `--md`.

For PHP, both `sf grep` and `sf refs` compute enclosing scopes once per matching file. The line
naming a method and its preceding PHPDoc belong to the containing type.
Subsequent lines through the closing brace belong to the method. If the
file cannot be parsed cleanly, matches are still returned without a scope.

By default the pattern is matched as a substring (like `grep`), so the stem
`techno` matches `technology`; `--word` restricts to whole-word matches.

On the first page of an empty literal search, the text CLI points out `--regex` and separate `-e` patterns on stderr for simple alternatives like `foo|bar`.

Flags: `--regex` (Go regexp), `--ext php,ts,vue`, `--ignore-dir extra,paths`,
`--root`, `--case`, `--word` (literal mode only), `--max-per-pattern N`, the
common `--md`/`--json` aliases. Default ignores: `vendor`, `node_modules`,
`var`, `.git`, `dist`, `build`, `target`, `__pycache__`, IDE directories.

All formats default to 60 hits per page (`--limit` or `--max-total`) and 16 KiB of rendered UTF-8 stdout (`--max-bytes 16384`, including any footer). Follow `page.next_offset` with `--offset` to reach every match. A single matching pattern can fill the page. When multiple patterns match, the default search takes up to 30 hits per pattern in input order, then starts another round on a new page. A shorter page can therefore have a continuation. A byte or hit limit can split a round across several pages. For example, with 47 hits for A and 35 for B, the first page can contain 30 of each and the next 17 and 5.

An explicit positive `--max-per-pattern N` limits the entire search to the first N hits per pattern. Explicit `--max-per-pattern 0` keeps all hits in pattern order without rounds. Setting `--max-total 0` disables rounds and the page hit limit. Keep the same options and files when following offsets. `total` counts all matches, `eligible` counts those within explicit caps, `shown` counts this page and `truncated` is `total - shown`. When bytes shorten a page, `page.byte_limited` is true. The byte cap selects complete hits; it does not cut serialized JSON or shorten JSON fields. Existing text-format line previews still apply and retain valid UTF-8. MCP `grep` accepts `max_bytes`, `max_total` and `offset` with the same defaults.

`--max-bytes 0` disables the byte cap; other values must be at least 512. If metadata plus the next complete hit cannot fit, the command exits nonzero without advancing the offset. JSON stdout is a bounded error object: `{"error":"max_bytes_too_small","max_bytes":512,"required_bytes":1234,"offset":0}`. Retry the same offset with at least `required_bytes`, or narrow the query; the required size includes metadata and any footer. Empty results with oversized metadata follow the same contract. To retrieve every match in one response, explicitly use `--max-per-pattern 0 --max-total 0 --max-bytes 0`; normally keep the byte cap and follow `next_offset`. Pagination assumes unchanged source files and search/filter options. The byte limit is not a limit on billed tokens or scan memory.

### `sf refs` — who defines/uses a symbol, with enclosing context

`sf refs <symbol>` answers "who defines/uses this symbol across the tree,
and from where" in one call — `grep -rn <symbol>` plus opening every caller
by hand to see what function it's in, folded into a single deterministic
scan (Go/PHP/Python/TS/JS/Vue by default). Every hit is labeled `def` or `use`
(textually — a name declared in several places shows several defs) and
carries its enclosing function/type. Go and PHP use AST ranges. Python,
TS, JS and Vue share the text heuristics used by `sf grep`.

```bash
sf refs Handle                 # who defines/calls Handle, across the tree
sf refs deleteUser --ext php   # PHP only
sf refs deleteUser --body --ext php  # include the unique numbered PHP declaration
sf refs Enclosing --max -1     # remove the default 30-hit cap
```

Matching is literal and word-boundary-forced (not regex — `<symbol>` must be
a bare identifier). Output is sorted defs-first, then by file, then by line;
capped at 30 hits by default (`Defs`/`Uses` in the header are always the
true totals, even when the list is capped) with `--max 0` selecting the default and a negative `--max` removing the cap.

`--body` independently checks for a unique named PHP method or function across the selected files, before the hit cap. The name is case-sensitive and unqualified. Matches inside anonymous classes are excluded. Source ranges are one-based and relative paths start at the search root. Other selected languages still contribute textual references. The PHP parser verifies declarations, not the runtime target of each call.

JSON adds `body.status` and, on `found`, `body.declaration` with file, symbol, original text and inclusive line range. Other statuses are `missing`, `ambiguous`, `too_large` (over 16 KiB of source) and `incomplete` (such as an unparseable candidate, skipped PHP file or candidate file over 4 MiB). The response gives up to five candidates and five issues with totals. For ambiguous results select a file and qualified symbol with `sf code -n` from the search root. The command can still return useful references without a body. Check the status before consuming it.

Measured on this repo's own tree
([docs/measurements/tools/refs.md](docs/measurements/tools/refs.md)).

### `sf move`: reviewed PHP file and directory moves

`sf move plan FROM TO --out PLAN --diff` prepares an offline relocation. `FROM` and `TO` are exact project-relative paths, and `TO` must not exist. The source may be one file or a directory, including ordinary assets and empty directories. PHP files follow `composer.json` PSR-4 mappings in `autoload` and `autoload-dev`. Renaming a PHP file also renames its declared type. Plans preserve source bytes outside targeted edits, including property hooks, comments and line endings. They update resolved class references and normal/grouped imports while retaining import aliases. Functions and constants are resolved separately from classes.

```bash
sf move plan src/Old/Widget.php src/Domain/Widget.php --out /tmp/widget-move.json --diff
sf move plan src/Old src/Domain --out /tmp/domain-move.json
sf move apply /tmp/widget-move.json
sf move apply /tmp/widget-move.json --journal-dir /private/project-recovery
```

Planning changes no project sources. The JSON plan stores original/replacement bytes as base64, exact source edits, class mappings, input hashes, exclusions and review warnings. The plan file is created with mode `0600`, must be new, and must be outside the project or inside an existing `.sf-move` directory. Review output is text, with an optional unified diff. Successful application returns a JSON receipt with the transaction directory. Exit 0 means the requested operation completed, and failures return nonzero. Root discovery uses `--root`, `SOFIA_PROJECT_ROOT`, then the nearest parent `composer.json`.

`apply` rebuilds the plan and rejects changed source, new references in the scan scope, different permissions, collisions or edited plan contents before changing project files. It creates a lock and a private recovery journal under `.sf-move`, stages replacement files, and rolls back on ordinary I/O failures. A rollback never deliberately overwrites a detected concurrent edit. An incomplete rollback retains the lock and reports the journal. The journal includes the original plan and recovery bytes. Recovery after process termination or power loss is manual. Individual file replacements are atomic, but the whole move is not. Keep other writers out of the workspace during application. File contents and permission bits are preserved as specified in the plan, not ownership, timestamps or extended metadata.

Use `apply --journal-dir DIR` to keep all new recovery bytes, transaction markers and the lock outside a checkout that is automatically deployed. The parent must already exist, the directory must be private (no group/other permission bits), and no recovery data is written inside the checkout. Recovery storage may be on a different filesystem, including a different bind mount. Replacement bytes use a short-lived sibling temporary file, removed after an atomic link or rename. No `.sf-move` directory is created in the project in this mode. Recovery plans retain their original project-relative paths. Existing `.sf-move/lock` blocks switching until its transaction is recovered. Use one stable journal directory per project, including for recovery after an incomplete rollback. On Linux a directory advisory lock also serializes active moves across different journal directories. On other platforms, do not run concurrent moves with different journal locations. The default without this flag remains `.sf-move`.

The first version requires one explicit nonempty namespace and one named type in each moved PHP file. It rejects moved files with namespace functions/constants, parser errors, ambiguous Composer mappings, symlinked move paths and destination collisions. A grouped import with comments can be adjusted in place, but splitting it across unrelated namespace roots fails if doing so could lose those comments. The PHP reader's known heredoc limitation also blocks relocation of affected candidate files.

With the default in-project journal, Linux rejects source or destination paths on a different filesystem before changing sources, because staging and rollback use hard links and renames. On other platforms a cross-filesystem I/O failure in this mode can still require manual recovery from the journal. PSR-4 namespace prefixes must have a trailing backslash, and moved PHP file names must use the `.php` extension with that exact case.

PHPDoc types, possible class names in strings, namespace fallback behavior, `__NAMESPACE__`, location-dependent expressions and matching non-PHP text are review warnings, not automatic changes. `apply --accept-warnings` acknowledges those warnings in the exact saved plan. It does not repair them or bypass stale-plan checks. Computed/dynamic references and arbitrary external file formats remain outside static guarantees. Complete any required manual changes before application by rebuilding the plan, or after application before using the result.

Reference search covers `.php` syntax and text hints in `.inc`, `.phtml`, `.json`, `.yaml`, `.yml`, `.xml`, `.neon`, `.ini`, `.twig`, `.md`, `.ts`, `.tsx`, `.js`, `.jsx`, `.vue` and `.txt`. Components `.git`, `.sf-move`, `.idea`, `vendor`, `node_modules` and `var` are excluded. Other symlinks are recorded as review warnings and never followed. Additional literal files or directory trees may be omitted with repeatable `--exclude PATH`, visible in the saved plan. Exclusions cannot overlap the move or Composer manifest. Limits are 50,000 visited entries, 8 MiB per searched/moved file, 256 MiB of source input, 128 MiB per plan and 4 MiB of review output. Limits fail explicitly, without silently truncating references. The command runs no PHP, Composer, Git or deployment operations.

### `sf code` — structural summary of a source file (Go + PHP + Python + TS/JS/Vue)

After a search, use `sf code --at Task.php:24 Task.php:26 panel.ts:12` to see numbered lines with five lines of context on each side and the smallest known enclosing declaration. Use `-C 0` for the exact lines or `--whole` for the declaration. PHP, TS, JS and Vue use one-based original file positions. Adjacent or overlapping ranges in the same scope merge. If the declaration is unknown or ambiguous, the preview still works and `--whole` reports an error. JSON blocks include `file`, requested `lines`, optional `scope`, and the selected range and text or an error. A failed lookup preserves the other ranges and exits nonzero.

A compact structural summary of a file **without function bodies**: for Go —
package, imports, types (struct fields + tags, interface methods), function
and method signatures, const/var; for PHP — namespace, class/interface/trait/
enum, extends/implements, attributes (`#[ORM\…]`/`#[Route]`/`#[IsGranted]`),
constructor dependencies, properties, method signatures; for Python — imports,
top-level classes (with bases) and their methods, module-level functions and
assignments; for TS/JS/Vue (`.ts/.tsx/.mts/.cts`, `.js/.jsx/.mjs/.cjs`,
`.vue`) — imports, top-level declarations, **members** of
`interface`/`type`/`enum`, classes with their method names, and for `.vue` — the component,
`defineProps`/`defineEmits`/`defineModel`, stores and API calls it uses, and
the components referenced from `<template>`. It replaces `cat`-ing a whole file
when what's needed is shape or API — which is exactly where read tokens go.

Go uses the stdlib `go/parser`. PHP uses `dimasma0305/php-parser-go` v0.1.1 with a native PHP 8.5 grammar, including property hooks, asymmetric visibility and full DNF types. Supported syntax is parsed from the original bytes. Structural summaries can recover from syntax errors, but always mark those results `Partial` and include original diagnostics. Legacy normalization remains isolated as a lossy recovery fallback, including a place for future syntax workarounds. Python and TS/JS/Vue use a line-based extractor (approximate, no full parser; for Python, nested defs and docstring text are skipped; for JS the type-level patterns simply never match).

PHP property summaries include hook signatures and explicit write visibility. Structural JSON includes promoted properties as well as constructor dependencies, with modifiers, attributes and hook metadata. Text summaries omit ordinary promoted dependencies already shown under `ctor`.

`sf code` is a thin **router**: it dispatches by extension to per-language
libraries under `internal/common/code/{gocode,phpcode,pycode,tscode}` (each tested
in isolation), runs multiple files **in parallel**, and aggregates the
result. Pass a list of files: `sf code a.go b.php api/types.ts`. Or
`<file> <symbol...>` to **slice** one or more symbols (the source of each
function/method/type; Go, PHP, Python, TS/JS/Vue) instead of the whole file — a symbol that
isn't found doesn't fail the others, it's just noted as missing. Invariant:
**compact-or-raw** — if a file can't be parsed, or the summary isn't
shorter, the full file is returned (== `cat`), never an error, so `sf code`
preserves readable content on parser failures. A missing or unreadable file is an error: other files in a batch remain visible, but the command exits nonzero and the failure is recorded in history.

An explicit Twig path such as `sf code templates/panel.html.twig` returns the complete template with a raw header or the usual JSON raw envelope. The command never evaluates the template. Twig has no structural backend, so the summary threshold does not apply. Symbol selectors, `-n`, `--api`, `--brief` and `--exported` are unavailable for Twig. Directory walks, globs and symbol discovery keep their existing language lists. For a narrow search in large templates, use `sf grep --ext twig --group -C 3 'KEY'`.

For structural summaries below **8 KB**, the raw file comes back behind a one-line `# raw: …` header (per file inside a batch). The project's own A/B measured structural round-trips losing to a plain read on small files. `SOFIA_CODE_RAW_BELOW=<bytes>` moves this summary threshold; `0` disables the passthrough.

For file summaries, `sf code --json` emits one compact JSON object per file, each on its own line. If a summary cannot be built, the object contains `raw: true`, a note and the original source in `content`.

Explicit symbol requests always parse and slice, including files below 8 KB: `sf code small.php get getDiscount` returns the requested method bodies and reports missing names. Text output falls back to the raw file when the combined slice would be larger than the original. For ordinary symbol selections, `--json` returns an ordered array with `file`, `symbol` and either `text` or `error` with optional `available` names. It never substitutes raw source for JSON. If every selection fails, the command still exits nonzero with a diagnostic. The summary threshold does not affect symbol validation.

For a numbered overview, run `sf code -n file.php` with one PHP, TS, JS or Vue path. Below the usual raw threshold this prints the source with original line numbers. Larger files show qualified symbol names and inclusive ranges from the same index used for selection. It falls back to numbered source if the index is unavailable, empty or more expensive. In the JSON array, `summary` contains either `declarations` with symbol and line ranges or `raw: true`, original `content` and the range for a nonempty file.

For PHP, TS, JS and Vue citations, use `sf code -n file.php first second` (`--lines`) or `sf code a.php::A::first b.php::second` (implies numbering). These forms print the path, inclusive range and original line numbers, including PHP attributes. Requests are grouped in first-seen file order and parsed once per file. In a batch, a bare path requests a file summary alongside the selected excerpts, as in `sf code Panel.ts client.js::api.load`. The first file can take positional names immediately before the first explicit selector, as in `sf code a.php first second b.php::run`. After that, qualify each symbol with its file. Use one mode per path and avoid globs and summary flags. A summary follows the usual compact-or-raw rules. Its JSON entry contains `file` and either `summary` (the ordinary summary object) or `error`. If a script member has the wrong owner and only one qualified name fits, the error suggests that name without selecting it automatically. Selected excerpts stay numbered even on small files. A failed selection exits nonzero and keeps the successful excerpts. In this mode `--json` produces an array of objects with `file`, `symbol`, and either `text`, `start_line`, `end_line` or `error`. Use `--force` when a repeated call must return the full data.

PHP slices also accept properties and hooks: `sf code Example.php 'Example::$name' 'Example::$name::get'`. Quote the selector to protect `$` from the shell. `$name` and `$name::get` work when unique. A property with several variables returns their shared declaration, and a promoted property returns its constructor parameter. Slices preserve original bytes, comments inside the declaration and line endings. Syntax errors anywhere in the file are rejected, with no normalization, and ambiguous bare names require qualification.

For TS/JS/Vue use `sf code -n panel.ts open close` or mix explicit selectors such as `sf code panel.ts::Panel.open api.js::client.load Editor.vue::save Task.php::Task::run`. Script members use a dot. Vue line numbers refer to the original component, including lines above the script block. Numbered overloads and accessors produce a separate range for each declaration, so the same symbol can appear more than once. Omit `-n` in the single-file form for plain source. CLI JSON for symbol slices preserves literal `<`, `>` and `&`, including PHP operators. Escape JSON separately before embedding it in HTML.

TS/JS slices preserve source text and adjacent JSDoc for top-level functions, simple named bindings, classes/types, class members (`Class.method`) and direct members of named object literals (`API.load`). Bare member names work when unique; an exact top-level name takes precedence. Overload signatures and accessor pairs are returned together. Vue slices search both inline `<script>` and `<script setup>` blocks without including template/style markup; duplicate names across the blocks are ambiguous. The extractor tracks lexical delimiters, comments, strings, regexes and template interpolation; it is not a TypeScript parser/type checker. JSX bodies, external Vue scripts and unsupported script languages return errors. Nested local bindings, destructuring names and arbitrary object/call expressions are not indexed. Node.js is not required to run sf.

The `sf` CLI omits the cost footer for detected agent sessions (including Codex with a thread ID) and explicit `SOFIA_SOURCE=agent`. Set `SOFIA_FOOTER=on` to show it or `off` to hide it. Ordinary CLI JSON stays machine-readable. The footer and call history estimate command output, often relative to a whole file. For a cost comparison, measure the complete task against a targeted alternative, including follow-up calls, cached input, output and correctness.

**`--api`** (PHP): the effective public surface of a class — its own methods
plus methods from `use`-d traits (recursively) plus inherited ones from
`extends`, each with a `via` column naming its source. One call instead of
`find vendor | grep`/`cat`-ing traits and parents by hand; resolved via PSR-4
(the class's own namespace plus `vendor/composer/autoload_psr4.php`),
gracefully falling back to `# unresolved` for anything it can't resolve.
`--exported` on a class with traits/a parent adds a one-line hint pointing at
`--api`.

```bash
sf code internal/server/server.go
sf code frontend/src/api/types.ts frontend/src/views/ProductsView.vue  # several at once
sf code src/User/Entity/User.php --exported    # public API only
sf code vendor/acme/lib/src/FluentThing.php --api  # the full surface: traits+inheritance
sf code internal/server/server.go Server.Routes  # slice of a single method
sf code internal/cc/cc.go Parse ingestEntry      # slice several symbols at once
sf code frontend/Track.ts FleetTrack.draw calcT # TS method and function
sf code frontend/Editor.vue save                # inline Vue script binding
```

Measured: Go **6–23×**, PHP **2–20×** (`--api` over traits/inheritance
**~10×**), TS/Vue **~6–14×**, JS **~13–50×** against `cat`
([docs/measurements/tools/code.md](docs/measurements/tools/code.md)).

### `sf vue routes` — vue-router route map

```bash
sf vue routes --root /path/to/frontend               # finds router/index.ts
sf vue routes frontend/src/router/index.ts --md
```

Parses `createRouter({ routes: [...] })` into a flat table `{path, name,
component, meta}` (nested `children` are flattened onto the parent). The
frontend counterpart of a backend routes command. Measured: **~6.3×** against
reading the router file
([docs/measurements/tools/vue-routes.md](docs/measurements/tools/vue-routes.md)).

### `sf changed` — classified git diff

A compact diff summary instead of reading the full `git diff`: per file —
status, churn (+/-), category (source/test/config/docs/build/migration),
language, and the **functions/classes touched** (from git's own funcname
context, no file parsing), plus per-category totals.

```bash
sf changed                 # working tree vs HEAD (+ untracked)
sf changed --staged        # staged only
sf changed HEAD~3          # last 3 commits
sf changed main..HEAD --md
```

Measured: **~48×** against the full `git diff` (22.7k→0.47k tokens), at
roughly the size of `--stat`, but with classification and touched symbols
included ([docs/measurements/tools/changed.md](docs/measurements/tools/changed.md)).

### `sf worktrees` — cross-project overview of worktree forks

Read-only, cross-project view of git-worktree dev forks under a parent
directory (`/www` by default, override with `--www`), so every parallel
session is visible at a glance. For repos that ship a `dev/worktree.sh`
script, each row is enriched with that script's stack state, health, ports
and dirty/ahead flags (via its own `ls --json`); other repos just show their
plain linked worktrees. The tool itself is read-only — create/remove forks
through the project's own `dev/worktree.sh`.

```bash
sf worktrees               # all forks (TOON)
sf worktrees --json        # machine-readable
sf wt --md                 # alias + markdown
sf worktrees --www ~/code  # scan a different parent directory
```

### `sf doctor` — installation health

The `calllog` check opens the configured history file for append without inserting a sample call. It can create an empty file. This tests current access and cannot reconstruct missing entries.

Not a token tool but insurance against a silent deploy gap: one call checks
that the local `sf` install is current and working.

```bash
sf doctor          # TOON checklist; exit 1 if anything fails
sf doctor --json
```

Checks: **staleness** — `bin/sf` older than the git HEAD it's linked from
(the classic "fixed it in git but forgot to rebuild" trap, where the agent
keeps running the stale binary; core check, `fail`); **path** — whether `sf`
on `$PATH` resolves to the binary that's actually running; **completions** —
whether the fish/bash scripts are installed; **claude** — whether the
`claude` CLI is available; **hook** — whether the PreToolUse `sf hook pre`
hook is configured in `~/.claude/settings.json`; **skill** — whether the
`sf-context` skill is installed under `~/.claude/skills/` and not stale;
**calllog** — the resolved log path. A non-zero exit code on any `fail`
makes it a usable gate in a script or make target
([docs/measurements/tools/doctor.md](docs/measurements/tools/doctor.md)).

### `sf gripe` — feedback when sf didn't help

Not a token tool but a feedback channel. It catches the one failure class
invisible in `calls.jsonl`: sf exited 0 but produced the wrong thing, **or**
the agent had to fall back to `cat`/`rg`/`grep` because sf didn't cover the
case. Hard failures (non-zero exit) are already in the log and visible via
`sf history --failed --source agent`.

```bash
sf gripe 'sf code .kt does not structure it — dumped raw, had to read in full'  # record one
sf gripe                                                                        # list (newest first)
sf gripe --limit 50 --md
```

An entry is auto-tagged with project, session and time (so the text itself
can stay short) and logged like any other call (`tool=gripe`); a bare
`sf gripe` is a reader for the maintainer and doesn't itself write a log
entry. `sf doctor` surfaces the count of gripes accumulated since the last
build, so the loop closes without manual copy-pasting
([docs/measurements/tools/gripe.md](docs/measurements/tools/gripe.md)).

### `sf hook` + skill `sf-context` — guarding the Read channel

Intercepts the single biggest spend channel: full reads of large source
files. A Claude Code PreToolUse hook calls the hidden `sf hook pre` command:
a full `Read` or bare `cat` of a source file `sf code` can read (Go/PHP/Python/TS/JS/Vue) ≥8K is denied
**once** with a hint toward `sf code <file>` / `sf code <file> <Symbol>`; an
identical repeat call is allowed (so a Read-before-Edit flow doesn't break).
Modes via `SOFIA_HOOK_MODE`: `off | suggest | nudge (default) | strict`;
threshold via `SOFIA_HOOK_MIN_BYTES`. The pass-through path writes nothing to
the log; fired nudges show up under `sf history --tool hook.nudge --stats`.
Fail-open: with no `sf` on `$PATH`, sessions behave exactly as before.
Configuration (global, `~/.claude/settings.json`):

```json
"hooks": {"PreToolUse": [{"matcher": "Read|Bash",
  "hooks": [{"type": "command", "command": "sf hook pre", "timeout": 10}]}]}
```

The `sf-context` skill (`skills/sf-context/SKILL.md` → `~/.claude/skills/`,
installed by `make install`) documents the same decision tree — structural
read → narrow search → point-read a single body — for any project;
`sf doctor` checks both the hook and the freshness of the installed skill
copy. Philosophy and metrics — [docs/measurements/tools/hook.md](docs/measurements/tools/hook.md).

### `sf init` — one-shot per-project onboarding

Wires a project up for its coding agents in one pass: a managed sf block in
`AGENTS.md` (markers `<!-- sf:begin -->`/`<!-- sf:end -->`, safe to rerun —
it replaces its own block in place), the `sf-context` skill installed into
`$CLAUDE_DIR/skills`, the PreToolUse hook merged into
`$CLAUDE_DIR/settings.json` (backing up the old file to `settings.json.sf-bak`
first), and the `sofia` MCP server registered in the project's `.mcp.json`
(Claude Code's project-scope MCP config — nothing else installs this yet).
The last three steps only fire when Claude Code is actually detected (on the
machine and/or in the project); otherwise they're reported as skipped rather
than failing the call.

```bash
sf init                # full onboarding for the current directory
sf init --project ../other-repo
sf init --check         # dry run: report what each step would do
sf init --force         # also overwrite a hand-edited installed skill
sf init --corporate     # AGENTS.md only — no ~/.claude or .mcp.json writes,
                        # for locked-down environments
sf init --revert        # undo it all; --check combines for a dry run
```

`--revert` removes everything init wired: the managed `AGENTS.md` block (the
file itself when it held nothing else), the installed skills, the PreToolUse
hooks and the MCP registrations — surgically, leaving every other key, hook
and line in those files untouched. The `.sf-bak` backups are kept rather than
restored (they may predate later hand edits); a hand-edited skill copy is
left alone unless `--force`.

Codex CLI is wired the same way, automatically, whenever `sf init` detects
it on the machine (`~/.codex` or `$CODEX_HOME`) — the hook and MCP server go
into `$CODEX_HOME/config.toml`, the skill into `$HOME/.agents/skills`. See
[docs/codex.md](docs/codex.md) for what that hook does on Codex (no `Read`
tool — reads happen via `Bash`), manual TOML snippets, and the
`--corporate` story under enterprise lockdown.

### `sf claude` — launch Claude Code for a project

Pairs with `sf init`: `init` wires a project up (AGENTS.md, skill, hook, MCP),
`sf claude` launches into it. It's a thin wrapper around the `claude` CLI —
the only binding is running with cwd set to the project dir, so claude loads
that project's own root `AGENTS.md`/`CLAUDE.md` the normal way. No separate
instruction tree, no injected prompt unless you opt in.

```bash
sf claude                        # launch claude in the current directory
sf claude myproj                 # launch $SF_CLAUDE_DIR/myproj
sf claude myproj 2               # fork s2 of myproj (needs dev/worktree.sh)
sf claude --dir ~/code/myproj
sf claude myproj --model opus --permission-mode plan
sf claude myproj --task "add error handling to fetchUser in api.js"
sf claude myproj --dry-run       # print the resolved command, don't launch
```

Project resolution for a bare name, in order: `--dir` wins outright; else a
saved alias; else an existing `$SF_CLAUDE_DIR/<project>` (the projects root —
set it once and every project resolves under it); else a dir next to you,
`./<project>` or `../<project>` (the sibling form also picks the current dir
when it's named `<project>`). If none match, `sf` searches a couple of levels
under `$SF_CLAUDE_DIR` and the current dir for a directory of that name — a
single hit launches, several list for you to pick — and remembers the choice as
an alias in `~/.config/sofia/projects.yaml`, so the next `sf claude <name>` is
instant. Override or curate that file by hand anytime. With no name at all,
it's the current directory.
Set `$SF_CLAUDE_PROMPT_FILE` to a file of extra system-prompt text if you
want claude to see something beyond `AGENTS.md`; unset, none is added.

A second positional forks the session into an isolated git-worktree copy of
the project via that project's own `dev/worktree.sh` (own branch, own
stack), created on first use — a bare number `N` maps to fork `sN`.

`--task`/`-t` runs claude non-interactively (`claude -p`) and exits with its
status code, for scripting or CI.

### `sf composer` — PHP package tree overview

Compact views over the `composer.json` files in a tree instead of `cat`-ing
each one by hand (plus `git tag` and grepping `phpstan.neon`). Useful for a
monorepo or a set of sibling package repos.

```bash
sf composer ls /path/to/your/packages   # one row per package: version/type/php/phpstan/scripts/deps/dev
sf composer show array-reader           # one package in detail (scripts with their commands, all deps)
sf composer check enum                  # run the check gate, collapsed to pass/fail
sf composer check --root /path/to/your/packages   # every package
```

- **`ls`** — walks the tree (`internal/walker`) → TOON `{pkg, version
  (git tag), type, php, phpstan, scripts, deps, dev}` (`deps` = require,
  `dev` = require-dev, both without `php`/`ext-*`). Measured: **~7.3×**
  against reading 9 `composer.json` files
  ([docs/measurements/tools/composer-ls.md](docs/measurements/tools/composer-ls.md)).
- **`show`** — full metadata for one package (by name/dir/path): scripts
  with their commands, require/require-dev. Measured **~2.6×**.
- **`check`** — runs each package's `check` script (test+phpstan+cs) and
  collapses the verbose output into `{pkg, status, exit, dur_ms, fail}`.
  Measured: **~17×** per package, ~30× across a whole collection
  ([docs/measurements/tools/composer-check.md](docs/measurements/tools/composer-check.md)).

### `sf packagist` — release status vs Packagist

For every package in a tree: local tag vs whether it's pushed vs the latest
version on Packagist → shows what still needs tagging/updating (the webhook
doesn't fire for every package).

```bash
sf packagist status /path/to/your/packages
sf packagist status --offline /path/to/your/packages   # local tags only
sf packagist release array-reader 2.1.0 --dry-run       # preview a release
sf packagist release array-reader 2.1.0                 # tag+push+update+verify
```

- **`status`** — one row per package: `{pkg, local_tag, pushed, packagist,
  state}`; `state` = in-sync | needs-update | unpublished | no-tags |
  local-stale. Measured: **~23×** against a manual check (git plus parsing 9
  p2 documents)
  ([docs/measurements/tools/packagist-status.md](docs/measurements/tools/packagist-status.md)).
  Read-only (HTTP to p2 + `git ls-remote`).
- **`release <pkg> <version>`** — **mutating**: an annotated tag (reused if
  it already exists) → push to origin → Packagist's `update-package` →
  polling p2 until the version shows up. Token: `$PACKAGIST_API_TOKEN`, or a
  per-vendor dotfile under `~/.config/<vendor>/packagist.env`. `--dry-run`
  prints every step without touching anything; `--allow-dirty`,
  `--username`, `--timeout`
  ([docs/measurements/tools/packagist-release.md](docs/measurements/tools/packagist-release.md)).

### `sf github` — CI runs, PR digest, branch cleanup

```bash
sf github ci array-reader --root /path/to/your/packages   # latest runs
sf github ci enum --root /path/to/your/packages --watch    # wait for the final status, one row
sf github ci --root /path/to/your/packages                 # rollup across the whole tree

sf github pr            # your open PRs across all repos + CI status
sf github pr --md       # markdown table (for humans)

sf github branches              # non-default branches across your own repos
sf github branches --delete     # delete branches whose PR is already merged
```

- **`ci`** wraps `gh run list/view` into TOON `{id, workflow, status,
  conclusion, branch, event, created, title}`. The listing itself is
  roughly 1× on tokens (but scriptable, and resolves a package by name);
  the real win is `--watch`: silent polling until the run finishes plus one
  final row, instead of `gh run watch`'s verbose stream (and a non-zero exit
  code on failure). When the target is a tree of packages (the root isn't a
  git repo itself), it prints a per-package rollup — one row per package
  with its latest run (a `pkg` column, `# failing=K` in the header when
  something's red) — one call instead of looping over packages by hand
  ([docs/measurements/tools/github-ci.md](docs/measurements/tools/github-ci.md)).
- **`pr`** — a single `gh api graphql` call collects every open PR
  (`author:@me` + `review-requested:@me`) across all repos, plus a CI rollup
  of the head commit and the review decision. TOON
  `{repo, num, ci(✓/✗/⏳/–), review, role, draft, title}`; PRs needing
  action (broken CI / changes requested) sort first. The saving comes from
  **collapsing** per-PR `gh pr checks` into one rollup (like `--watch`
  above): **14.7×** on a real run, and the ratio grows with the number of
  PRs and matrix jobs
  ([docs/measurements/tools/github-pr.md](docs/measurements/tools/github-pr.md)).
- **`branches`** — lists every non-default branch across your own
  (non-fork, non-archived) repos with age, the newest associated PR, and a
  status (merged | closed | open | no-pr); branches safe to delete (PR
  already merged) sort first. A single `gh api graphql` call. `--delete`
  removes branches whose PR is merged (`--delete=closed` also removes
  closed-PR branches); worktree branches are always left for manual removal.

### `sf cc` — Claude Code session analysis

A context provider over the agent's own transcripts
(`~/.claude/projects/**.jsonl`). Unlike `sf history` (which is about
**sofia's own** `calls.jsonl`), `cc` reads Claude Code's own sessions: 2–4 MB
of raw JSON compressed into a TOON digest of a few hundred tokens. The
project root is resolved from `--projects-dir`, then `$CC_PROJECTS_DIR`,
then `~/.claude/projects`.

```bash
sf cc ls                          # session index across all projects, newest first
sf cc ls --project myproject --since 24h
sf cc show last                   # digest of the last session
sf cc show 6bd96fc7                # by session-id prefix
sf cc show myproject               # last session of a project, by name
sf cc resume myproject             # a tiny brief for a cheap session restart
sf cc prompts myproject            # human turns only, in full
sf cc bash myproject --category db # executed commands: deduped, categorised, counted
sf cc candidates --project myproject # tool candidates: what's repeated/expensive
sf cc value                        # weekly $ delta + token-type breakdown, from your own transcripts
sf cc value --quota                # subscription angle: sf's own token savings, last 7 days
```

A session selector resolves everywhere the same way as an xref lookup:
`last` → id prefix → project name → path.

- **`show`** — an on-screen digest: metadata, **real** token counts from the
  transcript's own `usage` records, human prompts (system-reminders,
  continuation summaries and tool_results filtered out), a tool-call
  histogram, a bash breakdown by category, files touched, token-heavy
  results, PRs. Measured: **~400–940×** against reading the raw transcript
  ([docs/measurements/tools/cc-show.md](docs/measurements/tools/cc-show.md)).
- **`ls`** — a session index with real out/cache tokens; ≈22 tokens/session.
- **`prompts`** — human turns verbatim, in order.
- **`bash`** — commands deduped + categorised (search/read/git/test/build/db/
  fs) + counted; `--full` for the full text, `--min-count`/`--category`.
- **`candidates`** — a meta-tool: scans one or many sessions and ranks where
  the token budget actually goes, by **measured** tokens: `heavy_tools`
  (tokens per tool), `repeated_commands`, `repeated_reads`. This is
  "measure the value before building" as a command — how the next tool
  candidates get found.
- **`value`** — your own weekly $ delta and token-type breakdown, from
  Claude Code's own transcripts
  ([docs/measurements/tools/cc-value.md](docs/measurements/tools/cc-value.md)).
  On a flat-fee subscription plan there's no $ to save, so `--quota` swaps
  in a different report: it reads sf's own `calls.jsonl` (not your
  transcripts) and shows how many output tokens sf handed back to you
  instead of a raw read/grep/diff, plus the single busiest 5-hour window —
  the actual unit a subscription's quota resets on.

### Output format

Structural readers and search tools normally default to **TOON** for agent-facing tables. This is not a universal format: code slices and small-file fallbacks return source, diagnostics use text, and plugins define their own contracts (for example JSON database rows or Extended JSON documents). Use JSON when another program must parse the result. A short plain-text lookup can be cheaper than a table; TOON is not automatically the smallest encoding.

Built-in commands emit compact JSON with no indentation when JSON is selected. Whitespace inside string values is preserved. Commands with a byte budget such as `sf grep` measure the compact output before selecting the page, so more complete records may fit. Follow `page.next_offset` for the next page. For an indented view, pipe JSON to `jq .`. Third-party plugins control their own formatting.

Set `SOFIA_FORMAT=json` for JSON by default on commands using the shared format flags. Valid values are `toon`, `md` and `json`. Leave the variable unset or empty for the command's built-in default. An explicit `--format`, `--json` or `--md` takes precedence. Incompatible explicit flags still fail. For example, `SOFIA_FORMAT=json sf grep --group TODO` keeps the requested text layout, as do `-l` and positive `-C`. Use an explicit `--json` without these display options when a script requires JSON. Fixed-format commands and plugins with their own format handling can behave differently. Plugins using the Go SDK need to be rebuilt with the updated helper.

Tools supporting the common format flags accept these aliases:

```bash
sf grep --md   TODO   # equivalent to --format=md
sf grep --json TODO   # equivalent to --format=json
```

## Shell completion

Cobra generates dynamic suggestions: package names, `--format` values,
directories for `--root`. Both Fish and Bash.

**Fish:**

```fish
./bin/sf completion fish | source                                       # for this session
./bin/sf completion fish > ~/.config/fish/completions/sf.fish           # permanently
```

**Bash:**

```bash
source <(./bin/sf completion bash)                                                       # for this session
./bin/sf completion bash > ~/.local/share/bash-completion/completions/sf                 # permanently
```

Once installed, `<Tab>` works:

```
sf composer show <Tab>          → array-reader, enum, ...
sf grep --ignore-dir <Tab>      → vendor, node_modules, ...
sf grep --format <Tab>          → toon, md, json
```

## Call history

Every call is written to a JSONL log. The path is resolved by priority:

1. `$SOFIA_LOG_DIR/calls.jsonl` — explicit override (CI, dev mode).
2. `$XDG_STATE_HOME/sofia/calls.jsonl` — XDG default.
3. `~/.local/state/sofia/calls.jsonl` — fallback (matches the XDG spec's
   own default).

Every sofia binary (`sf` and the standalone binaries) writes to the same
file, so `sf history` aggregates the full picture. Every entry is tagged
with a `source` — `agent` (how Claude invokes it; detected via
`CLAUDECODE=1` in the Bash tool's environment), `manual` (typed by hand in a
terminal), or `test` (`go test` runs never write to the shared log at all).
Entries also carry `sid`, resolved from `CLAUDE_CODE_SESSION_ID`, explicit `SOFIA_SESSION_ID`, or Codex's `CODEX_THREAD_ID` — and `tag` — the project (`SOFIA_TAG`, or the basename of the git
root otherwise). Parallel sessions don't interfere with each other: the env
is inherited down the process tree, and log writes are atomic.

Use `SOFIA_SOURCE=benchmark` with a separate `SOFIA_LOG_DIR` for CLI acceptance/format measurements; `--source agent` alone cannot distinguish such checks from real work. `build` records the host build revision and dirty state; `plugin_version` records the plugin manifest version. Participating plugins provide a bounded optional summary without duplicating the history entry. Sensitive commands with `log_args: false` suppress that channel as well. These are produced stdout estimates, not billed tokens, post-truncation context, or end-to-end task duration.

Codex thread IDs are used for attribution, not evidence that an earlier answer survived compaction. Automatic `code` dedup stubs remain off when `CODEX_THREAD_ID` is present unless `SOFIA_DEDUP_WINDOW` is explicitly set.

```bash
sf history                                  # last 20 calls
sf history --since 24h --limit 50           # last 24h
sf history --tool grep                      # a single tool
sf history --stats --source agent           # clean agent-only aggregates (no manual/test noise)
sf history --stats --top-inputs 10          # aggregates + top-10 input arguments
sf history --session 6bd96fc7               # one session (same id as `sf cc`)
sf history --tag myproject --source agent   # agent traffic for one project
sf history --adoption --since 7d            # adoption by project × source over a week
sf history --stats --format md              # markdown, for reports
sf history --histogram=hour                 # calls by hour of day
sf history --histogram=day --since 7d       # last week, by day
sf history --clear                          # truncate the log
```

`--adoption` aggregates by `(project, source)`: call count, distinct
sessions (by `sid`), errors, failed% and total tokens — which projects
actually adopt `sf` (agent) versus running it by hand.

`--stats` reports, per tool: call count, errors, total/mean/p50/p95/max
duration, total output size, and the top-N most frequent arguments (to spot
repeated queries — candidates for caching).

### Sample entry

```json
{"ts":"2026-05-21T01:36:00Z","tool":"grep","source":"agent",
 "sid":"fb92295c-9af0-4931-960c-8d0567ec309f","tag":"myproject",
 "args":["--format=toon","DeleteUser"],
 "fp":"0f290d253081ac56","dur_ms":477,"exit":0,"out_bytes":4533,"out_tokens":1180,
 "summary":{"inputs":["DeleteUser"],"queries":1,"total_hits":22}}
```

### Log fields (useful for analysis)

| Field | What it gives you |
|---|---|
| `ts` | When it was called — time-of-day patterns |
| `tool` | Which tool — per-tool breakdowns |
| `source` | `agent` (Claude, via `CLAUDECODE=1`) / `manual` / `test` — separates agent traffic from manual use |
| `sid` | Claude, explicit Sofia or Codex session ID; per-session attribution (only Claude transcripts join with `sf cc`) |
| `tag` | Project (`SOFIA_TAG`, or basename of the git root) — adoption by project |
| `args` | Command inputs; built-in tools may normalize flags. Code slices include requested symbols. |
| `fp` | SHA-256 prefix of the sorted args — groups equivalent queries |
| `dur_ms` | Duration — total/mean/p50/p95 |
| `exit` | Exit code — error rate |
| `out_bytes` | Size of the stdout payload, in bytes |
| `out_tokens` | Approximate LLM token cost (see `internal/tokens`: ASCII bytes/4 + non-ASCII runes×1) |
| `summary.inputs` | Canonical names/values that top-inputs is built from |
| `summary.total_hits` | How many places in the code matched — spotting bloated responses |

### What might get added later

- **Cache hits** — once tools learn to cache, a `cache_hit` field in the log.
- **Delta between calls sharing an `fp`** — to detect speed regressions.
- **Anti-pareto: rarest but slowest `fp`** — optimisation candidates.
- **A real tokenizer (tiktoken-go)** — the ASCII heuristic currently
  diverges from actual billing by ±20–30%; fine for trends, not for literal
  cost attribution.

## Packs

`sf pack install <git-url|dir>` installs a "pack" — a git repo or local
directory holding a `pack.yaml` — laying out everything it declares: sf
plugins (`$XDG_DATA_HOME/sofia/plugins`), Claude skills/commands (`$CLAUDE_DIR`,
env override, default `~/.claude`), and project instructions/templates
(`--project`, default cwd). A destination the pack doesn't own, or one edited
by hand since install, blocks the install as a conflict; `--force` overwrites
it.

```yaml
schema: 1
name: acme
description: Acme agent pack
plugins:
  - path: plugins/acme
instructions:
  - src: instructions/AGENTS.md
claude:
  skills: [ { src: skills/my-skill } ]
```

`sf pack list` / `info <name>` / `status [<name>]` / `uninstall <name>` round
out the lifecycle.

`sf pack new <name>` scaffolds a new, installable pack skeleton to build one
from scratch. Already have a project set up the way you like it? `sf pack
export <name>` captures its AGENTS.md and installed plugins into a new pack,
ready to install elsewhere or share.

Writing a plugin from scratch rather than pulling one from a pack?
`sf plugin new <name>` scaffolds a working one — see
[docs/plugins.md](docs/plugins.md) for the 5-minute walkthrough. For a
declarative plugin with no code — one that just names your project's layers and
lets the host synthesize `layers`/`grep`/`refs` grouped by layer — reach for a
Tier-1 adapter (`sf plugin new <name> --adapter`); see
[docs/adapters.md](docs/adapters.md). Building a Go tool instead of a plugin?
The parsers and primitives behind `sf` itself are importable directly — see
[docs/sdk.md](docs/sdk.md).

## Layout

```
sofia/
├── embed.go                      # go:embed the sf-context skill (package sofia; used when there's no repo checkout)
├── cmd/                          # Go binary entry points (one per tool)
│   ├── sf/                       # master CLI with all subcommands
│   └── common/<tool>/            # standalone binaries: grep, cc, code, changed, doctor,
│                                  #   composer, packagist, github, vue, worktrees
├── internal/                     # reusable packages
│   ├── calllog/                  # JSONL call log (XDG path) + Counter + Fingerprint
│   ├── cc/                       # `sf cc` — Claude Code session digests
│   ├── cli/                      # Cobra command tree for the master binary (RootCmd)
│   ├── common/changed/           # `sf changed` — classified git diff
│   ├── common/code/              # `sf code` — structural file summary (Go/PHP/Python/TS/JS/Vue)
│   ├── common/composer/          # `sf composer` — PHP package tree overview
│   ├── common/doctor/            # `sf doctor` — installation health (staleness)
│   ├── common/github/            # `sf github` — CI runs, PR digest, branch cleanup
│   ├── common/grep/              # `sf grep` — cross-project search
│   ├── common/gripe/             # `sf gripe` — feedback on silent misses
│   ├── common/hook/              # `sf hook pre` — PreToolUse guard for the Read channel
│   ├── common/initcmd/           # `sf init` — per-project onboarding (AGENTS.md, skill, hook, MCP)
│   ├── common/packagist/         # `sf packagist` — release status + publishing
│   ├── common/refs/              # `sf refs` — symbol def/use finder with enclosing context
│   ├── common/vue/               # `sf vue routes` — vue-router route map
│   ├── common/worktrees/         # `sf worktrees` — cross-project worktree overview
│   ├── envfile/                  # .env load/save/prompt
│   ├── history/                  # `sf history` — reads and aggregates the call log
│   └── launch/                   # `sf claude` — launch Claude Code for a project
├── pkg/                          # public Go SDK (Tier 3, semver-stable) — see docs/sdk.md
│   ├── cliflags/                 # shared flag helpers (--md/--json, dir completion, arg hints)
│   ├── codectx/                  # enclosing-function lookup for PHP/TS/Twig/INI
│   ├── emit/                     # output budget: compact-or-raw (SmallerOf)
│   ├── matcher/                  # line-based search (literal + regex)
│   ├── php/                      # PHP 8.5 summaries and source slices
│   ├── strdist/                  # Levenshtein for typo hints (did you mean)
│   ├── tokens/                   # fast heuristic LLM token estimate
│   ├── toon/                     # TOON primitives (Scalar, JoinList)
│   └── walker/                   # parallel tree walker
└── bin/                          # gitignored — build artifacts
```
