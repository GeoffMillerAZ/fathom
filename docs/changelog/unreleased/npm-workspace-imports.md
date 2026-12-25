### Changed

- `fathom-lang deps`, `closure` and `affected` (provisional) follow an import of a sibling package in an npm, yarn or pnpm workspace on a tree with nothing installed. The importer declares it by a `workspace:` spec, or for npm and yarn by `*` or the member's exact version. A registry range, a build output not in the tree, a shared name and an undeclared member stay unknown.
