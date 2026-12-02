### Fixed

- A9: a Go symbol's `Line`/`EndLine` under a `//line` directive (as goyacc emits) now name the physical line of its own file, not the directive's numbering, so a symbol span reads the right text.
