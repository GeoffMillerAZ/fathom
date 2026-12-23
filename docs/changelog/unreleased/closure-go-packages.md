### Added

- `fathom-lang closure -reverse -go-packages` (provisional) prints the Go package folders a change to a Go file can reach, with the `closure-go-packages` schema. Arcs come from the written imports of every Go file and say when the file is a test or build-tagged. An unread or unparsed Go file, or a `replace`, workspace or vendor folder that could move an import, leaves `complete` false. `compose.ReverseGoPackages` returns the same answer. The default `closure` output does not change.
