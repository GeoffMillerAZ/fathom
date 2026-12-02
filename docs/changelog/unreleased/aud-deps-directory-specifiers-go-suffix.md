### Fixed

- A1: a relative TypeScript or JavaScript specifier ending in `/` binds the directory (its manifest entry or index), never a sibling file of the same name.
- A2: the relative specifiers `.`, `..` and any ending in `/.` or `/..` bind the directory they name, never a sibling file of the same name.
- A15: a Go file whose platform suffix precedes a further dot, such as `x_windows.gen.go`, is read as GOOS/GOARCH-constrained the way go/build reads it, so an import of a package holding only such files is no longer a definite directory edge.
