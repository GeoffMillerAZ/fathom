### Added

- `fathom-lang` symbols from Go, Python, TypeScript and Java carry `visibility` (`public`, `private` or `unknown`),
  with `visibility_unknown` naming why. It is the declaration's own visibility in its own file, not whether an
  enclosing declaration lets a caller reach it. `ReadVisibility` in `pkg/lang` fills both.
