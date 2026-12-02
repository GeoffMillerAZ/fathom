### Fixed

- A `certifies:` marker under a `//line` directive now reports the test file's physical line, not the directive's line.
- The Go typed pass reads generated Go (goyacc output with `//line` directives) at its physical file and lines: the file stays in the connector's scope, edges into its functions are no longer dropped as out of scope, and an unresolved call's marker carries the physical line. cgo files still resolve from their source file. The typed-edge epoch moves to 9, so the typed pass re-runs once on every Go service.
