### Added

- `fathom-lang review -git DIR OLD NEW` (provisional) reviews two revisions from the object store, so no tree is copied out. An id from `git stash create` reviews uncommitted tracked changes. Untracked files are not in it.
- Every `-git` revision may now be a unique short id of 7 or more digits, and may be followed by `~N`.
