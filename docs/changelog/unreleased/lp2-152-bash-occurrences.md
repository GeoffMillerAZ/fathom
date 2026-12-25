### Changed
- `fathom-lang occurrences` and `view.ReadOccurrences` find more bash names, such as `let` operands, `local -n` targets and expansions inside patterns. They list `eval` strings, indirect expansions and computed names under `unknown`. The capability table reads bash occurrences as proven.
