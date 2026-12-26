### Added

- `fathom-lang occurrences` lists every written use of a name in Go, Python, Java, C, C++, C#, Rust, TypeScript, JavaScript, CUE, bash, PostgreSQL, Terraform and GitHub Actions files (provisional in most). A file it cannot read whole is skipped with its reason, and computed names read `unknown`.
- `occurrences -brief` counts skipped rows, and most code languages skip a dotted name such as `fmt.Println` with a reason instead of reporting no match. Escapes in Go strings and in JavaScript identifiers are decoded.
- `occurrences -of PATH#NAME` lists only the uses of one Go package level function, type, variable or constant (provisional). Methods and fields are refused.
