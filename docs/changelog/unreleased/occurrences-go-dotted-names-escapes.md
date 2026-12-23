### Fixed

- `fathom-lang occurrences` lists Go files as skipped with `unmeasured-dialect` for a dotted name such as `fmt.Println`, instead of reporting a complete read with no matches.
- `fathom-lang occurrences` counts a name in the value of an interpreted Go string, so an escape such as `\n` separates words and `\x41` is the letter it encodes.
