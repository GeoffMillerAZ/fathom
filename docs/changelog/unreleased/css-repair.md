### Fixed

- CSS with a doubled semicolon, a semicolon right after `{`, a range media query or a named `@container` now reads complete, and so does a `style` block that holds a Go template action. `find`, `links` and `check` no longer drop such a file.
- A name that a template action is part of is not reported. The file reads incomplete (`css-templated-name`).
