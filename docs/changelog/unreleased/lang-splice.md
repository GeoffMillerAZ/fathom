### Added

- `fathom-lang splice` (experimental) merges one Go file by symbol. It takes the base, ours and theirs and prints the merged bytes, or exits 1 with one reason from a closed list. Two new symbols or imports at one place are both kept. It writes no file. `change.SpliceFile` returns the same answer. It also merges a Python file, by functions and classes, and may refuse with `bound-twice` or `indent-differs`.
