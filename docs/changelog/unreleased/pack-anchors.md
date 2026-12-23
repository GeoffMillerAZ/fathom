### Fixed

- `fathom-lang pack` (provisional) reads `-at ./a.go:3` as `a.go`, as `at` does. It answered `not-in-tree` for a file that exists.
- `pack -diff` lists a file that the diff emptied under `unheld`. It left the file out without a word.
