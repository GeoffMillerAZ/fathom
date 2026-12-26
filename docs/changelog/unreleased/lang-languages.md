### Added

- `extract` gives Go, Python, TypeScript, JavaScript, C#, Java and Rust declarations body, signature or context fingerprints, and Jenkinsfile and PHP symbols a byte digest. Equal values mean equal tokens, never equal behavior, and a symbol without one says why.
- A symbol `signature` stops before the first quoted literal, so strings, defaults and images are not printed. Go, Python, TypeScript and Java symbols carry the `visibility` of their own declaration.
- The library also reports reference lines, Markdown section and CUE field ranges, doc comment spans and TypeScript ambient variable declarations.
- `at`, `window` and `outline` name the block at a line in configuration files such as CSS, Kubernetes, Compose, Helm and Dockerfile. An item that is not closed or not read has no end line.
- Go templates read as the `go-template` dialect, with `define` and `block` as symbols.
- Markdown reads leave out sections that a heading form makes unsure, and say so. Headings held in lists have withheld fingerprints.
- Plain text, CSV, JSON Lines, `go.sum` and JSON data files read with no edges, so they do not stop dependency answers that follow imports and embeds.
- A tree-sitter read whose syntax query fails reads incomplete and keeps the symbols it read.
