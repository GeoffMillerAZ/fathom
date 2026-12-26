### Added

- `fathom-lang deps` and `pkg/lang/deps` list direct dependencies of Go, Python, TypeScript, JavaScript, Rust, Java, C, CUE, Dockerfile, HTML, CSS, shell and Godot files, with every gap named. Java, C, Rust, HTML and CSS are unmeasured, so no closure through them claims complete.
- Go callers can inspect each reader's dialects and trust, and each result has a `coverage` record per edge kind (provisional). `deps -rows` prints the same as JSON Lines.
- Go imports resolve through `go.work`, vendor directories and build constraints, with `runtime` edges for the standard library and candidate archive pins.
- Go test files and external test packages get their own edges, and `complete_kinds` says which edge kinds of a file are certain even when its package membership is not.
- TypeScript and JavaScript imports resolve through relative paths, aliases, package exports, lockfile pins and Node built-ins. A bare name reads external only when the tree proves it is not a local package, and an unread parent configuration leaves the file unread.
- `deps`, `closure` and `affected` follow sibling package imports in npm, yarn and pnpm workspaces with nothing installed (provisional). A package export with no loaded file behind it reads unknown.
- Python imports resolve from packages, `src` layouts and `__init__.py` files, and each file gains `implied` edges to its package initializers. A name no tree file can supply reads `outside-tree`, and an undecidable package root reads incomplete.
- `deps`, `closure` and `affected` follow literal `source` paths between shell scripts, and other paths leave the file incomplete.
- `//go:embed` matches and CUE `@embed` files are `embed` edges, so a changed data file reaches its importers.
- `-any-build` on `deps` and `closure` reads every Go build at once and marks edges that only some builds have. `deps -build-context DIR DOCKERFILE` reads a Dockerfile's sources against the context and ignore file you name (both provisional).
- `deps -export` writes declared unit pairs for a closure engine. `deps -tree` reads dependencies from one bounded tree inventory and writes a companion file that binds what was read.
- External Go and npm dependencies carry a package URL or the reason none is given (provisional).
- Any tracked UTF-8 path without control characters is read, including names such as `[...slug]` or `(group)`.
