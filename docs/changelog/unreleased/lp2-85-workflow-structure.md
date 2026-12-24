### Fixed

- `check` no longer reads a GitHub Actions workflow clean when its shape breaks the workflow syntax: a missing `on`, `jobs`, `runs-on` or `steps`, an empty file, an unknown key or a value of the wrong kind.
- `inventory` no longer lists a job's local call without its folder as an input with an empty reference. `extract` still reports the call as unresolved.
