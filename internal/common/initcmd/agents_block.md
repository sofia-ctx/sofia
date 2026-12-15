<!-- sf:begin -->
## Source context via `sf`

- For a PHP method and its callers, start with `sf refs NAME --body --ext php`. Check the listed candidates if ambiguous. Hits are textual.
- Already know the path? Read related methods together with `sf code -n file.php first second` or `sf code a.php::first b.php::second`. Reuse the line numbers.
- Use `sf code FILE SYMBOL...` for other supported languages, `sf code FILE` for structure and `sf grep --group -e PATTERN` when enclosing scopes matter. For a classified diff use `sf changed [range]` where allowed.
- Use narrow `rg` for plain text and read small files directly. Skip redundant searches and broad directory maps. Repeat a deduplicated read with `--force` only if needed.
<!-- sf:end -->
