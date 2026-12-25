### Fixed

- `fathom-lang occurrences` finds a JavaScript or TypeScript identifier written with a unicode escape.
- `fathom-lang occurrences` skips Python, Java, TypeScript and JavaScript files for a dotted name, as it did Go files. It no longer reads them as holding no match.
- The range and node of a decorated Python, JavaScript or TypeScript symbol start at its first decorator.
