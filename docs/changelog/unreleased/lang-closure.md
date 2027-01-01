### Added

- `fathom-lang closure`, `cycles` and `paths` walk the dependency, link and order graph of a tree, with JSON or DOT output (provisional). `complete` means nothing unread may hide an arc, `tree_complete` covers arcs inside the tree, and a symbol key a whole file does not hold exits 2.
- `paths` answers `yes`, `no` or `unknown` in `reach`, and says `no` only with full coverage (provisional). `closure -go-config GOOS/GOARCH/cgo0` follows the Go package members of one build.
- `closure -kinds order` follows GitHub Actions `needs`, Compose `depends_on` and Taskfile `deps`, and can read complete (provisional).
- `closure -kinds build-context` and `image-name` walk from a source file to the images and workloads built from it, including Skaffold builds (experimental).
- `closure -reverse -go-packages` prints the Go package folders a change can reach. `closure -rows` prints the graph as JSON Lines rows with recursive SQL recipes (both provisional).
- `closure -root NAME=DIR` walks several trees as one graph, joined by package name except for Cargo. `closure`, `closure -brief` and `closure -rows` list package URLs and reasons for withheld URLs on external nodes. `cycles` and `paths` use node IDs without package details (provisional).
