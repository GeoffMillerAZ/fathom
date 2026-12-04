### Added

- `fathom-lang deps -rows` prints the direct dependencies as JSON Lines, one `file` row with `complete`, `measured`, `trusted` and, when present, `complete_kinds`, then one row per edge and per unknown, for jq, SQLite or DuckDB. It is provisional. `fathom-lang schema deps` and `deps-rows` print the schemas of the nested document and of a row. Without `-rows` the output is unchanged, and `-rows` with `-export` exits 2.
