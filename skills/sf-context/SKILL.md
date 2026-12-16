---
name: sf-context
description: Use sf for symbol definitions, callers, source ranges, structural summaries or classified diffs. Plain literal searches and known small files can use native tools.
---

# sf-context

Choose the shortest route to the evidence. When you need a PHP method and its callers, start with `sf refs NAME --body --ext php`. Check candidates for ambiguous names. References are textual matches.

Already know the path? Use `sf code -n file.php first second` or `sf code a.php::first b.php::second` for PHP bodies with original line numbers. Reuse those numbers. For plain text, prefer narrow `rg`. For a known small file, read it directly.

## Decision tree

| Need | Instead of | Call |
|---|---|---|
| A file's shape: types, signatures, API | Read/cat the whole thing | `sf code <file>` (Go/PHP/Python/TS/JS/Vue; ~6–23×; small files auto-return raw) |
| Map a small, relevant directory | reading files one by one | `sf code <dir> --brief` (recursive, one call) |
| Only the public surface | — | `sf code <file> --exported`; PHP with traits/parents — `--api` |
| One function/method/type's body | re-reading the whole file | `sf code <file> <Sym1> [Sym2 …]` (one call, several bodies) |
| Search with enclosing scopes | `rg -C` / `grep -rn` | `sf grep --group --ext=go,php -e '<pattern>'` (60 hits/page, follow `--offset`, use `--regex` for regex) |
| Who defines/uses a symbol | `grep -rn` + opening each caller | `sf refs <symbol>` (one call, with enclosing context) |
| What changed | full `git diff` | `sf changed [range]` (~48×) |
| Resume work with a small context | re-reading everything from scratch | `sf cc resume [proj]` |

`sf <cmd> --help` for flags; `--md`/`--json` for output format; `sf --help` for the full catalog.

## Batching — one call, not one per file

Several relevant files? **One call**: `sf code file1.go file2.go file3.go` —
never one call per file. Every extra tool call costs a full round-trip over
your whole context; batching is where the real savings are. This applies to
`sf grep` too (multiple patterns in one call).

The same goes for symbol bodies: `sf code file.go Run Finish Track` pulls
several bodies in one call. And never re-request a structure or body you
already fetched — earlier tool results are still in your context; look back
instead of calling again.

## When `sf` is NOT needed
- Non-code files (md/json/yaml/config) — plain Read.
- **The file you are about to Edit — plain Read, not `sf`**: the harness
  requires a native Read before Edit anyway, so an `sf code` call on the
  edit target is pure overhead (measured: it re-created the exact loss it
  was meant to fix). Use `sf code` for files you only need to *understand* —
  summaries of small files include the full source plus a header.
- The bodies you need cover most of the file — one full Read beats slicing it
  piece by piece (batched or not).
- Structural summaries can fall back to raw source. Explicit PHP slices require a clean parse. Numbered selections keep successful results and report any failure with a nonzero exit code.

## About the PreToolUse hook
The `sf hook pre` hook may deny the **first** full Read/cat of a large code
file, pointing back here. An identical repeat call goes through (e.g. when a
Read is required right before an Edit).

## If `sf` let you down
It exited 0 but gave you the wrong thing, or you had to fall back to cat/rg —
record it in one line: `sf gripe '<what went wrong>'` (context is attached
automatically).
