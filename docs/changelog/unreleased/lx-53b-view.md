### Changed

- `pkg/lang/view` and the verbs that read it (`at`, `window`, `annotate`) answer `unknown` on every line of a TypeScript, TSX or JavaScript file whose grammar could not fit part of it (`syntax_error_count` above zero), with the nearest symbol read as the hint, and `touched` is not complete there. Before this change such a line answered `found` with an outer symbol, though the reader may have lost the declaration that holds it. Other dialects, and files with no such place, answer as before (LX-53b).
- `fathom-lang annotate` exits 1 when any record names a line of such a file: each such row is unresolved, `unknown` with the error `span-unavailable` (LX-53b).
- `fathom-lang find` keeps printing the matches of such a file, and exits 1 as for an incomplete tree read when it lists one under `unfit` (LX-53b).
- `fathom-lang outline` carries the count of such a file: `syntax_error_count` in its JSON (omitted when zero and for every other dialect) and `syntax_error_count=N` in its text header (LX-53b).
