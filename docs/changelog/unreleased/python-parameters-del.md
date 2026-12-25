### Fixed

- `fathom-lang delta -parameters` now lists a Python function or method as `unknown` with reason `rebound` when a `del` statement names it, by name or by attribute. It no longer reports definite parameter changes for it.
- `fathom-lang delta -parameters` no longer reports a changed default or annotation for a `u` string prefix or for a trailing comma in a tuple of two or more items.
