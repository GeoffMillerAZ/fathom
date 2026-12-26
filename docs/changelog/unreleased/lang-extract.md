### Added

- `fathom-lang extract` prints the symbols, references with their lines, unresolved items and facts of the files you name. It reads in a supervised child, so a file that hangs or takes over `-max-memory` (4 GiB) reads incomplete and the batch goes on.
- `extract -archive` reads tarballs without extracting them and writes resumable JSON Lines (provisional). `-result-cache` is not allowed with it, and data after the archive end is refused.
- `extract -rows` prints JSON Lines rows, and `fathom-lang rows` prints the SQLite or DuckDB SQL that loads and queries them, including identical Go bodies (provisional). Check `rows_identity_duplicates` first, and treat a row marked `lower_bound` as partial.
- `extract -result-cache DIR` reuses the complete result for unchanged bytes, path and reader (provisional). It is off by default, and a build with no released version keeps nothing.
- `fathom-lang schema` prints the JSON Schema of each output, also published under `docs/schema/fathom-lang/`, and `schema -compat DIR` exits 1 when a key was removed or retyped. Symbol addresses have the form `PATH#KEY~DISAMBIGUATOR`, and `PATH#KEY` works for a key declared once.
