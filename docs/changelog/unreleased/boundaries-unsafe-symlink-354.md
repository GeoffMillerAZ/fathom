### Fixed

- `fathom-lang boundaries` discovery no longer drops a symlink whose name falls outside the path grammar: like an unsafe-named regular file it is kept unread, so a rule it might fall under reads unverified instead of clean (issue 354).
