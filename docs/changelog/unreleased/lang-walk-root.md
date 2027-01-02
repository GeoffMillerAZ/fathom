### Fixed

- `fathom-lang extract -walk` now finds sibling files when the root is a symlink to a directory. Helm templates keep their chart context. The walk skips symlinks inside the tree and excludes `.git`.
