### Added

- `fathom-lang at` and `outline` say which symbol holds a line and how a file nests, also for TOML tables and unclaimed YAML key paths (provisional). No source text is printed, and a line the reader cannot vouch for reads `unknown`.
- `at`, `window` and `annotate` answer `unknown` on every line of a TypeScript or JavaScript file with a syntax error the grammar could not fit. `find` lists such files under `unfit`, and `outline` carries the error count.
- `fathom-lang window` prints the lines to read around a position, and `outline -skeleton` shows each documentation comment span, for Go, shell, Kotlin, PHP, Ruby and other code dialects. A span of 0 never means there is no comment.
