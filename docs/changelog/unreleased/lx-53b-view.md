### Changed

- `pkg/lang/view` and the verbs that read it (`at`, `window`, `annotate`) answer `unknown` on every line of a TypeScript, TSX or JavaScript file whose grammar could not fit part of it (`syntax_error_count` above zero), with the nearest symbol read as the hint, and `touched` is not complete there. Before this change such a line answered `found` with an outer symbol, though the reader may have lost the declaration that holds it. Other dialects, and files with no such place, answer as before. `view.UnfitSyntax` reports the condition (LX-53b).
- `fathom-lang find` lists each such file it read and its `-dialect` filter admits under a new summary field `unfit` (reason `unfit-syntax`, omitted when empty), keeps printing its matches, and exits 1 as for an incomplete tree read (LX-53b).
- `fathom-lang outline` carries the count of such a file: `syntax_error_count` in its JSON (omitted when zero and for every other dialect) and `syntax_error_count=N` in its text header (LX-53b).
