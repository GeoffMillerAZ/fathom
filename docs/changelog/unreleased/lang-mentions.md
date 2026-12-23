### Added

- `fathom-lang mentions` and `view.ResolveMentions` (provisional) join each inline code span in Markdown to the Go, Python and TypeScript symbols it may name. Every match is a `candidate`. A span with none is `unknown` with its reason (LP2-47e).
