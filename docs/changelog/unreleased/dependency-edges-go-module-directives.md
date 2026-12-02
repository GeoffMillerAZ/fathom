### Fixed

- The Go dependency reader resolves local imports in modules with ordinary `go.mod` directives. It discloses affected replacements, exclusions and legacy module graphs, and leaves malformed module configuration incomplete.
