### Changed

- An empty `fathom-lang` answer now says when nothing could have matched. `find` exits 2 and lists the accepted values for an unknown `-kind` or `-dialect`. `occurrences` exits 2 for a name with a space, tab or round bracket, and skips Go, CUE, Python, Rust, Java, TypeScript and JavaScript files for a dotted name with reason `dotted-name`, not `unmeasured-dialect`. `tasks` skips a tree with no Go file as `no-go-file`. `unused-exports` with no JavaScript module and no TypeScript file reads `status: unknown` with `no-javascript-module` and exits 0.
