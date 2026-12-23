### Added

- `fathom-lang extract -git DIR -rev REV` and `fathom-lang treedelta -git DIR A B` (provisional) read a revision from the object store of a repository, with no git binary and no network. Every object is checked against its id, and the output carries the verified git tree id beside the tree digest. The new package `pkg/lang/gittree` (provisional) serves such a tree as a read-only `fs.FS`.
