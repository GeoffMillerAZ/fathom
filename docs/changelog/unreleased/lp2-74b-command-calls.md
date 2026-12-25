### Added

- `fathom-lang commands -calls` (provisional) says which declared command each GitHub Actions `run` step and `package.json` script calls, as linked, missing or unknown with a reason, and lists declared commands that no read call links to. A literal `actions/checkout` path is mapped back to the tree, and a name that only a `%:` rule would accept reads `catch-all`.
