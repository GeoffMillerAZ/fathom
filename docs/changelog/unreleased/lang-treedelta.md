### Added

- `fathom-lang treedelta OLD NEW` compares two directory trees file by file with a digest per tree, using no version control (provisional). A tree it cannot read whole reads `unknown`.
- `treedelta -symbols` traces Go, Python and JavaScript symbols that moved or were renamed (provisional). Other code dialects are listed as unread.
- `treedelta -graph` compares the dependency graphs of the two trees (provisional).
- `treedelta -locks` says which packages an npm or Cargo lockfile change added, removed or changed (provisional).
- `treedelta -facts` compares the facts of two trees, including protobuf and OpenAPI field types (provisional). A fact it could not compare is listed as `unknown` with its reason.
