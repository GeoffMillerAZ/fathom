### Changed

- `fathom-lang affected` (provisional) answers Go files from written imports when no kind flag is given. It adds `go_packages` and `not_in_tree`, a test file reaches only the tests of its folder, and a deleted file no longer widens to every file or exits 1. Go callers use `compose.AffectedGoPackages`.
